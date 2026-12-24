/*
Petscii Proxy server
Copyright (C) 2026 Frank Putman
SPDX-License-Identifier: GPL-3.0-or-later

This program acts as a middle man between the Commodore 64 (Ultimate, WiC64, Meatloaf) with networking capabilities
and the various Teletext services.

[Teletext services]  <--HTTPS--> [PetsciiProxy] <--HTTP--> [Commodore 64/other clients]

From release 3.1 it also acts as a Teletext BBS supporting both PETSCII and ANSI.

Functionality:
- HTTPS/HTTP middle man proxy
- Default listening port is 8080; user can override this by starting to program with a parameter
- Parser/transformer
- Teletext BBS

Supported teletext services:

== German-language ==
- ARD TEXT (Germany)
- ZDF Text, ZDF Info, ZDF Neo (Germany)
- WDR text (Germany)
- NDR Text (Germany)
- ORF 1, ORF 2, ORF III, ORF Sport+ (Austria)
- 3SAT (Germany)
- hr-text (Germany)
- SWR BW (Germany, Baden-Württemberg)
- SWR RP (Germany, Rheinland-Pfalz)
- SRF 1, SRF zwei, SRF Info (Switzerland)
- Forum64 (Germany, RSS feed)

== English-language ==
- NMS CEEFAX (UK, closed by the BBC in 2012 and recreated by Nathan Dane)
- TEEFAX (UK, a community-based service with a huge collection of fine teletext art, historical pages and other great stuff)
- Chunkytext (UK)
- SPARK (UK, by TVARK)
- Webfax 1 & 2 (UK)
- CRYPTEXT (USA, live US public data: weather, earthquakes, space weather, government spending, recalls, tech news)
- Nemetext (UK, by Jamie Nemeth, accompanies his Twitch channel)

== Nordic languages ==
- DR Tekst-TV (Denmark, Danish)
- SVT Text (Sweden, Swedish)
- YLE Teksti-TV (Finland, Finnish)
- HBN Teksti-TV (Finland, Finnish)
- TEXTAVARP (Iceland, Icelandic)

== Other languages ==
- NOS Teletekst / NOS-TT (The Netherlands, Dutch)
- NOS Nieuws (The Netherlands, Dutch, RSS feed)
- NOS Archief / teletekstarchief.nl (The Netherlands, Dutch, an archive filled with historic pages from 1980 and later)
- BMN1 Bollentekst (The Netherlands, Dutch)
- RTS Un, RTS Deux (Switzerland, French)
- RSI LA 1, RSI LA 2 (Switzerland, Italian)
- MTVA Text (Hungary, Hungarian)
- Telegazeta TVP 1, 2, 3, Kultura, Historia, Sport, Polonia (Poland, Polish)
- Gazeta TV Polsat (Poland, Polish)
- Antena 3, La Sexta (Spain, Spanish)
- RTP Teletexto (Portugal, Portugese)
- RTV SLO Teletekst (Slovenia, Slovenian)
- HRT Teletekst (Croatia, Croatian)
- Teletext ČT (Czechia, Czech)

Work in progress:
- RAI Televideo Nazionale and regional services (Italy, Italian)

The NOS-TT file format is being used for the other teletext services:
Is set up fairly efficient: mostly around 1073 bytes; or bigger if a page has subpages or page links.
The file format is a text block with (sub)page and fastext links followed by a <pre>..</pre> block
which contains 1000 bytes of raw teletext data (control codes, text and mosiac characters).

It looks like this:
    pn=p_503-1
    pn=n_521-1
    pn=ps520-1
    pn=ns520-3
	ct=20
    ftl=101-0
    ftl=102-0
    ftl=103-0
    ftl=601-0
	lnk=128,07,37
	lnk=110,09,37
	lnk=109,11,37
	<pre>
    ...40 columns x 25 rows = 1000 bytes of raw teletext data
    </pre>

Note: I added new parameters which are not NOS-TT native!
ct=n; cycle time is used for rotating between subpages. n is the delay in seconds.
lnk=nnn,rr,cc; these represent pagenumber references from the current page with their screen coordinate.
E.g. lnk=110,09,37 refers to page 110 on row 9 column 37 (counting from 0,0).

Why transform to the NOS-TT format? Basically to keep things simple for the Teletext64U viewer program on the C64.
- It only has to support one uniform way of communicating with this proxy program.
- It only needs to have one routine to decode teletext data.
- Adding a new teletext service within Teletext64U is just adding an item to a few tables.
*/

package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Fonts and mouse driver are baked straight into the executable at build time!
//
//go:embed fonts
var embeddedFontsFS embed.FS

//go:embed drivers
var embeddedDriversFS embed.FS

// Version
const pp_version = "3.2.1"

