/*****************************************************************
Teletext 64 Ultimate
WiC64 edition

- D64 image version
- Stand alone version, also hosted on the WiC64 Portal
 
Copyright (C) 2026 Frank Putman
SPDX-License-Identifier: GPL-3.0-or-later
******************************************************************/
#include <stdlib.h>
#include <conio.h>
#include <string.h>
#include <c64.h>
#include <ctype.h>
#include <peekpoke.h>
#include "wiclib/wic64.h"
#include "txtlib.h"
#include "station_picker.h"

//#define WUD_TEST        // WUD=WiC64 User Data; skip portal login/load; go straight to config screen for UI testing

#define WIC64VERSION "WiC64 edition"
#define MOUSESUPPORT

#define WIC64_RESP_MAX 2048
static char response_buf[WIC64_RESP_MAX];

#ifndef DISK_CONFIG
static void wic64_enter_portal(void);
#endif

#include "teletext_common.c"

#ifndef DISK_CONFIG
// WiC64 firmware uppercases the URL path; petsciiproxy normalises to lowercase
// User Config: stored using the MAC-address, like WiC's mechanism for the WiC64 Portal
// http://petsciiproxy.nl/ud/<mac>/<cmd>
//
// load: GET /ud/<mac>/l8 -> \x00\x08<8 bytes> or \x01 (not found)
// save: GET /ud/<mac>/s/<16hexchars> -> \x00 ok, \x01 error
//
// Config layout: 8 bytes, little-endian: [0..1] refreshtime; [2..3] cycletime; [4] station; [5..6] startpage;
// [7] translang (2.13; the server gives 0 for a config saved by an older version)
#define WUD_DATA_BYTES   8
#define WUD_HEX_LEN      16   // WUD_DATA_BYTES * 2
#define WUD_DATA_OFFSET  (41 + PETSCIIPROXY_EXTRA)

#define WUD_URL_L_SIZE (45 + PETSCIIPROXY_EXTRA)
#define WUD_URL_S_SIZE (62 + PETSCIIPROXY_EXTRA)
#define WUD_AREA   (19 + 13 + WUD_URL_L_SIZE + WUD_URL_S_SIZE)
#define WUD_MAC    (response_buf + WIC64_RESP_MAX - WUD_AREA)
#define WUD_MAC_ID (response_buf + WIC64_RESP_MAX - WUD_AREA + 19)
#define WUD_URL_L  (response_buf + WIC64_RESP_MAX - WUD_AREA + 19 + 13)
#define WUD_URL_S  (response_buf + WIC64_RESP_MAX - WUD_AREA + 19 + 13 + WUD_URL_L_SIZE)

// Everything from here till the next pragma pop runs ONLY at startup. To save memory, all this code is put at
// SCREEN_RAM/BITMAP VIC bank 2. It will be overwritten over when init_bitmap_mode() starts using the address range.
#pragma code-name (push, "OVLCODE")
#pragma rodata-name (push, "OVLRODATA")

#include "settings_screen.c"

#ifndef WUD_TEST
// fetch user preferences from server
static unsigned char wud_load(void) {
	unsigned char status;
	unsigned char *d;
	int dc;

	dc = wic64_http_get(WUD_URL_L, response_buf, WIC64_RESP_MAX);
	
	if (wic64_status != WIC64_SUCCESS || dc < 1) return 0xFF;
	
	status = response_buf[0];
	if (status == 0x00 && dc >= (2 + WUD_DATA_BYTES) && response_buf[1] == WUD_DATA_BYTES) {
		d = (unsigned char *)response_buf + 2;
		
		config.refreshtime = (unsigned int)d[0] | ((unsigned int)d[1] << 8);
		config.cycletime = (unsigned int)d[2] | ((unsigned int)d[3] << 8);
		
		config.station = d[4];
		if (config.station >= STATION_COUNT) config.station = 0;
		
		config.startpage = (unsigned int)d[5] | ((unsigned int)d[6] << 8);
		if (config.startpage < 100 || config.startpage > 899) config.startpage = 101;

		config.translang = d[7];
	}
	return status;
}

static bool wud_save(void) {
	unsigned char buf[WUD_DATA_BYTES];
	unsigned char s_st, s_rb;
	
	buf[0] = config.refreshtime & 0xFF;
	buf[1] = config.refreshtime >> 8;
	buf[2] = config.cycletime & 0xFF;
	buf[3] = config.cycletime >> 8;
	buf[4] = config.station;
	buf[5] = config.startpage & 0xFF;
	buf[6] = config.startpage >> 8;
	buf[7] = config.translang;
	bytes_to_hex(buf, WUD_DATA_BYTES, WUD_URL_S + WUD_DATA_OFFSET);
	wic64_http_get(WUD_URL_S, response_buf, WIC64_RESP_MAX);
	s_st = wic64_status;
	s_rb = response_buf[0];
	return (s_st == WIC64_SUCCESS) && (s_rb == 0x00);
}
#endif

