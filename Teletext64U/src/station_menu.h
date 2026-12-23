/*****************************************************************
Teletext 64 Ultimate
 
Copyright (C) 2026 Frank Putman
SPDX-License-Identifier: GPL-3.0-or-later

Edit/add new station: always edit this file, txtlib.c and txtlib.h
******************************************************************/

#ifndef STATION_MENU_H
#define STATION_MENU_H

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
	GROUP("Eastern Europe",			STATION_MTVATEXT,		STATION_CTTEXT) \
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

#endif
