// --- Image to Teletext data conversion ---
//
// Currently used by:
// - mtvatxt.go
// - telegazeta.go
// - atresmedia.go
// - rtp.go
// - raifp.go
//
// Each cell in the image has the same size, and consists of 2 colours. Each cell can be recognised exactly:
//   - text characters through a glyph table (see the specific <station>_glyphs.go files)
//   - mosaics are not in there; they are detected by sampling their 2x3 blocks
//   - double height characters by reading the cell over two rows, taking every other pixel line
//   - double width characters by reading two cells, taking every other pixel column
//   - double size characters by doing both
//
// Encoding (encodeRow): control codes go in blank cells where possible. When a colour code has no free cell:
//   - Black + New Background tricks, and solid runs as a background instead of full blocks
//   - Hold Mosaics for a colour change inside a repeated mosaic graphic
// Each row is encoded with and without Hold Mosaics; imgTxtRenderRow renders it the way Teletext64U does and imgTxtRowMismatches
// picks the version closest to the image.
//
// Note:
// - Double width and double size are Teletext level 2.5 spec; I currently support level 1.5, which is the default level for
//   most Teletext services. Double width becomes normal text and double size becomes double height!
// - Teletext 64 Ultimate misuses double width and double size control codes for orange text/mosiacs (also not level 1.5 off course)
//   The reason for this initially was the representation of the forum64.de logo, which has orange in it.
//
// Copyright (C) 2026 Frank Putman
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	imgTxtCols     = 40
	imgTxtRows     = 25
	imgTxtMaxCellW = 16
	imgTxtMaxCellH = 16
)

// describes how a service draws its Teletext pages
type imgTxtProfile struct {
	name         string // name used for logging
	cellW, cellH int    // pixels per cell
	firstRow     int    // teletext row of the first pixel row (0, or 1 if the image has no header row)
	rows         int    // number of teletext rows in the image

	// Pixel ranges of the 2x3 mosaic blocks: x for left/right, y for top/middle/bottom
	mosaicX, separatedX [2][2]int
	mosaicY, separatedY [3][2]int

	glyphs          map[imgTxtGlyphKey]byte // shape -> byte sent to the client
	glyphTableName  string                  // name used for logging lines
	doubleWidthUsed bool                    // also look for double width and double size characters

	loggedMu sync.Mutex
	logged   map[string]bool // unknown cell pictures already logged
}

// Some servers (e.g. Antena 3) refuse Go's default User-Agent with a 403, so it presents itself as a browser
const imgTxtUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

var (
	imgTxtClientsMu sync.Mutex
	imgTxtClients   = map[string]*http.Client{}
)

// imgTxtClient returns the HTTP client of a station (name = profile name, e.g. "RTP"); it is made once and reused.
// When the environment variable <name>_PROXY is set, e.g. RTP_PROXY=http://user:password@host:port, the requests of
// that station go through that proxy. This is for broadcasters that block the network of the server (RTP blocks
// hosting providers). Without the variable the requests go directly.
func imgTxtClient(name string) *http.Client {
	imgTxtClientsMu.Lock()
	defer imgTxtClientsMu.Unlock()
	if c, ok := imgTxtClients[name]; ok {
		return c
	}
	c := &http.Client{Timeout: 10 * time.Second}
	if v := strings.TrimSpace(os.Getenv(name + "_PROXY")); v != "" {
		proxyURL, err := url.Parse(v)
		if err != nil || proxyURL.Host == "" {
			// the value is not printed: it holds the password
			fmt.Printf("%s: %s_PROXY is not a valid URL, fetching directly\n", name, name)
		} else {
			t := http.DefaultTransport.(*http.Transport).Clone()
			t.Proxy = http.ProxyURL(proxyURL)
			c.Transport = t
			fmt.Printf("%s: using proxy %s\n", name, proxyURL.Host)
		}
	}
	imgTxtClients[name] = c
	return c
}

func imgTxtFetch(name, url string) ([]byte, int, bool) {
	client := imgTxtClient(name)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		fmt.Println(name+": bad URL:", err)
		return nil, 0, true
	}
	req.Header.Set("User-Agent", imgTxtUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println(name+": connection error:", err)
		return nil, 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		fmt.Println(name+": HTTP error, status", resp.StatusCode, "for", url)
		return nil, resp.StatusCode, true
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Println(name+": read error:", err)
		return nil, resp.StatusCode, false
	}
	return body, resp.StatusCode, true
}

// --- Glyph table ---

// this is a picture of a single character: cellH lines of cellW '#' or '.' characters
type imgTxtGlyph struct {
	char rune
	art  string
}

// this is a cell shape: a number per pixel line, the leftmost pixel in the highest bit used
type imgTxtGlyphKey [imgTxtMaxCellH]uint16

// Turns the pictures into a lookup table
// It stops the program at startup when a picture is malformed or when two characters have the same picture.
func imgTxtBuildGlyphTable(tableName string, glyphs []imgTxtGlyph, w, h int, toByte func(rune) byte) map[imgTxtGlyphKey]byte {
	table := make(map[imgTxtGlyphKey]byte, len(glyphs))
	seen := make(map[imgTxtGlyphKey]rune, len(glyphs))
	for _, g := range glyphs {
		key, err := imgTxtParseGlyphArt(g.art, w, h)
		if err != nil {
			panic(fmt.Sprintf("%s: character %q: %v", tableName, g.char, err))
		}
		if other, dup := seen[key]; dup {
			panic(fmt.Sprintf("%s: characters %q and %q have the same picture!", tableName, other, g.char))
		}
		seen[key] = g.char
		table[key] = toByte(g.char)
	}
	return table
}

