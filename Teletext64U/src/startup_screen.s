; Copyright (C) 2026 Frank Putman
;
; SPDX-License-Identifier: GPL-3.0-or-later
;
; ===================================================================
; startup_screen.s - graphic start-up screen
; -------------------------------------------------------------------
; The whole start-up screen is ONE character mode screen in VIC bank 2, with one character set
; and one background colour, and without any raster interrupt. Nothing changes during a frame,
; so nothing can flicker or break up while the kernal loads from disk or IEC with interrupts
; off (config from disk, every Meatloaf request), the same on PAL, NTSC and at any CPU speed.
;
;   $A000  screen (kernal/conio print here: HIBASE = $A0)
;   $A800  character set: codes 0-90 and 100 from charset/startup.bin (the text; the thin blue
;          box: 30 and 31 the lines, 27-29 and 35-37 the sides and corners; the symbols of the
;          steps: 39, 64, 100 and 0), the other codes the logo (tools/kla2logo.go, startup_logo.inc)
;   $B000  copy of the logo map and colours
;
; $A000-$BFFF is free during start-up: init_bitmap_mode() puts the bitmap there.
;
;   rows 0-7   logo                 multicolour characters (colour RAM 8-15)
;   rows 8-19  the start-up steps   hires characters (colour RAM 0-7), black background
;   rows 20-24 thin blue box        multicolour characters, around three rows of white text
;              (rows 21-23, columns 1-38):
;
;                 BOX_TOP_LEFT     LINE_LOW ... LINE_LOW     BOX_TOP_RIGHT      row 20
;                 BOX_LEFT         version                   BOX_RIGHT          row 21
;                 BOX_LEFT         developer                 BOX_RIGHT          row 22
;                 BOX_LEFT         F8 hint / error message   BOX_RIGHT          row 23
;                 BOX_BOTTOM_LEFT  LINE_HIGH ... LINE_HIGH   BOX_BOTTOM_RIGHT   row 24
;
; Multicolour mode is on for the whole screen: a cell with colour RAM 0-7 is a normal hires
; character, a cell with colour 8-15 a multicolour character (%00 black = $D021, %01 $D022,
; %10 $D023, %11 colour RAM 0-7). The logo's blue background is $D022, so the screen itself
; stays black, and the box uses the same blue.
;
; The settings screen (F2) switches to plain mode: the C64's own lowercase character set (ROM,
; seen by the VIC at $9800 in bank 2) and multicolour off.
;
; If the program exits during start-up (exit(0) after an error, see step_fail() in
; teletext_common.c), the destructor copies the steps and the error message of the box to the
; normal screen at $0400 and restores the VIC, so they stay readable at the BASIC prompt.

; ===================================================================

        .export _startup_screen_init
        .export _startup_screen_show
        .export _startup_screen_plain
        .export _startup_turbo_present
        .export _startup_screen_end

        .importzp ptr1, ptr2

SS_SCREEN       = $A000
SS_CHARSET      = $A800
SS_MAP_COPY     = $B000
SS_TEXT_CODES   = 91            ; codes 0-90 of startup.bin are text
SS_BAR_CODE     = 100           ; and code 100 (the wait bar)
; the box, all from startup.bin
LINE_HIGH       = 30            ; line at the top of the cell (bottom line, row 24)
LINE_LOW        = 31            ; line at the bottom of the cell (top line, row 21)
BOX_TOP_LEFT    = 27
BOX_LEFT        = 28
BOX_BOTTOM_LEFT = 29
BOX_TOP_RIGHT   = 35
BOX_RIGHT       = 36
BOX_BOTTOM_RIGHT = 37
LINE_ROW_ABOVE  = 20            ; the top line
BOX_TEXT_ROW    = 21            ; the three text rows (= STARTUP_BOX_ROW in teletext_common.c)
BOX_TEXT_ROWS   = 3
LINE_ROW_BELOW  = BOX_TEXT_ROW + BOX_TEXT_ROWS   ; the bottom line (24)
MSG_ROW         = LINE_ROW_BELOW - 1             ; F8 hint / error message (= STARTUP_MSG_ROW)
.assert LINE_ROW_BELOW = 24, error, "the box must end at the last row"

; the symbols of the steps in startup.bin (= SYM_* in teletext_common.c)
SYM_OK          = 39
SYM_FAIL        = 64
SYM_BUSY        = 100
SYM_WARN        = 0

LOGO_MAP_SIZE   = LOGO_ROWS * 40
LOGO_COL_SIZE   = LOGO_ROWS * 20
SS_COL_COPY     = SS_MAP_COPY + LOGO_MAP_SIZE
.assert SS_COL_COPY + LOGO_COL_SIZE <= $C000, error, "start-up screen data beyond $BFFF"

