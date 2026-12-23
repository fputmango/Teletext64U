/*****************************************************************
Teletext 64 Ultimate
 
Copyright (C) 2026 Frank Putman
SPDX-License-Identifier: GPL-3.0-or-later
******************************************************************/
#include <string.h>
#include "txtlib.h"

Config config;
unsigned long refresh_interval_jiffies;

#if !defined(WIC64VERSION) || defined(DISK_CONFIG)
unsigned char cbm_device = 8; // the actual device number will be determinde at program start
#endif

// Edit/add new station: always edit this file, txtlib.h and station_menu.h
// 1st item:	id used in the GET <url>
// 2nd item:	menu name, padded with spaces to 13 characters
// 3rd item:	language, see https://www.etsi.org/deliver/etsi_i_ets/300700_300799/300706/01_60/ets_300706e01p.pdf page 115
//						the national option sub-sets are stored in these files: teletext-languages-bold.bin/teletext-languages-thin.bin
//						note: in real Teletext each page can have a language code; this is not implemented in this program to save memory
const Station stations[] = {
	// The stations are ordered by language group, see MENU_GROUPS in station_menu.h
	// Group: Dutch
	{"NOS-TT",    	  		"NOS Teletekst", TXT_LANG_GERMAN},					// Dutch (German fallback)
	{"NOSNEWS",  	   			"NOS Nieuws   ", TXT_LANG_GERMAN},
	{"TELETEKSTARCHIEF",	"NOS Archief  ", TXT_LANG_GERMAN},
	{"BMN1", 							"Bollentekst  ", TXT_LANG_GERMAN},
	// Group: German
	{"ARD-TEXT",					"ARD Text     ", TXT_LANG_GERMAN},
	{"ZDF-TEXT",					"ZDF Text     ", TXT_LANG_GERMAN},
	{"ZDFINFO",						"ZDF Info     ", TXT_LANG_GERMAN},
	{"ZDFNEO",						"ZDF Neo      ", TXT_LANG_GERMAN},
	{"WDR-TEXT",					"WDR Text     ", TXT_LANG_GERMAN},
	{"NDR",								"NDR Text     ", TXT_LANG_GERMAN},
	{"HR-TEXT",						"HR-text      ", TXT_LANG_GERMAN},
	{"SWR-BW",						"SWR Baden-Wb ", TXT_LANG_GERMAN},
	{"SWR-RP",						"SWR Rhein-Pf ", TXT_LANG_GERMAN},
	{"3SAT",							"3SAT         ", TXT_LANG_GERMAN},
	{"ORF1",							"ORF 1        ", TXT_LANG_GERMAN},
	{"ORF2",							"ORF 2        ", TXT_LANG_GERMAN},
	{"ORF3",							"ORF III      ", TXT_LANG_GERMAN},
	{"ORFSPORT",					"ORF Sport+   ", TXT_LANG_GERMAN},
	{"SRF1",							"SRF 1        ", TXT_LANG_GERMAN},
	{"SRF2",							"SRF zwei     ", TXT_LANG_GERMAN},
	{"SRFINFO",						"SRF Info     ", TXT_LANG_GERMAN},
	{"FORUM64",						"Forum64      ", TXT_LANG_GERMAN},
	// Group: English
	{"CEEFAX",						"Ceefax       ", TXT_LANG_ENGLISH},
	{"TEEFAX",   	 				"Teefax       ", TXT_LANG_ENGLISH},
	{"CHUNKYTEXT",	 			"Chunkytext   ", TXT_LANG_ENGLISH},
	{"SPARK",    	  			"SPARK        ", TXT_LANG_ENGLISH},
	{"WEBFAX1",     			"Webfax 1     ", TXT_LANG_ENGLISH},
	{"WEBFAX2",   	  		"Webfax 2     ", TXT_LANG_ENGLISH},
	{"CRYPTEXT",   	  		"CRYPTEXT     ", TXT_LANG_ENGLISH},
	{"NEMETEXT",   	  		"Nemetext     ", TXT_LANG_ENGLISH},
	// Group: Nordic
	{"DR-TEKST-TV",				"DR Tekst-TV  ", TXT_LANG_SWEDISH_FINNISH},	// Danish (Swedish/Finnish fallback)
	{"SVT-TEXT",  	 			"SVT Text     ", TXT_LANG_SWEDISH_FINNISH},
	{"TEKSTI-TV",   			"YLE Teksti-TV", TXT_LANG_SWEDISH_FINNISH},
	{"HBN-TEKSTI-TV",			"HBN Teksti-TV", TXT_LANG_SWEDISH_FINNISH},
	{"TEXTAVARP",					"Textavarp    ", TXT_LANG_ENGLISH, TXT_G2_ICELANDIC}, // there is no Icelandic national subset, so we use English and we get: # $ @ [ ]
	// Group: French
	{"RTS1", 	   					"RTS 1        ", TXT_LANG_FRENCH},
	{"RTS2", 	    				"RTS 2        ", TXT_LANG_FRENCH},
	// Group: Spanish/Portuguese
	{"ANTENA3", 					"Antena 3     ", TXT_LANG_SPANISH, TXT_G2_SPANISH},
	{"LASEXTA", 					"laSexta      ", TXT_LANG_SPANISH, TXT_G2_SPANISH},
	{"RTP", 							"RTP Teletexto", TXT_LANG_SPANISH, TXT_G2_PORTUGUESE},	// Portuguese: shares national option subset with Spanish
	// Group: Eastern Europe
	{"MTVA-TXT",   		    "MTVA Teletext", TXT_LANG_SWEDISH_FINNISH},	// Hungarian (Swedish/Finnish fallback)
	{"TLGZ-TG1", 					"Telegaz TVP 1", TXT_LANG_POLISH},
	{"TLGZ-TG2", 					"Telegaz TVP 2", TXT_LANG_POLISH},
	{"TLGZ-OTV", 					"Telegaz TVP 3", TXT_LANG_POLISH},
	{"TLGZ-KUL", 					"Telegaz Kult.", TXT_LANG_POLISH},
	{"TLGZ-HIS", 					"Telegaz Hist.", TXT_LANG_POLISH},
	{"TLGZ-SPO", 					"Telegaz Sport", TXT_LANG_POLISH},
	{"TLGZ-SAT", 					"Telegaz Polon", TXT_LANG_POLISH},
	{"TLGZ-POLSAT", 			"Gazeta Polsat", TXT_LANG_POLISH},
	{"RTVSLO", 						"RTV SLO      ", TXT_LANG_SLOVENIAN},
	{"HRT", 							"HRT Teletekst", TXT_LANG_SLOVENIAN},	// Also Croatian
	{"CT-TEXT",						"Teletext CT  ", TXT_LANG_SLOVENIAN},	// Also Czech
	// Group: Italian (RAI last, so it can be left out of the menu)
	{"RSILA1", 	   					"RSI LA 1     ", TXT_LANG_ITALIAN},
	{"RSILA2", 	   		  		"RSI LA 2     ", TXT_LANG_ITALIAN},
	{"RAI", 								"RAI Televideo", TXT_LANG_ITALIAN},
	{"RAI-ABRUZZO",					"-Abruzzo     ", TXT_LANG_ITALIAN},
	{"RAI-ALTO-ADIGE",			"-Alto Adige  ", TXT_LANG_ITALIAN},
	{"RAI-BASILICATA",			"-Basilicata  ", TXT_LANG_ITALIAN},
	{"RAI-CALABRIA",				"-Calabria    ", TXT_LANG_ITALIAN},
	{"RAI-CAMPANIA",				"-Campania    ", TXT_LANG_ITALIAN},
	{"RAI-EMILIA-ROMAGNA",	"-Emilia Romag", TXT_LANG_ITALIAN},
	{"RAI-FRIULI-VG",				"-Friuli V.G. ", TXT_LANG_ITALIAN},
	{"RAI-LAZIO",						"-Lazio       ", TXT_LANG_ITALIAN},
	{"RAI-LIGURIA",					"-Liguria     ", TXT_LANG_ITALIAN},
	{"RAI-LOMBARDIA",				"-Lombardia   ", TXT_LANG_ITALIAN},
	{"RAI-MARCHE",					"-Marche      ", TXT_LANG_ITALIAN},
	{"RAI-MOLISE",					"-Molise      ", TXT_LANG_ITALIAN},
	{"RAI-PIEMONTE",				"-Piemonte    ", TXT_LANG_ITALIAN},
	{"RAI-PUGLIA",					"-Puglia      ", TXT_LANG_ITALIAN},
	{"RAI-SARDEGNA",				"-Sardegna    ", TXT_LANG_ITALIAN},
	{"RAI-SICILIA",					"-Sicilia     ", TXT_LANG_ITALIAN},
	{"RAI-TOSCANA",					"-Toscana     ", TXT_LANG_ITALIAN},
	{"RAI-TRENTINO",				"-Trentino    ", TXT_LANG_ITALIAN},
	{"RAI-UMBRIA",					"-Umbria      ", TXT_LANG_ITALIAN},
	{"RAI-VALLE-D-AOSTA",		"-Valle DAosta", TXT_LANG_ITALIAN},
	{"RAI-VENETO",					"-Veneto      ", TXT_LANG_ITALIAN},
	{"TELETEXT64",   				"Teletext 64  ", TXT_LANG_ENGLISH},// Hidden in the menu. This is (F8) User's Guide as Teletext service
};

