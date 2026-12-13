/*****************************************************************
Teletext 64 Ultimate

Copyright (C) 2026 Frank Putman
SPDX-License-Identifier: GPL-3.0-or-later
******************************************************************/

#include "station_picker.h"

#define TRANSLANG_COUNT				17
#define TRANSLANG_NAME_WIDTH	12

// target translation languages
static const char translang_names[] =
	"English (UK)\0"
	"English (US)\0"
	"Croatian\0"
	"Danish\0"
	"Dutch\0"
	"Finnish\0"
	"French\0"
	"German\0"
	"Hungarian\0"
	"Icelandic\0"
	"Italian\0"
	"Norwegian\0"
	"Polish\0"
	"Portuguese\0"
	"Slovenian\0"
	"Spanish\0"
	"Swedish";

static const char *translang_name(unsigned char n) {
	const char *p = translang_names;

	while (n--) p += strlen(p) + 1;
	return p;
}

static void translang_select(unsigned char x, unsigned char y) {
	unsigned char i;
	char c;

	if (config.translang >= TRANSLANG_COUNT) config.translang = 0;
	picker_window(x-1, y-1, TRANSLANG_NAME_WIDTH+1, TRANSLANG_COUNT+1);
	while (1) {
		for (i=0; i<TRANSLANG_COUNT; ++i) {
			gotoxy(x, y+i);
			if (i == config.translang) {
				textcolor(SCREEN_COLOR_GREEN);
				revers(1);
			} else {
				textcolor(SCREEN_COLOR_GRAY_3);
				revers(0);
			}
			cputs(translang_name(i));
			cclear(TRANSLANG_NAME_WIDTH - strlen(translang_name(i)));
		}
		revers(0);
		c = cgetc();
		if (c == KEY_RETURN) break;
		if (c == KEY_CRSR_UP && config.translang > 0) --config.translang;
		if (c == KEY_CRSR_DOWN && config.translang < TRANSLANG_COUNT-1) ++config.translang;
	}
	for (i=0; i<TRANSLANG_COUNT+2; ++i) {
		gotoxy(x-1, y-1+i);
		cclear(TRANSLANG_NAME_WIDTH+2);
	}
}