#pragma rodata-name (pop)
#pragma code-name (pop)
#endif

static void build_url(char *url, const char *pageStr, int subPageNumber) {
	char numstr[6];
	
#ifdef DISK_CONFIG
	strcpy(url, "http://");
	strcat(url, host);
	if (config.port != 80) {
		strcat(url, ":");
		strcat(url, utoa(config.port, numstr, 10));
	}
	strcat(url, "/");
#else
	strcpy(url, "http://" PETSCIIPROXY "/");
#endif
	strcat(url, stations[station_index].url_name);
	strcat(url, "/");
	strcat(url, pageStr);
	strcat(url, "-");
	strcat(url, itoa(subPageNumber, numstr, 10));
#ifdef TRANSLATE
	if (translate_on) {
		strcat(url, "/U/");	// + the language number (see translang.h)
		strcat(url, utoa(config.translang, numstr, 10));
	}
#endif
}

static void build_font_url(char *url, FontFileKind kind, bool thin) {
#ifdef DISK_CONFIG
	char numstr[6];
	strcpy(url, "http://");
	strcat(url, host);
	if (config.port != 80) {
		strcat(url, ":");
		strcat(url, utoa(config.port, numstr, 10));
	}
	strcat(url, "/fonts/");
#else
	strcpy(url, "http://" PETSCIIPROXY "/fonts/");
#endif
	strcat(url, font_filename(kind, thin));
}

bool fetch_font_file(FontFileKind kind, bool thin, unsigned char *dest, unsigned int len) {
	char url[72];
	int dc;

	build_font_url(url, kind, thin);
	petscii_to_ascii(url);
	dc = wic64_http_get(url, response_buf, WIC64_RESP_MAX);
	if (dc < (int)len) return false;
	memcpy(dest, response_buf, len);
	return true;
}

#ifdef MOUSESUPPORT
static void build_mouse_driver_url(char *url) {
#ifdef DISK_CONFIG
	char numstr[6];
	strcpy(url, "http://");
	strcat(url, host);
	if (config.port != 80) {
		strcat(url, ":");
		strcat(url, utoa(config.port, numstr, 10));
	}
	strcat(url, "/drivers/c64-1351.mou");
#else
	strcpy(url, "http://" PETSCIIPROXY "/drivers/c64-1351.mou");
#endif
}

unsigned char *fetch_mouse_driver(unsigned int *out_len) {
	char url[64];
	int dc;

	build_mouse_driver_url(url);
	petscii_to_ascii(url);
	dc = wic64_http_get(url, response_buf, WIC64_RESP_MAX);
	if (wic64_status != WIC64_SUCCESS || dc <= 0) { *out_len = 0; return 0; }
	*out_len = dc;
	return (unsigned char *)response_buf;
}
#endif

#ifndef DISK_CONFIG
static void wic64_enter_portal(void) {
	char url[] = "http://x.wic64.net/menue.prg";
	
	petscii_to_ascii(url);
	wic64_load_and_run(url);
}
#endif

#ifndef DISK_CONFIG
#pragma code-name (push, "OVLCODE")
#pragma rodata-name (push, "OVLRODATA")
#endif
// Step "WiC64 found": five attempts, half a second apart; stops with an error if there is no WiC64
void wic64_present(void) {
	unsigned char attempt;
	unsigned long t;

	step_begin();
	cputs("Looking for WiC64");
	for (attempt = 0; attempt < 5; attempt++) {
		if (wic64_detect()) {
			step_retext();
			step_value("WiC64");
			cputs(" found");
			step_ok();
			return;
		}
		cputc('.');
		t = get_jiffies();
		while ((get_jiffies() - t) < 30); // wait 0.5 sec.
	}
	step_retext();
	cputs("No ");
	step_value("WiC64");
	cputs(" found");
	step_fail("Is the WiC64 plugged in?");
}
#ifndef DISK_CONFIG
#pragma rodata-name (pop)
#pragma code-name (pop)
#endif

// A page request. In U mode the server translates the page first (it can take several seconds): the WiC64 gets 12 s
// instead of its default 5 s to wait for the answer, for this request only.
static unsigned int page_http_get(const char *url) {
#ifdef TRANSLATE
	if (translate_on) wic64_set_remote_timeout(12);
#endif
	return wic64_http_get(url, response_buf, WIC64_RESP_MAX);
}

