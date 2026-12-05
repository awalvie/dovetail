package main

import (
	"context"
	"os"
	"runtime/debug"

	"github.com/awalvie/dovetail/internal/cli"
	"github.com/charmbracelet/fang"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = ""

func main() {
	v := version
	if v == "" {
		v = "dev"
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
			v = info.Main.Version
		}
	}
	if err := fang.Execute(context.Background(), cli.NewRootCmd(v), fang.WithVersion(v)); err != nil {
		os.Exit(1)
	}
}
