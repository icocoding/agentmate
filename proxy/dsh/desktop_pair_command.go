package dsh

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"runtime"
)

func PairDesktopCommand(ctx context.Context, args []string, output io.Writer, defaultState string) error {
	flags := flag.NewFlagSet("pair-dsh-desktop", flag.ContinueOnError)
	address := flags.String("url", "", "running DSH Desktop's loopback URL")
	state := flags.String("state-dir", defaultState, "existing private Agma Proxy state directory")
	home := flags.String("dsh-home", "", "native Desktop data directory (defaults to DSH Home)")
	register := flags.Bool("register-device", false, "register an existing pairing in DSH Desktop device management")
	remember := flags.Bool("remember-address", false, "keep the paired Desktop's loopback address across restarts (macOS)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *state == "" {
		return errors.New("pair-dsh-desktop requires --state-dir and accepts no positional arguments")
	}
	if *register {
		if *address != "" || *remember {
			return errors.New("--register-device uses the existing pairing without --url or --remember-address")
		}
		grant, origin, err := LoadDesktopRemote(*state)
		if err != nil {
			return err
		}
		if err := registerDesktopDevice(ctx, origin, grant); err != nil {
			return err
		}
		fmt.Fprintln(output, "已在 DSH Desktop 设备管理登记 Agma Proxy")
		return nil
	}
	if *address != "" || !*remember {
		origin, err := RemoteOrigin(*address)
		if err != nil {
			return err
		}
		if err := PairDesktopRemote(ctx, origin, *state, output); err != nil {
			return err
		}
	}
	if !*remember {
		return nil
	}
	if runtime.GOOS != "darwin" {
		return errors.New("remembering the native DSH Desktop address is only supported on macOS")
	}
	grant, origin, err := LoadDesktopRemote(*state)
	if err != nil {
		return errors.New("no valid DSH Desktop pairing was found")
	}
	if origin.Scheme != "http" || origin.Hostname() != "127.0.0.1" {
		return errors.New("remembering the native DSH Desktop address requires its ordinary IPv4 loopback listener")
	}
	if err := VerifyDesktopRemoteGrant(ctx, grant, origin); err != nil {
		return err
	}
	if *home == "" {
		*home = Home()
	}
	if err := ConfigureDesktopAddress(*home, origin.Port()); err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "已保留 DSH Desktop 配对地址 %s，重启后继续使用现有配对\n", origin)
	return err
}