static void get_teletext_page_impl(const char *pageStr, int subPageNumber) {
	char LPageNum[5];
	char url[80];
	int datacount = 0, i = 0;
	signed char result;
	bool had_loading_screen;

	LPageNum[0] = 'P';
	strcpy(LPageNum + 1, pageStr);
	build_url(url, pageStr, subPageNumber);
	petscii_to_ascii(url);
	init_page_processor(LPageNum);

	had_loading_screen = loading_screen_active;
	loading_screen_active = false;

	// Stopwatch: record start time here so we measure the full round-trip
	// (HTTP fetch + decode + render). Only active when the user enables it with F4
	if (stopwatch_enabled) stopwatch_jiffies = get_jiffies();

	// busy indicator: the same dot animation as the UCI edition after the page number while the WiC64 waits for
	// the server (see wic64_blink_tick in wic64.s; IRQs are off during a transfer). The dots are drawn black on
	// black: the driver makes them visible by changing their colour. The page drawn afterwards overwrites them.
	if (!had_loading_screen) {
		unsigned char dots_col = PAGENUMBER_X + strlen(LPageNum);

		txt_draw_string("..", dots_col, 0, SCREEN_COLOR_BLACK, SCREEN_COLOR_BLACK);
		wic64_blink(&SCREEN_RAM[row_screen_offset[0] + dots_col]);
	}

	datacount = page_http_get(url);

	{
		unsigned long fetch_start = get_jiffies();
		unsigned char retry = 0;
		unsigned char timeouts = 0;

		// The jiffy clock stands still while IRQs are off (during each transfer), so a timeout of the driver
		// (up to ~8 s, ~15 s in U mode) hardly counts for PAGE_FETCH_TIMEOUT_JIFFIES: driver timeouts get at most 3 retries.
		while ((get_jiffies() - fetch_start) < PAGE_FETCH_TIMEOUT_JIFFIES &&
		       ((wic64_status == WIC64_DRV_TIMEOUT && ++timeouts <= 3) ||
		        wic64_status == WIC64_CONNECTION_ERROR ||
		        wic64_status == WIC64_NETWORK_ERROR)) {
			{
				unsigned long t = get_jiffies();
				
				while ((get_jiffies() - t) < 30) ;
			}
			++retry;
			datacount = page_http_get(url);
		}
	}
	wic64_blink(0);

	if (wic64_status != WIC64_SUCCESS || datacount == 0) {
		if (had_loading_screen) clear_bitmap_screen();
		txt_draw_string(LPageNum, PAGENUMBER_X, 0, SCREEN_COLOR_RED, SCREEN_COLOR_BLACK);
		if (!had_loading_screen) txt_draw_string("  ", PAGENUMBER_X + strlen(LPageNum), 0, SCREEN_COLOR_WHITE, SCREEN_COLOR_BLACK);
		return;
	}

	// drain keyboard buffer before rendering
	while (kbhit()) cgetc();

	// Assembly fast path: process the whole buffer in one call
	result = process_page_bytes((const unsigned char *)response_buf, datacount);
	if (result == -1) return;
	finalize_page();
	// display elapsed time for WiC64 network transfer + decode + render on screen
	if (stopwatch_enabled) time_elapsed();
}

void get_teletext_page(int pageNumber, int subPageNumber) {
	char numstr[4];
	
	itoa(pageNumber, numstr, 10);
	get_teletext_page_impl(numstr, subPageNumber);
}

void get_teletext_page_str(const char *pageStr, int subPageNumber) {
	get_teletext_page_impl(pageStr, subPageNumber);
}

