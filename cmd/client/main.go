// Package main содержит точку входа CLI/TUI клиента GophKeeper.
package main

import (
	"fmt"
	"os"

	"github.com/ioncode/gophkeeper/internal/client/ui/cli"
)

var (
	buildVersion = "N/A"
	buildDate    = "N/A"
	buildCommit  = "N/A"
)

func main() {
	rootCmd := cli.NewRootCmd(cli.BuildInfo{
		Version: buildVersion,
		Date:    buildDate,
		Commit:  buildCommit,
	})

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
		os.Exit(1)
	}
}
