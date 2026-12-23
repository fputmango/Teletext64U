// Copyright (C) 2026 Frank Putman
// SPDX-License-Identifier: GPL-3.0-or-later
//
// -----------------------------------------------------------------
// AI disclosure: This file was made by Claude using Opus 5.5 Medium
// -----------------------------------------------------------------
//
// Teletext BBS: callers "dial in" with a terminal program over TCP (StrikeTerm Ultimate, CCGMS with a WiFi modem,
// SyncTERM, ...) and read the same teletext pages as Teletext64U, drawn in PETSCII (C64 terminals) or in ANSI (PC
// terminals, CP437). Off unless PetsciiProxy is started with -bbs <port>.
//
// The pages come from the same fetch functions and cache as the HTTP requests (ensurePage, main.go). Each cached page
// is turned into a 40x25 screen of cells (bbsDecode) and then written as PETSCII (bbsPETSCII) or ANSI (bbsANSI).
//
// What a terminal can't show: double height (the second row stays empty), flashing, separated mosaics (drawn
// contiguous) and, in PETSCII, a background colour behind text: such text is drawn in reverse, the letters in black on
// the background colour. Teletext mosaics have 2x3 blocks, PETSCII and CP437 only 2x2 (quadrants) or halves.
//
// Keys: 3 digits = page, CRSR up/down or + - = next/previous page, CRSR left/right = subpages, F1 F3 F5 F7 (PETSCII)
// or F1-F4 (ANSI) or R G Y C = the four fastext links, I = index (100), S = stations, H = help, RETURN = reload,
// Q = hang up.

package main

import (
	"bufio"
	"bytes"
	"fmt"
	"math/bits"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	bbsMaxCallers  = 32               // callers at the same time
	bbsMaxPerIP    = 3                // callers from one IP address
	bbsIdleTimeout = 15 * time.Minute // hang up after this long without a key press
	bbsMinFetchGap = time.Second      // a caller fetches at most one page per second
	bbsMinCycle    = 8 * time.Second  // rotating subpages: never faster than this
	bbsDefaultPage = "100"
)

// The fetch function of every station, filled in by makeHandler (main.go)
var stationFetch = map[string]fetchFunc{}

type bbsStation struct{ dir, name string }

type bbsGroup struct {
	name     string
	stations []bbsStation
}

// The station menu, in the order of Teletext64U's menu. Stations this build doesn't have (RAI) are left out.
var bbsGroups = []bbsGroup{
	{"Dutch", []bbsStation{{DirNOS, "NOS Teletekst"}, {DirNOSNEWS, "NOS Nieuws"}, {DirTELETEKSTARCHIEF, "NOS Archief"},
		{DirBMN1, "Bollentekst"}}},
	{"German", []bbsStation{{DirARD, "ARD Text"}, {DirZDF, "ZDF Text"}, {DirZDFinfo, "ZDF Info"}, {DirZDFneo, "ZDF Neo"},
		{DirWDR, "WDR Text"}, {DirNDR, "NDR Text"}, {DirHR, "HR-text"}, {DirSWRBW, "SWR Baden-Wb"}, {DirSWRRP, "SWR Rhein-Pf"},
		{Dir3sat, "3SAT"}, {DirORF1, "ORF 1"}, {DirORF2, "ORF 2"}, {DirORF3, "ORF III"}, {DirORFSport, "ORF Sport+"},
		{DirSRF1, "SRF 1"}, {DirSRF2, "SRF zwei"}, {DirSRFInfo, "SRF Info"}, {DirFORUM64, "Forum64"}}},
	{"English", []bbsStation{{DirCEEFAX, "Ceefax"}, {DirTEEFAX, "Teefax"}, {DirCHUNKYTEXT, "Chunkytext"},
		{DirSPARK, "SPARK"}, {DirWEBFAX1, "Webfax 1"}, {DirWEBFAX2, "Webfax 2"}, {DirCRYPTEXT, "CRYPTEXT"},
		{DirNEMETEXT, "Nemetext"}, {DirTELETEXT64, "Teletext 64 Guide"}}},
	{"Nordic", []bbsStation{{DirDR, "DR Tekst-TV"}, {DirSVT, "SVT Text"}, {DirTEKSTI, "YLE Teksti-TV"},
		{DirHBNTEKSTI, "HBN Teksti-TV"}, {DirTEXTAVARP, "Textavarp"}}},
	{"French", []bbsStation{{DirRTS1, "RTS 1"}, {DirRTS2, "RTS 2"}}},
	{"Spanish/Portuguese", []bbsStation{{DirAntena3, "Antena 3"}, {DirLaSexta, "laSexta"}, {DirRTP, "RTP Teletexto"}}},
	{"Eastern Europe", []bbsStation{{DirMTVATXT, "MTVA Teletext"}, {DirTLGZ_TVP1, "Telegazeta TVP 1"},
		{DirTLGZ_TVP2, "Telegazeta TVP 2"}, {DirTLGZ_TVP3, "Telegazeta TVP 3"}, {DirTLGZ_Kultura, "Telegazeta Kult."},
		{DirTLGZ_Historia, "Telegazeta Hist."}, {DirTLGZ_Sport, "Telegazeta Sport"}, {DirTLGZ_Polonia, "Telegazeta Polon."},
		{DirTLGZ_Polsat, "Gazeta Polsat"}, {DirRTVSLO, "RTV SLO"}, {DirHRT, "HRT Teletekst"},
		{DirCT, "Teletext CT"}}},
	{"Italian", []bbsStation{{DirRSILA1, "RSI LA 1"}, {DirRSILA2, "RSI LA 2"}, {DirRAI, "RAI Televideo"},
		{DirRAI_ABRUZZO, "RAI Abruzzo"}, {DirRAI_ALTO_ADIGE, "RAI Alto Adige"}, {DirRAI_BASILICATA, "RAI Basilicata"},
		{DirRAI_CALABRIA, "RAI Calabria"}, {DirRAI_CAMPANIA, "RAI Campania"}, {DirRAI_EMILIA_ROMAGNA, "RAI Emilia Rom."},
		{DirRAI_FRIULI_VENEZIA_GIULIA, "RAI Friuli V.G."}, {DirRAI_LAZIO, "RAI Lazio"}, {DirRAI_LIGURIA, "RAI Liguria"},
		{DirRAI_LOMBARDIA, "RAI Lombardia"}, {DirRAI_MARCHE, "RAI Marche"}, {DirRAI_MOLISE, "RAI Molise"},
		{DirRAI_PIEMONTE, "RAI Piemonte"}, {DirRAI_PUGLIA, "RAI Puglia"}, {DirRAI_SARDEGNA, "RAI Sardegna"},
		{DirRAI_SICILIA, "RAI Sicilia"}, {DirRAI_TOSCANA, "RAI Toscana"}, {DirRAI_TRENTINO, "RAI Trentino"},
		{DirRAI_UMBRIA, "RAI Umbria"}, {DirRAI_VALLE_D_AOSTA, "RAI Valle d'Aosta"}, {DirRAI_VENETO, "RAI Veneto"}}},
	{"Manual", []bbsStation{{DirTELETEXT64, "Teletext 64 Ultimate User's manual"}}},
}

