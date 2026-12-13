// --- RTV SLO Teletekst---
//
// Slovenian teletext service
//
// Very similar to Telegazeta
//
// Copyright (C) 2026 Frank Putman
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"fmt"
	"image/png"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	rtvsloBaseURL = "https://teletext.rtvslo.si"
	rtvsloCellW   = 12
	rtvsloCellH   = 14
)

// How RTV SLO draws its pages (see imagetxt.go): the same as Telegazeta
var rtvsloProfile = &imgTxtProfile{
	name:            "RTVSLO",
	cellW:           rtvsloCellW,
	cellH:           rtvsloCellH,
	firstRow:        1, // the image has no header row!
	rows:            24,
	mosaicX:         [2][2]int{{0, 6}, {6, 12}},
	mosaicY:         [3][2]int{{0, 4}, {4, 10}, {10, 14}},
	separatedX:      [2][2]int{{1, 5}, {7, 11}},
	separatedY:      [3][2]int{{1, 4}, {5, 9}, {10, 13}},
	glyphs:          imgTxtBuildGlyphTable("rtvsloGlyphArt", rtvsloGlyphArt, rtvsloCellW, rtvsloCellH, rtvsloRuneToByte),
	glyphTableName:  "rtvsloGlyphArt",
	doubleWidthUsed: true,
}

// fastext links when the page has none in its image map: the fastext row of page 109 (Zadnja novica, Slovenija, EU, Svet)
var rtvsloDefaultFastext = []string{"101", "110", "130", "140"}

var (
	rtvsloImageRe   = regexp.MustCompile(`<img id="mainDisplay" src="(/ttxdata/[^"]+\.png[^"]*)"`)
	rtvsloPrevRe    = regexp.MustCompile(`#btnPrPage"\)\.click\(function\(\)\{\s*location\.href = "/([1-8][0-9]{2})/`)
	rtvsloNextRe    = regexp.MustCompile(`#btnNePage"\)\.click\(function\(\)\{\s*location\.href = "/([1-8][0-9]{2})/`)
	rtvsloSubpageRe = regexp.MustCompile(`class="podstranLink[^"]*"\s+href="/[1-8][0-9]{2}/([0-9]+)"`)
	rtvsloAreaRe    = regexp.MustCompile(`<area [^>]*coords="(\d+),(\d+),\d+,\d+"[^>]*href="/([1-8][0-9]{2})/`)
)

