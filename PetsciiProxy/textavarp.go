// --- Textavarp ---
//
// Icelandic teletext service of RÚV
//
// Copyright (C) 2026 Frank Putman
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const (
	textavarpUserAgent = "Mozilla/5.0 (compatible; PetsciiProxy; Teletext 64 Ultimate)"
	textavarpRows      = 23 // rows 1-23 of the teletext page
)

var (
	textavarpRowRe   = regexp.MustCompile(`(?s)<div><pre>(.*?)</pre></div>`)
	textavarpTokenRe = regexp.MustCompile(`(?s)<span style=['"]([^'"]*)['"]>|<[^>]*>|[^<]+`)

	textavarpColours = map[string]byte{
		"black": 0, "red": 1, "green": 2, "yellow": 3, "blue": 4, "magenta": 5, "cyan": 6, "white": 7,
	}
)

// post-fix
// the two rows of the "Tv íþróttafréttir" mosaics header of sport pages 302-320
var (
	textavarpSportHeaderTop = []byte{0x04, 0x1D, 0x12, 0x23, 0x7F, 0x63, 0x33, 0x73, 0x20, 0x28, 0x3D, 0x6A, 0x6C, 0x68,
		0x24, 0x3E, 0x34, 0x3D, 0x6A, 0x24, 0x2C, 0x34, 0x77, 0x68, 0x24, 0x3E, 0x34, 0x3D, 0x6A, 0x24, 0x34, 0x3C, 0x20,
		0x20, 0x20, 0x20, 0x20, 0x20, 0x20, 0x20}
	textavarpSportHeaderBottom = []byte{0x04, 0x1D, 0x12, 0x20, 0x7F, 0x2A, 0x75, 0x3F, 0x20, 0x20, 0x75, 0x6A, 0x2E,
		0x6A, 0x20, 0x75, 0x35, 0x75, 0x6A, 0x30, 0x77, 0x35, 0x35, 0x6A, 0x20, 0x77, 0x31, 0x75, 0x6A, 0x30, 0x35, 0x35, 0x07}
)

func textavarpGetTeletexPage(pageNr string) bool {
	parts := strings.Split(pageNr, "-")
	page := parts[0]
	sub := 1 // Textavarp counts subpages from 1; subpage 0 (the default) is the first one
	if len(parts) > 1 {
		if v, err := strconv.Atoi(parts[1]); err == nil && v > 0 {
			sub = v
		}
	}

	rows, found, reachable := textavarpFetch(page, sub)
	if rows == nil {
		return reachable
	}
	if !found {
		// an old copy is kept on purpose: special editions of pages stay available (archive)
		fmt.Printf("TEXTAVARP: page %s subpage %d does not exist\n", page, sub)
		return true
	}

	// subpage navigation: the previous one exists if this isn't the first, the next one is probed
	var nav NavignationInfo
	nav.prevSubpage = sub - 1
	if _, nextFound, _ := textavarpFetch(page, sub+1); nextFound {
		nav.nextSubpage = sub + 1
	}
	ps, ns, _ := getPrevNextSubpage(page, nav)

	// header row (the HTML has none)
	row0 := []byte(strings.Repeat(" ", 40))
	copy(row0[8:], fmt.Sprintf("\x02TEXTAVARP%s", getTTXDate()))

	// fastext row: website links
	row24 := []byte(strings.Repeat(" ", 40))
	copy(row24, textavarpLatin1("\x01Fréttir  \x02Veður   \x03Dagskrá  \x06Íþróttir"))

	var output []byte
	output = fmt.Appendf(output, "pn=p_\npn=n_\n%v%vftl=101\nftl=160\nftl=200\nftl=300\n<pre>", ps, ns)
	output = append(output, row0...)
	for _, r := range rows {
		output = append(output, r...)
	}
	output = append(output, row24...)
	output = append(output, "</pre>"...)

	savePage(DirTEXTAVARP, pageNr, output)
	return true
}

func textavarpFetch(page string, sub int) (rows [][]byte, found bool, reachable bool) {
	url := fmt.Sprintf("https://www.textavarp.is/sida/%s/%d", page, sub)
	logFetchingPage(url)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, false, true
	}
	req.Header.Set("User-Agent", textavarpUserAgent)
	resp, err := http.DefaultClient.Do(req) // the default client, so /T requests share downloads (ttiout.go)
	if err != nil {
		return nil, false, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Println("HTTP Error: Could not retrieve page", page, "subpage", sub, "Status:", resp.StatusCode)
		// a server error (5xx) means the service itself is down: not reachable, so the station gets the offline backoff
		return nil, false, resp.StatusCode < 500
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, false, false
	}

	text := string(body)
	if i := strings.Index(text, `id="layerData"`); i >= 0 {
		text = text[i:]
	} else {
		fmt.Println("TEXTAVARP: no page data in", url)
		return nil, false, true
	}

	rows = make([][]byte, textavarpRows)
	matches := textavarpRowRe.FindAllStringSubmatch(text, textavarpRows)
	for i := range rows {
		var cells []textavarpCell
		if i < len(matches) {
			cells = textavarpCells(matches[i][1])
		}
		if len(cells) > 0 {
			found = true
		}
		rows[i] = textavarpRow(cells)
		// make the first news item on page 100 double height, like on TV
		if page == "100" && i == 5 && sub < 2 {
			rows[i][0] = TCC_DOUBLE_HEIGHT
		}
		// make sport header double height, like on TV?
		if page == "300" && i == 0 && sub < 2 {
			// first bytes: 04 1D 07 20; we take the 20 = column 3
			rows[i][3] = TCC_DOUBLE_HEIGHT
		}
	}
	// the "Tv íþróttafréttir" header of the sport pages is two rows of mosaics; some pages (315) leave out the
	// lower half: it is put back (columns 0-31, the date on the right stays)
	if n, err := strconv.Atoi(page); err == nil && n >= 302 && n <= 320 && bytes.Equal(rows[0], textavarpSportHeaderTop) {
		copy(rows[1], textavarpSportHeaderBottom)
	}
	return rows, found, true
}

