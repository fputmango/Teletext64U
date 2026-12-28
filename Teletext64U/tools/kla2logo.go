// Copyright (C) 2026 Frank Putman
//
// SPDX-License-Identifier: GPL-3.0-or-later
//
// kla2logo: converts the start-up logo (a Koala Painter picture) into the data of the
// graphic start-up screen: multicolour characters, a screen map and colour RAM values for
// the top LOGO_ROWS character rows.
//
//	go run tools/kla2logo.go images/teletext64u-logo.kla src/startup_logo.inc [charset/startup.bin]
//
// The build scripts run this, so after editing the Koala file a rebuild is enough.
//
// How the picture becomes characters: every 4x8-pixel cell of the top LOGO_ROWS rows becomes
// one multicolour character; identical cells share a character. The whole start-up screen uses
// ONE character set and one background colour (black, $D021), without any raster interrupt, so
// nothing can flicker while the kernal loads with interrupts off. A multicolour cell shows:
//
//	%00  the screen background ($D021, black)
//	%01  shared colour 1 ($D022)
//	%10  shared colour 2 ($D023)
//	%11  its own colour (colour RAM, only 0-7)
//
// The picture's own background (blue) is just one of its colours, so it normally becomes a
// shared colour. The tool picks the two shared colours so that every cell fits, and stops with
// a list of the cells that don't.
//
// Character codes: the start-up text keeps codes 1-26 and 32-90 of charset/startup.bin (letters,
// digits, punctuation); codes 30-31, 27-29 and 35-37 are the thin blue box (startup_screen.s), 39, 64,
// 100 and 0 the symbols of the start-up steps (SYM_* in teletext_common.c). The logo gets the other
// codes, in this order: 101-255, 91-99, and the punctuation the start-up text never uses: 60 (<) and 63 (?). A cell with only screen background
// pixels uses code 32 (the space). If you want one of these codes for a symbol of your own in
// startup.bin, take it out of logoBlocks below (the logo then has fewer codes).
//
// In charset/startup.bin every code of logoBlocks holds the marker character below (a crossed-out
// block), so CharPad shows which codes belong to the logo. Given the character set as third
// argument, the tool warns about every logo code that holds something else: that character would
// be overwritten by the logo at start-up. Run it with -mark to (re)write the markers:
//
//	go run tools/kla2logo.go -mark charset/startup.bin
package main

import (
	"fmt"
	"os"
	"strings"
)

// the marker of the logo codes in startup.bin: a crossed-out block
var marker = [8]byte{0xFF, 0xC3, 0xA5, 0x99, 0x99, 0xA5, 0xC3, 0xFF}

const (
	logoRows  = 8 // character rows of the logo
	screenBg  = 0 // $D021 of the start-up screen: black
	spaceCode = 32
)

// the codes the logo may use: blocks of consecutive codes, filled in this order
// (startup_screen.s copies each block to its place in the character set)
var logoBlocks = [][2]int{{101, 255}, {91, 99}, {60, 60}, {63, 63}}

var logoCodes = func() (c []int) {
	for _, b := range logoBlocks {
		for i := b[0]; i <= b[1]; i++ {
			c = append(c, i)
		}
	}
	return
}()