func rtvsloGetTeletexPage(pageNr string) bool {
	parts := strings.SplitN(pageNr, "-", 2)
	page := parts[0]
	pageNum, err := strconv.Atoi(page)
	if err != nil || len(page) != 3 {
		fmt.Println("RTVSLO: invalid page number", pageNr)
		return true
	}
	sub := 1 // counts subpages from 1; subpage 0 (the default) is the first one
	if len(parts) > 1 {
		if v, err := strconv.Atoi(parts[1]); err == nil && v > 0 {
			sub = v
		}
	}

	// HTML page: image and navigation
	url := fmt.Sprintf("%s/%s/%d", rtvsloBaseURL, page, sub)
	logFetchingPage(url)
	data, code, reachable := imgTxtFetch(rtvsloProfile.name, url)
	if data == nil {
		if code == 404 {
			return rtvsloNoPage(pageNr, page, sub)
		}
		// a server error (5xx) means the service itself is down: not reachable, so the station gets the offline backoff
		return reachable && code < 500
	}
	html := string(data)
	m := rtvsloImageRe.FindStringSubmatch(html)
	if m == nil || !strings.Contains(m[1], fmt.Sprintf("/%s_%04d.png", page, sub)) {
		return rtvsloNoPage(pageNr, page, sub) // no image of this (sub)page: it doesn't exist
	}

	imgURL := rtvsloBaseURL + m[1]
	logFetchingPage(imgURL)
	pngData, _, reachable := imgTxtFetch(rtvsloProfile.name, imgURL)
	if pngData == nil {
		return reachable
	}
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		fmt.Println("RTVSLO: PNG decode error:", err, "for", imgURL)
		return true
	}
	pageBuffer, unknown := imgTxtDecodeImage(img, rtvsloProfile)
	if pageBuffer == nil {
		fmt.Println("RTVSLO: unexpected PNG size", img.Bounds().Size(), "for", imgURL)
		return true
	}
	rtvsloProfile.logUnknownCells(fmt.Sprintf("%s_%04d", page, sub), unknown)
	pageBuffer[0] = rtvsloHeaderRow(page)

	var nav NavignationInfo
	if p := rtvsloPrevRe.FindStringSubmatch(html); p != nil {
		if v, _ := strconv.Atoi(p[1]); v != pageNum {
			nav.prevPage = v
		}
	}
	if p := rtvsloNextRe.FindStringSubmatch(html); p != nil {
		if v, _ := strconv.Atoi(p[1]); v != pageNum {
			nav.nextPage = v
		}
	}
	subCount := sub
	for _, s := range rtvsloSubpageRe.FindAllStringSubmatch(html, -1) {
		if v, err := strconv.Atoi(s[1]); err == nil && v > subCount {
			subCount = v
		}
	}
	nav.numberOfSubpages = subCount
	nav.prevSubpage = sub - 1
	if sub < subCount {
		nav.nextSubpage = sub + 1
	}
	pp, np := buildPageNavDirectives(nav.prevPage, nav.nextPage)
	ps, ns, _ := getPrevNextSubpage(page, nav)

	var output []byte
	output = append(output, []byte(pp+np+ps+ns)...)
	for _, f := range rtvsloFastext(html) {
		output = append(output, []byte("ftl="+f+"\n")...)
	}
	output = append(output, []byte("<pre>")...)
	for _, r := range pageBuffer {
		output = append(output, r...)
	}
	output = append(output, []byte("</pre>")...)

	savePage(DirRTVSLO, pageNr, output)
	return true
}

func rtvsloNoPage(pageNr, page string, sub int) bool {
	// an old copy is kept on purpose: special editions of pages stay available (archive)
	fmt.Printf("RTVSLO: page %s subpage %d does not exist\n", page, sub)
	return true
}

func rtvsloFastext(html string) []string {
	type area struct {
		x    int
		page string
	}
	var areas []area
	row24 := (24 - rtvsloProfile.firstRow) * rtvsloCellH // the image starts with row 1
	for _, m := range rtvsloAreaRe.FindAllStringSubmatch(html, -1) {
		x, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		if y >= row24 {
			areas = append(areas, area{x, m[3]})
		}
	}
	if len(areas) != 4 {
		return rtvsloDefaultFastext
	}
	sort.Slice(areas, func(i, j int) bool { return areas[i].x < areas[j].x })
	links := make([]string, 4)
	for i, a := range areas {
		links[i] = a.page
	}
	return links
}

func rtvsloHeaderRow(page string) []byte {
	//	days := []string{"ned", "pon", "tor", "sre", "čet", "pet", "sob"}
	now := time.Now()
	//	text := fmt.Sprintf("\x07RTV SLO  %s\x02%s %02d.%02d. \x03%s", page, days[now.Weekday()], now.Day(), now.Month(), now.Format("15:04:05"))
	text := fmt.Sprintf("\x07%s MMC RTV SLO  \x02%02d.%02d.\x03%s", page, now.Day(), now.Month(), now.Format("15:04:05"))
	var header []byte
	for _, r := range text {
		if r < 0x20 {
			header = append(header, byte(r))
		} else {
			header = append(header, rtvsloRuneToByte(r))
		}
	}
	row := newPageBuffer(1)[0]
	if len(header) > len(row) {
		header = header[:len(row)]
	}
	copy(row[len(row)-len(header):], header) // right aligned
	return row
}