type textavarpCell struct {
	r      rune
	fg, bg byte
}

func textavarpCells(rowHTML string) []textavarpCell {
	var cells []textavarpCell
	fg, bg := byte(7), byte(0)
	for _, m := range textavarpTokenRe.FindAllStringSubmatchIndex(rowHTML, -1) {
		token := rowHTML[m[0]:m[1]]
		switch {
		case m[2] >= 0: // <span style='color:...;background-color:...'>
			fg, bg = 7, 0
			for _, part := range strings.Split(rowHTML[m[2]:m[3]], ";") {
				key, value, _ := strings.Cut(strings.TrimSpace(part), ":")
				code, ok := textavarpColours[strings.TrimSpace(value)]
				if !ok {
					continue
				}
				switch strings.TrimSpace(key) {
				case "color":
					fg = code
				case "background-color":
					bg = code
				}
			}
		case token == "</span>":
			fg, bg = 7, 0
		case strings.HasPrefix(token, "<"): // other tags (<a>, </a>, ...) don't take a cell
		default:
			for _, r := range html.UnescapeString(token) {
				cells = append(cells, textavarpCell{r: r, fg: fg, bg: bg})
			}
		}
	}
	return cells
}

// A mosaic block is a private use character: U+EE00 + (teletext code - 0x20) for the contiguous blocks, and the same plus 0x20 for
// the separated ones (U+EE20-EE3F and U+EE60-EE7F). Example: the dashed line of 101 and 200 is U+EE2C, the separated middle row
// (code 0x2C); contiguous it is U+EE0C.
func textavarpIsMosaic(r rune) bool {
	return r >= 0xEE00 && r <= 0xEE7F
}

// the teletext code of a mosaic block, and whether it is separated
func textavarpMosaic(r rune) (byte, bool) {
	x := byte(r - 0xEE00)
	return 0x20 + x&^0x20, x&0x20 != 0
}

// converts the cells of a row to 40 teletext bytes
func textavarpRow(cells []textavarpCell) []byte {
	row := []byte(strings.Repeat(" ", 40))
	if len(cells) > 40 {
		cells = cells[:40]
	}
	fg, bg, mosaic, separated := byte(7), byte(0), false, false
	var free []int // spaces since the last character or code, for codes

	// a colour code (alpha or mosaic) in the first free space; false if there is none
	setColour := func(colour byte, gfx bool) bool {
		if len(free) == 0 {
			return false
		}
		code := colour
		if gfx {
			code += TCC_MOSAIC_BLACK
		}
		row[free[0]] = code
		free = free[1:]
		fg, mosaic = colour, gfx
		return true
	}
	// the background of cell i: a code in cell i itself (only if it is a space)
	setBackground := func(i int, colour byte) bool {
		if colour == 0 {
			row[i] = TCC_BLACK_BACKGROUND
		} else {
			if fg != colour && !setColour(colour, mosaic) {
				return false
			}
			row[i] = TCC_NEW_BACKGROUND
		}
		bg = colour
		free = nil
		return true
	}

	for i, c := range cells {
		if c.r == ' ' {
			if c.bg != bg && setBackground(i, c.bg) {
				continue
			}
			free = append(free, i)
			continue
		}
		// a character: first its background (in the last free space), then its colour
		if c.bg != bg && len(free) > 0 {
			last := free[len(free)-1]
			free = free[:len(free)-1]
			if !setBackground(last, c.bg) {
				free = append(free, last)
			}
		}
		isMosaic := textavarpIsMosaic(c.r)
		if c.fg != fg || isMosaic != mosaic {
			setColour(c.fg, isMosaic)
		}
		code, sep := textavarpMosaic(c.r)
		if isMosaic && sep != separated && len(free) > 0 { // separated or contiguous blocks: a code of its own
			row[free[0]] = TCC_CONTINUOUS_MOSAICS
			if sep {
				row[free[0]] = TCC_SEPERATED_MOSAICS
			}
			free = free[1:]
			separated = sep
		}
		switch {
		case isMosaic:
			row[i] = code
		case c.r >= 0x20 && c.r <= 0xFF && c.r != 0x7F:
			row[i] = byte(c.r)
		default:
			row[i] = '?'
		}
		free = nil
	}
	return row
}

// Latin-1 bytes for a string with Icelandic letters (all of them are in Latin-1)
func textavarpLatin1(s string) []byte {
	var b []byte
	for _, r := range s {
		if r <= 0xFF {
			b = append(b, byte(r))
		} else {
			b = append(b, '?')
		}
	}
	return b
}