// Supported teletext services
const (
	DirNOS              = "NOS-TT"
	DirARD              = "ARD-TEXT"
	DirZDF              = "ZDF-TEXT"
	DirZDFinfo          = "ZDFINFO"
	DirZDFneo           = "ZDFNEO"
	Dir3sat             = "3SAT"
	DirWDR              = "WDR-TEXT"
	DirORF1             = "ORF1"
	DirORF2             = "ORF2"
	DirORF3             = "ORF3"
	DirORFSport         = "ORFSPORT"
	DirHR               = "HR-TEXT"
	DirNDR              = "NDR"
	DirSWRBW            = "SWR-BW"
	DirSWRRP            = "SWR-RP"
	DirCEEFAX           = "CEEFAX"
	DirTEEFAX           = "TEEFAX"
	DirTEKSTI           = "TEKSTI-TV"
	DirHBNTEKSTI        = "HBN-TEKSTI-TV"
	DirSVT              = "SVT-TEXT"
	DirDR               = "DR-TEKST-TV"
	DirCHUNKYTEXT       = "CHUNKYTEXT"
	DirWEBFAX1          = "WEBFAX1"
	DirWEBFAX2          = "WEBFAX2"
	DirSPARK            = "SPARK"
	DirSRF1             = "SRF1"
	DirSRF2             = "SRF2"
	DirSRFInfo          = "SRFINFO"
	DirRTS1             = "RTS1"
	DirRTS2             = "RTS2"
	DirRSILA1           = "RSILA1"
	DirRSILA2           = "RSILA2"
	DirNOSNEWS          = "NOSNEWS"    // RSS-generated NOS Nieuws pages (Dutch), see nosnews.go
	DirFORUM64          = "FORUM64"    // RSS-generated forum64.de thread activity (German), see forum64.go
	DirMTVATXT          = "MTVA-TXT"   // Hungarian teletext
	DirBMN1             = "BMN1"       // aka Bollentekst
	DirCRYPTEXT         = "CRYPTEXT"   // live US public data, TTI pages (English), see tti.go
	DirNEMETEXT         = "NEMETEXT"   // Jamie Nemeth's teletext service, git mirror of TTI pages (English), see tti.go
	DirUD               = "UD"         // User Directory where user preferences are stored for the stand alone WiC64 edition
	DirTELETEXT64       = "TELETEXT64" // Teletext 64 Ultimate's own Users's Guide as a Teletext service
	DirTELETEXT64TTI    = "teletext64" // Host folder of the TTI files; deliberate lower case folder name - see teletext64GetTeletexPage in tti.go
	DirTELETEKSTARCHIEF = "TELETEKSTARCHIEF"
	DirTLGZ_TVP1        = "TLGZ-TG1" // TLGZ=Telegazeta
	DirTLGZ_TVP2        = "TLGZ-TG2"
	DirTLGZ_TVP3        = "TLGZ-OTV"
	DirTLGZ_Kultura     = "TLGZ-KUL"
	DirTLGZ_Historia    = "TLGZ-HIS"
	DirTLGZ_Sport       = "TLGZ-SPO"
	DirTLGZ_Polonia     = "TLGZ-SAT"
	DirTLGZ_Polsat      = "TLGZ-POLSAT" // Gazeta TV Polsat, handled in telegazeta.go
	DirAntena3          = "ANTENA3"
	DirLaSexta          = "LASEXTA"
	DirRTP              = "RTP"
	DirTEXTAVARP        = "TEXTAVARP" // Iceland
	DirRTVSLO           = "RTVSLO"    // Slovenia
	DirHRT              = "HRT"       // Croatia
	DirCT               = "CT-TEXT"   // Czechia/Teletext CT

	// RAI Televideo (Italy): National and regional services
	DirRAI                       = "RAI"
	DirRAI_ABRUZZO               = "RAI-ABRUZZO"
	DirRAI_ALTO_ADIGE            = "RAI-ALTO-ADIGE"
	DirRAI_BASILICATA            = "RAI-BASILICATA"
	DirRAI_CALABRIA              = "RAI-CALABRIA"
	DirRAI_CAMPANIA              = "RAI-CAMPANIA"
	DirRAI_EMILIA_ROMAGNA        = "RAI-EMILIA-ROMAGNA"
	DirRAI_FRIULI_VENEZIA_GIULIA = "RAI-FRIULI-VG"
	DirRAI_LAZIO                 = "RAI-LAZIO"
	DirRAI_LIGURIA               = "RAI-LIGURIA"
	DirRAI_LOMBARDIA             = "RAI-LOMBARDIA"
	DirRAI_MARCHE                = "RAI-MARCHE"
	DirRAI_MOLISE                = "RAI-MOLISE"
	DirRAI_PIEMONTE              = "RAI-PIEMONTE"
	DirRAI_PUGLIA                = "RAI-PUGLIA"
	DirRAI_SARDEGNA              = "RAI-SARDEGNA"
	DirRAI_SICILIA               = "RAI-SICILIA"
	DirRAI_TOSCANA               = "RAI-TOSCANA"
	DirRAI_TRENTINO              = "RAI-TRENTINO"
	DirRAI_UMBRIA                = "RAI-UMBRIA"
	DirRAI_VALLE_D_AOSTA         = "RAI-VALLE-D-AOSTA"
	DirRAI_VENETO                = "RAI-VENETO"
)

const StationDownloads = "DOWNLOADS"

