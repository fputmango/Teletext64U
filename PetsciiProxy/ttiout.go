// --- .TTI output ---
//
// Serves a teletext page as a MRG TTI file (ASCII) when the URL ends with /T
//
// Teletext Control Codes use the 7-bit translation, so ESC (0x1B) followed by the code + 0x40.
//
// Note: this feature is not used by Teletext 64 Ultimate. It was added so that other clients can make use of this, and PetsciiProxy is
// no longer limited to Commodore 64 users only.
//
// To prevent misuse or Teletext broadcasters ban this server, a rate limit is applied: a request can make up to ttiMaxSubpages fetches at
// the broadcaster, so each client may make ttiRateBurst /T requests in a row and after that one per ttiRateInterval. Faster requests
// get a "429 Too Many Requests" with a Retry-After header (seconds), before anything is fetched.
//
// Copyright (C) 2026 Frank Putman
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const ttiMaxSubpages = 50
const ttiRateBurst = 10                   // number of requests a client IP may make in one streak
const ttiRateInterval = 2 * time.Second   // and after that one per interval
const ttiDefaultCycleTime = 15            // CT value used by client for auto rotating to the next subpage
const ttiFetchCacheTTL = 15 * time.Second // how long a previously fetched page is reused by the subpages of a request

// National option character subsets (ETS 300 706 table 32/36, page 109), numbered as in the table (English 0, German 1, ...).
// https://www.etsi.org/deliver/etsi_i_ets/300700_300799/300706/01_60/ets_300706e01p.pdf
// In PS the control three bits are C12, C13, C14 in bits 7, 8 and 9, and the table number has C14 as its lowest bit, so the order is reversed:
// calculated in ttiPSLanguage().
const (
	ttiLangEnglish = iota
	ttiLangGerman
	ttiLangSwedishFinnishHungarian
	ttiLangItalian
	ttiLangFrench
	ttiLangPortugueseSpanish
	ttiLangCzechSlovak
	ttiLangPolish                   = 0 // also needs region 1 (vbit2 RE line).
	ttiLangSerbianCroatianSlovenian = 5 // also needs region 3 (G0 designation 0x1D)
)

type ttiLanguage struct {
	lang, region int
}

// The national option subset per station; similar to the language column of stations[] in the Teletext64U (txtlib.c). Mssing stations use English!
var ttiStationLanguage = map[string]ttiLanguage{
	DirARD:              {ttiLangGerman, 0},
	DirZDF:              {ttiLangGerman, 0},
	DirZDFinfo:          {ttiLangGerman, 0},
	DirZDFneo:           {ttiLangGerman, 0},
	DirWDR:              {ttiLangGerman, 0},
	DirNDR:              {ttiLangGerman, 0},
	DirHR:               {ttiLangGerman, 0},
	DirSWRBW:            {ttiLangGerman, 0},
	DirSWRRP:            {ttiLangGerman, 0},
	Dir3sat:             {ttiLangGerman, 0},
	DirORF1:             {ttiLangGerman, 0},
	DirORF2:             {ttiLangGerman, 0},
	DirORF3:             {ttiLangGerman, 0},
	DirORFSport:         {ttiLangGerman, 0},
	DirSRF1:             {ttiLangGerman, 0},
	DirSRF2:             {ttiLangGerman, 0},
	DirSRFInfo:          {ttiLangGerman, 0},
	DirFORUM64:          {ttiLangGerman, 0},
	DirBMN1:             {ttiLangGerman, 0},
	DirNOS:              {ttiLangGerman, 0},
	DirNOSNEWS:          {ttiLangGerman, 0},
	DirTELETEKSTARCHIEF: {ttiLangGerman, 0},
	DirDR:               {ttiLangSwedishFinnishHungarian, 0},
	DirSVT:              {ttiLangSwedishFinnishHungarian, 0},
	DirTEKSTI:           {ttiLangSwedishFinnishHungarian, 0},
	DirHBNTEKSTI:        {ttiLangSwedishFinnishHungarian, 0},
	DirMTVATXT:          {ttiLangSwedishFinnishHungarian, 0},
	DirRTS1:             {ttiLangFrench, 0},
	DirRTS2:             {ttiLangFrench, 0},
	DirRSILA1:           {ttiLangItalian, 0},
	DirRSILA2:           {ttiLangItalian, 0},
	DirTLGZ_TVP1:        {ttiLangPolish, 1},
	DirTLGZ_TVP2:        {ttiLangPolish, 1},
	DirTLGZ_TVP3:        {ttiLangPolish, 1},
	DirTLGZ_Kultura:     {ttiLangPolish, 1},
	DirTLGZ_Historia:    {ttiLangPolish, 1},
	DirTLGZ_Sport:       {ttiLangPolish, 1},
	DirTLGZ_Polonia:     {ttiLangPolish, 1},
	DirTLGZ_Polsat:      {ttiLangPolish, 1},
	DirAntena3:          {ttiLangPortugueseSpanish, 0},
	DirLaSexta:          {ttiLangPortugueseSpanish, 0},
	DirRTP:              {ttiLangPortugueseSpanish, 0},
	DirRTVSLO:           {ttiLangSerbianCroatianSlovenian, 3},
	DirHRT:              {ttiLangSerbianCroatianSlovenian, 3},
	DirCT:               {ttiLangSerbianCroatianSlovenian, 3}, // the cached page; Czech: č š ž from this subset (ceskatelevize.go). TTI output: see ttiOutputRecode
}

