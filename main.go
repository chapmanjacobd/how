package main

import (
	"context"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/chapmanjacobd/how/internal/cli"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	received := make(chan os.Signal, 1)
	go func() {
		if sig, ok := <-signals; ok {
			received <- sig
			// Restore the default action so a second interrupt can terminate
			// work that does not observe the context, such as a stuck man or
			// filesystem read.
			signal.Stop(signals)
			cancel()
		}
	}()

	code := cli.New(version(), os.Stdout, os.Stderr, os.Stdin).Run(ctx, os.Args[1:])

	signal.Stop(signals)
	cancel()
	select {
	case sig := <-received:
		if number, ok := sig.(syscall.Signal); ok {
			code = 128 + int(number)
		}
	default:
	}
	os.Exit(code)
}

// versionOverride is set by release builds with -ldflags.
var versionOverride string

func version() string {
	if versionOverride != "" {
		return versionOverride
	}
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "dev"
	}
	return info.Main.Version
}