// Each service has its own handler
var handlers = map[string]http.HandlerFunc{
	DirNOS:              makeHandler(DirNOS, nosttGetTeletexPage),
	DirARD:              makeHandler(DirARD, ardtextGetTeletexPage),
	DirZDF:              makeHandler(DirZDF, func(p string) bool { return zdftextGetTeletexPage(p, "zdf", DirZDF) }),
	DirZDFinfo:          makeHandler(DirZDFinfo, func(p string) bool { return zdftextGetTeletexPage(p, "zdfinfo", DirZDFinfo) }),
	DirZDFneo:           makeHandler(DirZDFneo, func(p string) bool { return zdftextGetTeletexPage(p, "zdfneo", DirZDFneo) }),
	Dir3sat:             makeHandler(Dir3sat, func(p string) bool { return zdftextGetTeletexPage(p, "3sat", Dir3sat) }),
	DirWDR:              makeHandler(DirWDR, wdrtextGetTeletexPage),
	DirNDR:              makeHandler(DirNDR, ndrtextGetTeletexPage),
	DirHR:               makeHandler(DirHR, hrtextGetTeletexPage),
	DirSWRBW:            makeHandler(DirSWRBW, func(p string) bool { return swrGetTeletexPage(p, "bw", DirSWRBW) }),
	DirSWRRP:            makeHandler(DirSWRRP, func(p string) bool { return swrGetTeletexPage(p, "rp", DirSWRRP) }),
	DirORF1:             makeHandler(DirORF1, func(p string) bool { return orfGetTeletexPage(p, "orf1", DirORF1) }),
	DirORF2:             makeHandler(DirORF2, func(p string) bool { return orfGetTeletexPage(p, "orf2", DirORF2) }),
	DirORF3:             makeHandler(DirORF3, func(p string) bool { return orfGetTeletexPage(p, "orfiii", DirORF3) }),
	DirORFSport:         makeHandler(DirORFSport, func(p string) bool { return orfGetTeletexPage(p, "sportplus", DirORFSport) }),
	DirCEEFAX:           makeHandler(DirCEEFAX, ceefaxGetTeletexPage),
	DirTEEFAX:           makeHandler(DirTEEFAX, teefaxGetTeletexPage),
	DirCHUNKYTEXT:       makeHandler(DirCHUNKYTEXT, chunkytextGetTeletexPage),
	DirWEBFAX1:          makeHandler(DirWEBFAX1, func(p string) bool { return webfaxGetTeletexPage(p, "Webfax", DirWEBFAX1) }),
	DirWEBFAX2:          makeHandler(DirWEBFAX2, func(p string) bool { return webfaxGetTeletexPage(p, "Webfax2", DirWEBFAX2) }),
	DirSPARK:            makeHandler(DirSPARK, sparkGetTeletexPage),
	DirTEKSTI:           makeHandler(DirTEKSTI, tekstiGetTeletexPage),
	DirHBNTEKSTI:        makeHandler(DirHBNTEKSTI, hbntekstiGetTeletexPage),
	DirSVT:              makeHandler(DirSVT, svttextGetTeletexPage),
	DirDR:               makeHandler(DirDR, drteksttvGetTeletexPage),
	DirSRF1:             makeHandler(DirSRF1, func(p string) bool { return srgGetTeletexPage(p, "SRF1", DirSRF1) }),
	DirSRF2:             makeHandler(DirSRF2, func(p string) bool { return srgGetTeletexPage(p, "SRFzwei", DirSRF2) }),
	DirSRFInfo:          makeHandler(DirSRFInfo, func(p string) bool { return srgGetTeletexPage(p, "SRFInfo", DirSRFInfo) }),
	DirRTS1:             makeHandler(DirRTS1, func(p string) bool { return srgGetTeletexPage(p, "RTSUn", DirRTS1) }),
	DirRTS2:             makeHandler(DirRTS2, func(p string) bool { return srgGetTeletexPage(p, "RTSDeux", DirRTS2) }),
	DirRSILA1:           makeHandler(DirRSILA1, func(p string) bool { return srgGetTeletexPage(p, "RSILA1", DirRSILA1) }),
	DirRSILA2:           makeHandler(DirRSILA2, func(p string) bool { return srgGetTeletexPage(p, "RSILA2", DirRSILA2) }),
	DirNOSNEWS:          makeHandler(DirNOSNEWS, nosnewsGetTeletexPage),
	DirFORUM64:          makeHandler(DirFORUM64, forum64GetTeletexPage),
	DirMTVATXT:          makeHandler(DirMTVATXT, mtvatxtGetTeletexPage),
	DirBMN1:             makeHandler(DirBMN1, bmn1GetTeletexPage),
	DirCRYPTEXT:         makeHandler(DirCRYPTEXT, cryptextGetTeletexPage),
	DirNEMETEXT:         makeHandler(DirNEMETEXT, nemetextGetTeletexPage),
	DirTELETEXT64:       makeHandler(DirTELETEXT64, teletext64GetTeletexPage),
	DirTELETEKSTARCHIEF: makeHandler(DirTELETEKSTARCHIEF, teletekstarchiefGetTeletexPage),
	DirTLGZ_TVP1:        makeHandler(DirTLGZ_TVP1, func(p string) bool { return tlgzGetTeletexPage(p, DirTLGZ_TVP1) }),
	DirTLGZ_TVP2:        makeHandler(DirTLGZ_TVP2, func(p string) bool { return tlgzGetTeletexPage(p, DirTLGZ_TVP2) }),
	DirTLGZ_TVP3:        makeHandler(DirTLGZ_TVP3, func(p string) bool { return tlgzGetTeletexPage(p, DirTLGZ_TVP3) }),
	DirTLGZ_Kultura:     makeHandler(DirTLGZ_Kultura, func(p string) bool { return tlgzGetTeletexPage(p, DirTLGZ_Kultura) }),
	DirTLGZ_Historia:    makeHandler(DirTLGZ_Historia, func(p string) bool { return tlgzGetTeletexPage(p, DirTLGZ_Historia) }),
	DirTLGZ_Sport:       makeHandler(DirTLGZ_Sport, func(p string) bool { return tlgzGetTeletexPage(p, DirTLGZ_Sport) }),
	DirTLGZ_Polonia:     makeHandler(DirTLGZ_Polonia, func(p string) bool { return tlgzGetTeletexPage(p, DirTLGZ_Polonia) }),
	DirTLGZ_Polsat:      makeHandler(DirTLGZ_Polsat, func(p string) bool { return tlgzGetTeletexPage(p, DirTLGZ_Polsat) }),
	DirAntena3:          makeHandler(DirAntena3, func(p string) bool { return atrGetTeletexPage(p, DirAntena3) }),
	DirLaSexta:          makeHandler(DirLaSexta, func(p string) bool { return atrGetTeletexPage(p, DirLaSexta) }),
	DirRTP:              makeHandler(DirRTP, func(p string) bool { return rtpGetTeletexPage(p, DirRTP) }),
	DirTEXTAVARP:        makeHandler(DirTEXTAVARP, textavarpGetTeletexPage),
	DirRTVSLO:           makeHandler(DirRTVSLO, rtvsloGetTeletexPage),
	DirHRT:              makeHandler(DirHRT, hrtGetTeletexPage),
	DirCT:               makeHandler(DirCT, ctGetTeletexPage),
}

