package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"uspdesk/internal/app"
)

var version = "0.1.0"

func main() {
	dataDirFlag := flag.String("data-dir", "", "data directory (default: %LOCALAPPDATA%\\uspdesk or the user config directory)")
	noBrowser := flag.Bool("no-browser", false, "do not open the browser automatically on startup")
	noMock := flag.Bool("no-mock", false, "disable the built-in Mock Agent (overrides config.yaml)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("uspdesk", version)
		return
	}
	dataDir := *dataDirFlag
	if dataDir == "" {
		dataDir = defaultDataDir()
	}
	if err := app.Run(context.Background(), app.RunOptions{
		DataDir:   dataDir,
		NoBrowser: *noBrowser,
		NoMock:    *noMock,
		Version:   version,
	}); err != nil {
		fmt.Fprintln(os.Stderr, "uspdesk:", err)
		os.Exit(1)
	}
}

func defaultDataDir() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "uspdesk")
		}
	}
	if d, err := os.UserConfigDir(); err == nil && d != "" {
		return filepath.Join(d, "uspdesk")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".uspdesk")
	}
	return "uspdesk-data"
}
