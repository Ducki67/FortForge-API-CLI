package main

import (
	"os"

	"fortforge/internal/cli"
)

var version = "0.1.0"

func main() {
	os.Exit(cli.Run(version, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