func init() {
	for dirStation := range raifpInstances { // all RAI Televideo services
		ttiStationLanguage[dirStation] = ttiLanguage{ttiLangItalian, 0}
	}
}

// Letters of each national option subset that also exist in ISO-8859-1, with their position (ETS 300 706 table 36). See URL in  a comment above for more info.
var ttiSubsetLetters = map[int]map[rune]byte{
	ttiLangEnglish:                 {'£': 0x23},
	ttiLangGerman:                  {'§': 0x40, 'Ä': 0x5B, 'Ö': 0x5C, 'Ü': 0x5D, '°': 0x60, 'ä': 0x7B, 'ö': 0x7C, 'ü': 0x7D, 'ß': 0x7E},
	ttiLangSwedishFinnishHungarian: {'¤': 0x24, 'É': 0x40, 'Ä': 0x5B, 'Ö': 0x5C, 'Å': 0x5D, 'Ü': 0x5E, 'é': 0x60, 'ä': 0x7B, 'ö': 0x7C, 'å': 0x7D, 'ü': 0x7E},
	ttiLangItalian:                 {'£': 0x23, 'é': 0x40, '°': 0x5B, 'ç': 0x5C, 'ù': 0x60, 'à': 0x7B, 'ò': 0x7C, 'è': 0x7D, 'ì': 0x7E},
	ttiLangFrench:                  {'é': 0x23, 'ï': 0x24, 'à': 0x40, 'ë': 0x5B, 'ê': 0x5C, 'ù': 0x5D, 'î': 0x5E, 'è': 0x60, 'â': 0x7B, 'ô': 0x7C, 'û': 0x7D, 'ç': 0x7E},
	ttiLangPortugueseSpanish:       {'ç': 0x23, '¡': 0x40, 'á': 0x5B, 'é': 0x5C, 'í': 0x5D, 'ó': 0x5E, 'ú': 0x5F, '¿': 0x60, 'ü': 0x7B, 'ñ': 0x7C, 'è': 0x7D, 'à': 0x7E},
	ttiLangCzechSlovak:             {'é': 0x60, 'á': 0x7B, 'í': 0x5E, 'ú': 0x7D, 'ý': 0x5D},
}

// Stations whose TTI output uses another national option subset than their cached page. The cached CT-TEXT page holds
// Serbian/Croatian/Slovenian bytes (Teletext64U has no Czech font, see ceskatelevize.go), but CT itself broadcasts
// Czech/Slovak. So a TTI file of it gets the Czech/Slovak subset, and bytes maps the letters of the cached page to it.
// ttiStationLanguage keeps describing the cached page, because the BBS and translation read the cached bytes with it.
type ttiRecoding struct {
	lang  ttiLanguage
	bytes map[byte]byte // letter position in the cached page -> position (or a plain letter) in the TTI output
}

var ttiOutputRecode = map[string]ttiRecoding{
	DirCT: {ttiLanguage{ttiLangCzechSlovak, 1}, map[byte]byte{ // Czech/Slovak: # ů č ť ž ý í ř é á ě ú š
		0x24: 'E', 0x40: 'C', 0x5B: 'C', 0x5C: 'Z', 0x5D: 'D', 0x5E: 'S', // Ë Č Ć Ž Đ Š: the Czech subset has no capitals
		0x5F: 'e', 0x60: 0x40, 0x7B: 'c', 0x7C: 0x5C, 0x7D: 'd', 0x7E: 0x7E, // ë č ć ž đ š
	}},
}