func main() {
	if len(os.Args) == 3 && os.Args[1] == "-mark" {
		markCharset(os.Args[2])
		return
	}
	if len(os.Args) != 3 && len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: kla2logo <picture.kla> <output.inc> [<startup.bin>]")
		fmt.Fprintln(os.Stderr, "       kla2logo -mark <startup.bin>     (write the marker into every logo code)")
		os.Exit(2)
	}
	if len(os.Args) == 4 {
		defer checkCharset(os.Args[3])
	}
	kla, err := os.ReadFile(os.Args[1])
	if err != nil {
		fail("%v", err)
	}
	if len(kla) != 10003 {
		fail("%s: %d bytes, a Koala file has 10003", os.Args[1], len(kla))
	}
	bitmap := kla[2 : 2+8000]
	screen := kla[2+8000 : 2+9000]
	colram := kla[2+9000 : 2+10000]
	bg := kla[2+10000] & 15

	// pixel colours of a cell: 8 rows of 4 colours
	cellColours := func(row, col int) [8][4]byte {
		var px [8][4]byte
		i := row*40 + col
		c := [4]byte{bg, screen[i] >> 4, screen[i] & 15, colram[i] & 15}
		for y := 0; y < 8; y++ {
			b := bitmap[i*8+y]
			for x := 0; x < 4; x++ {
				px[y][x] = c[(b>>(6-2*x))&3]
			}
		}
		return px
	}

	// colours each cell uses besides the screen background
	var used [logoRows][40]uint16
	for r := 0; r < logoRows; r++ {
		for c := 0; c < 40; c++ {
			px := cellColours(r, c)
			for y := 0; y < 8; y++ {
				for x := 0; x < 4; x++ {
					if px[y][x] != screenBg {
						used[r][c] |= 1 << px[y][x]
					}
				}
			}
		}
	}

	// the two shared colours: the first pair (in colour order) that lets every cell fit
	fits := func(s1, s2 byte) (bad []string) {
		for r := 0; r < logoRows; r++ {
			for c := 0; c < 40; c++ {
				rest := used[r][c] &^ (1<<s1 | 1<<s2)
				if rest == 0 {
					continue
				}
				if rest&(rest-1) != 0 || rest > 0xFF {
					bad = append(bad, fmt.Sprintf("row %d col %d", r, c))
				}
			}
		}
		return
	}
	d022, d023 := byte(255), byte(255)
	var firstBad []string
	for s1 := byte(0); s1 < 16 && d022 == 255; s1++ {
		for s2 := s1 + 1; s2 < 16; s2++ {
			if s1 == screenBg || s2 == screenBg {
				continue
			}
			bad := fits(s1, s2)
			if bad == nil {
				d022, d023 = s1, s2
				break
			}
			if firstBad == nil || len(bad) < len(firstBad) {
				firstBad = bad
			}
		}
	}
	if d022 == 255 {
		fail("no pair of shared colours fits every cell; best pair still fails at: %s\n"+
			"(a cell may use black, the two shared colours and one more colour 0-7)", strings.Join(firstBad, ", "))
	}

	// characters, map and colour RAM
	var chars [][8]byte
	index := map[[8]byte]int{}
	var scrmap, colours []byte
	for r := 0; r < logoRows; r++ {
		for c := 0; c < 40; c++ {
			px := cellColours(r, c)
			own := byte(0)
			if rest := used[r][c] &^ (1<<d022 | 1<<d023); rest != 0 {
				for own = 0; rest&(1<<own) == 0; own++ {
				}
			}
			var ch [8]byte
			for y := 0; y < 8; y++ {
				for x := 0; x < 4; x++ {
					var bits byte
					switch px[y][x] {
					case screenBg:
						bits = 0
					case d022:
						bits = 1
					case d023:
						bits = 2
					default:
						bits = 3
					}
					ch[y] |= bits << (6 - 2*x)
				}
			}
			code := spaceCode
			if ch != ([8]byte{}) {
				n, ok := index[ch]
				if !ok {
					n = len(chars)
					if n == len(logoCodes) {
						fail("the logo needs more than %d different characters", len(logoCodes))
					}
					index[ch] = n
					chars = append(chars, ch)
				}
				code = logoCodes[n]
			}
			scrmap = append(scrmap, byte(code))
			colours = append(colours, 8|own) // 8 and up: multicolour character
		}
	}

	// output: a ca65 include file
	var b strings.Builder
	fmt.Fprintf(&b, "; Generated by tools/kla2logo.go from %s - do not edit, edit the picture\n", os.Args[1])
	fmt.Fprintf(&b, "; %d characters (of %d codes), shared colours $D022=%d $D023=%d on black\n\n", len(chars), len(logoCodes), d022, d023)
	fmt.Fprintf(&b, "LOGO_ROWS       = %d\n", logoRows)
	fmt.Fprintf(&b, "LOGO_D022       = %d\nLOGO_D023       = %d\n\n", d022, d023)
	// the characters per block: LOGO_BLOCKn_CODE (first code), LOGO_BLOCKn_COUNT, logo_block<n>
	n := 0
	for i, bl := range logoBlocks {
		count := bl[1] - bl[0] + 1
		if count > len(chars)-n {
			count = len(chars) - n
		}
		fmt.Fprintf(&b, "LOGO_BLOCK%d_CODE  = %d\nLOGO_BLOCK%d_COUNT = %d\n", i, bl[0], i, count)
		fmt.Fprintf(&b, "logo_block%d:\n", i)
		for _, ch := range chars[n : n+count] {
			writeBytes(&b, ch[:])
		}
		n += count
	}
	fmt.Fprintf(&b, "LOGO_BLOCKS       = %d\n\n", len(logoBlocks))
	b.WriteString("logo_map:\n")
	for i := 0; i < len(scrmap); i += 20 {
		writeBytes(&b, scrmap[i:i+20])
	}
	b.WriteString("logo_colours:           ; two cells per byte: low nibble = left cell, high nibble = right cell\n")
	packed := make([]byte, len(colours)/2)
	for i := range packed {
		packed[i] = colours[2*i] | colours[2*i+1]<<4
	}
	for i := 0; i < len(packed); i += 20 {
		writeBytes(&b, packed[i:i+20])
	}
	if err := os.WriteFile(os.Args[2], []byte(b.String()), 0644); err != nil {
		fail("%v", err)
	}
	fmt.Printf("kla2logo: %d characters (of %d), $D022=%d $D023=%d\n", len(chars), len(logoCodes), d022, d023)
}

// checkCharset warns about logo codes in the character set that don't hold the marker
func checkCharset(path string) {
	cs, err := os.ReadFile(path)
	if err != nil {
		fail("%v", err)
	}
	var drawn []string
	for _, code := range logoCodes {
		if code*8+8 > len(cs) || [8]byte(cs[code*8:code*8+8]) != marker {
			drawn = append(drawn, fmt.Sprint(code))
		}
	}
	if drawn != nil {
		fmt.Printf("kla2logo: WARNING %s: code(s) %s hold a character, but belong to the logo: overwritten at start-up\n",
			path, strings.Join(drawn, ", "))
	}
}

// markCharset writes the marker into every logo code of the character set
func markCharset(path string) {
	cs, err := os.ReadFile(path)
	if err != nil {
		fail("%v", err)
	}
	for _, code := range logoCodes {
		if code*8+8 > len(cs) {
			fail("%s: %d bytes, too short for code %d", path, len(cs), code)
		}
		copy(cs[code*8:code*8+8], marker[:])
	}
	if err := os.WriteFile(path, cs, 0644); err != nil {
		fail("%v", err)
	}
	fmt.Printf("kla2logo: marker written into the %d logo codes of %s\n", len(logoCodes), path)
}

func writeBytes(b *strings.Builder, p []byte) {
	b.WriteString("        .byte ")
	for i, v := range p {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(b, "$%02X", v)
	}
	b.WriteString("\n")
}

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "kla2logo: "+format+"\n", a...)
	os.Exit(1)
}