D018_STARTUP    = $80 | (((SS_CHARSET - $8000) / $800) << 1)   ; screen $A000, charset $A800
D018_PLAIN      = $80 | ((($9800 - $8000) / $800) << 1)        ; screen $A000, ROM lowercase set

SCREEN_BG       = 0             ; $D021: black
STATUS_COLOUR   = 1             ; colour RAM of the text in the box: white
BOX_COLOUR      = 8             ; colour RAM of the box: multicolour (its pixels are %01 = $D022)

VIC_CTRL1       = $D011
VIC_RASTER      = $D012
VIC_CTRL2       = $D016
VIC_MEMPTR      = $D018
VIC_IRQ         = $D019
VIC_BORDER      = $D020
VIC_BG0         = $D021
VIC_BG1         = $D022
VIC_BG2         = $D023
CIA2_PRA        = $DD00
COLOUR_RAM      = $D800
HIBASE          = $0288
LINE_TABLE      = $D9           ; kernal: high byte of each screen line (+$80)
CURS_X          = $D3
CURS_Y          = $D6
KERNAL_CLRSCR   = $E544
KERNAL_PLOT     = $FFF0

; ===================================================================
; Data that is only needed at start-up: in the overlay. startup_screen_init() copies it to
; $A800-$B1DF first thing, because parts of the overlay area are used during start-up (UCI
; network buffer at $9C00, Meatloaf heap at $9C00-$9FFF, the fonts at $9000-$9DFF).
; ===================================================================
.segment "OVLRODATA"
        .include "startup_logo.inc"     ; constants (LOGO_*) and data
text_font:
        .incbin "../charset/startup.bin", 0, SS_TEXT_CODES * 8
bar_glyph:
        .incbin "../charset/startup.bin", SS_BAR_CODE * 8, 8

; ===================================================================
; Resident part (main memory): plain mode, end and the exit handler.
; ===================================================================
.segment "BSS"
ss_active:      .res 1          ; $FF while the start-up screen is in use
ss_save_dd00:   .res 1
ss_save_d016:   .res 1
ss_save_d018:   .res 1
ss_save_d020:   .res 1
ss_save_d021:   .res 1

.segment "CODE"

; -------------------------------------------------------------------
; void startup_screen_plain(void);
; Whole screen in plain text mode (settings screen): ROM character set, multicolour off.
; startup_screen_show() switches back.
; -------------------------------------------------------------------
_startup_screen_plain:
        lda     #D018_PLAIN
        sta     VIC_MEMPTR
        lda     ss_save_d016
        and     #$EF
        sta     VIC_CTRL2
        rts

; -------------------------------------------------------------------
; void startup_screen_end(void);
; Before init_bitmap_mode(): kernal screen back at $0400. The display is switched off
; ($D011 bit 4): init_bitmap_mode() first clears $A000-$BF3F, where the start-up screen and
; its character set still are, and switches it on again together with the bitmap.
; -------------------------------------------------------------------
_startup_screen_end:
        lda     ss_active
        beq     @done
        jsr     _startup_screen_plain
        lda     VIC_CTRL1
        and     #$6F                    ; display off (raster compare bit 8 = 0)
        sta     VIC_CTRL1
        lda     ss_save_d021
        sta     VIC_BG0
        lda     #$00
        sta     ss_active
        ; kernal screen at $0400 again: HIBASE and the screen line table
        lda     #$04
        sta     HIBASE
        sta     ptr1+1
        lda     #$00
        sta     ptr1
        tax
@line:  lda     ptr1+1
        ora     #$80
        sta     LINE_TABLE,x
        lda     ptr1
        clc
        adc     #40
        sta     ptr1
        bcc     :+
        inc     ptr1+1
:       inx
        cpx     #25
        bne     @line
@done:  rts

; -------------------------------------------------------------------
; Exit during start-up (destructor): the steps (rows 8-19) go to the normal screen at $0400 with
; their colours (colour RAM is shared), the error message of the box (row 23) goes to row 20 below
; them, the logo and the box disappear, the VIC is restored and the cursor is put back (step_fail()
; puts it in row 21), so BASIC's READY appears below the message. The symbols are replaced by
; characters of the C64's own character set: + x - !
; -------------------------------------------------------------------
        .destructor ss_exit, 20
ss_exit:
        lda     ss_active
        bne     :+
        rts
:       jsr     _startup_screen_end
        lda     #<SS_SCREEN
        sta     ptr1
        lda     #>SS_SCREEN
        sta     ptr1+1
        lda     #$00
        sta     ptr2
        lda     #$04
        sta     ptr2+1
        ldx     #$00                    ; row