// Plain replacement for ISO-8859-1 characters that aren't in the station's subset. Note: Teletext64U has additional G2 character set to support these
var ttiPlainLetters = map[rune]byte{
	'À': 'A', 'Á': 'A', 'Â': 'A', 'Ã': 'A', 'Ä': 'A', 'Å': 'A', 'Æ': 'A', 'Ç': 'C', 'È': 'E', 'É': 'E', 'Ê': 'E', 'Ë': 'E',
	'Ì': 'I', 'Í': 'I', 'Î': 'I', 'Ï': 'I', 'Ð': 'D', 'Ñ': 'N', 'Ò': 'O', 'Ó': 'O', 'Ô': 'O', 'Õ': 'O', 'Ö': 'O', 'Ø': 'O',
	'Ù': 'U', 'Ú': 'U', 'Û': 'U', 'Ü': 'U', 'Ý': 'Y', 'Þ': 'T', 'ß': 's',
	'à': 'a', 'á': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a', 'å': 'a', 'æ': 'a', 'ç': 'c', 'è': 'e', 'é': 'e', 'ê': 'e', 'ë': 'e',
	'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i', 'ð': 'd', 'ñ': 'n', 'ò': 'o', 'ó': 'o', 'ô': 'o', 'õ': 'o', 'ö': 'o', 'ø': 'o',
	'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u', 'ý': 'y', 'þ': 't', 'ÿ': 'y',
	'¡': '!', '¿': '?', '«': '"', '»': '"', '°': 'o', 'º': 'o', 'ª': 'a', '·': '.', '×': 'x', '÷': '/', '¦': '|',
	'¤': '$', '£': 'L', '¥': 'Y', '¢': 'c', '§': 'S', '´': '\'', '¨': '"', '¸': ',', '¬': '-', '­': '-', '¯': '-',
	'±': '+', '²': '2', '³': '3', '¹': '1', '¼': '1', '½': '1', '¾': '3', 'µ': 'u', '¶': 'P', '©': 'C', '®': 'R',
	'€': 'E', // 0x80 is used for the euro sign
}

type ttiCacheEntry struct {
	time   time.Time
	status int
	header http.Header
	body   []byte
}

var (
	ttiFetchActive  atomic.Int32 // number of requests running
	ttiFetchHits    atomic.Int32 // downloads saved, logged when the last request ends
	ttiFetchMu      sync.Mutex
	ttiFetchEntries = map[string]*ttiCacheEntry{}
)

type ttiCacheTransport struct {
	next http.RoundTripper
}

func init() {
	http.DefaultClient.Transport = &ttiCacheTransport{next: http.DefaultTransport}
}

// switches the fetch cache on for one /T request; call the returned function when request is done
func ttiFetchCacheScope() func() {
	ttiFetchActive.Add(1)
	return func() {
		if ttiFetchActive.Add(-1) == 0 {
			ttiFetchMu.Lock()
			clear(ttiFetchEntries)
			ttiFetchMu.Unlock()
			if hits := ttiFetchHits.Swap(0); hits > 0 {
				fmt.Printf("TTI: %d downloads reused from the fetch cache\n", hits)
			}
		}
	}
}

func (t *ttiCacheTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet || ttiFetchActive.Load() == 0 {
		return t.next.RoundTrip(req)
	}
	key := req.URL.String()

	ttiFetchMu.Lock()
	e := ttiFetchEntries[key]
	ttiFetchMu.Unlock()
	if e != nil && time.Since(e.time) < ttiFetchCacheTTL {
		ttiFetchHits.Add(1)
		return e.response(req), nil
	}

	resp, err := t.next.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		return resp, err
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return nil, err
	}
	e = &ttiCacheEntry{time: time.Now(), status: resp.StatusCode, header: resp.Header.Clone(), body: body}
	ttiFetchMu.Lock()
	ttiFetchEntries[key] = e
	ttiFetchMu.Unlock()
	return e.response(req), nil
}

// a fresh response for every caller, each with its own copy of the header and its own reader on the body
func (e *ttiCacheEntry) response(req *http.Request) *http.Response {
	return &http.Response{
		Status:        fmt.Sprintf("%d %s", e.status, http.StatusText(e.status)),
		StatusCode:    e.status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        e.header.Clone(),
		Body:          io.NopCloser(bytes.NewReader(e.body)),
		ContentLength: int64(len(e.body)),
		Request:       req,
	}
}

// token bucket per client IP for the rate limit
type ttiRateBucket struct {
	tokens  float64   // requests the client may still make right now (max ttiRateBurst)
	last    time.Time // last request
	refused int       // requests refused since the limit started, for the log
}