// converts a picture of h lines of w '#' or '.' chars into a key
func imgTxtParseGlyphArt(art string, w, h int) (imgTxtGlyphKey, error) {
	var key imgTxtGlyphKey
	lines := strings.Split(strings.TrimSpace(art), "\n")
	if len(lines) != h {
		return key, fmt.Errorf("picture has %d lines instead of %d", len(lines), h)
	}
	for y, line := range lines {
		line = strings.TrimSpace(line)
		if len(line) != w {
			return key, fmt.Errorf("line %d has %d characters instead of %d", y+1, len(line), w)
		}
		for x := 0; x < w; x++ {
			switch line[x] {
			case '#':
				key[y] |= 1 << (w - 1 - x)
			case '.':
			default:
				return key, fmt.Errorf("line %d has %q; only '#' and '.' are allowed", y+1, line[x])
			}
		}
	}
	return key, nil
}

// --- Pixels ---

// holds the image as teletext colour numbers, one byte per pixel
type imgTxtPixels struct {
	w, h int
	p    []byte
}

// one cell's pixels as colour numbers; only the first cellH lines and cellW columns are used!
type imgTxtCellPixels [imgTxtMaxCellH][imgTxtMaxCellW]byte

// Teletext colour control codes: 0 black, 1 red, 2 green, 3 yellow, 4 blue, 5 magenta, 6 cyan, 7 white
func imgTxtColourNumber(c color.Color) byte {
	r, g, b, _ := c.RGBA()
	var n byte
	if r >= 0x8000 {
		n |= 1
	}
	if g >= 0x8000 {
		n |= 2
	}
	if b >= 0x8000 {
		n |= 4
	}
	return n
}

func imgTxtImagePixels(img image.Image) imgTxtPixels {
	bounds := img.Bounds()
	px := imgTxtPixels{w: bounds.Dx(), h: bounds.Dy()}
	px.p = make([]byte, px.w*px.h)
	if pal, ok := img.(*image.Paletted); ok {
		// check how the decoded image stores its pixels, with each pixel pointing to the palette colour table
		// always the case for GIFs and PNGs in palette mode; lookup table turns it into the Teletext colour
		// MTVA + Telegazeta use this fast route
		lut := make([]byte, 256)
		for i, c := range pal.Palette {
			lut[i] = imgTxtColourNumber(c)
		}
		for y := 0; y < px.h; y++ {
			for x := 0; x < px.w; x++ {
				px.p[y*px.w+x] = lut[pal.ColorIndexAt(bounds.Min.X+x, bounds.Min.Y+y)]
			}
		}
		return px
	}
	// the slow route (>100k conversions) for images saved in full colour (currently not used)
	for y := 0; y < px.h; y++ {
		for x := 0; x < px.w; x++ {
			// img.At returns pixel colour and gets converted
			px.p[y*px.w+x] = imgTxtColourNumber(img.At(bounds.Min.X+x, bounds.Min.Y+y))
		}
	}
	return px
}

// returns the pixels of the cell in pixel row ir, column col. Double height reads over this row and the next one,
// skipping every other pixel line; double width reads this cell and the next one, skipping every other pixel column.
// NB: Both give back the normal size shape
func (p *imgTxtProfile) cell(px *imgTxtPixels, ir, col int, dh, dw bool) imgTxtCellPixels {
	var c imgTxtCellPixels
	stepY, stepX := 1, 1
	if dh {
		stepY = 2
	}
	if dw {
		stepX = 2
	}
	for y := 0; y < p.cellH; y++ {
		line := (ir*p.cellH + y*stepY) * px.w
		for x := 0; x < p.cellW; x++ {
			c[y][x] = px.p[line+col*p.cellW+x*stepX]
		}
	}
	return c
}

// --- Decoding ---

const (
	imgCellSolid     = iota // one colour cell (fg == bg)
	imgCellText             // character from the glyph table
	imgCellMosaic           // contiuous mosaic
	imgCellSeparated        // separated mosaic
	imgCellUnknown          // will be handled as a solid cell in its main colour
)

type imgTxtCell struct {
	kind   int
	fg, bg byte
	ch     byte // text: the output byte; mosaics: the sextant bits (bit 0 top left .. bit 5 bottom right)
	dh     bool // double height?
}

// a cell the decoder could not recognise
type imgTxtUnknownCell struct {
	row, col int
	pixels   imgTxtCellPixels // at normal size, also for a double height cell
}

