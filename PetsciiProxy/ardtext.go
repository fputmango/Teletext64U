// --- ARD Text ---
//
// German Teletext service
//
// Copyright (C) 2026 Frank Putman
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// html acccent marks with corresponding teletext values and other entities (far from complete, but all we need for now)
var entityMap = map[string]byte{
	"nbsp":   0x20,
	"gt":     '>',
	"lt":     '<',
	"euml":   0xEB, // ë
	"eacute": 0xE9, // é
	"ecirc":  0xEA, // ê
	"egrave": 0xE8, // è
	"iacute": 0xED, // í
	"aacute": 0xE1, // á
	"acirc":  0xE2, // â
	"szlig":  0xDF, // ß
	"Auml":   0xC4, // Ä
	"Ouml":   0xD6, // Ö
	"Uuml":   0xDC, // Ü
	"auml":   0xE4, // ä
	"ouml":   0xF6, // ö
	"uuml":   0xFC, // ü
	"iuml":   0xEF, // ï
	"deg":    0xB0, // °
}

// --- ARD-TEXT ---

func ardtextHasNextSubpage(page string, subpage string) int {
	subpageNumber, err := strconv.Atoi(subpage)
	if err != nil {
		return -1
	}
	if subpageNumber < 2 {
		subpageNumber = 2
	} else {
		subpageNumber++
	}

	url := fmt.Sprintf("https://www.ard-text.de/page_only.php?page=%s&sub=%v", page, subpageNumber)
	resp, err := http.Get(url)
	if err != nil {
		return -1
	}
	defer resp.Body.Close()

	reader := bufio.NewReader(resp.Body)

	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return -1
	}
	if len(line) < 150 {
		return -1
	}
	return subpageNumber
}

// client for ardtextPageExists: does not follow redirects, so the redirect itself can be seen
var ardRedirectClient = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// ardtextPageExists reports whether a page exists. For a page that does not exist, page_only.php returns the next existing page
// (for every subpage number), but index.php answers with a redirect to that page: index.php?page=257 -> 302 -> index.php?page=258.
// Only the status and the Location header are used; the body (about 125 KB for an existing page) is not read.
// When the check itself fails, the page is assumed to exist, so the normal fetch decides.
func ardtextPageExists(page string) bool {
	req, err := http.NewRequest("GET", "https://www.ard-text.de/index.php?page="+page, nil)
	if err != nil {
		return true
	}
	req.Header.Set("User-Agent", imgTxtUserAgent)
	resp, err := ardRedirectClient.Do(req)
	if err != nil {
		return true
	}
	resp.Body.Close()
	if resp.StatusCode < 300 || resp.StatusCode > 399 {
		return true
	}
	// redirected: the page exists only if the redirect points to the same page number
	target := resp.Header.Get("Location")
	i := strings.Index(target, "page=")
	if i < 0 {
		return false
	}
	target = target[i+len("page="):]
	if j := strings.IndexByte(target, '&'); j >= 0 {
		target = target[:j]
	}
	return target == page
}

func ardtextGetTeletexPage(pageNr string) bool {
	parts := strings.Split(pageNr, "-")

	// only checked for the first subpage: the other subpages are reached through its "next subpage" link
	if parts[1] == "0" && !ardtextPageExists(parts[0]) {
		fmt.Println("ARD-TEXT: page", parts[0], "does not exist (ARD redirects it to another page)")
		// remove copies saved before this check existed, otherwise they would still be served
		if old, _ := filepath.Glob(filepath.Join(DirARD, parts[0]+"-*")); len(old) > 0 {
			for _, f := range old {
				os.Remove(f)
			}
		}
		return true
	}

	url := fmt.Sprintf("https://www.ard-text.de/page_only.php?page=%s&sub=%s", parts[0], parts[1])
	logFetchingPage(url)
	resp, err := http.Get(url)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		fmt.Println("HTTP Error: Could not retrieve page", pageNr, "Status:", resp.StatusCode)
		return true
	}

	// determine number of subpages
	var nav NavignationInfo
	nav.nextSubpage = ardtextHasNextSubpage(parts[0], parts[1])
	ps, ns, ct := getPrevNextSubpage(parts[0], nav)

	// Note: the ftl - fastext links are fixed for now; it could be made dynamic in a future release
	// Startseite (100), Sport (200), Wetter (171) and Börse (711)
	// aka: start page, sport, weather, stocks
	// Note: to support prev/next subpage numbers; the full site must be parsed: e.g. https://www.ard-text.de/index.php?page=403
	// and detect something like this: <div id="output_unterseite" class="subpageCounter">1/3</div>
	var output []byte
	output = fmt.Appendf(output, "%v%v%vftl=100\nftl=200\nftl=171\nftl=710\n<pre>", ps, ns, ct)

	// create the ARD Text header, just like it is on TV
	row0 := make([]byte, 40)
	for i := range row0 {
		row0[i] = 0x20
	}
	dt := getArdDate()
	stationPage := "\x07" + parts[0] + "\x06ARD Text\x07" + dt
	copy(row0[7:], []byte(stationPage))
	output = append(output, row0...)

	rows := parseARDRows(resp.Body)

	if len(rows) > 24 {
		rows = rows[:24]
	}

	for _, r := range rows {
		output = append(output, r...)
	}

	output = append(output, []byte("</pre>")...)
	savePage(DirARD, pageNr, output)
	return true
}