// the stations of a group this build has
func bbsAvailable(g bbsGroup) []bbsStation {
	var out []bbsStation
	for _, s := range g.stations {
		if _, ok := stationFetch[s.dir]; ok {
			out = append(out, s)
		}
	}
	return out
}

func bbsStationName(dir string) string {
	for _, g := range bbsGroups {
		for _, s := range g.stations {
			if s.dir == dir {
				return s.name
			}
		}
	}
	return dir
}

// --- callers ---

var (
	bbsMu      sync.Mutex
	bbsCallers int
	bbsPerIP   = map[string]int{}
)

func bbsEnter(ip string) bool {
	bbsMu.Lock()
	defer bbsMu.Unlock()
	if bbsCallers >= bbsMaxCallers || bbsPerIP[ip] >= bbsMaxPerIP {
		return false
	}
	bbsCallers++
	bbsPerIP[ip]++
	return true
}

func bbsLeave(ip string) {
	bbsMu.Lock()
	defer bbsMu.Unlock()
	bbsCallers--
	if bbsPerIP[ip]--; bbsPerIP[ip] <= 0 {
		delete(bbsPerIP, ip)
	}
}

// startBBS listens for callers on the given TCP port (started from main with -bbs <port>)
func startBBS(port int) {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		fmt.Println("BBS error:", err)
		return
	}
	fmt.Printf("Teletext BBS: callers welcome on port %d\n", port)
	for {
		conn, err := ln.Accept()
		if err != nil {
			fmt.Println("BBS accept error:", err)
			time.Sleep(time.Second)
			continue
		}
		go bbsServe(conn)
	}
}

func bbsServe(conn net.Conn) {
	defer conn.Close()
	ip, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err != nil {
		ip = conn.RemoteAddr().String()
	}
	if !bbsEnter(ip) {
		conn.Write([]byte("\r\nTELETEXT BBS IS BUSY, PLEASE CALL AGAIN LATER.\r\n"))
		return
	}
	defer bbsLeave(ip)
	fmt.Printf("%v BBS: caller %s connected\n", time.Now().Format("2006-01-02 15:04:05"), ip)
	defer fmt.Printf("%v BBS: caller %s hung up\n", time.Now().Format("2006-01-02 15:04:05"), ip)

	s := &bbsSession{conn: conn, ip: ip, keys: make(chan bbsKey, 16), done: make(chan struct{})}
	defer close(s.done)
	go s.readKeys()
	s.run()
}

// --- keys ---

const (
	keyChar = iota
	keyUp
	keyDown
	keyLeft
	keyRight
	keyF1 // red
	keyF2 // green
	keyF3 // yellow
	keyF4 // cyan
	keyEnter
	keyDelete
)

type bbsKey struct {
	code int
	ch   byte // keyChar: a digit, a lower case letter or a sign
}

// readKeys turns what the terminal sends into keys: PETSCII codes, ASCII, ANSI escape sequences. Telnet commands are
// skipped.
func (s *bbsSession) readKeys() {
	defer close(s.keys)
	r := bufio.NewReader(s.conn)
	send := func(k bbsKey) {
		select {
		case s.keys <- k:
		case <-s.done:
		}
	}
	for {
		b, err := r.ReadByte()
		if err != nil {
			return
		}
		switch {
		case b == 0xFF: // telnet IAC
			cmd, err := r.ReadByte()
			if err != nil {
				return
			}
			if cmd >= 251 && cmd <= 254 { // WILL WONT DO DONT <option>
				r.ReadByte()
			} else if cmd == 250 { // subnegotiation up to IAC SE
				for prev := byte(0); ; {
					c, err := r.ReadByte()
					if err != nil {
						return
					}
					if prev == 0xFF && c == 240 {
						break
					}
					prev = c
				}
			}
		case b == 0x1B: // ANSI escape sequence
			b1, err := r.ReadByte()
			if err != nil {
				return
			}
			if b1 == 'O' { // ESC O P..S = F1-F4, ESC O A..D = cursor
				b2, _ := r.ReadByte()
				if k, ok := map[byte]int{'P': keyF1, 'Q': keyF2, 'R': keyF3, 'S': keyF4, 'A': keyUp, 'B': keyDown,
					'C': keyRight, 'D': keyLeft}[b2]; ok {
					send(bbsKey{code: k})
				}
				continue
			}
			if b1 != '[' {
				continue
			}
			var param []byte
			final := byte(0)
			for len(param) < 8 {
				c, err := r.ReadByte()
				if err != nil {
					return
				}
				if c >= 0x40 && c <= 0x7E && !(c == '[' && len(param) == 0) {
					final = c
					break
				}
				param = append(param, c)
			}
			switch {
			case final == 'A':
				send(bbsKey{code: keyUp})
			case final == 'B':
				send(bbsKey{code: keyDown})
			case final == 'C':
				send(bbsKey{code: keyRight})
			case final == 'D':
				send(bbsKey{code: keyLeft})
			case final == '~': // ESC [ 11~ .. 14~
				if k, ok := map[string]int{"11": keyF1, "12": keyF2, "13": keyF3, "14": keyF4}[string(param)]; ok {
					send(bbsKey{code: k})
				}
			case string(param) == "[" && final >= 'A' && final <= 'D': // Linux console: ESC [ [ A .. D = F1-F4
				send(bbsKey{code: keyF1 + int(final-'A')})
			}
		case b == 145:
			send(bbsKey{code: keyUp})
		case b == 17:
			send(bbsKey{code: keyDown})
		case b == 157:
			send(bbsKey{code: keyLeft})
		case b == 29:
			send(bbsKey{code: keyRight})
		case b >= 133 && b <= 136: // PETSCII F1 F3 F5 F7
			send(bbsKey{code: keyF1 + int(b-133)})
		case b == 13:
			send(bbsKey{code: keyEnter})
		case b == 20 || b == 8 || b == 0x7F: // PETSCII DEL, backspace
			send(bbsKey{code: keyDelete})
		case b >= 'A' && b <= 'Z': // ASCII upper case, PETSCII lower case
			send(bbsKey{ch: b - 'A' + 'a'})
		case b >= 'a' && b <= 'z':
			send(bbsKey{ch: b})
		case b >= 0xC1 && b <= 0xDA: // PETSCII upper case
			send(bbsKey{ch: b - 0xC1 + 'a'})
		case b >= 0x20 && b < 0x40:
			send(bbsKey{ch: b})
		}
	}
}

