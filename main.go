package main

import (
	"fmt"
	"os"

	"github.com/qdxiao/ddk/internal/app"
)

var version = "dev"

func main() {
	if err := app.Run(os.Args[1:], version, os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "ddk:", err)
		os.Exit(1)
	}
}
