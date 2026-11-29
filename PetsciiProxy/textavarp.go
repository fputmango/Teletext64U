// --- Textavarp ---
//
// Icelandic teletext service of RÚV
//
// Copyright (C) 2026 Frank Putman
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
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
	textavarpTokenRe = regexp.MustCompile(`(?s)<span style='([^']*)'>|<[^>]*>|[^<]+`)

	textavarpColours = map[string]byte{
		"black": 0, "red": 1, "green": 2, "yellow": 3, "blue": 4, "magenta": 5, "cyan": 6, "white": 7,
	}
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
		fmt.Printf("TEXTAVARP: page %s subpage %d does not exist\n", page, sub)
		os.Remove(filepath.Join(DirTEXTAVARP, pageNr)) // no old copy of a page that is gone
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
	return rows, found, true
}

// one cell of a row: its character, and the style of the span that starts at this cell (empty if none)
type textavarpCell struct {
	r     rune
	style string
}

// splits the HTML of a row into cells
func textavarpCells(rowHTML string) []textavarpCell {
	var cells []textavarpCell
	style := ""
	for _, m := range textavarpTokenRe.FindAllStringSubmatchIndex(rowHTML, -1) {
		token := rowHTML[m[0]:m[1]]
		switch {
		case m[2] >= 0: // <span style='...'>: belongs to the next cell
			style = rowHTML[m[2]:m[3]]
		case strings.HasPrefix(token, "<"): // other tags (<a>, </a>, ...) don't take a cell
		default:
			for _, r := range html.UnescapeString(token) {
				cells = append(cells, textavarpCell{r: r, style: style})
				style = ""
			}
		}
	}
	return cells
}

func textavarpIsMosaic(r rune) bool {
	return r >= 0xEE00 && r <= 0xEE5F
}

// converts the cells of a row to 40 teletext bytes
//
// The HTML doesn't say whether a colour code is alphanumeric or mosaic: that follows from the first character after it. It also
// leaves out a colour code that doesn't change the colour, for example the yellow text code after a yellow mosaic block (160:
// "<span style='color:yellow'> \uee5f Há- og lágmörk"): the code cell is just a space. So when text follows mosaics (or mosaics
// follow text) without a colour code in between, the space right before it gets the code of the current colour.
func textavarpRow(cells []textavarpCell) []byte {
	row := []byte(strings.Repeat(" ", 40))
	if len(cells) > 40 {
		cells = cells[:40]
	}

	// is the first character after the colour code in cell i (before the next colour code) a mosaic?
	mosaicRun := func(i int) bool {
		for j := i + 1; j < len(cells); j++ {
			if strings.HasPrefix(cells[j].style, "color:") {
				return false
			}
			if cells[j].style != "" || cells[j].r == ' ' {
				continue
			}
			return textavarpIsMosaic(cells[j].r)
		}
		return false
	}

	fg := byte(TCC_ALPHA_WHITE)
	mosaic := false // alphanumeric or mosaic mode
	lastSpace := -1 // the last space since the last character, for a code the HTML left out
	for i, c := range cells {
		switch {
		case strings.HasPrefix(c.style, "color:"):
			code, ok := textavarpColours[strings.TrimPrefix(c.style, "color:")]
			if !ok {
				code = TCC_ALPHA_WHITE // unknown colour: white
			}
			fg, mosaic = code, mosaicRun(i)
			if mosaic {
				code += TCC_MOSAIC_BLACK
			}
			row[i] = code
			lastSpace = -1
		case c.style == "background-color:black":
			row[i] = TCC_BLACK_BACKGROUND
			lastSpace = -1
		case strings.HasPrefix(c.style, "background-color:"):
			row[i] = TCC_NEW_BACKGROUND
			lastSpace = -1
		case c.r == ' ':
			lastSpace = i
		case textavarpIsMosaic(c.r):
			if !mosaic && lastSpace >= 0 {
				row[lastSpace] = TCC_MOSAIC_BLACK + fg
				mosaic = true
			}
			row[i] = byte(0x20 + (c.r - 0xEE00))
			lastSpace = -1
		default: // text
			if mosaic && lastSpace >= 0 {
				row[lastSpace] = fg
				mosaic = false
			}
			if c.r >= 0x20 && c.r <= 0xFF && c.r != 0x7F {
				row[i] = byte(c.r)
			} else {
				row[i] = '?'
			}
			lastSpace = -1
		}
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