// Compile time check: gets negative if the number of stations[] items not equal to the STATION_ list in txtlib.h
typedef char stations_table_matches_station_list[(sizeof(stations) / sizeof(stations[0]) == STATION_ENUM_END) ? 1 : -1];

// Station menu: data and logic are shared by the bitmap menu in teletext_common.c and the character mode picker in station_picker.c
unsigned char open_folder;		// see txtlib.h

// The group arrays are made from the MENU_GROUPS table (station_menu.h)
#define GROUP_LABEL_OF(label, first, last)	label,
#define GROUP_FIRST_OF(label, first, last)	(first),
#define GROUP_SIZE_OF(label, first, last)		MENU_GROUP_SIZE(first, last),
static const char *const menu_group_label[MENU_GROUP_COUNT] = { MENU_GROUPS(GROUP_LABEL_OF) };
static const unsigned char menu_group_first[MENU_GROUP_COUNT] = { MENU_GROUPS(GROUP_FIRST_OF) };
static const unsigned char menu_group_size[MENU_GROUP_COUNT] = { MENU_GROUPS(GROUP_SIZE_OF) };

unsigned char menu_win_items, menu_col1, menu_win_x, menu_win_y, menu_win_w;
unsigned char menu_prev_x, menu_prev_y, menu_prev_w, menu_prev_h;