// --- Parsing the HTML of page_only.php ---
//
// The HTML is a grid: a <div> per row (rows 1-23), and in it spans like
//
//	<span class='fgbl bgb' style='width:20px;'><nobr><img src='./img/g1g7f.gif'><img src='./img/g1b6a.gif'></nobr></span>
//
// class: the foreground (fg) and background (bg) colour; width: the number of cells (10px per cell); content: a cell per
// character, entity (&nbsp;) or image (a mosaic character). A row has 39 cells: columns 1-39. Column 0 is left out, it always
// holds a control code.
// ARD starts a new span at every change of colour, background or mosaic mode, and the first cell of that span is where the control
// code is. That cell shows a space, or with Hold Mosaics the held mosaic character in the colour before the code: an image with
// another colour than its span (g1g7f in the fgbl span above). So the bytes can be rebuilt cell by cell, with every control code
// in its own cell, and nothing can shift: a span always gets the number of cells of its width.
// Example, row 2 of the logo on most pages (the green and blue bar with half a cell of black between them):
//
//	col:  0  1  2  3  4  5  6  7  8  9 10 11
//	     12 7F 1E 7F 7F 7F 7F 7F 14 6A 1D 07  Sport: ...
//
// green mosaics, Hold Mosaics at col 2 (shows the held block), blue mosaics at col 8 (still shows the held green block), 6A: a blue
// right half (the left half is the black gap), new background at col 10 (shows the held 6A, blue on blue) and white text.

// colours in the class names: class='fgy bgb' is yellow on black
var ardClassColours = map[string]byte{"b": 0, "r": 1, "g": 2, "y": 3, "bl": 4, "m": 5, "c": 6, "w": 7}

// colours in the image names, which differ from the class names for black and blue: g1b6a.gif is blue, g1bl7f.gif is black
var ardImageColours = map[string]byte{"bl": 0, "r": 1, "g": 2, "y": 3, "b": 4, "m": 5, "c": 6, "w": 7}

var ardSpanRe = regexp.MustCompile(`<span class='fg(\w+)(?: bg(\w+))?' style='width:(\d+)px;'><nobr>(.*?)</nobr>`)

// an entity, a mosaic image (g1 + s for separated + colour + the mosaic character in hex), another tag, or a character
var ardTokenRe = regexp.MustCompile(`&[a-zA-Z0-9#]+;|<img src='\./img/g1(s?)(bl|[a-z])([0-9a-fA-F]{2})\.gif'>|<[^>]*>|[^&<]`)

type ardCell struct {
	mosaic bool
	sep    bool
	ch     byte // text: the character (ASCII or ISO-8859-1); mosaic: the mosaic character (0x20-0x3F, 0x60-0x7F)
	colour byte // mosaic: the colour of the image
}

type ardSpan struct {
	fg, bg byte
	col    int // column of the first cell
	cells  []ardCell
}

