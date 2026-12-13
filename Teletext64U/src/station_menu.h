/*****************************************************************
Teletext 64 Ultimate
 
Copyright (C) 2026 Frank Putman
SPDX-License-Identifier: GPL-3.0-or-later

I made a new station select menu: first a window with languages/regions and after that a window with the stations.
The old menu is still available in case I want to revert. MENU_BY_LANGUAGE selects which one is built:
 1 (default):	language window (MENU_GROUPS) -> station window with the stations of that group
 0: main window with 2 columns, language headers and folders (MENU_LEFT / MENU_RIGHT)
 set with -DMENU_BY_LANGUAGE=0 or 1 in the build-all.sh file or change the default below.

main window layout (MENU_BY_LANGUAGE 0), 2 columns
 - MENU_HEADER:		language group label
 - MENU_FOLDER:		shows the first part (till the 1st space) of the station name
									if the name is longer than 13 characters: till the 2nd space
									the number tells how many stations are in the submenu
 - MENU_STATION:		station name, directly selectable
 
Edit/add new station: always edit this file, txtlib.c and txtlib.h
******************************************************************/

#ifndef STATION_MENU_H
#define STATION_MENU_H

#ifndef MENU_BY_LANGUAGE
#define MENU_BY_LANGUAGE	1
#endif

#if MENU_BY_LANGUAGE
// Language -> station
// MENU_GROUPS: label in the language window, first and last station of the group.
// The stations of a group must be next to each other in the STATION_ list (txtlib.h) and in stations[] (txtlib.c).
// Add a station: put it inside its group in both lists; if it is the new last one, change "last" below.
// remove the // to add RAI (STATION_RAI .. STATION_RAI_VENETO) to the Italian group
#define MENU_WITH_RAI

#ifdef MENU_WITH_RAI
#define MENU_ITALIAN_LAST	STATION_RAI_VENETO
#else
#define MENU_ITALIAN_LAST	STATION_RSILA2
#endif

#define MENU_GROUPS(GROUP) \
	GROUP("Dutch",							STATION_BMN1,				STATION_TELETEKSTARCHIEF) \
	GROUP("German",							STATION_ARDTEXT,		STATION_FORUM64) \
	GROUP("English",						STATION_CEEFAX,			STATION_NEMETEXT) \
	GROUP("Nordic",							STATION_DRTEKSTTV,	STATION_TEXTAVARP) \
	GROUP("French",							STATION_RTS1,				STATION_RTS2) \
	GROUP("Spanish/Portuguese",	STATION_ANTENA3,		STATION_RTP) \
	GROUP("Eastern Europe",			STATION_MTVATEXT,		STATION_HRT) \
	GROUP("Italian",						STATION_RSILA1,			MENU_ITALIAN_LAST)

// Window positions (column 0-39, row 0-24) of the top left corner. Try other values here; the checks below stop the build
// if a window (including its shadow) would not fit on the screen.
#define MENU_LANG_X				3		// language window
#define MENU_LANG_Y				3
#define MENU_STN_X				8	// station window with 2 columns
#define MENU_STN1_X				9	// station window with 1 column
#define MENU_STN_Y				5		// station window, both
#define MENU_TWO_COL_MIN	16	// from this number of stations the station window gets 2 columns

#define MENU_LANG_ITEM_WIDTH	18	// longest label: "Spanish/Portuguese"
#define MENU_LANG_WIDTH				(MENU_LANG_ITEM_WIDTH + 1)	// +1 for the right border

// number of groups and the number of stations in a group
#define MENU_ONE_GROUP(label, first, last)	+ 1
#define MENU_GROUP_COUNT	(0 MENU_GROUPS(MENU_ONE_GROUP))
#define MENU_GROUP_SIZE(first, last)	((last) - (first) + 1)
#define MENU_STN_ROWS(n)	((n) >= MENU_TWO_COL_MIN ? ((n) + 1) / 2 : (n))

// Compile time checks (negative array size = build error). A window takes w+2 columns and h+2 rows incl. its shadow.
// - labels fit in the language window
#define MENU_LABEL_FITS(label, first, last)	&& (sizeof(label) - 1 <= MENU_LANG_ITEM_WIDTH)
typedef char menu_labels_fit[(1 MENU_GROUPS(MENU_LABEL_FITS)) ? 1 : -1];
// - every group has at least 1 station and its station window fits on the screen
#define MENU_GROUP_FITS(label, first, last)	&& ((last) >= (first)) && (MENU_STN_Y + MENU_STN_ROWS(MENU_GROUP_SIZE(first, last)) + 2 <= 24)
typedef char menu_station_windows_fit[(1 MENU_GROUPS(MENU_GROUP_FITS)) ? 1 : -1];
// - the windows fit horizontally (1 column window is 14 wide, 2 columns 28), the language window vertically
//   x >= 1 and y >= 1: the area of a closed station window is cleared including one extra column and row
typedef char menu_windows_fit[(MENU_LANG_X >= 1 && MENU_STN_X >= 1 && MENU_STN1_X >= 1 && MENU_LANG_Y >= 1 && MENU_STN_Y >= 1
	&& MENU_LANG_X + MENU_LANG_WIDTH + 1 <= 39 && MENU_STN_X + 28 + 1 <= 39 && MENU_STN1_X + 14 + 1 <= 39
	&& MENU_LANG_Y + MENU_GROUP_COUNT + 2 <= 24) ? 1 : -1];