// --- RAI Televideo: two versions (both WIP, not yet available) ---
//
// The build tag decides if, and which version serves the RAI stations:
//
//	go build .               no RAI stations (rai_stub.go; RAI source files are not in the public repo yet)
//	go build -tags raifp .   raifp.go - uses the built-in image decoder in imagetxt.go (WIP)
//	go build -tags rai .     rai.go   - Giancarlo version. Note: build the converter also after making changes to it (also WIP)
//
// set by rai.go, which is only compiled in with -tags rai
var raiCnvGetTeletexPage func(pageNr string, dirStation string) bool

// returns the fetch function of a RAI station: rai.go's version when it is compiled in (otherwise raifp.go)
func raiFetch(dirStation string) fetchFunc {
	return func(pageNr string) bool {
		if raiCnvGetTeletexPage != nil {
			return raiCnvGetTeletexPage(pageNr, dirStation)
		}
		return raifpGetTeletexPage(pageNr, dirStation)
	}
}

func init() {
	for dirStation := range raifpInstances {
		handlers[dirStation] = makeHandler(dirStation, raiFetch(dirStation))
	}
}

// Teletext control codes (range 0x00..0x1F); Alpha is a regular character; a mosaic is a graphics character
// Note: not every value is used yet in this program; I just added all to be complete here
const (
	TCC_ALPHA_BLACK        = 0x00
	TCC_ALPHA_RED          = 0x01
	TCC_ALPHA_GREEN        = 0x02
	TCC_ALPHA_YELLOW       = 0x03
	TCC_ALPHA_BLUE         = 0x04
	TCC_ALPHA_MAGENTA      = 0x05
	TCC_ALPHA_CYAN         = 0x06
	TCC_ALPHA_WHITE        = 0x07
	TCC_FLASH              = 0x08
	TCC_STEADY             = 0x09
	TCC_ENDBOX             = 0x0A
	TCC_STARTBOX           = 0x0B
	TCC_NORMAL_HEIGHT      = 0x0C
	TCC_DOUBLE_HEIGHT      = 0x0D
	TCC_DOUBLE_WIDTH       = 0x0E
	TCC_DOUBLE_SIZE        = 0x0F
	TCC_MOSAIC_BLACK       = 0x10
	TCC_MOSAIC_RED         = 0x11
	TCC_MOSAIC_GREEN       = 0x12
	TCC_MOSAIC_YELLOW      = 0x13
	TCC_MOSAIC_BLUE        = 0x14
	TCC_MOSAIC_MAGENTA     = 0x15
	TCC_MOSAIC_CYAN        = 0x16
	TCC_MOSAIC_WHITE       = 0x17
	TCC_CONCEAL            = 0x18
	TCC_CONTINUOUS_MOSAICS = 0x19
	TCC_SEPERATED_MOSAICS  = 0x1A
	TCC_ESC_GO_SWITCH      = 0x1B
	TCC_BLACK_BACKGROUND   = 0x1C
	TCC_NEW_BACKGROUND     = 0x1D
	TCC_HOLD_MOSAICS       = 0x1E
	TCC_RELEASE_MOSAICS    = 0x1F
	// Note: these two colour codes don't exist in Teletext level 1.5; I 'misuse' them so Teletext 64 Ultimate can set the colour orange
	TCC_ALPHA_ORANGE  = TCC_DOUBLE_WIDTH
	TCC_MOSAIC_ORANGE = TCC_DOUBLE_SIZE
)