// Sets the window data for the language window (NO_FOLDER) or the station window of a group
static void menu_open_window(unsigned char group) {
	open_folder = group;
	if (group == NO_FOLDER) {
		menu_win_items = menu_col1 = MENU_GROUP_COUNT;
		menu_win_x = MENU_LANG_X;
		menu_win_y = MENU_LANG_Y;
		menu_win_w = MENU_LANG_WIDTH;
	} else {
		menu_win_items = menu_col1 = menu_group_size[group];
		menu_win_x = MENU_STN1_X;
		menu_win_w = SUBMENU_WIDTH;
		if (menu_win_items >= MENU_TWO_COL_MIN) {
			menu_col1 = (menu_win_items + 1) >> 1;
			menu_win_x = MENU_STN_X;
			menu_win_w = MENU_WIDTH;
		}
		menu_win_y = MENU_STN_Y;
	}
}

// The group label (not padded) or the station name (padded)
static const char *menu_plain_name(unsigned char i) {
	if (open_folder == NO_FOLDER) return menu_group_label[i];
	return stations[menu_group_first[open_folder] + i].menu_name;
}

const char *menu_item_name(unsigned char i, char *buf) {
	const char *name = menu_plain_name(i);

	if (open_folder != NO_FOLDER) return name;		// station names are already padded
	// group label: padded with spaces, so the selection bar has the width of the window
	memset(buf, ' ', MENU_LANG_ITEM_WIDTH);
	memcpy(buf, name, strlen(name));
	buf[MENU_LANG_ITEM_WIDTH] = 0;
	return buf;
}

unsigned char menu_navigate(unsigned char selected, unsigned char key) {
	unsigned char last_item = menu_win_items-1, previous = selected, step;

	switch (key) {
		case KEY_CRSR_LEFT:
		case KEY_CRSR_RIGHT:
			// 2 columns: same row in the other column; the right column can be 1 shorter, then take its last item
			if (menu_col1 <= last_item) {
				selected = (selected < menu_col1) ? selected + menu_col1 : selected - menu_col1;
				if (selected > last_item) selected = last_item;
			}
			break;
		case KEY_CRSR_UP:
			selected = (selected == 0) ? last_item : selected-1;
			break;
		case KEY_CRSR_DOWN:
			selected = (selected == last_item) ? 0 : selected+1;
			break;
		default:
			// Letter or digit: jump to the next item that starts with it (& 0x7F: upper and lower case are the same)
			for (step = 1; step <= last_item; ++step) {
				if (++selected > last_item) selected = 0;
				if (((*menu_plain_name(selected) ^ key) & 0x7F) == 0) return selected;
			}
			selected = previous;
			break;
	}
	return selected;
}

unsigned char menu_choose(unsigned char current_station, unsigned char (*run)(unsigned char selected)) {
	unsigned char group, item;

	// Start at the group of the current station (the 1st group if it is in none)
	for (group = MENU_GROUP_COUNT-1; group != 0; --group) {
		if ((unsigned char)(current_station - menu_group_first[group]) < menu_group_size[group]) break;
	}
	menu_prev_w = 0;
	while (1) {
		menu_open_window(NO_FOLDER);
		group = run(group);
		if (group == MENU_CANCEL) return MENU_CANCEL;
		menu_open_window(group);
		item = current_station - menu_group_first[group];
		if (item >= menu_win_items) item = 0;
		item = run(item);
		if (item != MENU_CANCEL) return menu_group_first[group] + item;
		// RUN/STOP: back to the language window, which clears this station window first
		menu_prev_x = menu_win_x;
		menu_prev_y = menu_win_y;
		menu_prev_w = menu_win_w;
		menu_prev_h = MENU_WIN_HEIGHT;
	}
}