// turns the image into a 25 row teletext page buffer
func imgTxtDecodeImage(img image.Image, p *imgTxtProfile) ([][]byte, []imgTxtUnknownCell) {
	px := imgTxtImagePixels(img)
	if px.w != imgTxtCols*p.cellW || px.h != p.rows*p.cellH {
		return nil, nil
	}
	pageBuffer := newPageBuffer(imgTxtRows)
	var unknown []imgTxtUnknownCell
	for ir := 0; ir < p.rows; ir++ {
		row := ir + p.firstRow
		cells := make([]imgTxtCell, imgTxtCols)
		for col := range cells {
			cells[col] = p.classifyCell(p.cell(&px, ir, col, false, false))
		}
		// Double height: these are only rows 1-22
		dhStart := -1
		if row >= 1 && row <= imgTxtRows-3 && ir+1 < p.rows {
			dhStart = p.doubleHeightStart(&px, ir, cells)
		}
		for col := 0; col < imgTxtCols; col++ {
			if dhStart >= 0 && col >= dhStart {
				c := p.classifyCell(p.cell(&px, ir, col, true, false))
				if c.kind != imgCellUnknown {
					c.dh = true
					cells[col] = c
					continue
				}
				// double size: shown as a double height character plus space
				if c, ok := p.doubleWidthCell(&px, ir, col, true); ok {
					c.dh = true
					cells[col] = c
					cells[col+1] = imgTxtCell{kind: imgCellSolid, fg: c.bg, bg: c.bg, dh: true}
					col++
					continue
				}
				// otherwise it may be a normal height cell after a normal height code: keep that
				if cells[col].kind == imgCellUnknown {
					unknown = append(unknown, imgTxtUnknownCell{row, col, p.cell(&px, ir, col, true, false)})
					continue
				}
			}
			if cells[col].kind == imgCellUnknown {
				// double width: shown as a normal character plus space
				if c, ok := p.doubleWidthCell(&px, ir, col, false); ok {
					cells[col] = c
					cells[col+1] = imgTxtCell{kind: imgCellSolid, fg: c.bg, bg: c.bg}
					col++
					continue
				}
				unknown = append(unknown, imgTxtUnknownCell{row, col, p.cell(&px, ir, col, false, false)})
			}
		}
		copy(pageBuffer[row], p.encodeRow(cells))
		if dhStart >= 0 {
			// The row below a double height row is hidden by the teletext decoder; left empty
			ir++
		}
	}
	return pageBuffer, unknown
}

// tries to read a double width character (or with dh set: a double size character) from this cell and the next one
func (p *imgTxtProfile) doubleWidthCell(px *imgTxtPixels, ir, col int, dh bool) (imgTxtCell, bool) {
	if !p.doubleWidthUsed || col+1 >= imgTxtCols {
		return imgTxtCell{}, false
	}
	c := p.classifyCell(p.cell(px, ir, col, dh, true))
	// Double width mosaics are already recognised as two normal mosaics, so only text counts here
	return c, c.kind == imgCellText
}

// first column of a double height row, or -1 for a normal row. A cell is double height (or double size)
// when it can't be recognised at normal size, but it can be when read over this row and the next one.
func (p *imgTxtProfile) doubleHeightStart(px *imgTxtPixels, ir int, cells []imgTxtCell) int {
	for col, c := range cells {
		if c.kind != imgCellUnknown {
			continue
		}
		if _, ok := p.doubleWidthCell(px, ir, col, false); ok {
			continue // double width, normal height
		}
		dh := p.classifyCell(p.cell(px, ir, col, true, false))
		if dh.kind != imgCellUnknown && dh.kind != imgCellSolid {
			return col
		}
		if _, ok := p.doubleWidthCell(px, ir, col, true); ok {
			return col // double size
		}
	}
	return -1
}

func (p *imgTxtProfile) classifyCell(c imgTxtCellPixels) imgTxtCell {
	var count [8]int
	for y := 0; y < p.cellH; y++ {
		for x := 0; x < p.cellW; x++ {
			count[c[y][x]&7]++
		}
	}
	var colours []byte
	main := byte(0)
	for n := byte(0); n < 8; n++ {
		if count[n] > 0 {
			colours = append(colours, n)
		}
		if count[n] > count[main] {
			main = n
		}
	}
	if len(colours) == 1 {
		return imgTxtCell{kind: imgCellSolid, fg: main, bg: main}
	}
	unknown := imgTxtCell{kind: imgCellUnknown, fg: main, bg: main}
	if len(colours) > 2 {
		return unknown
	}
	a, b := colours[0], colours[1]

	// Text: try both colours as foreground
	for _, fg := range [2]byte{a, b} {
		var key imgTxtGlyphKey
		for y := 0; y < p.cellH; y++ {
			for x := 0; x < p.cellW; x++ {
				if c[y][x] == fg {
					key[y] |= 1 << (p.cellW - 1 - x)
				}
			}
		}
		if ch, ok := p.glyphs[key]; ok {
			bg := a
			if fg == a {
				bg = b
			}
			return imgTxtCell{kind: imgCellText, fg: fg, bg: bg, ch: ch}
		}
	}

	// Continuous mosaic: every block one colour
	if bits, ok := p.sextants(c, a, p.mosaicX, p.mosaicY); ok {
		return imgTxtCell{kind: imgCellMosaic, fg: a, bg: b, ch: bits}
	}

	// separated: gaps around the blocks in the background colour
	for _, bg := range [2]byte{a, b} {
		fg := a
		if bg == a {
			fg = b
		}
		bits, ok := p.sextants(c, fg, p.separatedX, p.separatedY)
		if !ok {
			continue
		}
		inBlock := func(x, y int) bool {
			inX := (x >= p.separatedX[0][0] && x < p.separatedX[0][1]) || (x >= p.separatedX[1][0] && x < p.separatedX[1][1])
			inY := false
			for _, yr := range p.separatedY {
				inY = inY || (y >= yr[0] && y < yr[1])
			}
			return inX && inY
		}
		gapsOK := true
		for y := 0; y < p.cellH && gapsOK; y++ {
			for x := 0; x < p.cellW; x++ {
				if !inBlock(x, y) && c[y][x] != bg {
					gapsOK = false
					break
				}
			}
		}
		if gapsOK {
			return imgTxtCell{kind: imgCellSeparated, fg: fg, bg: bg, ch: bits}
		}
	}
	return unknown
}

