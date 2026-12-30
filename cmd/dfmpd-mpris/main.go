// SPDX-FileCopyrightText: 2026 dot-1245
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/dfmpd/dfmpd-mpris/internal/bridge"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

func main() {
	socket := flag.String("socket", os.Getenv("DFMPD_SOCKET"), "DFMPD Unix socket (default: DFMPD_SOCKET or XDG runtime)")
	name := flag.String("name", "org.mpris.MediaPlayer2.dfmpd", "MPRIS bus name")
	flag.Parse()
	if flag.NArg() != 0 {
		os.Exit(2)
	}
	if *socket == "" {
		runtime := os.Getenv("XDG_RUNTIME_DIR")
		if !filepath.IsAbs(runtime) {
			fmt.Fprintln(os.Stderr, "XDG_RUNTIME_DIR must be absolute, or supply -socket")
			os.Exit(2)
		}
		*socket = filepath.Join(runtime, "dfmpd/control.sock")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if e := bridge.Run(ctx, *socket, *name); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
