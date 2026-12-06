package main

import (
	"context"
	"os"
	"os/signal"
	"runtime/debug"

	"github.com/xk/how/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	os.Exit(cli.New(version(), os.Stdout, os.Stderr, os.Stdin).Run(ctx, os.Args[1:]))
}

func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "dev"
	}
	return info.Main.Version
}