// check that each block is single colour, and return a bit per block that has colour fg
func (p *imgTxtProfile) sextants(c imgTxtCellPixels, fg byte, xs [2][2]int, ys [3][2]int) (byte, bool) {
	var bits byte
	// outer loops is only 3 block rows * 2 block columns
	for by, yr := range ys {
		for bx, xr := range xs {
			// inner loops walks pixels inside the block
			v := c[yr[0]][xr[0]]
			for y := yr[0]; y < yr[1]; y++ {
				for x := xr[0]; x < xr[1]; x++ {
					if c[y][x] != v {
						return 0, false
					}
				}
			}
			if v == fg {
				bits |= 1 << (by*2 + bx)
			}
		}
	}
	return bits, true
}

// sextant bits to the teletext mosaic character (0x20-0x3F, 0x60-0x7F)
func imgTxtMosaicChar(bits byte) byte {
	return 0x20 | (bits & 0x1F) | (bits&0x20)<<1
}

// --- Unrecognised cells logging---

// a two colour cell is logged as a ready to use glyph table entry
func (p *imgTxtProfile) logUnknownCells(name string, cells []imgTxtUnknownCell) {
	if len(cells) == 0 {
		return
	}
	fmt.Println(p.name+":", len(cells), "unrecognised cell(s) on", name)
	p.loggedMu.Lock()
	defer p.loggedMu.Unlock()
	if p.logged == nil {
		p.logged = map[string]bool{}
	}
	for _, c := range cells {
		entry, ok := p.glyphArtEntry(c.pixels)
		if !ok || p.logged[entry] {
			continue
		}
		p.logged[entry] = true
		fmt.Printf("%s: unrecognised cell on %s, row %d column %d. If it is a character, add it to %s with the right character instead of '?':\n%s\n",
			p.name, name, c.row, c.col, p.glyphTableName, entry)
	}
}

// format the cell as a glyph table entry. The less frequent colour is drawn as '#'
func (p *imgTxtProfile) glyphArtEntry(c imgTxtCellPixels) (string, bool) {
	var count [8]int
	for y := 0; y < p.cellH; y++ {
		for x := 0; x < p.cellW; x++ {
			count[c[y][x]&7]++
		}
	}
	var colours []byte
	for n := byte(0); n < 8; n++ {
		if count[n] > 0 {
			colours = append(colours, n)
		}
	}
	if len(colours) != 2 {
		// cell doesn't have exactly two colours!
		return "", false
	}
	fg := colours[0]
	if count[colours[1]] < count[fg] {
		fg = colours[1]
	}
	var sb strings.Builder
	sb.WriteString("\t{'?', `\n")
	for y := 0; y < p.cellH; y++ {
		for x := 0; x < p.cellW; x++ {
			if c[y][x] == fg {
				sb.WriteByte('#')
			} else {
				sb.WriteByte('.')
			}
		}
		if y < p.cellH-1 {
			sb.WriteByte('\n')
		}
	}
	sb.WriteString("`},")
	return sb.String(), true
}

// --- Row encoding ---

// A cell holds either a character or a control code. The encoder walks the row left to right and puts the control codes needed
// for the next character in the blank cells just before it.
// Those cells are where the original page had its control codes as well, so normally everything should fit. And if not, the least
// important codes are left out.

type imgTxtEncoder struct {
	out    []byte
	fg, bg byte
	mosaic bool
	sep    bool
	dh     bool
	free   []int // blank cells since the last character or control code, usable for control codes
	nbAt   int   // last New Background placed among the free cells: cells before it can't take colour codes

	useHold bool // may use Hold Mosaics for a colour change inside a mosaic graphic (see holdColourChange)
	hold    bool // Hold Mosaics is on
}

// control codes needed before a character
type imgTxtCodes struct {
	fg, bg, size, sep []byte
	fgKeepBg          []byte // foreground code needed when the background isn't changed (no room)
}

// encodes a row twice, without and with Hold Mosaics, and keeps the one that looks most like the cells in the image. Hold Mosaics can
// keep a mosaic that would otherwise be lost to its colour code, but it also changes every later control code cell of the row: they
// show the held character instead of a space.
// note: the comparison makes sure it is only used when the row gets better
func (p *imgTxtProfile) encodeRow(cells []imgTxtCell) []byte {
	plain := p.encodeRowWith(cells, false)
	held := p.encodeRowWith(cells, true)
	if !bytes.Equal(plain, held) && imgTxtRowMismatches(held, cells) < imgTxtRowMismatches(plain, cells) {
		return held
	}
	return plain
}