// --- the session ---

type bbsSession struct {
	conn net.Conn
	ip   string
	keys chan bbsKey
	done chan struct{} // closed when the session ends
	ansi bool

	station  string
	pageName string // "101-0"
	typed    string // digits typed so far
	missing  bool   // the last page asked for wasn't found
	screen   *bbsScreen
	clear    bool // the next draw clears the screen first
	nav      bbsNav
	lastPage time.Time
}

type bbsNav struct {
	prevPage, nextPage, prevSub, nextSub string
	fastext                              [4]string
	cycle                                int
}

func (s *bbsSession) write(b []byte) bool {
	s.conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
	_, err := s.conn.Write(b)
	return err == nil
}

// waitKey: the next key, false when the caller hung up or was idle too long
func (s *bbsSession) waitKey() (bbsKey, bool) {
	select {
	case k, ok := <-s.keys:
		return k, ok
	case <-time.After(bbsIdleTimeout):
		return bbsKey{}, false
	}
}

func (s *bbsSession) run() {
	// plain upper case ASCII and CR LF: reads the same on a PETSCII and an ANSI terminal
	s.write([]byte("\r\n\r\nPETSCIIPROXY TELETEXT BBS\r\n\r\n" +
		"PRESS P FOR PETSCII (C64 TERMINALS)\r\n" +
		"   OR A FOR ANSI (PC TERMINALS)\r\n"))
	for {
		k, ok := s.waitKey()
		if !ok {
			return
		}
		if k.ch == 'p' || k.ch == 'a' {
			s.ansi = k.ch == 'a'
			break
		}
		if k.ch == 'q' {
			return
		}
	}
	s.clear = true
	for {
		station, ok := s.stationMenu()
		if !ok {
			s.goodbye()
			return
		}
		s.station = station
		s.typed = ""
		s.screen = nil
		s.pageName = ""
		if !s.pages() {
			s.goodbye()
			return
		}
	}
}

func (s *bbsSession) goodbye() {
	var sc bbsScreen
	sc.clearAll()
	sc.text(11, 9, "Thanks for calling!", 3, 0)
	sc.text(13, 6, "PetsciiProxy Teletext BBS", 6, 0)
	s.draw(&sc)
	time.Sleep(500 * time.Millisecond)
}

// stationMenu: a language group, then a station. "", false: the caller hung up.
func (s *bbsSession) stationMenu() (string, bool) {
	for {
		var sc bbsScreen
		sc.clearAll()
		sc.title("Teletext BBS - choose a language")
		row := 4
		for i, g := range bbsGroups {
			if len(bbsAvailable(g)) == 0 {
				continue
			}
			sc.text(row, 6, strconv.Itoa(i+1), 3, 0)
			sc.text(row, 9, g.name, 7, 0)
			row += 2
		}
		sc.text(23, 1, "Press a number", 6, 0)
		sc.text(24, 1, "H = help   Q = hang up", 6, 0)
		s.draw(&sc)

		var group []bbsStation
		for group == nil {
			k, ok := s.waitKey()
			if !ok || k.ch == 'q' {
				return "", false
			}
			if k.ch == 'h' || k.ch == '?' {
				if !s.help() {
					return "", false
				}
				break
			}
			if k.ch >= '1' && k.ch <= '9' {
				if n := int(k.ch - '1'); n < len(bbsGroups) {
					group = bbsAvailable(bbsGroups[n])
					if len(group) == 0 {
						group = nil
					} else {
						sc.title("Teletext BBS - " + bbsGroups[n].name)
					}
				}
			}
		}
		if group == nil {
			continue
		}

		// the stations of the group, A-Z in two columns
		for r := 2; r < 25; r++ {
			sc.textFill(r, 0, "", 7, 0, 40)
		}
		half := (len(group) + 1) / 2
		for i, st := range group {
			row, col := 4+i, 1
			if i >= half {
				row, col = 4+i-half, 21
			}
			sc.text(row, col, string(rune('A'+i)), 3, 0)
			sc.text(row, col+2, st.name, 7, 0)
		}
		sc.text(23, 1, "Press a letter", 6, 0)
		sc.text(24, 1, "RETURN = back", 6, 0)
		s.draw(&sc)
		for {
			k, ok := s.waitKey() // no Q to hang up here: Q is a station when there are 17 or more
			if !ok {
				return "", false
			}
			if k.code == keyEnter || k.code == keyDelete {
				break
			}
			if k.ch >= 'a' && int(k.ch-'a') < len(group) {
				return group[k.ch-'a'].dir, true
			}
		}
	}
}