// moved these vars to a struct; I found out that using global vars is very tricky because a
// HTTP request is executed concurrently and global var assignments might lead to variable shadowing
// The nav info gets passed around now the ensure they hold their values
type NavignationInfo struct {
	prevPage         int
	nextPage         int
	prevSubpage      int
	nextSubpage      int
	numberOfSubpages int
	cycleTime        int
}

type FastextLinks struct {
	ftl1 string
	ftl2 string
	ftl3 string
	ftl4 string
}

// Data to store in the log file (CSV format)
type LogEntry struct {
	Date      string `json:"date"`
	Time      string `json:"time"`
	IPAddress string `json:"ip"`
	Station   string `json:"station"`
	Page      string `json:"page"`
	Type      string `json:"type"` // C64, TTI, U or DL
}

// Global channel for background logger
var logChan = make(chan LogEntry, 100) // Buffer 100 entries to handle peaks

// startCSVLogger runs in background and processes the log queue
func startCSVLogger() {
	dataDir := "./data"
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		fmt.Printf("CSV Logger Error: map %s could not be created: %v\n", dataDir, err)
		return
	}

	csvPath := filepath.Join(dataDir, "pp-history.csv")

	file, err := os.OpenFile(csvPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("CSV Logger Error: could not open %s: %v\n", csvPath, err)
		return
	}
	defer file.Close()

	// The same log as JSON Lines: one JSON object per line, easier to read for other programs (field names instead of
	// column positions). The extension .jsonl tells that it is not one JSON document but one per line.
	jsonPath := filepath.Join(dataDir, "pp-history.jsonl")
	jsonFile, err := os.OpenFile(jsonPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("JSON Logger Error: could not open %s: %v\n", jsonPath, err)
	} else {
		defer jsonFile.Close()
	}

	// Listen to incoming log data from the channel
	for entry := range logChan {
		if jsonFile != nil {
			if line, err := json.Marshal(entry); err == nil {
				if _, err := jsonFile.Write(append(line, '\n')); err != nil {
					fmt.Printf("JSON Logger write error: %v\n", err)
				}
			}
		}
		logLine := fmt.Sprintf("%s,%s,%s,%s,%s,%s\n",
			entry.Date,
			entry.Time,
			entry.IPAddress,
			entry.Station,
			entry.Page,
			entry.Type,
		)
		if _, err := file.WriteString(logLine); err != nil {
			fmt.Printf("CSV Logger write error: %v\n", err)
		}
	}
}

var (
	downloadLogMu   sync.Mutex
	downloadLogSeen = map[string]time.Time{}
)

// Time gap between chunk requests from the same client+file still considered the same download. Each new chunk slides
// the window forward, so a download that takes longer than this only logs once as long as no single gap between its chunks exceeds it.
const downloadLogCooldown = 30 * time.Second

func logDownloadOnce(clientIP, filename string) {
	key := clientIP + "|" + filename
	now := time.Now()

	downloadLogMu.Lock()
	last, seen := downloadLogSeen[key]
	downloadLogSeen[key] = now // slide the window forward on every chunk, seen or not
	downloadLogMu.Unlock()

	if seen && now.Sub(last) < downloadLogCooldown {
		return
	}

	fmt.Printf("%v Download: %-30s | Client IP: %s\n", now.Format("2006-01-02 15:04:05"), filename, clientIP)

	select {
	case logChan <- LogEntry{
		Date:      now.Format("2006-01-02"),
		Time:      now.Format("15:04:05"),
		IPAddress: clientIP,
		Station:   StationDownloads,
		Page:      filename,
		Type:      "DL",
	}:
	default:
		fmt.Println("CSV Logger warning: log queue is full, entry skipped.")
	}
}

func cleanupDownloadLog() {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for range ticker.C {
		cutoff := time.Now().Add(-downloadLogCooldown * 2)
		downloadLogMu.Lock()
		for k, t := range downloadLogSeen {
			if t.Before(cutoff) {
				delete(downloadLogSeen, k)
			}
		}
		downloadLogMu.Unlock()
	}
}

// extracts the real IP from the request
func getClientIP(r *http.Request) string {
	// Check for X-Forwarded-For proxy header first
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ips := strings.Split(xff, ",")
		return strings.TrimSpace(ips[0]) // First IP is always the original client
	}

	// Fallback to X-Real-IP
	if realIP := r.Header.Get("X-Real-IP"); realIP != "" {
		return realIP
	}

	// Ultimate fallback to RemoteAddr (and strip the port)
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr // return unparsed if splitting fails
	}
	return ip
}

func ipLoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/downloads/") {
			next.ServeHTTP(w, r)
			return
		}
		now := time.Now()
		clientIP := getClientIP(r)
		// Log the IP along with the request method and path
		//		fmt.Printf("%v [CONN] Client IP: %-15s | Request: %s %s", now.Format("2006-01-02 15:04:05"), clientIP, r.Method, r.URL.Path)
		fmt.Printf("%v Client IP: %-15s\n", now.Format("2006-01-02 15:04:05"), clientIP)
		// Pass the request along to the actual handler
		next.ServeHTTP(w, r)
	})
}

func main() {
	var err error

	// Command line parameter flags: name, default value, description
	portPtr := flag.Int("p", 8080, "Listening port number (0-65535)")
	keyPtr := flag.String("k", "", `Yle Teksti-TV API key string. Mandatory if you want to use the Finnish teletext service. 

For the Finnish Yle Teksti-TV service to work you have to use your personal API-key. 
If you do not have one, you can request one here: https://developer.yle.fi/en/index.html`)

	bbsPtr := flag.Int("bbs", 0, "Port number of the teletext BBS for terminal programs (0 = off)")

	flag.Parse()
	port := *portPtr
	tekstiAPIkey = *keyPtr

	if port < 0 || port > 65535 {
		fmt.Println("Error: Invalid port number (should be in range 0-65535)")
		os.Exit(1)
	}

	if tekstiAPIkey == "" {
		fmt.Printf(">> No Yle Teksti-TV API key provided. Select Teksti-TV in Teletext64U for more information.\n")
	} else {
		if !strings.Contains(tekstiAPIkey, "app_id") || !strings.Contains(tekstiAPIkey, "app_key") {
			fmt.Println("The Teksti-TV API key should contain an app_id and an app_key.")
			fmt.Printf("\r\nStart PetsciiProxy like the example below. Use quotes around the whole API key!\r\n")
			fmt.Printf("petsciiproxy-mac-silicon -k \"app_id=123a456b789c0&app_key=0abc1def2\"\r\n")
			os.Exit(1)
		}
	}

	mux := http.NewServeMux()

	// Create folders if needed and assign handler functions for each station
	for name, handler := range handlers {
		err = os.MkdirAll(name, 0755)
		if err != nil {
			fmt.Printf("Could not create folder %s: %v\n", name, err)
		}
		mux.HandleFunc(fmt.Sprintf("/%s/{id}", name), handler)
		mux.HandleFunc(fmt.Sprintf("/%s/{id}/T", name), handler)        // TTI output
		mux.HandleFunc(fmt.Sprintf("/%s/{id}/U", name), handler)        // Translates page to English
		mux.HandleFunc(fmt.Sprintf("/%s/{id}/U/{lang}", name), handler) // Translates page to another language, e.g. nl-NL
	}

	// Create UD folder (=User Data) for user config storage and register handler
	// WiC64 firmware v2.1.0 uppercases the URL path, so we register both cases
	err = os.MkdirAll(DirUD, 0755)
	if err != nil {
		fmt.Printf("Could not create folder %s: %v\n", DirUD, err)
	}
	mux.HandleFunc("/UD/", udHandler)
	mux.HandleFunc("/ud/", udHandler)

	// for remote loading teletext64-mlf.prg
	downloadsFS := http.StripPrefix("/downloads/", http.FileServer(http.Dir("downloads")))
	mux.Handle("/downloads/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filename := strings.TrimPrefix(r.URL.Path, "/downloads/")
		if filename != "" {
			logDownloadOnce(getClientIP(r), filename)
		}
		downloadsFS.ServeHTTP(w, r)
	}))

	// for remote loading teletext64 Pnnn.tti files
	teletext64FS := http.StripPrefix("/teletext64/", http.FileServer(http.Dir("teletext64")))
	mux.Handle("/teletext64/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filename := strings.TrimPrefix(r.URL.Path, "/teletext64/")
		if filename != "" {
			logDownloadOnce(getClientIP(r), filename)
		}
		teletext64FS.ServeHTTP(w, r)
	}))

	// for remote loading fonts - served from the binary's embedded copy (see
	// embeddedFontsFS above), not a "fonts" folder on this server's disk
	fontsSubFS, err := fs.Sub(embeddedFontsFS, "fonts")
	if err != nil {
		panic(err) // only possible if the embed directive itself is broken - a build-time bug, not a runtime one
	}
	fontsFS := http.StripPrefix("/fonts/", http.FileServer(http.FS(fontsSubFS)))
	mux.Handle("/fonts/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filename := strings.TrimPrefix(r.URL.Path, "/fonts/")
		if filename != "" {
			logDownloadOnce(getClientIP(r), filename)
		}
		fontsFS.ServeHTTP(w, r)
	}))

	// for remote loading drivers (currently only a mouse driver) - also embedded, see above
	driversSubFS, err := fs.Sub(embeddedDriversFS, "drivers")
	if err != nil {
		panic(err)
	}
	driversFS := http.StripPrefix("/drivers/", http.FileServer(http.FS(driversSubFS)))
	mux.Handle("/drivers/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filename := strings.TrimPrefix(r.URL.Path, "/drivers/")
		if filename != "" {
			logDownloadOnce(getClientIP(r), filename)
		}
		driversFS.ServeHTTP(w, r)
	}))

	// for other self-hosted PetsciiProxy instances to fetch this station's hand-authored .tti source when they don't have a local
	// copy - see teletext64GetTeletexPage's fallback in tti.go. Served straight from local disk.
	teletext64TTIFS := http.StripPrefix("/teletext64-tti/", http.FileServer(http.Dir(DirTELETEXT64TTI)))
	mux.Handle("/teletext64-tti/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filename := strings.TrimPrefix(r.URL.Path, "/teletext64-tti/")
		if filename != "" {
			logDownloadOnce(getClientIP(r), filename)
		}
		teletext64TTIFS.ServeHTTP(w, r)
	}))

	go startCSVLogger()
	go cleanupDownloadLog()

	syncChunkytextRepo()
	go func() {
		ticker := time.NewTicker(chunkytextSyncInterval)
		defer ticker.Stop()
		for range ticker.C {
			syncChunkytextRepo()
		}
	}()

	syncNemetextRepo()
	go func() {
		ticker := time.NewTicker(nemetextSyncInterval)
		defer ticker.Stop()
		for range ticker.C {
			syncNemetextRepo()
		}
	}()

	fmt.Printf("Teletext PetsciiProxy server v%v, serving on port %d\n", pp_version, port)
	if *bbsPtr > 0 && *bbsPtr <= 65535 {
		go startBBS(*bbsPtr)
	}

	address := fmt.Sprintf(":%d", port)
	err = http.ListenAndServe(address, ipLoggingMiddleware(mux))
	if err != nil {
		fmt.Println("Server error:", err)
	}
}