// put control codes in blank cells if possible
func (p *imgTxtProfile) encodeRowWith(cells []imgTxtCell, useHold bool) []byte {
	e := &imgTxtEncoder{out: bytes.Repeat([]byte{' '}, imgTxtCols), fg: 7, nbAt: -1, useHold: useHold}
	for i := 0; i < len(cells); i++ {
		c := cells[i]
		if c.kind != imgCellSolid && c.kind != imgCellUnknown {
			nextIsMosaic := i+1 < len(cells) && (cells[i+1].kind == imgCellMosaic || cells[i+1].kind == imgCellSeparated)
			e.put(i, c, nextIsMosaic)
			continue
		}
		u := c.bg
		switch {
		// same colour as the current background? a blank cell, kept free for later control codes
		case u == e.bg:
			e.free = append(e.free, i)
		// Mosaic mode in this colour and no text on it follows?
		case e.mosaic && !e.sep && u == e.fg && !imgTxtTextOnRun(cells, i, u) && !imgTxtMosaicOnRun(cells, i, u, e.bg):
			e.out[i] = 0x7F // write full block
			e.free = e.free[:0]
		// part of a mosaic graphic, or the background returns after it?
		case imgTxtSolidIsMosaic(cells, i, u, e.bg):
			e.put(i, imgTxtCell{kind: imgCellMosaic, fg: u, bg: e.bg, ch: 0x3F, dh: c.dh}, false)
		// foreground already has this colour?
		case u == e.fg && u != 0:
			e.out[i] = TCC_NEW_BACKGROUND
			e.bg = u
			e.nbAt = i
		// a single black cell, directly followed by a run of another colour and a free cell before it? A black background doesn't change the foreground,
		// so the colour code of that run can go in the free cell before the black cell, and its New Background in the first cell of the run.
		case u == 0 && e.blackThenRun(cells, i):
			v := cells[i+1].bg
			e.out[e.free[len(e.free)-1]] = e.colourCode(v, e.mosaic) // put the colour code in the free cell before the black cell
			e.out[i] = TCC_BLACK_BACKGROUND
			e.out[i+1] = TCC_NEW_BACKGROUND // and New Background in the first cell of the run
			e.fg, e.bg = v, v
			e.nbAt = i + 1
			e.free = e.free[:0]
			i++
		// a black cell, directly followed by a character that needs a colour code, with a free cell before the black cell? See blackThenChar
		case u == 0 && e.blackThenChar(cells, i) != 0:
			code := e.colourCode(e.blackThenChar(cells, i), cells[i+1].kind == imgCellMosaic)
			e.out[e.free[len(e.free)-1]] = code // the colour code in the free cell before the black cell
			e.apply(code)
			e.out[i] = TCC_BLACK_BACKGROUND
			e.bg = 0
			e.free = e.free[:0]
		// black?
		case u == 0:
			e.out[i] = TCC_BLACK_BACKGROUND
			e.bg = 0
			e.free = e.free[:0]
		// other colour with a free cell before it?
		case len(e.free) > 0:
			e.out[e.free[len(e.free)-1]] = e.colourCode(u, e.mosaic) // put colour code in prev cell
			e.out[i] = TCC_NEW_BACKGROUND
			e.fg, e.bg = u, u
			e.free = e.free[:0]
		// no free cell, directly after a mosaic graphic? Then Hold Mosaics can show the graphic on the code cells (see holdBackgroundChange)
		case u != 0 && e.holdBackgroundChange(i, u):
		// // no free cell, but next one has the same colour?
		case i+1 < len(cells) && cells[i+1].kind == imgCellSolid && cells[i+1].bg == u:
			// colour code here, New Background there
			e.out[i] = e.colourCode(u, e.mosaic)
			e.out[i+1] = TCC_NEW_BACKGROUND
			e.fg, e.bg = u, u
			e.free = e.free[:0]
			i++
		// lone cell of another colour with no room for codes?
		default:
			e.free = append(e.free, i) // left in the current background
		}
	}
	return e.out
}

// tells if black cell i is followed directly by a run of another colour that becomes a background change, and if there is a free cell
// before i to put the colour code of that run in. The free cell must be after the last New Background among the free cells: a colour
// code before it would change the colour that New Background gives.
func (e *imgTxtEncoder) blackThenRun(cells []imgTxtCell, i int) bool {
	if len(e.free) == 0 || e.free[len(e.free)-1] <= e.nbAt || i+1 >= len(cells) {
		return false
	}
	next := cells[i+1]
	v := next.bg
	return next.kind == imgCellSolid && v != 0 && v != e.fg && !imgTxtSolidIsMosaic(cells, i+1, v, 0)
}

// tells if black cell i is followed directly by a character (text, or a contiguous mosaic) on black that needs another colour, and if
// there is a free cell before i for its colour code. Black Background doesn't change the foreground, so the colour code can go in that
// free cell (it shows a space in the current background, like before), Black Background in cell i, and the character keeps its own cell.
// Returns the colour for that code, or 0 (no). A contiguous mosaic can be drawn either way round: a black mosaic on blue is the same as
// a blue mosaic on black (put turns it round).
// Only in the second pass (useHold), so encodeRow keeps it only for rows it makes better.
// Example: RAI 300, rows with text: cyan box, a black cell, then the thin blue frame edge (35):
// ... 20 14 1C 35  instead of  ... 20 20 1C 14 (the frame edge lost)
func (e *imgTxtEncoder) blackThenChar(cells []imgTxtCell, i int) byte {
	if !e.useHold || len(e.free) == 0 || e.free[len(e.free)-1] <= e.nbAt || i+1 >= len(cells) || e.dh {
		return 0
	}
	next := cells[i+1]
	if next.dh {
		return 0
	}
	switch next.kind {
	case imgCellMosaic:
		colour := next.fg
		if next.bg != 0 {
			if next.fg != 0 {
				return 0 // no black side
			}
			colour = next.bg
		}
		if colour == 0 || e.sep || (colour == e.fg && e.mosaic) {
			return 0
		}
		return colour
	case imgCellText:
		if next.bg != 0 || next.fg == 0 || (next.fg == e.fg && !e.mosaic) {
			return 0
		}
		return next.fg
	}
	return 0
}

