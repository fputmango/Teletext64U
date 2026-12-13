// --- HRT Teletekst ---
//
// Croatian teletext service
//
// Copyright (C) 2026 Frank Putman
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/gif"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	hrtCellW = 13
	hrtCellH = 16
)

// How HRT draws its pages (see imagetxt.go): same as MTVA Text
var hrtProfile = &imgTxtProfile{
	name:           "HRT",
	cellW:          hrtCellW,
	cellH:          hrtCellH,
	firstRow:       0,
	rows:           25,
	mosaicX:        [2][2]int{{0, 6}, {6, 13}},
	mosaicY:        [3][2]int{{0, 5}, {5, 11}, {11, 16}},
	separatedX:     [2][2]int{{1, 6}, {7, 12}},
	separatedY:     [3][2]int{{0, 4}, {5, 10}, {11, 15}},
	glyphs:         imgTxtBuildGlyphTable("hrtGlyphArt", hrtGlyphArt, hrtCellW, hrtCellH, hrtRuneToByte),
	glyphTableName: "hrtGlyphArt",
}

var hrtDefaultFastext = [4]string{"110", "150", "300", "500"}

var (
	hrtNextDataRe = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__"[^>]*>(.*?)</script>`)
	hrtNumberRe   = regexp.MustCompile(`[1-8][0-9][0-9]`)
)

type hrtNextData struct {
	Props struct {
		PageProps struct {
			TtxImg string `json:"ttxImg"`
		} `json:"pageProps"`
	} `json:"props"`
}

func hrtGetTeletexPage(pageNr string) bool {
	parts := strings.SplitN(pageNr, "-", 2)
	page := parts[0]
	if _, err := strconv.Atoi(page); err != nil || len(page) != 3 {
		fmt.Println("HRT: invalid page number", pageNr)
		return true
	}
	sub := 1 // counts subpages from 1; subpage 0 (the default) is the first one
	if len(parts) > 1 {
		if v, err := strconv.Atoi(parts[1]); err == nil && v > 0 && v <= 99 {
			sub = v
		}
	}

	img, found, reachable := hrtFetch(page, sub)
	if img == nil {
		if found {
			return true // no usable image (logged)
		}
		if reachable {
			// an old copy is kept on purpose: special editions of pages stay available (archive)
			fmt.Printf("HRT: page %s subpage %d does not exist\n", page, sub)
		}
		return reachable
	}
	pageBuffer, unknown := imgTxtDecodeImage(img, hrtProfile)
	if pageBuffer == nil {
		fmt.Println("HRT: unexpected GIF size", img.Bounds().Size(), "for", page, sub)
		return true
	}
	hrtProfile.logUnknownCells(fmt.Sprintf("%s-%02d", page, sub), unknown)
	pageBuffer[0] = hrtHeaderRow(page)

	// subpages: the previous one exists if this isn't the first, the next one is fetched to see if it exists
	var nav NavignationInfo
	nav.prevSubpage = sub - 1
	if sub < 99 {
		if next, _, _ := hrtFetch(page, sub+1); next != nil {
			nav.nextSubpage = sub + 1
		}
	}
	ps, ns, _ := getPrevNextSubpage(page, nav)

	var output []byte
	output = append(output, []byte("pn=p_\npn=n_\n"+ps+ns)...)
	for _, f := range hrtFastext(pageBuffer[24]) {
		output = append(output, []byte("ftl="+f+"\n")...)
	}
	output = append(output, []byte("<pre>")...)
	for _, r := range pageBuffer {
		output = append(output, r...)
	}
	output = append(output, []byte("</pre>")...)

	savePage(DirHRT, pageNr, output)
	return true
}

func hrtFetch(page string, sub int) (img image.Image, found bool, reachable bool) {
	url := fmt.Sprintf("https://teletekst.hrt.hr/%s-%02d.HTML", page, sub)
	logFetchingPage(url)
	data, code, reachable := imgTxtFetch(hrtProfile.name, url)
	if data == nil {
		// 404: doesn't exist; a server error (5xx) means the service itself is down: not reachable (offline backoff)
		return nil, false, reachable && code < 500
	}
	m := hrtNextDataRe.FindSubmatch(data)
	if m == nil {
		fmt.Println("HRT: no page data in", url)
		return nil, true, true
	}
	var nd hrtNextData
	if err := json.Unmarshal(m[1], &nd); err != nil {
		fmt.Println("HRT: page data error:", err, "for", url)
		return nil, true, true
	}
	b64, ok := strings.CutPrefix(nd.Props.PageProps.TtxImg, "data:image/gif;base64,")
	if !ok {
		return nil, false, true
	}
	gifData, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || !bytes.HasPrefix(gifData, []byte("GIF")) {
		return nil, false, true // a (sub)page that doesn't exist has an HTML error message here
	}
	img, err = gif.Decode(bytes.NewReader(gifData))
	if err != nil {
		fmt.Println("HRT: GIF decode error:", err, "for", url)
		return nil, true, true
	}
	return img, true, true
}

func hrtFastext(row24 []byte) []string {
	var text [4][]byte
	colour := -1
	for _, b := range row24 {
		switch b {
		case 0x01:
			colour = 0
		case 0x02:
			colour = 1
		case 0x03:
			colour = 2
		case 0x06:
			colour = 3
		default:
			if b < 0x20 {
				colour = -1
			} else if colour >= 0 {
				text[colour] = append(text[colour], b)
			}
		}
	}
	links := make([]string, 4)
	for i := range links {
		links[i] = hrtDefaultFastext[i]
		if n := hrtNumberRe.Find(text[i]); n != nil {
			links[i] = string(n)
		}
	}
	return links
}

func hrtHeaderRow(page string) []byte {
	days := []string{"Ned", "Pon", "Uto", "Sri", "čet", "Pet", "Sub"}
	now := time.Now()
	text := fmt.Sprintf("\x07%s\x03HTV 1   \x01%s %02d.%02d.\x03%s",
		page, days[now.Weekday()], now.Day(), now.Month(), now.Format("15:04:05"))
	var header []byte
	for _, r := range text {
		if r < 0x20 {
			header = append(header, byte(r)) // control code
		} else {
			header = append(header, hrtRuneToByte(r))
		}
	}
	row := newPageBuffer(1)[0]
	if len(header) > len(row) {
		header = header[:len(row)]
	}
	copy(row[len(row)-len(header):], header) // right aligned
	return row
}