func getPageName(r *http.Request, dirStation string) string {
	id := r.PathValue("id")
	pageName := strings.TrimPrefix(id, "/")

	now := time.Now()
	dateStr := now.Format("2006-01-02")
	timeStr := now.Format("15:04:05")
	clientIP := getClientIP(r)

	reqType := "C64"
	if strings.HasSuffix(r.URL.Path, "/T") {
		reqType = "TTI"
		fmt.Print("TTI ")
	} else {
		if strings.HasSuffix(r.URL.Path, "/U") || strings.Contains(r.URL.Path, "/U/") {
			reqType = "U"
		}
		fmt.Print("C64 ")
	}
	logPageRequest(dirStation, pageName)

	// fire log data in the channel asynchronously
	select {
	case logChan <- LogEntry{
		Date:      dateStr,
		Time:      timeStr,
		IPAddress: clientIP,
		Station:   dirStation,
		Page:      pageName,
		Type:      reqType,
	}:
	default:
		// If buffer 100 overflow (DDOS?), prevent server from blocking
		fmt.Println("CSV Logger warning: log queue is full, entry skipped.")
	}
	return pageName
}

func writeResponse(w http.ResponseWriter, dirStation string, pageName string) {
	path := filepath.Join(dirStation, pageName)
	if _, err := os.Stat(path); err == nil {
		content, err := os.ReadFile(path)
		if err != nil {
			sendErrorMsg(w, 500, "Internal error reading file")
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=ISO-8859-1")
		w.WriteHeader(200)
		w.Write(content)
	} else {
		sendErrorMsg(w, 404, "Teletext page "+pageName+" not found.")
	}
}

// Fetches (and caches to disk) one teletext page for a station, and reports whether the station's backend was reachable.
type fetchFunc func(pageNr string) bool

// If a page is older than 1 minute it will be fetched from internet, otherwise from disk cache
const freshTTL = 60 * time.Second

// Stations reported offline will be checked every 5 minutes to see if they are online again
const stationRecheckInterval = 5 * time.Minute

// This lists stations whose fetch function reads from local storage (a git mirror, a saved archive, ...) instead of making
// a live network call. Currently only Chunkeytext. note: syncChunkytextRepo checks if there is a newer repo.
var localOnlyStations = map[string]bool{
	DirCHUNKYTEXT: true,
	DirNEMETEXT:   true,
	DirNOSNEWS:    true,
	DirFORUM64:    true,
}

type stationHealth struct {
	offline   bool
	lastCheck time.Time
}

var (
	healthMu sync.Mutex
	health   = map[string]*stationHealth{}
)

func modTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime() // aka file age
}

// unused parameters path and dirStation; leave the for future rai.go
var bypassFreshnessCheck = func(path string) bool { return false }
var bypassOfflineBackoff = func(dirStation string) bool { return false }

// reports whether the cached file was written within the last freshTTL
func isFresh(path string) bool {
	if bypassFreshnessCheck(path) {
		return false
	}
	t := modTime(path)
	return !t.IsZero() && time.Since(t) < freshTTL
}

// reports if it's OK to try a live fetch for the station right now. A station that has never failed (or isn't currently marked
// offline) always returns true. Once marked offline, it's only retried after stationRecheckInterval has passed since the last attempt.
func shouldAttemptFetch(dirStation string) bool {
	if bypassOfflineBackoff(dirStation) {
		return true
	}
	healthMu.Lock()
	defer healthMu.Unlock()
	h, ok := health[dirStation]
	if !ok || !h.offline {
		return true
	}
	return time.Since(h.lastCheck) >= stationRecheckInterval
}

