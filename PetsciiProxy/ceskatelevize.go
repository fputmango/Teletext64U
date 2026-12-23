// --- Teletext ČT ---
//
// Czech Teletext service (Česká Televize)
//
// Copyright (C) 2026 Frank Putman
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/webp"
)

const (
	ctAPIURL  = "https://api-teletext.ceskatelevize.cz/pages"
	ctCellW   = 8
	ctCellH   = 12
	ctListTTL = 60 * time.Second // the page list is fetched again after this time (the website does the same)
)

var ctProfile = &imgTxtProfile{
	name:           "CT-TEXT",
	cellW:          ctCellW,
	cellH:          ctCellH,
	firstRow:       1, // the image has no header row
	rows:           23,
	mosaicX:        [2][2]int{{0, 4}, {4, 8}},
	mosaicY:        [3][2]int{{0, 4}, {4, 8}, {8, 12}},
	separatedX:     [2][2]int{{0, 3}, {4, 7}},
	separatedY:     [3][2]int{{0, 3}, {4, 7}, {8, 11}},
	glyphs:         imgTxtBuildGlyphTable("ctGlyphArt", ctGlyphArt, ctCellW, ctCellH, ctRuneToByte),
	glyphTableName: "ctGlyphArt",
}

// fixed fastext links: the main sections of page 100
var ctFastext = []string{"101", "200", "170", "890"}

// --- the page list ---

type ctPage struct {
	Subpages []string `json:"subpages"`
}

var (
	ctListMu   sync.Mutex
	ctList     map[string]ctPage
	ctListTime time.Time
	ctNumbers  []int // all page numbers, sorted (previous / next page)
)

// the page list, fetched again when it is older than ctListTTL. nil, false: not reachable
func ctPages() (map[string]ctPage, []int, bool) {
	ctListMu.Lock()
	defer ctListMu.Unlock()
	if ctList != nil && time.Since(ctListTime) < ctListTTL {
		return ctList, ctNumbers, true
	}
	logFetchingPage(ctAPIURL)
	data, code, reachable := imgTxtFetch(ctProfile.name, ctAPIURL)
	if data == nil {
		if ctList != nil { // keep using the old list
			return ctList, ctNumbers, true
		}
		return nil, nil, reachable && code < 500
	}
	var list struct {
		Data map[string]ctPage `json:"data"`
	}
	if err := json.Unmarshal(data, &list); err != nil || len(list.Data) == 0 {
		fmt.Println("CT-TEXT: page list not readable:", err)
		if ctList != nil {
			return ctList, ctNumbers, true
		}
		return nil, nil, true
	}
	ctList, ctListTime = list.Data, time.Now()
	ctNumbers = ctNumbers[:0]
	for p := range ctList {
		if n, err := strconv.Atoi(p); err == nil {
			ctNumbers = append(ctNumbers, n)
		}
	}
	sort.Ints(ctNumbers)
	return ctList, ctNumbers, true
}

// --- page ---

func ctGetTeletexPage(pageNr string) bool {
	parts := strings.SplitN(pageNr, "-", 2)
	page := parts[0]
	pageNum, err := strconv.Atoi(page)
	if err != nil || len(page) != 3 {
		fmt.Println("CT-TEXT: invalid page number", pageNr)
		return true
	}
	sub := 1 // counts subpages from 1; subpage 0 (the default) is the first one
	if len(parts) > 1 {
		if v, err := strconv.Atoi(parts[1]); err == nil && v > 0 {
			sub = v
		}
	}

	list, numbers, ok := ctPages()
	if list == nil {
		return ok
	}
	info, exists := list[page]
	code := page
	if exists && len(info.Subpages) > 0 {
		if sub > len(info.Subpages) {
			exists = false
		} else {
			code = page + info.Subpages[sub-1]
		}
	} else if sub > 1 {
		exists = false
	}
	if !exists {
		// an old copy is kept on purpose: special editions of pages stay available (archive)
		fmt.Printf("CT-TEXT: page %s subpage %d does not exist\n", page, sub)
		return true
	}

	imgURL := fmt.Sprintf("%s/%s/image.webp?t=%d", ctAPIURL, code, time.Now().Unix())
	logFetchingPage(imgURL)
	data, _, reachable := imgTxtFetch(ctProfile.name, imgURL)
	if data == nil {
		return reachable
	}
	img, err := webp.Decode(bytes.NewReader(data))
	if err != nil {
		fmt.Println("CT-TEXT: WebP decode error:", err, "for", imgURL)
		return true
	}
	pageBuffer, unknown := imgTxtDecodeImage(ctWithColumn0(img), ctProfile)
	if pageBuffer == nil {
		fmt.Println("CT-TEXT: unexpected image size", img.Bounds().Size(), "for", imgURL)
		return true
	}
	ctProfile.logUnknownCells(code, unknown)
	pageBuffer[0] = ctHeaderRow(page)
	pageBuffer[24] = ctFastextRow()

	// previous / next page from the page list, subpages
	var nav NavignationInfo
	i := sort.SearchInts(numbers, pageNum)
	if i > 0 {
		nav.prevPage = numbers[i-1]
	}
	if i+1 < len(numbers) && numbers[i] == pageNum {
		nav.nextPage = numbers[i+1]
	} else if i < len(numbers) && numbers[i] != pageNum {
		nav.nextPage = numbers[i]
	}
	subCount := max(len(info.Subpages), 1)
	nav.numberOfSubpages = subCount
	nav.prevSubpage = sub - 1
	if sub < subCount {
		nav.nextSubpage = sub + 1
	}
	pp, np := buildPageNavDirectives(nav.prevPage, nav.nextPage)
	ps, ns, _ := getPrevNextSubpage(page, nav)

	var output []byte
	output = append(output, []byte(pp+np+ps+ns)...)
	for _, f := range ctFastext {
		output = append(output, []byte("ftl="+f+"\n")...)
	}
	output = append(output, []byte("<pre>")...)
	for _, r := range pageBuffer {
		output = append(output, r...)
	}
	output = append(output, []byte("</pre>")...)

	savePage(DirCT, pageNr, output) // savePage adds the links (lnk=) of the page numbers in the text
	return true
}