// tells if a run of solid cells in colour u is followed by text on that colour. Then the run is the start of that background, and is
// better written as a background change than as full mosaic blocks.
func imgTxtTextOnRun(cells []imgTxtCell, i int, u byte) bool {
	j := i + 1
	for j < len(cells) && cells[j].kind == imgCellSolid && cells[j].bg == u {
		j++
	}
	return j < len(cells) && cells[j].kind == imgCellText && cells[j].bg == u
}

// tells if a run of solid cells in colour u is followed by mosaics in colour u and a colour other than the current background bg.
// Then u becomes their background: written as full blocks, every mosaic after it would need a colour code. Also when the run is
// followed by solid cells of another colour.
// Examples: MTVA 450: white box, then the yellow box. RAI 362 ultim'ora: blue cells, then yellow mosaics on blue.
func imgTxtMosaicOnRun(cells []imgTxtCell, i int, u, bg byte) bool {
	for j := i + 1; j < len(cells); j++ {
		c := cells[j]
		switch c.kind {
		case imgCellSolid:
			if c.bg == u {
				continue
			}
			// another colour: as full blocks, its colour code would take the place of its first cell
			return c.bg != bg
		case imgCellMosaic:
			return (c.bg == u || c.fg == u) && c.fg != bg && c.bg != bg
		case imgCellSeparated:
			return c.bg == u && c.fg != bg
		default:
			return false
		}
	}
	return false
}

// this decides if a run of solid cells in colour u is better written as full mosaic blocks than as a background change. We see that
// when the run belongs to a mosaic graphic in that colour, or when the current background returns right after it.
// Note: a background change would then need codes before and after the run, a mosaic colour only before it.
func imgTxtSolidIsMosaic(cells []imgTxtCell, i int, u, bg byte) bool {
	for j := i + 1; j < len(cells); j++ {
		c := cells[j]
		if c.kind == imgCellSolid && c.bg == u {
			continue
		}
		if c.kind == imgCellSolid || c.kind == imgCellUnknown {
			return c.bg == bg
		}
		return c.kind == imgCellMosaic && ((c.fg == u && c.bg == bg) || (c.bg == u && c.fg == bg))
	}
	return true
}

func (e *imgTxtEncoder) colourCode(colour byte, mosaic bool) byte {
	if mosaic {
		return TCC_MOSAIC_BLACK + colour
	}
	return TCC_ALPHA_BLACK + colour
}

// returns control codes needed before cell c
func (e *imgTxtEncoder) codesFor(c imgTxtCell, nextIsMosaic bool) imgTxtCodes {
	var codes imgTxtCodes
	alpha := c.kind == imgCellText
	if c.dh && !e.dh {
		codes.size = []byte{TCC_DOUBLE_HEIGHT}
	} else if !c.dh && e.dh {
		codes.size = []byte{TCC_NORMAL_HEIGHT}
	}
	// Chars 0x40-0x5F show as text in mosaic mode too. Use that for such a character between mosaics, or when there is no room to switch to text mode
	mosaicMode := !alpha
	if alpha && c.ch >= 0x40 && c.ch <= 0x5F && (nextIsMosaic || (e.mosaic && len(e.free) == 0)) {
		mosaicMode = true
	}
	curFg, curMosaic := e.fg, e.mosaic
	if c.bg != e.bg {
		switch {
		case c.bg == 0:
			codes.bg = []byte{TCC_BLACK_BACKGROUND}
		case c.bg == e.fg:
			codes.bg = []byte{TCC_NEW_BACKGROUND} // the foreground already has the right colour
		default:
			codes.bg = []byte{e.colourCode(c.bg, mosaicMode), TCC_NEW_BACKGROUND}
			curFg, curMosaic = c.bg, mosaicMode
		}
	}
	if c.fg != curFg || curMosaic != mosaicMode {
		codes.fg = []byte{e.colourCode(c.fg, mosaicMode)}
	}
	codes.fgKeepBg = codes.fg
	if len(codes.bg) > 0 {
		codes.fgKeepBg = nil
		if c.fg != e.fg || e.mosaic != mosaicMode {
			codes.fgKeepBg = []byte{e.colourCode(c.fg, mosaicMode)}
		}
	}
	if !alpha && e.sep != (c.kind == imgCellSeparated) {
		if c.kind == imgCellSeparated {
			codes.sep = []byte{TCC_SEPERATED_MOSAICS}
		} else {
			codes.sep = []byte{TCC_CONTINUOUS_MOSAICS}
		}
	}
	return codes
}

// A cell that is left half white and right half blue can be a white block on blue background or vice versa (inverted); this
// makes no difference in how it looks on screen. Here we calculate how many control code each a variant needs.
func (e *imgTxtEncoder) cost(c imgTxtCell) int {
	codes := e.codesFor(c, false)
	return len(codes.fg) + len(codes.bg) + len(codes.size) + len(codes.sep)
}