func (s *bbsSession) help() bool {
	var sc bbsScreen
	sc.clearAll()
	sc.title("Teletext BBS - keys")
	lines := []struct{ key, what string }{
		{"0-9", "type a page number"},
		{"CRSR up/down", "next / previous page"},
		{"+ / -", "next / previous page"},
		{"CRSR left/rt", "previous / next subpage"},
		{"F1 F3 F5 F7", "red green yellow cyan"},
		{"R G Y C", "red green yellow cyan"},
		{"I", "index page (100)"},
		{"RETURN", "load the page again"},
		{"S", "choose another station"},
		{"H", "this help"},
		{"Q", "hang up"},
	}
	for i, l := range lines {
		sc.text(2+i*2, 1, l.key, 3, 0)
		sc.text(2+i*2, 15, l.what, 7, 0)
	}
	sc.text(24, 1, "Press a key", 6, 0)
	s.draw(&sc)
	_, ok := s.waitKey()
	return ok
}

// pages: page view of the chosen station. false: hang up, true: back to the station menu.
func (s *bbsSession) pages() bool {
	s.show(bbsDefaultPage)
	for {
		var cycle <-chan time.Time
		if s.nav.cycle > 0 && !s.missing && s.typed == "" {
			d := time.Duration(s.nav.cycle) * time.Second
			if d < bbsMinCycle {
				d = bbsMinCycle
			}
			cycle = time.After(d)
		}
		var k bbsKey
		var ok bool
		select {
		case k, ok = <-s.keys:
		case <-time.After(bbsIdleTimeout):
			return false
		case <-cycle:
			if next := s.nextSubpage(); next != "" {
				s.load(next)
			}
			continue
		}
		if !ok {
			return false
		}
		page, _, _ := strings.Cut(s.pageName, "-")
		switch {
		case k.ch >= '0' && k.ch <= '9':
			if s.typed == "" && (k.ch == '0' || k.ch == '9') {
				continue // pages are 100-899
			}
			s.typed += string(k.ch)
			if len(s.typed) == 3 {
				p := s.typed
				s.typed = ""
				s.show(p)
			} else {
				s.redrawHeader()
			}
		case k.code == keyDelete:
			if s.typed != "" {
				s.typed = s.typed[:len(s.typed)-1]
				s.redrawHeader()
			}
		case k.code == keyUp || k.ch == '+':
			s.show(bbsOr(s.nav.nextPage, bbsStep(page, 1)))
		case k.code == keyDown || k.ch == '-':
			s.show(bbsOr(s.nav.prevPage, bbsStep(page, -1)))
		case k.code == keyRight:
			if next := s.nextSubpage(); next != "" {
				s.load(next)
			}
		case k.code == keyLeft:
			if s.nav.prevSub != "" {
				s.load(s.nav.prevSub)
			}
		case k.code >= keyF1 && k.code <= keyF4:
			if p := s.nav.fastext[k.code-keyF1]; p != "" {
				s.show(p)
			}
		case k.ch == 'r' || k.ch == 'g' || k.ch == 'y' || k.ch == 'c':
			if p := s.nav.fastext[strings.IndexByte("rgyc", k.ch)]; p != "" {
				s.show(p)
			}
		case k.ch == 'i':
			s.show(bbsDefaultPage)
		case k.code == keyEnter:
			s.load(s.pageName)
		case k.ch == 's':
			s.clear = true
			return true
		case k.ch == 'h' || k.ch == '?':
			if !s.help() {
				return false
			}
			s.draw(s.screen)
		case k.ch == 'q':
			return false
		}
	}
}

// the next subpage; after the last one the first again
func (s *bbsSession) nextSubpage() string {
	if s.nav.nextSub != "" {
		return s.nav.nextSub
	}
	page, sub, _ := strings.Cut(s.pageName, "-")
	if sub != "0" && sub != "1" && s.nav.prevSub != "" {
		return page + "-1"
	}
	return ""
}

func bbsOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// the page number one up or down (100-899)
func bbsStep(page string, d int) string {
	n, err := strconv.Atoi(page)
	if err != nil {
		return ""
	}
	n += d
	if n < 100 {
		n = 899
	} else if n > 899 {
		n = 100
	}
	return strconv.Itoa(n)
}

// show a page by its number (or "page-subpage")
func (s *bbsSession) show(p string) {
	if p == "" {
		return
	}
	s.load(p)
}

func (s *bbsSession) load(p string) {
	name, ok := normalizePageName(p)
	if !ok {
		return
	}
	fetch := stationFetch[s.station]
	if fetch == nil {
		return
	}
	if wait := bbsMinFetchGap - time.Since(s.lastPage); wait > 0 {
		time.Sleep(wait)
	}
	s.lastPage = time.Now()
	s.logRequest(name)
	ensurePage(s.station, fetch, name)
	data, err := os.ReadFile(filepath.Join(s.station, name))
	pre := bytes.Index(data, []byte("<pre>"))
	if err != nil || pre < 0 {
		// not found: keep the page that is shown, the page number turns red
		s.missing = true
		s.typed = ""
		missingPage, _, _ := strings.Cut(name, "-")
		if s.screen == nil { // nothing of this station on screen yet
			var sc bbsScreen
			sc.clearAll()
			sc.text(0, 8, bbsStationName(s.station), 6, 0)
			sc.text(11, 4, "This page is not available.", 7, 0)
			sc.text(13, 4, "Type another page number, or", 7, 0)
			sc.text(14, 4, "S for another station.", 7, 0)
			s.screen = &sc
		}
		s.screen.header(missingPage, "", 1)
		s.draw(s.screen)
		return
	}
	s.missing = false
	s.pageName = name
	s.nav = bbsParseNav(data[:pre])
	body := data[pre+5:]
	if end := bytes.Index(body, []byte("</pre>")); end >= 0 {
		body = body[:end]
	}
	s.screen = bbsDecode(body, s.station)
	s.redrawHeader()
}