// the spans of every row
func ardParseGrid(html string) [][]ardSpan {
	// the statistics scripts after the page are not part of it
	if i := strings.Index(html, "<!--"); i >= 0 {
		html = html[:i]
	}
	// double height text (only on a few pages) is in a <p> after the span it belongs to: put it back in the span. Teletext64U uses
	// the double size codes for orange, so it's shown in normal height.
	html = strings.ReplaceAll(html, "</nobr></span><p class='doubleheight'>", "")
	html = strings.ReplaceAll(html, "</p></nobr></span>", "</nobr></span>")

	var rows [][]ardSpan
	for _, div := range strings.Split(html, "<div>")[1:] {
		var spans []ardSpan
		col := 1
		for _, m := range ardSpanRe.FindAllStringSubmatch(div, -1) {
			width, _ := strconv.Atoi(m[3])
			n := width / 10                                                              // 0: only a control code, in the column before (column 0 at the start of a row)
			s := ardSpan{fg: ardClassColours[m[1]], bg: ardClassColours[m[2]], col: col} // no bg class: black
			for _, t := range ardTokenRe.FindAllStringSubmatch(m[4], -1) {
				tok := t[0]
				switch {
				case strings.HasPrefix(tok, "<img"):
					v, _ := strconv.ParseUint(t[3], 16, 8)
					s.cells = append(s.cells, ardCell{mosaic: true, sep: t[1] == "s", ch: byte(v), colour: ardImageColours[t[2]]})
				case strings.HasPrefix(tok, "<"): // a link around a page number, ...
				case strings.HasPrefix(tok, "&"):
					c, ok := entityMap[strings.Trim(tok, "&;")]
					if !ok {
						c = '?'
					}
					s.cells = append(s.cells, ardCell{ch: c})
				default:
					s.cells = append(s.cells, ardCell{ch: tok[0]})
				}
			}
			// the width decides the number of cells
			for len(s.cells) < n {
				s.cells = append(s.cells, ardCell{ch: ' '})
			}
			s.cells = s.cells[:n]
			spans = append(spans, s)
			col += n
		}
		rows = append(rows, spans)
	}
	return rows
}

// the mode a span needs: mosaic if it has a mosaic in its own colour, text if it has a letter, otherwise (only spaces or held
// mosaics) the current mode
func ardSpanMosaic(s ardSpan, current bool) bool {
	for _, c := range s.cells {
		if c.mosaic && c.colour == s.fg {
			return true
		}
		if !c.mosaic && c.ch != ' ' {
			return false
		}
	}
	return current
}

// a cell is held: a mosaic in another colour than its span, shown on the control code cell with Hold Mosaics
func ardHeld(s ardSpan, c ardCell) bool {
	return c.mosaic && c.colour != s.fg
}