var (
	ttiRateMu      sync.Mutex
	ttiRateBuckets = map[string]*ttiRateBucket{}
	ttiRateSweep   time.Time
)

// reports whether the client may make this /T request. If not, it has already sent 429 Too Many Requests.
// Logs once when a client hits the limit and once when it is back under it (so not per refused request to keep the log somewhat readable)
func ttiAllow(w http.ResponseWriter, r *http.Request) bool {
	ip := getClientIP(r)
	now := time.Now()

	ttiRateMu.Lock()
	defer ttiRateMu.Unlock()

	if now.Sub(ttiRateSweep) > 10*time.Minute {
		for k, b := range ttiRateBuckets {
			if b.refused == 0 && now.Sub(b.last) > ttiRateBurst*ttiRateInterval {
				delete(ttiRateBuckets, k)
			}
		}
		ttiRateSweep = now
	}

	b := ttiRateBuckets[ip]
	if b == nil {
		b = &ttiRateBucket{tokens: ttiRateBurst, last: now}
		ttiRateBuckets[ip] = b
	}
	b.tokens = min(b.tokens+float64(now.Sub(b.last))/float64(ttiRateInterval), ttiRateBurst)
	b.last = now

	if b.tokens >= 1 {
		if b.refused > 0 && b.tokens >= ttiRateBurst { // the client slowed down long enough to fill its bucket again
			fmt.Printf("%v TTI rate limit ended for %s: %d requests refused\n", now.Format("2006-01-02 15:04:05"), ip, b.refused)
			b.refused = 0
		}
		b.tokens--
		return true
	}

	if b.refused == 0 {
		fmt.Printf("%v TTI rate limit started for %s (more than %d requests, then 1 per %v)\n",
			now.Format("2006-01-02 15:04:05"), ip, ttiRateBurst, ttiRateInterval)
	}
	b.refused++
	wait := time.Duration((1 - b.tokens) * float64(ttiRateInterval))
	w.Header().Set("Retry-After", strconv.Itoa(int(wait/time.Second)+1))
	sendErrorMsg(w, http.StatusTooManyRequests, "Too many TTI requests, please slow down.")
	return false
}

func writeTTIResponse(w http.ResponseWriter, r *http.Request, dirStation string, fetch fetchFunc, pageName string) {
	page, sub, _ := strings.Cut(pageName, "-")
	subNr, _ := strconv.Atoi(sub)

	var subpages [][]byte
	seen := map[string]bool{}
	name := pageName
	for name != "" && !seen[name] && len(subpages) < ttiMaxSubpages && (subNr == 0 || len(subpages) == 0) {
		seen[name] = true
		if len(subpages) > 0 {
			ensurePage(dirStation, fetch, name)
		}
		data, err := os.ReadFile(filepath.Join(dirStation, name))
		if err != nil {
			break
		}
		subpages = append(subpages, data)
		name = ttiNextSubpage(data, page)
	}
	if len(subpages) == 0 {
		sendErrorMsg(w, 404, "Teletext page "+pageName+" not found.")
		return
	}

	tti := buildTTI(dirStation, page, subpages, subNr)
	// an optional extra step with the finished TTI file (ttipush.go, built with -tags ttipush; otherwise the stub in
	// ttipush_stub.go). false: the hook already answered the request itself
	if !ttiPushHook(w, r, dirStation, page, tti) {
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=us-ascii")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=\"P%s.tti\"", page))
	w.WriteHeader(200)
	w.Write(tti)
}

func ttiNextSubpage(data []byte, page string) string {
	for _, line := range ttiHeaderLines(data) {
		if next, ok := strings.CutPrefix(line, "pn=ns"); ok && strings.HasPrefix(next, page+"-") {
			return next
		}
	}
	return ""
}

func ttiHeaderLines(data []byte) []string {
	head, _, _ := bytes.Cut(data, []byte("<pre>"))
	return strings.Split(strings.ReplaceAll(string(head), "\r", ""), "\n")
}

// the actual teletext page between <pre> and </pre>
func ttiRows(data []byte) [][]byte {
	_, body, _ := bytes.Cut(data, []byte("<pre>"))
	body, _, _ = bytes.Cut(body, []byte("</pre>"))
	rows := make([][]byte, 25)
	for r := range rows {
		row := bytes.Repeat([]byte{' '}, 40)
		if r*40 < len(body) {
			copy(row, body[r*40:min(len(body), r*40+40)])
		}
		rows[r] = row
	}
	return rows
}