// writes character cell c at position i, preceded by needed control codes
func (e *imgTxtEncoder) put(i int, c imgTxtCell, nextIsMosaic bool) {
	if c.kind == imgCellMosaic {
		// A contiguous mosaic can be drawn either way round
		inverse := c
		inverse.fg, inverse.bg, inverse.ch = c.bg, c.fg, c.ch^0x3F
		if e.cost(inverse) < e.cost(c) {
			c = inverse
		}
	}
	codes := e.codesFor(c, nextIsMosaic)

	// Keep the most important codes that fit in the free cells: foreground, background, size, separation.
	// Colour codes can't go before a New Background that's among the free cells.
	room := len(e.free)
	colourRoom := 0
	for _, f := range e.free {
		if f > e.nbAt {
			colourRoom++
		}
	}
	var keep imgTxtCodes
	used, usedColour := 0, 0
	try := func(group []byte, colour bool) []byte {
		if len(group) == 0 || used+len(group) > room || (colour && usedColour+len(group) > colourRoom) {
			return nil
		}
		used += len(group)
		if colour {
			usedColour += len(group)
		}
		return group
	}
	keep.fg = try(codes.fg, true)
	keep.bg = try(codes.bg, true)
	if len(codes.bg) > 0 && keep.bg == nil {
		// No room to change the background: the foreground code (if any) must then suit the current state,
		// so the next characters don't need it again
		used, usedColour = 0, 0
		keep.fg = try(codes.fgKeepBg, true)
		codes.fg = codes.fgKeepBg
	}
	keep.size = try(codes.size, false)
	keep.sep = try(codes.sep, false)

	if used == 0 && len(codes.fg) > 0 {
		if c.kind == imgCellText && e.mosaic && nextIsMosaic {
			// A character that can't be shown in mosaic mode, squeezed between mosaics: switching to
			// text and back would cost two cells, so only this one is left blank
			e.free = append(e.free, i)
			return
		}
		if e.holdColourChange(i, c, codes) {
			return
		}
		// No room for the colour code: it takes the place of this character
		e.apply(codes.fg[0])
		e.out[i] = codes.fg[0]
		e.free = e.free[:0]
		return
	}
	// Size and separation codes first, the colour codes in the last free cells (after any New Background)
	var ordered []byte
	ordered = append(ordered, keep.size...)
	ordered = append(ordered, keep.sep...)
	ordered = append(ordered, keep.bg...)
	ordered = append(ordered, keep.fg...)
	slots := e.free[len(e.free)-len(ordered):]
	for k, code := range ordered {
		e.out[slots[k]] = code
		e.apply(code)
	}
	if c.kind == imgCellText {
		e.out[i] = c.ch
	} else {
		e.out[i] = imgTxtMosaicChar(c.ch)
	}
	e.free = e.free[:0]
}

// with Hold Mosaics on, a control code cell shows the held mosaic character instead of a space, in the colour before the code. When mosaic
// character c needs a colour code and there is no free cell, but the cells before it repeat the same mosaic character, the colour code can
// take the place of the last of them, and Hold Mosaics (if not on yet) the place of the one before. Both then show that same character,
// so nothing changes on screen and c itself is kept.
// Example: RAI 568, row 4 blue film strip 7B 7B 7B 7B 7B, then a yellow 7B:  ... 7B 1E 7B 13 7B  instead of  ... 7B 7B 7B 13 (lost)
func (e *imgTxtEncoder) holdColourChange(i int, c imgTxtCell, codes imgTxtCodes) bool {
	if !e.useHold || !e.mosaic || (c.kind != imgCellMosaic && c.kind != imgCellSeparated) ||
		len(codes.fg) != 1 || len(codes.bg) > 0 || len(codes.size) > 0 || len(codes.sep) > 0 {
		return false
	}
	need := 3 // Character to hold, Hold Mosaics and the colour code
	if e.hold {
		need = 2
	}
	if i < need {
		return false
	}
	m := e.out[i-1]
	if m == ' ' || !imgTxtIsMosaicByte(m) {
		return false
	}
	for k := i - need; k < i-1; k++ {
		if e.out[k] != m {
			return false
		}
	}
	if !e.hold {
		e.out[i-2] = TCC_HOLD_MOSAICS
		e.hold = true
	}
	e.out[i-1] = codes.fg[0]
	e.apply(codes.fg[0])
	e.out[i] = imgTxtMosaicChar(c.ch)
	e.free = e.free[:0]
	return true
}

// like holdColourChange, for a new background directly after a mosaic graphic with no free cell in between: the colour code of the new
// background takes the place of the last mosaic character and New Background the first cell of the new colour. With Hold Mosaics on,
// the colour code cell still shows that mosaic character (the one before it is the same), in the colour before the code; the New
// Background cell shows it in the new colour on the new colour: a solid cell, as it should be. Hold Mosaics (if not on yet) goes on an
// earlier cell of the graphic that repeats the character before it, so it shows the same character too.
// Example: CT 100B, row 19: the shadow below the red box (7C 7C), then the blue box with "Panorama... 680":
// ... 7C 14 1D 07 Panorama  instead of  ... 7C 7C 14 1D 17 07 norama (a black cell, and "Pa" lost)
func (e *imgTxtEncoder) holdBackgroundChange(i int, u byte) bool {
	if !e.useHold || !e.mosaic || e.dh || u == e.fg || len(e.free) > 0 || i < 3 {
		return false
	}
	m := e.out[i-1]
	if m == ' ' || !imgTxtIsMosaicByte(m) || e.out[i-2] != m {
		return false
	}
	if !e.hold {
		// an earlier cell in the same graphic that repeats the character before it
		q := -1
		for k := i - 2; k >= 1 && imgTxtIsMosaicByte(e.out[k]) && imgTxtIsMosaicByte(e.out[k-1]); k-- {
			if e.out[k] == e.out[k-1] && e.out[k] != ' ' {
				q = k
				break
			}
		}
		if q < 0 {
			return false
		}
		e.out[q] = TCC_HOLD_MOSAICS
		e.hold = true
	}
	code := e.colourCode(u, true)
	e.out[i-1] = code
	e.apply(code)
	e.out[i] = TCC_NEW_BACKGROUND
	e.apply(TCC_NEW_BACKGROUND)
	e.nbAt = i
	e.free = e.free[:0]
	return true
}