#else	// MENU_BY_LANGUAGE 0

#define MENU_LEFT(ITEM) \
	ITEM(MENU_HEADER(1)) \
	ITEM(MENU_STATION(STATION_ARDTEXT, KEY_A)) \
	ITEM(MENU_FOLDER(STATION_ZDFTEXT, 3, KEY_Z)) \
	ITEM(MENU_STATION(STATION_WDRTEXT, KEY_W)) \
	ITEM(MENU_STATION(STATION_NDR, KEY_N)) \
	ITEM(MENU_STATION(STATION_HR, KEY_H)) \
	ITEM(MENU_FOLDER(STATION_SWR_BW, 2, KEY_S)) \
	ITEM(MENU_STATION(STATION_3SAT, KEY_0+3)) \
	ITEM(MENU_FOLDER(STATION_ORF1, 4, KEY_O)) \
	ITEM(MENU_FOLDER(STATION_SRF1, 3, KEY_S)) \
	ITEM(MENU_STATION(STATION_FORUM64, KEY_F)) \
	ITEM(MENU_HEADER(2)) \
	ITEM(MENU_STATION(STATION_CEEFAX, KEY_C)) \
	ITEM(MENU_STATION(STATION_TEEFAX, KEY_T)) \
	ITEM(MENU_STATION(STATION_CHUNKYTEXT, KEY_C)) \
	ITEM(MENU_STATION(STATION_SPARK, KEY_S)) \
	ITEM(MENU_FOLDER(STATION_WEBFAX1, 2, KEY_W)) \
	ITEM(MENU_STATION(STATION_CRYPTEXT, KEY_C)) \
	ITEM(MENU_STATION(STATION_NEMETEXT, KEY_N))

#define MENU_RIGHT(ITEM) \
	ITEM(MENU_HEADER(3)) \
	ITEM(MENU_STATION(STATION_DRTEKSTTV, KEY_D)) \
	ITEM(MENU_STATION(STATION_SVTTEXT, KEY_S)) \
	ITEM(MENU_STATION(STATION_YLETEKSTITV, KEY_Y)) \
	ITEM(MENU_STATION(STATION_HBNTEKSTITV, KEY_H)) \
	ITEM(MENU_STATION(STATION_TEXTAVARP, KEY_T)) \
	ITEM(MENU_HEADER(4)) \
	ITEM(MENU_STATION(STATION_BMN1, KEY_B)) \
	ITEM(MENU_STATION(STATION_MTVATEXT, KEY_M)) \
	ITEM(MENU_FOLDER(STATION_NOSTT, 3, KEY_N)) \
	ITEM(MENU_FOLDER(STATION_RTS1, 2, KEY_R)) \
	ITEM(MENU_FOLDER(STATION_RSILA1, 2, KEY_R)) \
	ITEM(MENU_FOLDER(STATION_TLGZ_TVP1, 7, KEY_T)) \
	ITEM(MENU_STATION(STATION_POLSAT, KEY_G)) \
	ITEM(MENU_STATION(STATION_ANTENA3, KEY_A)) \
	ITEM(MENU_STATION(STATION_LASEXTA, KEY_L)) \
	ITEM(MENU_STATION(STATION_RTP, KEY_R)) \
	ITEM(MENU_STATION(STATION_RTVSLO, KEY_R)) \
	ITEM(MENU_STATION(STATION_HRT, KEY_H))
// RAI is not in the public release yet
#define MENU_RAI(ITEM) \
	ITEM(MENU_STATION(STATION_RAI, KEY_R)) \
	ITEM(MENU_FOLDER(STATION_RAI_ALTO_ADIGE, 10, KEY_A)) \
	ITEM(MENU_FOLDER(STATION_RAI_MARCHE, 11, KEY_M))

#define MENU_HEADER(number)								(number), 0, 0
#define MENU_STATION(station, key)				(station), 1, (key)
#define MENU_FOLDER(station, count, key)	(station), (count), (key)

// counts follow from the table, every item adds 1. coount incl. headers
#define MENU_ONE_ITEM(item)	+ 1
#define MENU_COL1_COUNT		(0 MENU_LEFT(MENU_ONE_ITEM))
#define MENU_COL2_COUNT		(0 MENU_RIGHT(MENU_ONE_ITEM))
#define MENU_ENTRY_COUNT	(MENU_COL1_COUNT + MENU_COL2_COUNT)

// determine longest column and menu height
enum {
	MENU_ROWS = (MENU_COL1_COUNT > MENU_COL2_COUNT ? MENU_COL1_COUNT : MENU_COL2_COUNT),
	MENU_HEIGHT = MENU_ROWS + 1		// window height: number of rows between borders + 1
};

// Compile time check: a folder window must fit inside the main window (menu_choose(),txtlib.c). A bigger folder would
// draw outside the screen and crash the program (negative array size if a folder is too big). Split it into two folders.
#define FITS_OF(station, count, key)	&& ((count) <= MENU_HEIGHT - 2)
#define AS_FITS(item)	FITS_OF(item)
typedef char menu_folders_fit_in_window[(1 MENU_LEFT(AS_FITS) MENU_RIGHT(AS_FITS)) ? 1 : -1];

#endif	// MENU_BY_LANGUAGE

#endif
