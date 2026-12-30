package main

import (
	"fmt"
	"os"

	"github.com/SamuelDenani/fin-buddy/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(cli.ExitCode(err))
	}
}