#ifndef DISK_CONFIG
#pragma code-name (push, "OVLCODE")
#pragma rodata-name (push, "OVLRODATA")
#endif
static void wic64_startup_config(void) {
#ifdef DISK_CONFIG
	{
		unsigned char dev = PEEK(186);
		cbm_device = (dev >= 8 && dev <= 11) ? dev : 8;
	}
	config_load();		// step "Config loaded from disk"

	// step "Connected to <server>": a small request to the server of the config (one byte back)
	{
		char url[64];
		char numstr[6];

		step_begin();
		cputs("Connecting to ");
		print_server();
		strcpy(url, "http://");
		strcat(url, host);
		if (config.port != 80) {
			strcat(url, ":");
			strcat(url, utoa(config.port, numstr, 10));
		}
		strcat(url, "/ud/000000000000/r");
		petscii_to_ascii(url);
		if (wic64_http_get(url, response_buf, WIC64_RESP_MAX) != 1 || wic64_status != WIC64_SUCCESS) {
			step_retext();
			cputs("No answer from ");
			print_server();
			step_fail("Server unreachable: run config");
		}
		step_retext();
		cputs("Connected to ");
		print_server();
		step_ok();
	}
	startup_start_page();
#else
#if !defined(WUD_TEST)
	unsigned char wud_status;
#endif

#ifdef WUD_TEST
	// skip login/load and go straight to the config screen
	settings_screen();
#else
	// step "Connected to petsciiproxy.nl": the MAC-address of the WiC64 is the id of the user's config
	step_begin();
	cputs("Connecting to ");
	step_value(PETSCIIPROXY);
	if (!wic64_get_mac(WUD_MAC)) {
		step_retext();
		cputs("Could not read the MAC-address");
		step_fail("Update the WiC64 firmware");
	}

	// Convert MAC-address to lowercase
	{
		char *p = WUD_MAC;
		while (*p) {
			if (*p >= 'A' && *p <= 'F') {
				*p += 32;
			}
			p++;
		}
	}

	// Build no-colon MAC-address which is the id for load/save config
	{
		char *src = WUD_MAC, *dst = WUD_MAC_ID;
		while (*src) {
			if (*src != ':') {
				*dst++ = *src;
			}
			src++;
		}
		*dst = '\0';
	}

	{
		char suf[20];
		strcpy(WUD_URL_L, "http://" PETSCIIPROXY "/ud/");
		petscii_to_ascii(WUD_URL_L);
		strcat(WUD_URL_L, WUD_MAC_ID);
		strcpy(suf, "/l8"); petscii_to_ascii(suf); strcat(WUD_URL_L, suf);

		strcpy(WUD_URL_S, "http://" PETSCIIPROXY "/ud/");
		petscii_to_ascii(WUD_URL_S);
		strcat(WUD_URL_S, WUD_MAC_ID);
		strcpy(suf, "/s/0000000000000000"); petscii_to_ascii(suf); strcat(WUD_URL_S, suf);
	}

	wud_status = wud_load();
	step_retext();
	if (wud_status == 0xFF) {
		cputs("No answer from ");
		step_value(PETSCIIPROXY);
		step_fail("Server unreachable, try later");
	}
	cputs("Connected to ");
	step_value(PETSCIIPROXY);
	step_ok();

	// step "Config loaded from server", or the settings screen for a first-time user
	step_begin();
	if (wud_status == 0x00) {
		cputs("Config loaded from server");
		step_ok();
		startup_start_page();
		if (startup_f2_countdown()) {
			settings_screen();
			startup_settings_done(wud_save());
		}
	} else {
		cputs("No config on server yet");
		step_warn();
		delay_jiffies(60);

		// set defaults
		config.refreshtime = 60;
		config.cycletime = 15;
		config.station = STATION_NOSTT; // Why NOS-TT? Because I'm Dutch!
		config.startpage = 101;

		settings_screen();
		startup_settings_done(wud_save());
	}
#endif // WUD_TEST
	strcpy(host, "PETSCIIPROXY.NL");
	config.port = PETSCIIPROXY_PORT;
	refresh_interval_jiffies = (unsigned long)config.refreshtime * JIFFIES_PER_SECOND;
#endif // DISK_CONFIG
}
#ifndef DISK_CONFIG
#pragma rodata-name (pop)
#pragma code-name (pop)
#endif

void main(void) {
	int currentSubpageNumber = 0, currentPageNumber;

#ifdef MOUSESUPPORT
	// mod_load() needs a C heap; the start address is computed, see heap_start.s
	{
		unsigned heap_start = get_heap_start();
		_heapadd((void *)heap_start, HEAP_TOP - heap_start);
	}
#endif

	// IRQs stay on during WiC64 transfers while the start-up screen is shown
	wic64_keep_irq = 1;

	welcome_screen();
	startup_cpu_step(false);
	wic64_present();
	wic64_startup_config();

	station_index = config.station;
	currentPageNumber = config.startpage;

	startup_load_fonts_and_mouse();	// one row: "Loading...<name>", ending with "done"

#ifndef WIC64_IRQ_TEST
	wic64_keep_irq = 0;	// page loading: IRQs off during transfers, as before
#endif
	startup_screen_end();
	init_bitmap_mode();
	init_row_tables();
	init_font_ptr();
	apply_g2_font_ptr();

#ifdef MOUSESUPPORT
	mouse_cursor_start();
#endif

	get_teletext_page(currentPageNumber, currentSubpageNumber);
	teletext_main_loop(currentPageNumber);
}
