#!/bin/bash
# Runs an edition from target/ on a Commodore 64 Ultimate / Ultimate 64 / Ultimate-II+ through
# its REST API (Ultimate firmware 3.11 or later; the Web API must be enabled on the device).
#
#   ./run-on-c64u.sh <edition>
#
#   u          teletext64u  (mounts Teletext64U.d64 in drive A for ut64.cfg, then runs it)
#   wic64disk  teletext64w  (mounts Teletext64W.d64 in drive A, then runs it)
#   config     the config utility (mounts Teletext64U.d64, then runs it)
#   uci        teletext64-uci.prg
#   wic64      teletext64-wic64.prg
#   mlf        teletext64-mlf.prg (with C64U_MLF_DEVICE: on the Meatloaf with that device number)
#
# The build scripts call this when given an edition: ./build-all-dev.sh uci
#
# Settings, from the environment (for example in ~/.zshrc), never in this file:
#   C64U_HOST       IP address or host name of the Ultimate, e.g. export C64U_HOST=192.168.178.50
#   C64U_PASSWORD   the device's Network Password, only if one is set
#   C64U_MLF_DEVICE the Meatloaf's device number, e.g. export C64U_MLF_DEVICE=10
#                   (the Meatloaf edition takes its device from the last LOAD, $BA; a program
#                   started by DMA had no LOAD, so without this it uses device 8)
#
# The program is loaded by DMA after a reset of the C64. A mounted disk image is a copy in the
# Ultimate: what the config utility saves there does not come back to target/.

case "$1" in
	u|wic64disk|config|uci|wic64|mlf) ;;
	*) echo "usage: $0 u|wic64disk|config|uci|wic64|mlf"; exit 2 ;;
esac

cd "$(dirname "$0")/target" || exit 1

HOST=${C64U_HOST:?set C64U_HOST to the IP address of the C64 Ultimate (export C64U_HOST=...)}
AUTH=()
[ -n "$C64U_PASSWORD" ] && AUTH=(-H "X-Password: $C64U_PASSWORD")

# api <method> <route> [file to attach]
api() {
	local reply
	if [ -n "$3" ]; then
		reply=$(curl -fsS -X "$1" "${AUTH[@]}" -H "Content-Type: application/octet-stream" \
			--data-binary "@$3" "http://$HOST/v1/$2") || { echo "run-on-c64u: $2 failed"; exit 1; }
	else
		reply=$(curl -fsS -X "$1" "${AUTH[@]}" "http://$HOST/v1/$2") || { echo "run-on-c64u: $2 failed"; exit 1; }
	fi
	echo "  $2: $reply"
}

# run_prg <file>
run_prg() {
	[ -f "$1" ] || { echo "run-on-c64u: target/$1 not found"; exit 1; }
	echo "run-on-c64u: running $1 on $HOST"
	api POST "runners:run_prg" "$1"
}

# run_on_device <file> <device>: load it, set the last-used device ($BA) and type RUN
run_on_device() {
	[ -f "$1" ] || { echo "run-on-c64u: target/$1 not found"; exit 1; }
	case "$2" in
		''|*[!0-9]*) echo "run-on-c64u: device number '$2' is not a number"; exit 1 ;;
	esac
	echo "run-on-c64u: running $1 on $HOST with device $2"
	api POST "runners:load_prg" "$1"
	sleep 2                                                     # the reset clears zero page and the keyboard buffer
	api PUT "machine:writemem?address=00BA&data=$(printf '%02X' "$2")"
	api PUT "machine:writemem?address=0277&data=52554E0D"        # keyboard buffer: R U N <return>
	api PUT "machine:writemem?address=00C6&data=04"              # 4 keys in the buffer
}

# run_from_d64 <image> <file on the disk>: mount the image in drive A, run the file from it
run_from_d64() {
	[ -f "$1" ] || { echo "run-on-c64u: target/$1 not found"; exit 1; }
	local tmp
	tmp=$(mktemp -d) || exit 1
	c1541 "$1" -read "$2" "$tmp/run.prg" >/dev/null || { echo "run-on-c64u: $2 not on $1"; rm -rf "$tmp"; exit 1; }
	echo "run-on-c64u: mounting $1 in drive A and running $2 on $HOST"
	api POST "drives/a:mount?type=d64&mode=readwrite" "$1"
	api POST "runners:run_prg" "$tmp/run.prg"
	rm -rf "$tmp"
}

case "$1" in
	u)         run_from_d64 Teletext64U.d64 teletext64u ;;
	wic64disk) run_from_d64 Teletext64W.d64 teletext64w ;;
	config)    run_from_d64 Teletext64U.d64 config ;;
	uci)       run_prg teletext64-uci.prg ;;
	wic64)     run_prg teletext64-wic64.prg ;;
	mlf)       if [ -n "$C64U_MLF_DEVICE" ]; then run_on_device teletext64-mlf.prg "$C64U_MLF_DEVICE"
	           else run_prg teletext64-mlf.prg; fi ;;
esac