@row:   ldy     #39
@col:   lda     #$20                    ; rows outside 8-20: space
        cpx     #8
        bcc     @put
        cpx     #LINE_ROW_ABOVE
        bcc     @step
        bne     @put
        lda     COLOUR_RAM + MSG_ROW*40,y       ; row 20: the message row of the box
        sta     COLOUR_RAM + LINE_ROW_ABOVE*40,y
        lda     SS_SCREEN + MSG_ROW*40,y
        jmp     @map
@step:  lda     (ptr1),y
@map:   jsr     ss_rom_char
@put:   sta     (ptr2),y
        dey
        bpl     @col
        lda     ptr1                    ; (both low bytes are equal)
        clc
        adc     #40
        sta     ptr1
        sta     ptr2
        bcc     :+
        inc     ptr1+1
        inc     ptr2+1
:       inx
        cpx     #25
        bne     @row
        lda     CIA2_PRA                ; VIC bank as it was
        and     #$FC
        sta     ptr1
        lda     ss_save_dd00
        and     #$03
        ora     ptr1
        sta     CIA2_PRA
        lda     ss_save_d018
        sta     VIC_MEMPTR
        lda     ss_save_d016
        sta     VIC_CTRL2
        lda     ss_save_d020
        sta     VIC_BORDER
        lda     VIC_CTRL1
        and     #$7F
        ora     #$10                    ; display on again
        sta     VIC_CTRL1
        ldx     CURS_Y
        ldy     CURS_X
        clc
        jmp     KERNAL_PLOT             ; cursor pointers into $0400

; A = a screen code of the start-up screen -> a code that reads well in the C64's own set (X, Y kept)
ss_rom_char:
        cmp     #SYM_OK
        bne     :+
        lda     #'+'
        rts
:       cmp     #SYM_FAIL
        bne     :+
        lda     #24                     ; x
        rts
:       cmp     #SYM_BUSY
        bne     :+
        lda     #'-'
        rts
:       cmp     #SYM_WARN
        bne     :+
        lda     #'!'
        rts
:       cmp     #BOX_LEFT
        beq     :+
        cmp     #BOX_RIGHT
        bne     :++
:       lda     #$20
:       rts

; ===================================================================
; Start-up only (overlay)
; ===================================================================
.segment "OVLCODE"

; -------------------------------------------------------------------
; unsigned char startup_turbo_present(void);
; 1 when the C64U/U64 turbo registers are there: a value written to $D031 reads back (on a
; C64 without them, and with Turbo Control "Manual" or "Off", $D031 reads $FF). In assembly
; because cc65's optimiser reuses the written value instead of reading $D031 again.
; -------------------------------------------------------------------
_startup_turbo_present:
        lda     $D031
        pha                             ; the value at the start, restored below
        ldx     #$05
        cmp     #$05
        bne     :+
        ldx     #$06                    ; probe: 5, or 6 if $D031 already holds 5
:       stx     $D031
        ldy     #0                      ; result: 0 = not there
        cpx     $D031                   ; a real read of $D031
        bne     :+
        iny                             ; 1 = there
:       pla
        sta     $D031
        tya
        ldx     #0
        rts

; copy X pages + A bytes from (ptr1) to (ptr2)
ss_copy:
        sta     ss_copy_rest+1
        ldy     #$00
        cpx     #$00
        beq     ss_copy_rest
@page:  lda     (ptr1),y
        sta     (ptr2),y
        iny
        bne     @page
        inc     ptr1+1
        inc     ptr2+1
        dex
        bne     @page
ss_copy_rest:
        cpy     #$00                    ; patched: number of remaining bytes
        beq     @done
        lda     (ptr1),y
        sta     (ptr2),y
        iny
        bne     ss_copy_rest
@done:  rts

; copy <bytes> from <src> to <dst>
.macro  COPY    src, dst, bytes
        lda     #<(src)
        sta     ptr1
        lda     #>(src)
        sta     ptr1+1
        lda     #<(dst)
        sta     ptr2
        lda     #>(dst)
        sta     ptr2+1
        ldx     #>(bytes)
        lda     #<(bytes)
        jsr     ss_copy
.endmacro

; the logo characters of one block (see kla2logo.go) to their codes
.macro  COPY_LOGO_BLOCK n
    .if .ident(.sprintf("LOGO_BLOCK%d_COUNT", n)) > 0
        COPY    .ident(.sprintf("logo_block%d", n)), SS_CHARSET + .ident(.sprintf("LOGO_BLOCK%d_CODE", n)) * 8, .ident(.sprintf("LOGO_BLOCK%d_COUNT", n)) * 8
    .endif
.endmacro