func (s *bbsSession) logRequest(name string) {
	fmt.Print("BBS ")
	logPageRequest(s.station, name)
	now := time.Now()
	select {
	case logChan <- LogEntry{Date: now.Format("2006-01-02"), Time: now.Format("15:04:05"), IPAddress: s.ip,
		Station: s.station, Page: name, Type: "BBS"}:
	default:
	}
}

// the page number in the top left corner: "P101.02", or what is being typed ("P1--")
func (s *bbsSession) redrawHeader() {
	if s.screen == nil {
		return
	}
	page, sub, _ := strings.Cut(s.pageName, "-")
	colour := byte(5)
	if s.typed != "" {
		page = (s.typed + "--")[:3]
		sub = ""
		colour = 3
	}
	if n, err := strconv.Atoi(sub); err == nil && n > 1 {
		sub = fmt.Sprintf("%02d", n%100)
	} else {
		sub = ""
	}
	s.screen.header(page, sub, colour)
	s.draw(s.screen)
}

func bbsParseNav(head []byte) bbsNav {
	var n bbsNav
	f := 0
	for _, line := range strings.Split(strings.ReplaceAll(string(head), "\r", ""), "\n") {
		switch {
		case strings.HasPrefix(line, "pn=p_"):
			n.prevPage = line[5:]
		case strings.HasPrefix(line, "pn=n_"):
			n.nextPage = line[5:]
		case strings.HasPrefix(line, "pn=ps"):
			n.prevSub = line[5:]
		case strings.HasPrefix(line, "pn=ns"):
			n.nextSub = line[5:]
		case strings.HasPrefix(line, "ct="):
			n.cycle, _ = strconv.Atoi(line[3:])
		case strings.HasPrefix(line, "ftl=") && f < 4:
			p, _, _ := strings.Cut(line[4:], ",")
			if _, ok := normalizePageName(p); ok {
				n.fastext[f] = p
			}
			f++
		}
	}
	return n
}

func (s *bbsSession) draw(sc *bbsScreen) {
	var out []byte
	if s.ansi {
		out = bbsANSI(sc, s.clear)
	} else {
		out = bbsPETSCII(sc, s.clear)
	}
	s.clear = false
	s.write(out)
}

// --- the screen ---

// One character cell. Colours are teletext colours: 0 black, 1 red, 2 green, 3 yellow, 4 blue, 5 magenta, 6 cyan,
// 7 white, 8 orange (Teletext64U's own).
type bbsCell struct {
	ch       rune // a text character
	isMosaic bool
	mosaic   byte // 2x3 blocks: 1 top left, 2 top right, 4 middle left, 8 middle right, 16 bottom left, 32 bottom right
	fg, bg   byte
}

type bbsScreen [25][40]bbsCell

func (sc *bbsScreen) clearAll() {
	for r := range sc {
		for c := range sc[r] {
			sc[r][c] = bbsCell{ch: ' ', fg: 7}
		}
	}
}

func (sc *bbsScreen) text(row, col int, t string, fg, bg byte) {
	for _, r := range t {
		if col >= 40 {
			return
		}
		sc[row][col] = bbsCell{ch: r, fg: fg, bg: bg}
		col++
	}
}

func (sc *bbsScreen) textFill(row, col int, t string, fg, bg byte, width int) {
	sc.text(row, col, (t + strings.Repeat(" ", width))[:width], fg, bg)
}

// a title row with a blue bar
func (sc *bbsScreen) title(t string) {
	sc.textFill(0, 0, " "+t, 7, 4, 40)
	sc.textFill(1, 0, "", 7, 0, 40)
}

// the page number in the first 7 cells of row 0
func (sc *bbsScreen) header(page, sub string, colour byte) {
	sc.textFill(0, 0, "", 7, 0, 7)
	sc.text(0, 0, "P"+page, colour, 0)
	if sub != "" {
		sc.text(0, 4, "."+sub, 2, 0)
	}
}

// The national option subset characters at 0x23 0x24 0x40 0x5B-0x60 0x7B-0x7E (ETS 300 706 table 36)
var bbsNationalPositions = []byte{0x23, 0x24, 0x40, 0x5B, 0x5C, 0x5D, 0x5E, 0x5F, 0x60, 0x7B, 0x7C, 0x7D, 0x7E}

var bbsSubsets = map[ttiLanguage][]rune{
	{ttiLangEnglish, 0}:                  []rune("£$@←½→↑#–¼‖¾÷"),
	{ttiLangGerman, 0}:                   []rune("#$§ÄÖÜ^_°äöüß"),
	{ttiLangSwedishFinnishHungarian, 0}:  []rune("#¤ÉÄÖÅÜ_éäöåü"),
	{ttiLangItalian, 0}:                  []rune("£$é°ç→↑#ùàòèì"),
	{ttiLangFrench, 0}:                   []rune("éïàëêùî#èâôûç"),
	{ttiLangPortugueseSpanish, 0}:        []rune("ç$¡áéíóú¿üñèà"),
	{ttiLangPolish, 1}:                   []rune("#ńąƵŚŁćóężśłź"),
	{ttiLangSerbianCroatianSlovenian, 3}: []rune("#ËČĆŽĐŠëčćžđš"),
}