// turns the spans of a row into 40 bytes: text as is, mosaics as 7-bit bytes (0x20-0x3F, 0x60-0x7F) and the control codes.
// Note: not with bit 7 set: Teletext64U then draws the block, but doesn't remember it for Hold Mosaics, and draws it contiguous
// after Separated Mosaics.
func ardEncodeRow(spans []ardSpan) []byte {
	out := bytes.Repeat([]byte{' '}, 40)
	isMosaic := make([]bool, 40) // the byte at this column is a mosaic character
	fg, bg := byte(TCC_ALPHA_WHITE), byte(0)
	mosaic, sep, hold := false, false, false

	// a free cell for a control code: column 0, or a cell that shows a space (a held mosaic counts as a space here: its span starts there)
	free := func(col int) bool {
		if col <= 0 {
			return col == 0
		}
		for _, s := range spans {
			if col >= s.col && col < s.col+len(s.cells) {
				c := s.cells[col-s.col]
				return (!c.mosaic && c.ch == ' ') || ardHeld(s, c) || (c.mosaic && c.ch == 0x20)
			}
		}
		return false
	}
	used := make([]bool, 40) // has a control code

	// Hold Mosaics before column p: on a mosaic that repeats the one before it, so the code cell still shows the same block
	setHold := func(p int) bool {
		for q := p - 1; q >= 2; q-- {
			if !isMosaic[q] || !isMosaic[q-1] {
				return false // the mosaic run ends here
			}
			if out[q] == out[q-1] {
				out[q] = TCC_HOLD_MOSAICS
				isMosaic[q] = false
				return true
			}
		}
		return false
	}

	for _, s := range spans {
		wantMosaic := ardSpanMosaic(s, mosaic)

		// the control codes this span needs, in order (followed in nfg/nmosaic, so New Background gets the right colour)
		var codes []byte
		colourCode := func(colour byte, m bool) byte {
			if m {
				return colour + 0x10
			}
			return colour
		}
		nfg, nmosaic := fg, mosaic
		if s.bg != bg {
			if s.bg == 0 {
				codes = append(codes, TCC_BLACK_BACKGROUND)
			} else {
				if nfg != s.bg {
					nfg, nmosaic = s.bg, wantMosaic // New Background takes the foreground colour
					codes = append(codes, colourCode(nfg, nmosaic))
				}
				codes = append(codes, TCC_NEW_BACKGROUND)
			}
		}
		if s.fg != nfg || wantMosaic != nmosaic {
			codes = append(codes, colourCode(s.fg, wantMosaic))
		}

		// the code cells: the first cell of the span, or the cell before it when that one has content (a span at column 1 has
		// its code in column 0); more codes take the next cells
		p := s.col
		if len(codes) > 0 && (len(s.cells) == 0 || !free(p)) && free(p-1) && !used[p-1] {
			p--
		}
		if len(codes) > 0 && p < 40 && p == s.col && ardHeld(s, s.cells[0]) && !hold {
			hold = setHold(p)
		}
		for k, code := range codes {
			if p+k < 40 {
				out[p+k] = code
				isMosaic[p+k] = false
				used[p+k] = true
			}
		}
		// follow the codes
		for _, code := range codes {
			switch {
			case code <= 0x07:
				fg, mosaic = code, false
			case code >= 0x10 && code <= 0x17:
				fg, mosaic = code-0x10, true
			case code == TCC_BLACK_BACKGROUND:
				bg = 0
			case code == TCC_NEW_BACKGROUND:
				bg = fg
			}
		}

		// the cells, except the ones that got a code
		for i, c := range s.cells {
			col := s.col + i
			if col >= 40 || used[col] {
				continue
			}
			switch {
			case c.mosaic && ardHeld(s, c):
				// shown by Hold Mosaics on a code cell; elsewhere a space
			case c.mosaic:
				if c.sep != sep {
					// the class doesn't change for separated mosaics, so there's no new span: the code goes in the space before
					code := byte(TCC_CONTINUOUS_MOSAICS)
					if c.sep {
						code = TCC_SEPERATED_MOSAICS
					}
					sep = c.sep
					// in a free cell before it, as long as there is no visible mosaic in between (its separation would change)
					placed := false
					for k := col - 1; k >= 0; k-- {
						if !used[k] && free(k) {
							out[k], isMosaic[k], used[k] = code, false, true
							placed = true
							break
						}
						if isMosaic[k] && out[k] != ' ' {
							break
						}
					}
					if !placed {
						out[col], used[col] = code, true
						continue
					}
				}
				out[col] = c.ch
				isMosaic[col] = true
			default:
				out[col] = c.ch
			}
		}
	}
	return out
}

// the 23 rows of the page and an extra fastext row
func parseARDRows(r io.Reader) [][]byte {
	data, _ := io.ReadAll(r)
	var rows [][]byte
	for _, spans := range ardParseGrid(string(data)) {
		rows = append(rows, ardEncodeRow(spans))
	}

	/*
		Added an extra FastextLinks row to the teletext page.
		Note: ARD-TEXT doesn't have this in their TV-station nor on the internet service.
		What I did (for now): provide some fixed FTL links. I think it's better than nothing.
		Of course, this could be made more fancy with dynamic info from the HTML page in the future.
	*/
	row := bytes.Repeat([]byte{' '}, 40)
	copy(row[0:], "\x01Startseite   \x02Sport    \x03Wetter   \x06B\xF6rse") // Börse
	return append(rows, row)
}

func getArdDate() string {
	now := time.Now()
	//	months := map[string]string{"Jan": "Jan", "Feb": "Feb", "Mar": "Mär", "Apr": "Apr", "May": "Mai", "Jun": "Jun", "Jul": "Jul", "Aug": "Aug", "Sep": "Sep", "Oct": "Okt", "Nov": "Nov", "Dec": "Dez"}
	//	days := map[string]string{"Sun": "Son", "Mon": "Mon", "Tue": "Die", "Wed": "Mit", "Thu": "Don", "Fri": "Fre", "Sat": "Sam"}
	days := map[string]string{"Sun": "So.", "Mon": "Mo.", "Tue": "Di.", "Wed": "Mi.", "Thu": "Do.", "Fri": "Fr.", "Sat": "Sa."}
	//	return fmt.Sprintf("%s %02d %s  %s", days[now.Format("Mon")], now.Day(), months[now.Format("Jan")], now.Format("15:04:05"))
	return fmt.Sprintf("%s%02d.%02d.  %s", days[now.Format("Mon")], now.Day(), now.Month(), now.Format("15:04:05"))
}