// mosaic characters: 0x20-0x3F and 0x60-0x7F (0x40-0x5F is text)
func imgTxtIsMosaicByte(b byte) bool {
	return (b >= 0x20 && b <= 0x3F) || (b >= 0x60 && b <= 0x7F)
}

// --- Checking an encoded row ---

// what a decoder shows in a cell: a text character, or six sextants with their colours (space or solid cell is six times the background colour)
type imgTxtShown struct {
	text   bool
	ch     byte
	fg, bg byte
	sep    bool
	px     [6]byte
}

func imgTxtShownMosaic(bits, fg, bg byte, sep bool) imgTxtShown {
	s := imgTxtShown{sep: sep && bits != 0}
	for k := 0; k < 6; k++ {
		if bits&(1<<k) != 0 {
			s.px[k] = fg
		} else {
			s.px[k] = bg
		}
	}
	return s
}

func imgTxtShownText(ch, fg, bg byte) imgTxtShown {
	if ch == ' ' {
		return imgTxtShownMosaic(0, fg, bg, false)
	}
	return imgTxtShown{text: true, ch: ch, fg: fg, bg: bg}
}

// shows an encoded row like Teletext64U does in process_page_byte: colour and mode codes are set-after, Black and New Background set-at;
// with Hold Mosaics on, a control code cell in mosaic mode shows the held character (the last mosaic character, a space included) in
// the colours of that cell, otherwise a space; Release Mosaics shows a space.
func imgTxtRenderRow(out []byte) []imgTxtShown {
	shown := make([]imgTxtShown, len(out))
	fg, bg := byte(7), byte(0)
	mosaic, sep, hold := false, false, false
	held, heldSep := byte(' '), false
	for i, b := range out {
		if b < 0x20 {
			newFg, newMosaic := fg, mosaic
			switch {
			case b <= 0x07:
				newFg, newMosaic = b, false
			case b >= 0x10 && b <= 0x17:
				newFg, newMosaic = b-0x10, true
			case b == TCC_BLACK_BACKGROUND:
				bg = 0
			case b == TCC_NEW_BACKGROUND:
				bg = fg
			case b == TCC_CONTINUOUS_MOSAICS:
				sep = false
			case b == TCC_SEPERATED_MOSAICS:
				sep = true
			case b == TCC_HOLD_MOSAICS:
				hold = true
			case b == TCC_RELEASE_MOSAICS:
				hold = false
			}
			if hold && mosaic && b != TCC_RELEASE_MOSAICS && held != ' ' {
				shown[i] = imgTxtShownMosaic((held&0x1F)|(held&0x40)>>1, fg, bg, heldSep)
			} else {
				shown[i] = imgTxtShownMosaic(0, fg, bg, false)
			}
			fg, mosaic = newFg, newMosaic
			continue
		}
		if mosaic && imgTxtIsMosaicByte(b) {
			held, heldSep = b, sep
			shown[i] = imgTxtShownMosaic((b&0x1F)|(b&0x40)>>1, fg, bg, sep)
			continue
		}
		if !mosaic {
			held = ' '
		}
		shown[i] = imgTxtShownText(b, fg, bg)
	}
	return shown
}

// what the image shows in a cell, in the same form as imgTxtRenderRow; false for a cell that wasn't recognised
func imgTxtCellShown(c imgTxtCell) (imgTxtShown, bool) {
	switch c.kind {
	case imgCellSolid:
		return imgTxtShownMosaic(0, c.bg, c.bg, false), true
	case imgCellText:
		return imgTxtShownText(c.ch, c.fg, c.bg), true
	case imgCellMosaic:
		return imgTxtShownMosaic(c.ch, c.fg, c.bg, false), true
	case imgCellSeparated:
		return imgTxtShownMosaic(c.ch, c.fg, c.bg, true), true
	}
	return imgTxtShown{}, false
}

// counts the cells where the encoded row doesn't look like the image
func imgTxtRowMismatches(out []byte, cells []imgTxtCell) int {
	shown := imgTxtRenderRow(out)
	n := 0
	for i, c := range cells {
		want, ok := imgTxtCellShown(c)
		if !ok {
			continue
		}
		got := shown[i]
		if want.text != got.text {
			n++
		} else if want.text {
			if want.ch != got.ch || want.fg != got.fg || want.bg != got.bg {
				n++
			}
		} else if want.px != got.px || want.sep != got.sep {
			n++
		}
	}
	return n
}

// updates encoder state for a control code
func (e *imgTxtEncoder) apply(code byte) {
	switch {
	case code <= TCC_ALPHA_WHITE:
		e.fg, e.mosaic = code, false
	case code >= TCC_MOSAIC_BLACK && code <= TCC_MOSAIC_WHITE:
		e.fg, e.mosaic = code-TCC_MOSAIC_BLACK, true
	case code == TCC_NEW_BACKGROUND:
		e.bg = e.fg
	case code == TCC_BLACK_BACKGROUND:
		e.bg = 0
	case code == TCC_DOUBLE_HEIGHT:
		e.dh = true
	case code == TCC_NORMAL_HEIGHT:
		e.dh = false
	case code == TCC_CONTINUOUS_MOSAICS:
		e.sep = false
	case code == TCC_SEPERATED_MOSAICS:
		e.sep = true
	}
}
