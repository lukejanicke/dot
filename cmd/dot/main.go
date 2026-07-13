package main

import (
	"fmt"
	"os"

	dot "github.com/lukejanicke/dot/internal/dot"
)

var version = "dev"

func main() {
	app := dot.App{Home: os.Getenv("HOME"), Stdout: os.Stdout, Stderr: os.Stderr, Version: version}
	if err := app.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
