/*****************************************************************
Teletext 64 Ultimate
Copyright (C) 2026 Frank Putman
SPDX-License-Identifier: GPL-3.0-or-later
******************************************************************/

#ifndef STATION_PICKER_H
#define STATION_PICKER_H

void station_picker_clear(bool draw_window); // true=draw; false=clear
void station_picker(void);
void picker_window(unsigned char x, unsigned char y, unsigned char w, unsigned char h);

#endif
