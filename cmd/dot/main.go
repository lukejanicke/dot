package main

import (
	"fmt"
	"os"

	dot "github.com/lukejanicke/dot/internal/dot"
)

var version = "dev"

func main() {
	workingDir, _ := os.Getwd()
	app := dot.App{Home: os.Getenv("HOME"), WorkingDir: workingDir, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Version: version}
	if err := app.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