// bbsDecode turns the 1000 bytes of a cached page into cells: the colours, mosaics and national characters, as
// Teletext64U shows them (as far as a terminal can).
func bbsDecode(body []byte, dirStation string) *bbsScreen {
	subset := bbsSubsets[ttiStationLanguage[dirStation]]
	if subset == nil {
		subset = bbsSubsets[ttiLanguage{ttiLangEnglish, 0}]
	}
	var sc bbsScreen
	sc.clearAll()
	rows := min(len(body)/40, 25)
	skip := false
	for r := 0; r < rows; r++ {
		if skip { // the lower half of a double height row
			skip = false
			continue
		}
		rb := body[r*40 : r*40+40]
		fg, bg := byte(7), byte(0)
		graphics, hold, conceal, doubleHeight := false, false, false, false
		var held byte
		for c, b := range rb {
			if b < 0x20 {
				// set-at: these take effect in this cell
				switch b {
				case TCC_BLACK_BACKGROUND:
					bg = 0
				case TCC_NEW_BACKGROUND:
					bg = fg
				case TCC_HOLD_MOSAICS:
					hold = true
				}
				cell := bbsCell{ch: ' ', fg: fg, bg: bg}
				if hold && graphics && held != 0 {
					cell = bbsCell{isMosaic: true, mosaic: held, fg: fg, bg: bg}
				}
				sc[r][c] = cell
				// set-after: these take effect from the next cell
				switch {
				case b <= TCC_ALPHA_WHITE:
					fg, graphics, conceal = b, false, false
				case b == TCC_ALPHA_ORANGE:
					fg, graphics, conceal = 8, false, false
				case b == TCC_MOSAIC_ORANGE:
					fg, graphics, conceal = 8, true, false
				case b >= TCC_MOSAIC_BLACK && b <= TCC_MOSAIC_WHITE:
					fg, graphics, conceal = b-TCC_MOSAIC_BLACK, true, false
				case b == TCC_DOUBLE_HEIGHT:
					doubleHeight = true
				case b == TCC_CONCEAL:
					conceal = true
				case b == TCC_RELEASE_MOSAICS:
					hold = false
				}
				if !graphics {
					held = 0
				}
				continue
			}
			cell := bbsCell{ch: ' ', fg: fg, bg: bg}
			m := b & 0x7F
			switch {
			case conceal:
			case graphics && (m < 0x40 || m >= 0x60): // a mosaic (bit 7 may be set)
				bits := m&0x1F | (m&0x40)>>1
				cell = bbsCell{isMosaic: true, mosaic: bits, fg: fg, bg: bg}
				held = bits
			case b == 0x7F: // a solid block in text mode
				cell = bbsCell{isMosaic: true, mosaic: 63, fg: fg, bg: bg}
			case b >= 0x80: // ISO-8859-1, Teletext64U's G2 font
				cell.ch = rune(b)
				if b == 0x80 {
					cell.ch = '€'
				}
			default:
				cell.ch = rune(b)
				if i := bytes.IndexByte(bbsNationalPositions, b); i >= 0 {
					cell.ch = subset[i]
				}
			}
			sc[r][c] = cell
		}
		skip = doubleHeight
	}
	return &sc
}

// --- mosaics ---
//
// A teletext mosaic has 2x3 blocks, a terminal character 8x8 pixels. Every mosaic is drawn as an 8x8 picture (the
// rows of blocks 3, 2 and 3 pixels high, the columns 4 wide), and gets the character (or its reverse) whose pixels
// differ the least. PETSCII has thin and thick bars, quadrants and halves to choose from, so a row of blocks becomes
// a 3/8 bar instead of a half block: letters drawn in mosaics (logos, headers) keep their shape much better.

type bbsGlyph struct {
	code byte
	bits [8]byte // 8 rows, bit 7 is the left pixel
}

func bbsRows(from, to int, b byte) (g [8]byte) {
	for r := from; r <= to; r++ {
		g[r] = b
	}
	return
}

func bbsJoin(a, b [8]byte) (g [8]byte) {
	for i := range g {
		g[i] = a[i] | b[i]
	}
	return
}

// the 8x8 picture of a mosaic: 1 top left, 2 top right, 4 middle left, 8 middle right, 16 bottom left, 32 bottom right
func bbsMosaicBits(m byte) (g [8]byte) {
	rows := [3][2]int{{0, 2}, {3, 4}, {5, 7}}
	for i := 0; i < 6; i++ {
		if m&(1<<i) != 0 {
			half := byte(0xF0)
			if i%2 == 1 {
				half = 0x0F
			}
			g = bbsJoin(g, bbsRows(rows[i/2][0], rows[i/2][1], half))
		}
	}
	return
}

// the character closest to a picture, and whether it is reversed (or, in ANSI, the colours swapped)
func bbsMatch(target [8]byte, glyphs []bbsGlyph) (byte, bool) {
	return bbsMatchWith(target, glyphs, []bool{false, true})
}

// inverts: false = the character as it is, true = its reverse; on a tie the first wins
func bbsMatchWith(target [8]byte, glyphs []bbsGlyph, inverts []bool) (byte, bool) {
	best, bestCode, bestInv := 65, byte(' '), false
	for _, inv := range inverts {
		for _, g := range glyphs {
			d := 0
			for r := 0; r < 8; r++ {
				x := g.bits[r]
				if inv {
					x = ^x
				}
				d += bits.OnesCount8(x ^ target[r])
			}
			if d < best {
				best, bestCode, bestInv = d, g.code, inv
			}
		}
	}
	return bestCode, bestInv
}

type bbsMosaicGlyph struct {
	code byte
	inv  bool
}

// for every mosaic: the closest character as the blocks, and the closest one as the space around the blocks
func bbsMosaicTable(glyphs []bbsGlyph) (fg, bg [64]bbsMosaicGlyph) {
	for m := 0; m < 64; m++ {
		t := bbsMosaicBits(byte(m))
		c, inv := bbsMatch(t, glyphs)
		fg[m] = bbsMosaicGlyph{c, inv}
		for r := range t {
			t[r] = ^t[r]
		}
		c, inv = bbsMatch(t, glyphs)
		bg[m] = bbsMosaicGlyph{c, inv}
	}
	return
}

// --- PETSCII ---