// the image with an empty (black) column 0 in front of it, so it has the 40 columns imagetxt.go expects; as a paletted image,
// for imagetxt.go's fast route.
func ctWithColumn0(img image.Image) image.Image {
	palette := make(color.Palette, 8)
	for n := range palette {
		palette[n] = color.RGBA{uint8(n&1) * 255, uint8(n>>1&1) * 255, uint8(n>>2&1) * 255, 255}
	}
	b := img.Bounds()
	out := image.NewPaletted(image.Rect(0, 0, b.Dx()+ctCellW, b.Dy()), palette)
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.Pix[y*out.Stride+x+ctCellW] = imgTxtColourNumber(img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}

func ctHeaderRow(page string) []byte {
	now := time.Now()
	// Header row like it is on Czech TV
	dayStr := []string{"Ne", "Po", "Út", "St", "Čt", "Pá", "So"}[now.Weekday()] // Czech, Sunday first like time.Weekday
	return ctRow(fmt.Sprintf(" \x07CT HD   %s  %s %02d.%02d.\x06%s", page, dayStr, now.Day(), now.Month(), now.Format("15:04:05")), true)
}

func ctFastextRow() []byte {
	return ctRow("\x01Zprávy    \x02Sport     \x03Počasí    \x06Obsah", false)
}

// row of 40 bytes from a text with control codes; right aligned (the header) or left aligned
func ctRow(text string, right bool) []byte {
	var b []byte
	for _, r := range text {
		if r < 0x20 {
			b = append(b, byte(r))
		} else {
			b = append(b, ctRuneToByte(r))
		}
	}
	row := newPageBuffer(1)[0]
	if len(b) > len(row) {
		b = b[:len(row)]
	}
	if right {
		copy(row[len(row)-len(b):], b)
	} else {
		copy(row, b)
	}
	return row
}

// --- characters ---

// The Czech letters Teletext 64 Ultimate can show: č š ž Č Š Ž from the Serbian/Croatian/Slovenian national option
// subset (rtvsloSubset), and the Latin-1 letters of its default G2 font. The other letters become plain letters.
var ctLatin1 = map[rune]bool{'á': true, 'é': true, 'í': true, 'ó': true, 'ú': true, 'Á': true, 'Í': true, 'Ó': true,
	'Ú': true, 'ô': true, 'ß': true}

var ctPlain = map[rune]byte{
	'ě': 'e', 'ř': 'r', 'ů': 'u', 'ď': 'd', 'ť': 't', 'ň': 'n', 'ý': 'y', 'ľ': 'l', 'ĺ': 'l', 'ŕ': 'r', 'ä': 'a',
	'ö': 'o', 'ü': 'u', 'Ě': 'E', 'Ř': 'R', 'Ů': 'U', 'Ď': 'D', 'Ť': 'T', 'Ň': 'N', 'Ý': 'Y', 'É': 'E', 'Ľ': 'L',
	'Ĺ': 'L', 'Ŕ': 'R', 'Ä': 'A', 'Ö': 'O', 'Ü': 'U', 'Ù': 'U', '°': 'o',
	// ASCII characters whose position holds a letter of the national option subset
	'$': 'S', '@': '*', '[': '(', '\\': '/', ']': ')', '^': ' ', '_': '-', '`': '\'', '{': '(', '|': '!', '}': ')',
	'~': '-',
}

func ctRuneToByte(r rune) byte {
	if b, ok := rtvsloSubset[r]; ok {
		return b
	}
	if b, ok := ctPlain[r]; ok {
		return b
	}
	if ctLatin1[r] {
		return byte(r)
	}
	if r == 0x7F {
		return 0x7F
	}
	if r >= 0x20 && r < 0x7F {
		return byte(r)
	}
	return '?'
}