; -------------------------------------------------------------------
; void startup_screen_init(void);
; Once, at the very start: saves the VIC state, builds the character set at $A800 (from the
; overlay, before anything else is loaded there), selects VIC bank 2 and the kernal screen at
; $A000, and draws the screen.
; -------------------------------------------------------------------
_startup_screen_init:
        lda     CIA2_PRA
        sta     ss_save_dd00
        lda     VIC_CTRL2
        sta     ss_save_d016
        lda     VIC_MEMPTR
        sta     ss_save_d018
        lda     VIC_BORDER
        sta     ss_save_d020
        lda     VIC_BG0
        sta     ss_save_d021
        ; character set: the text codes from startup.bin, then the logo blocks
        COPY    text_font, SS_CHARSET, SS_TEXT_CODES * 8
        COPY    bar_glyph, SS_CHARSET + SS_BAR_CODE * 8, 8
        COPY_LOGO_BLOCK 0
        COPY_LOGO_BLOCK 1
        COPY_LOGO_BLOCK 2
        COPY_LOGO_BLOCK 3
        .assert LOGO_BLOCKS = 4, error, "kla2logo.go has a different number of blocks"
        ; logo map and colours (contiguous in startup_logo.inc), for every startup_screen_show()
        COPY    logo_map, SS_MAP_COPY, LOGO_MAP_SIZE + LOGO_COL_SIZE
        ; VIC bank 2, kernal screen at $A000
        lda     #$00
        sta     VIC_BORDER
        lda     CIA2_PRA
        and     #$FC
        ora     #$01
        sta     CIA2_PRA
        lda     #>SS_SCREEN
        sta     HIBASE
        lda     #$FF
        sta     ss_active
        ; fall through

; -------------------------------------------------------------------
; void startup_screen_show(void);
; Clears the screen, draws the logo and the box, and switches the VIC to the
; start-up screen. The cursor is at the top left; the C code prints the rest.
; -------------------------------------------------------------------
_startup_screen_show:
        jsr     _startup_screen_plain   ; (the ROM set while drawing)
        jsr     KERNAL_CLRSCR           ; spaces, colour RAM = text colour, kernal line table
        ; logo map
        COPY    SS_MAP_COPY, SS_SCREEN, LOGO_MAP_SIZE
        ; logo colours: two cells per byte
        lda     #<COLOUR_RAM
        sta     ptr2
        lda     #>COLOUR_RAM
        sta     ptr2+1
        ldx     #$00
@col:   lda     SS_COL_COPY,x
        ldy     #$00
        sta     (ptr2),y
        lsr
        lsr
        lsr
        lsr
        iny
        sta     (ptr2),y
        lda     ptr2
        clc
        adc     #2
        sta     ptr2
        bcc     :+
        inc     ptr2+1
:       inx
        cpx     #LOGO_COL_SIZE
        bne     @col
        ; the box: the lines over the whole width, the text rows white, then the sides and corners
        ldx     #39
:       lda     #LINE_LOW
        sta     SS_SCREEN + LINE_ROW_ABOVE*40,x
        lda     #LINE_HIGH
        sta     SS_SCREEN + LINE_ROW_BELOW*40,x
        lda     #BOX_COLOUR
        sta     COLOUR_RAM + LINE_ROW_ABOVE*40,x
        sta     COLOUR_RAM + LINE_ROW_BELOW*40,x
        lda     #STATUS_COLOUR
    .repeat BOX_TEXT_ROWS, I
        sta     COLOUR_RAM + (BOX_TEXT_ROW+I)*40,x
    .endrepeat
        dex
        bpl     :-
        lda     #BOX_TOP_LEFT
        sta     SS_SCREEN + LINE_ROW_ABOVE*40
        lda     #BOX_TOP_RIGHT
        sta     SS_SCREEN + LINE_ROW_ABOVE*40 + 39
        lda     #BOX_BOTTOM_LEFT
        sta     SS_SCREEN + LINE_ROW_BELOW*40
        lda     #BOX_BOTTOM_RIGHT
        sta     SS_SCREEN + LINE_ROW_BELOW*40 + 39
        lda     #BOX_LEFT
    .repeat BOX_TEXT_ROWS, I
        sta     SS_SCREEN + (BOX_TEXT_ROW+I)*40
    .endrepeat
        lda     #BOX_RIGHT
    .repeat BOX_TEXT_ROWS, I
        sta     SS_SCREEN + (BOX_TEXT_ROW+I)*40 + 39
    .endrepeat
        lda     #BOX_COLOUR
    .repeat BOX_TEXT_ROWS, I
        sta     COLOUR_RAM + (BOX_TEXT_ROW+I)*40
        sta     COLOUR_RAM + (BOX_TEXT_ROW+I)*40 + 39
    .endrepeat
        ; colours and the start-up character set
        lda     #SCREEN_BG
        sta     VIC_BG0
        lda     #LOGO_D022
        sta     VIC_BG1
        lda     #LOGO_D023
        sta     VIC_BG2
        lda     ss_save_d016
        ora     #$10                    ; multicolour
        sta     VIC_CTRL2
        lda     #D018_STARTUP
        sta     VIC_MEMPTR
        rts