// teletext colour -> PETSCII colour code
var petsciiColour = [9]byte{144, 28, 30, 158, 31, 156, 159, 5, 129}

// the block characters of PETSCII's lower case set (C= graphics)
var petsciiGlyphs = []bbsGlyph{
	{32, [8]byte{}},
	{0xA1, bbsRows(0, 7, 0xF0)},                               // left half
	{0xA2, bbsRows(4, 7, 0xFF)},                               // lower half
	{0xA3, bbsRows(0, 0, 0xFF)},                               // top line
	{0xA4, bbsRows(7, 7, 0xFF)},                               // bottom line
	{0xA5, bbsRows(0, 7, 0x80)},                               // left line
	{0xA7, bbsRows(0, 7, 0x01)},                               // right line
	{0xAA, bbsRows(0, 7, 0x03)},                               // right quarter
	{0xAC, bbsRows(4, 7, 0x0F)},                               // lower right quadrant
	{0xAF, bbsRows(6, 7, 0xFF)},                               // lower quarter
	{0xB4, bbsRows(0, 7, 0xC0)},                               // left quarter
	{0xB5, bbsRows(0, 7, 0xE0)},                               // left 3/8
	{0xB6, bbsRows(0, 7, 0x07)},                               // right 3/8
	{0xB7, bbsRows(0, 1, 0xFF)},                               // upper quarter
	{0xB8, bbsRows(0, 2, 0xFF)},                               // upper 3/8
	{0xB9, bbsRows(5, 7, 0xFF)},                               // lower 3/8
	{0xBB, bbsRows(4, 7, 0xF0)},                               // lower left quadrant
	{0xBC, bbsRows(0, 3, 0x0F)},                               // upper right quadrant
	{0xBE, bbsRows(0, 3, 0xF0)},                               // upper left quadrant
	{0xBF, bbsJoin(bbsRows(0, 3, 0xF0), bbsRows(4, 7, 0x0F))}, // upper left and lower right
	{0xC0, bbsRows(3, 4, 0xFF)},                               // horizontal line
	{0xDD, bbsRows(0, 7, 0x18)},                               // vertical line
}

var petsciiMosaicFG, petsciiMosaicBG = bbsMosaicTable(petsciiGlyphs)

// bbsPETSCII writes the screen as PETSCII: lower case character set, the cursor never in the last cell (that would
// scroll the screen up).
func bbsPETSCII(sc *bbsScreen, clear bool) []byte {
	var b bytes.Buffer
	if clear {
		b.Write([]byte{147, 14, 8}) // clear screen, lower case set, lock the case
	} else {
		b.WriteByte(19) // home
	}
	b.WriteByte(146) // reverse off
	colour, rvs := -1, false
	put := func(code byte, reverse bool, col byte, colourless bool) {
		if reverse != rvs {
			if reverse {
				b.WriteByte(18)
			} else {
				b.WriteByte(146)
			}
			rvs = reverse
		}
		if !colourless && int(col) != colour {
			b.WriteByte(petsciiColour[col])
			colour = int(col)
		}
		b.WriteByte(code)
	}
	for r := 0; r < 25; r++ {
		for c := 0; c < 40; c++ {
			if r == 24 && c == 39 {
				break
			}
			cell := sc[r][c]
			switch {
			case cell.isMosaic:
				g, col := petsciiMosaicFG[cell.mosaic&63], cell.fg
				if cell.bg != 0 { // two colours don't fit: the background colour around the blocks, the blocks black
					g, col = petsciiMosaicBG[cell.mosaic&63], cell.bg
				}
				put(g.code, g.inv, col, g.code == 32 && !g.inv)
			case cell.bg != 0:
				put(petsciiChar(cell.ch), true, cell.bg, false)
			case cell.ch == ' ':
				put(32, false, 0, true)
			default:
				put(petsciiChar(cell.ch), false, cell.fg, false)
			}
		}
	}
	return b.Bytes()
}

// a character in PETSCII's lower case set
func petsciiChar(r rune) byte {
	r = bbsPlain(r)
	switch {
	case r >= 'a' && r <= 'z':
		return byte(r-'a') + 0x41
	case r >= 'A' && r <= 'Z':
		return byte(r-'A') + 0xC1
	case r >= 0x20 && r <= 0x40:
		return byte(r)
	}
	switch r {
	case '[':
		return 0x5B
	case ']':
		return 0x5D
	case '£':
		return 0x5C
	case '↑', '^':
		return 0x5E
	case '←':
		return 0x5F
	case '_':
		return 0xA4
	case '|', '‖':
		return 0xDD
	case '–', '—', '~':
		return 0xC0
	case '→':
		return '>'
	case '\\':
		return '/'
	case '`':
		return '\''
	case '{':
		return '('
	case '}':
		return ')'
	}
	return '?'
}

// letters with accents and signs a terminal may not have, as plain ASCII
var bbsPlainExtra = map[rune]rune{
	'ą': 'a', 'ć': 'c', 'č': 'c', 'ď': 'd', 'đ': 'd', 'ę': 'e', 'ě': 'e', 'ł': 'l', 'ń': 'n', 'ň': 'n', 'ő': 'o',
	'ř': 'r', 'ś': 's', 'š': 's', 'ť': 't', 'ů': 'u', 'ű': 'u', 'ź': 'z', 'ż': 'z', 'ž': 'z', 'ș': 's', 'ț': 't',
	'Ą': 'A', 'Ć': 'C', 'Č': 'C', 'Ď': 'D', 'Đ': 'D', 'Ę': 'E', 'Ě': 'E', 'Ł': 'L', 'Ń': 'N', 'Ň': 'N', 'Ő': 'O',
	'Ř': 'R', 'Ś': 'S', 'Š': 'S', 'Ť': 'T', 'Ů': 'U', 'Ű': 'U', 'Ź': 'Z', 'Ż': 'Z', 'Ž': 'Z', 'Ƶ': 'Z',
	'ÿ': 'y', 'ý': 'y', 'þ': 't',
	'½': '/', '¼': '/', '¾': '/', '÷': '/', '°': 'o', '§': 'S', '¤': '*', '€': 'E', '¡': '!', '¿': '?', '«': '"',
	'»': '"', '·': '.', '´': '\'', '¨': '"', '×': 'x', '±': '+', '©': 'c', '®': 'r', '¢': 'c', '¥': 'Y', ' ': ' ',
	'‘': '\'', '’': '\'', '“': '"', '”': '"', '…': '.',
}

