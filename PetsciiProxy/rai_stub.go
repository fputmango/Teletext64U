//go:build !raifp && !rai

// --- RAI Televideo: not compiled in ---
//
// RAI is in development. The source ia not in the public repository yet.
// Without a build tag this file takes their place. No RAI instances; main.go will not register RAI stations!
//
//	go build .               without RAI (public version)
//	go build -tags raifp .   with RAI, using the raifp.go & imagetxt.go
//	go build -tags rai .     with RAI, Giancarlo's version using rai.go and his external CnvPng2Raw converter
//
// Copyright (C) 2026 Frank Putman
// SPDX-License-Identifier: GPL-3.0-or-later

package main

var raifpInstances = map[string]struct{ api, name string }{}

func raifpGetTeletexPage(pageNr string, dirStation string) bool {
	return false
}
