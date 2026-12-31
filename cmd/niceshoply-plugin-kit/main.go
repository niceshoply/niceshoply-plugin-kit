package main

import (
	"os"

	"niceshoply-plugin-kit/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
