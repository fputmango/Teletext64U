//go:build !ttipush

// --- not compiled in ---
//
// Copyright (C) 2026 Frank Putman
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import "net/http"

// called by writeTTIResponse (ttiout.go) with every TTI file it has built, just before it is sent. Built with -tags ttipush, ttipush.go
// provides the real one. It returns true to send the TTI file as usual, or false when it has already answered the request itself.
func ttiPushHook(w http.ResponseWriter, r *http.Request, dirStation, page string, tti []byte) bool {
	return true
}