// updates a station's health state after a fetch attempt
func recordFetchResult(dirStation string, reachable bool) {
	healthMu.Lock()
	defer healthMu.Unlock()
	h, ok := health[dirStation]
	if !ok {
		h = &stationHealth{}
		health[dirStation] = h
	}
	h.offline = !reachable
	h.lastCheck = time.Now()
}

// builds HTTP handler for one station: parse the requested page name, then either serve a still-fresh cached copy, skip the fetch
// because the station is in its offline cooldown, or run the station's fetch function and record whether it actually reached the backend.
func makeHandler(dirStation string, fetch fetchFunc) http.HandlerFunc {
	stationFetch[dirStation] = fetch // also used by the teletext BBS
	return func(w http.ResponseWriter, r *http.Request) {
		pageName, ok := normalizePageName(getPageName(r, dirStation))
		if !ok {
			sendErrorMsg(w, 404, "Teletext page not found.")
			return
		}
		isTTI := strings.HasSuffix(r.URL.Path, "/T") // /<station>/<page>/T: the page and its subpages as a TTI file
		if isTTI && !ttiAllow(w, r) {                // per client IP limit, checked before anything is fetched (ttiout.go)
			return
		}
		if isTTI {
			defer ttiFetchCacheScope()() // subpages share downloads while this request runs (ttiout.go)
		}
		ensurePage(dirStation, fetch, pageName)
		if isTTI {
			writeTTIResponse(w, r, dirStation, fetch, pageName)
			return
		}
		if lang, isU := translateRequest(r); isU {
			if name, ok := translatePage(dirStation, pageName, lang); ok {
				writeResponse(w, dirStation, name)
				return
			}
		}
		writeResponse(w, dirStation, pageName)
	}
}

// A language for /U/<lang>: a language code (ISO 639-1), optionally with a country code ISO 3166-1, e.g. en, en-GB, nl-NL
var translateLangRe = regexp.MustCompile(`^[A-Za-z]{2}(-[A-Za-z]{2})?$`)

// The languages a client chooses by number (/U/<number>, the number is stored in the client's config). The numbers are
// fixed: a new language is added at the end. 0 is the default (/U without a language).
var translateLanguages = []string{
	"en-GB", // 0 English (UK)
	"en-US", // 1 English (US)
	"hr-HR", // 2 Croatian
	"da-DK", // 3 Danish
	"nl-NL", // 4 Dutch
	"fi-FI", // 5 Finnish
	"fr-FR", // 6 French
	"de-DE", // 7 German
	"hu-HU", // 8 Hungarian
	"is-IS", // 9 Icelandic
	"it-IT", // 10 Italian
	"nb-NO", // 11 Norwegian
	"pl-PL", // 12 Polish
	"pt-PT", // 13 Portuguese
	"sl-SI", // 14 Slovenian
	"es-ES", // 15 Spanish
	"sv-SE", // 16 Swedish
}

func translateRequest(r *http.Request) (string, bool) {
	if strings.HasSuffix(r.URL.Path, "/U") {
		return translateLanguages[0], true
	}
	lang := r.PathValue("lang")
	if n, err := strconv.Atoi(lang); err == nil { // a number from the client's config
		if n < 0 || n >= len(translateLanguages) {
			n = 0
		}
		return translateLanguages[n], true
	}
	if lang == "" || !translateLangRe.MatchString(lang) {
		return "", false
	}
	if len(lang) == 5 {
		return strings.ToLower(lang[:2]) + "-" + strings.ToUpper(lang[3:]), true
	}
	return strings.ToLower(lang), true
}

// a page number (3 characters: 1-8 and two hex digits, e.g. 100, 10B, 14a) with an optional subpage (1-4 digits)
var pageNameRe = regexp.MustCompile(`^([1-8][0-9A-Fa-f]{2})(-[0-9]{1,4})?$`)

// checks a requested page name before anything uses it, so the fetch functions (which split it at the '-') always get "page-subpage".
// A page without a subpage gets "-0" (the first subpage): "273" -> "273-0". Anything else ("abc", "27-", "273-x", "21550-0") is refused,
// so it never reaches a fetch function or the cache folder.
func normalizePageName(pageName string) (string, bool) {
	m := pageNameRe.FindStringSubmatch(pageName)
	if m == nil {
		return "", false
	}
	if m[2] == "" {
		return m[1] + "-0", true
	}
	return pageName, true
}

// fetches a page when the cached copy isn't fresh (and the station isn't marked offline)
func ensurePage(dirStation string, fetch fetchFunc, pageName string) {
	path := filepath.Join(dirStation, pageName)
	if localOnlyStations[dirStation] {
		fetch(pageName)
		logFetchingPage(path)
		return
	}
	if !isFresh(path) && shouldAttemptFetch(dirStation) {
		reachable := fetch(pageName)
		recordFetchResult(dirStation, reachable)
	} else {
		logFetchingPage(path)
	}
}