func bbsPlain(r rune) rune {
	if r < 0x80 {
		return r
	}
	if p, ok := ttiPlainLetters[r]; ok {
		return rune(p)
	}
	if p, ok := bbsPlainExtra[r]; ok {
		return p
	}
	return r
}

// --- ANSI ---

// teletext colour -> ANSI colour (bright, like teletext; orange becomes the dark yellow)
var ansiFG = [9]string{"30", "1;31", "1;32", "1;33", "1;34", "1;35", "1;36", "1;37", "33"}
var ansiBG = [9]string{"40", "41", "42", "43", "44", "45", "46", "47", "43"}

// the dark foreground colours, the same as the background colours
var ansiFGDark = [9]string{"30", "31", "32", "33", "34", "35", "36", "37", "33"}

// ansiDarkMosaic: a mosaic is drawn in the dark variant of its colour when that colour is the background colour of a
// cell next to it. ANSI only has dark background colours, and a teletext bar is often a background (behind its text)
// with mosaic lines in the same colour above and below it; in the bright colour those lines would look different.
func ansiDarkMosaic(sc *bbsScreen, r, c int, colour byte) bool {
	if colour == 0 {
		return false
	}
	for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		rr, cc := r+d[0], c+d[1]
		if rr >= 0 && rr < 25 && cc >= 0 && cc < 40 && sc[rr][cc].bg == colour {
			return true
		}
	}
	return false
}

// the block characters of CP437
var cp437Glyphs = []bbsGlyph{
	{' ', [8]byte{}},
	{0xDF, bbsRows(0, 3, 0xFF)}, // upper half
	{0xDC, bbsRows(4, 7, 0xFF)}, // lower half
	{0xDD, bbsRows(0, 7, 0xF0)}, // left half
	{0xDE, bbsRows(0, 7, 0x0F)}, // right half
	{0xC4, bbsRows(3, 4, 0xFF)}, // horizontal line
	{0xFE, bbsRows(2, 5, 0x3C)}, // small square
	{0xDB, bbsRows(0, 7, 0xFF)}, // full block (otherwise a space with swapped colours: the dark background colour)
}

// In ANSI a character is never reversed (colours swapped): that would put the mosaic colour in the background, and
// ANSI background colours are the dark ones (teletext yellow would become brown). CP437 has the halves and the full
// block, so the shapes hardly suffer.
var cp437Mosaic = func() (t [64]byte) {
	for m := range t {
		t[m], _ = bbsMatchWith(bbsMosaicBits(byte(m)), cp437Glyphs, []bool{false})
	}
	return
}()

// letters CP437 has
var cp437Letters = map[rune]byte{
	'Ç': 0x80, 'ü': 0x81, 'é': 0x82, 'â': 0x83, 'ä': 0x84, 'à': 0x85, 'å': 0x86, 'ç': 0x87, 'ê': 0x88, 'ë': 0x89,
	'è': 0x8A, 'ï': 0x8B, 'î': 0x8C, 'ì': 0x8D, 'Ä': 0x8E, 'Å': 0x8F, 'É': 0x90, 'æ': 0x91, 'Æ': 0x92, 'ô': 0x93,
	'ö': 0x94, 'ò': 0x95, 'û': 0x96, 'ù': 0x97, 'ÿ': 0x98, 'Ö': 0x99, 'Ü': 0x9A, '¢': 0x9B, '£': 0x9C, '¥': 0x9D,
	'á': 0xA0, 'í': 0xA1, 'ó': 0xA2, 'ú': 0xA3, 'ñ': 0xA4, 'Ñ': 0xA5, 'ª': 0xA6, 'º': 0xA7, '¿': 0xA8, '½': 0xAB,
	'¼': 0xAC, '¡': 0xAD, '«': 0xAE, '»': 0xAF, 'ß': 0xE1, '±': 0xF1, '÷': 0xF6, '°': 0xF8, '·': 0xFA,
	'–': 0xC4, '—': 0xC4, '‖': 0xBA, '↑': '^', '←': '<', '→': '>', ' ': ' ',
}

// bbsANSI writes the screen as ANSI with CP437 characters. Every row is placed with a cursor position, so it also
// works on an 80 column terminal; the last cell is left alone.
func bbsANSI(sc *bbsScreen, clear bool) []byte {
	var b bytes.Buffer
	if clear {
		b.WriteString("\x1b[0m\x1b[2J")
	}
	sgr := ""
	for r := 0; r < 25; r++ {
		fmt.Fprintf(&b, "\x1b[%d;1H", r+1)
		for c := 0; c < 40; c++ {
			if r == 24 && c == 39 {
				break
			}
			cell := sc[r][c]
			var ch byte
			fg, bg := cell.fg, cell.bg
			fgCode := ansiFG[fg]
			if cell.isMosaic {
				ch = cp437Mosaic[cell.mosaic&63]
				if ansiDarkMosaic(sc, r, c, cell.fg) {
					fgCode = ansiFGDark[fg]
				}
			} else if p, ok := cp437Letters[cell.ch]; ok {
				ch = p
			} else if p := bbsPlain(cell.ch); p >= 0x20 && p < 0x7F {
				ch = byte(p)
			} else {
				ch = '?'
			}
			if s := "\x1b[0;" + fgCode + ";" + ansiBG[bg] + "m"; s != sgr {
				b.WriteString(s)
				sgr = s
			}
			b.WriteByte(ch)
		}
	}
	b.WriteString("\x1b[0m")
	return b.Bytes()
}