func buildTTI(dirStation string, page string, subpages [][]byte, subNr int) []byte {
	lang := ttiStationLanguage[dirStation]
	var recode map[byte]byte
	if rc, ok := ttiOutputRecode[dirStation]; ok {
		lang, recode = rc.lang, rc.bytes
	}
	var b bytes.Buffer
	line := func(format string, args ...any) {
		fmt.Fprintf(&b, format, args...)
		b.WriteString("\r\n")
	}

	line("DE,%.24s", fmt.Sprintf("%s %s", dirStation, page))
	for i, data := range subpages {
		ss, sc := 0, 0
		if len(subpages) > 1 {
			ss, sc = i+1, i+1
		} else if subNr > 0 {
			ss, sc = min(subNr, 99), subNr // PN has two digits for the subpage
		}
		cycleTime := ttiDefaultCycleTime
		var links []string
		for _, l := range ttiHeaderLines(data) {
			if v, ok := strings.CutPrefix(l, "ct="); ok {
				if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
					cycleTime = n
				}
			} else if v, ok := strings.CutPrefix(l, "ftl="); ok {
				p, _, _ := strings.Cut(v, ",")
				if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil && n >= 100 && n <= 899 {
					links = append(links, strconv.Itoa(n))
				} else {
					links = append(links, "0")
				}
			}
		}
		for len(links) < 4 {
			links = append(links, "0")
		}

		line("PN,%s%02d", page, ss)
		line("SC,%04d", sc) // decimal digits, as usual for subpage numbers (subpage 14 -> 0014)
		ps := ttiPageStatus | ttiPSLanguage(lang.lang)
		if len(subpages) > 1 {
			ps |= ttiErasePage // carousel: clear the screen for every new subpage
		} else {
			// single page: no erase bit, to prevent a possible flicker when repeated
			ps |= ttiUpdatePage
		}
		line("PS,%04X", ps)
		if lang.region != 0 {
			line("RE,%X", lang.region)
		}
		line("CT,%d,T", cycleTime)
		for r, row := range ttiRows(data) {
			if r > 0 && bytes.Equal(row, bytes.Repeat([]byte{' '}, 40)) {
				continue // a missing row is a row of spaces
			}
			line("OL,%d,%s", r, ttiEncodeRow(row, lang.lang, recode))
		}
		line("FL,%s,%s,%s,%s,0,100", links[0], links[1], links[2], links[3])
	}
	return b.Bytes()
}

// PS bits: transmit page, C4 erase page (carousels only) and C8 update (single pages only), see buildTTI
const (
	ttiPageStatus = 0x8000
	ttiErasePage  = 0x4000
	ttiUpdatePage = 0x0008
)

func ttiPSLanguage(lang int) int {
	return (lang&1)<<9 | (lang&2)<<7 | (lang&4)<<5
}

// turns one row of a cached page into a TTI OL line: 7-bit teletext with ESC for the control codes.
// recode (may be nil): letters of the cached page that get another position in the output subset (ttiOutputRecode)
func ttiEncodeRow(row []byte, lang int, recode map[byte]byte) []byte {
	var out []byte
	graphics := false
	for _, c := range row {
		switch {
		case c == TCC_ALPHA_ORANGE: // Teletext64U's orange -> yellow (I misuse double size and double width as they are not level 1.5 Teletext)
			c = TCC_ALPHA_YELLOW
		case c == TCC_MOSAIC_ORANGE:
			c = TCC_MOSAIC_YELLOW
		case c >= 0x80 && graphics: // mosaic with bit 7 set
			c &= 0x7F
		case c >= 0x80: // ISO-8859-1 letter
			c = ttiLatin1(rune(c), lang)
		case recode != nil && (!graphics || (c >= 0x40 && c < 0x60)): // a letter (in mosaic mode 0x40-0x5F are letters too)
			if r, ok := recode[c]; ok {
				c = r
			}
		}
		if c < 0x20 {
			out = append(out, 0x1B, c+0x40)
		} else {
			out = append(out, c)
		}
		// set-after: the mode starts at the next character
		if c <= TCC_ALPHA_WHITE {
			graphics = false
		} else if c >= TCC_MOSAIC_BLACK && c <= TCC_MOSAIC_WHITE {
			graphics = true
		}
	}
	return out
}

func ttiLatin1(r rune, lang int) byte {
	if r == 0x80 {
		r = '€'
	}
	if b, ok := ttiSubsetLetters[lang][r]; ok {
		return b
	}
	if b, ok := ttiPlainLetters[r]; ok {
		return b
	}
	return '?'
}
