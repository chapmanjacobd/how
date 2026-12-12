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
	done := make(chan struct{})
	watcherDone := make(chan struct{})
	go func() {
		defer close(watcherDone)
		select {
		case sig := <-signals:
			received <- sig
			// Restore the default action so a second interrupt can terminate
			// work that does not observe the context, such as a stuck man or
			// filesystem read.
			signal.Stop(signals)
			cancel()
		case <-done:
		}
	}()

	code := cli.New(version(), os.Stdout, os.Stderr, os.Stdin).Run(ctx, os.Args[1:])

	close(done)
	signal.Stop(signals)
	cancel()
	<-watcherDone
	select {
	case sig := <-received:
		code = exitCodeForSignal(code, sig)
	case sig := <-signals:
		code = exitCodeForSignal(code, sig)
	default:
	}
	os.Exit(code)
}

func exitCodeForSignal(code int, sig os.Signal) int {
	if number, ok := sig.(syscall.Signal); ok {
		return 128 + int(number)
	}
	return code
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
