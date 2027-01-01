package main

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"

	"github.com/icocoding/agentmate/proxy/dsh"
	"github.com/icocoding/agentmate/proxy/fileexport"
	"github.com/icocoding/agentmate/proxy/lan"
	"github.com/icocoding/agentmate/proxy/session"
)

//go:embed version.txt
var version string

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "codex-watch-hook" {
		session.WatchHookCommand(os.Args[2:], os.Stdin, os.Stdout)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("agentmate-proxy", strings.TrimSpace(version))
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "install-dsh-session-links" {
		if len(os.Args) != 2 || runtime.GOOS != "darwin" {
			fmt.Fprintln(os.Stderr, "usage: agentmate-proxy install-dsh-session-links (macOS)")
			os.Exit(2)
		}
		if err := dsh.InstallRegistration(dsh.Home()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("DSH Desktop session registration installed")
		return
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if len(os.Args) >= 2 && os.Args[1] == "serve-files" {
		if err := fileexport.Serve(ctx, os.Args[2:], session.ReadFileExport, os.Stdout); err != nil && ctx.Err() == nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "pair-dsh-desktop" {
		if err := dsh.PairDesktopCommand(ctx, os.Args[2:], os.Stdout, ""); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := lan.Run(ctx, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
