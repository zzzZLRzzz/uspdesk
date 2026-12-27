package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

type browserCommand struct {
	name string
	args []string
}

// OpenBrowser opens target in the default browser without waiting for it.
// On Linux it falls back across common launchers (including WSL's Windows
// explorer.exe) so minimal headless or WSL setups work without xdg-open.
func OpenBrowser(target string) error {
	var errs []error
	for _, candidate := range browserCommands(runtime.GOOS, target, isWSL(), wslExplorerPath()) {
		c := exec.Command(candidate.name, candidate.args...)
		if err := c.Start(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", candidate.name, err))
			continue
		}
		go func() { _ = c.Wait() }()
		return nil
	}
	return errors.Join(errs...)
}

func browserCommands(goos, target string, wsl bool, explorerPath string) []browserCommand {
	switch goos {
	case "windows":
		return []browserCommand{{
			name: "rundll32",
			args: []string{"url.dll,FileProtocolHandler", target},
		}}
	case "darwin":
		return []browserCommand{{name: "open", args: []string{target}}}
	}
	if wsl {
		cmds := []browserCommand{{name: "wslview", args: []string{target}}}
		if explorerPath != "" {
			cmds = append(cmds, browserCommand{name: explorerPath, args: []string{target}})
		} else {
			cmds = append(cmds, browserCommand{name: "explorer.exe", args: []string{target}})
		}
		return append(cmds,
			browserCommand{name: "xdg-open", args: []string{target}},
			browserCommand{name: "gio", args: []string{"open", target}},
		)
	}
	return []browserCommand{
		{name: "xdg-open", args: []string{target}},
		{name: "gio", args: []string{"open", target}},
		{name: "sensible-browser", args: []string{target}},
	}
}

func isWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != "" {
		return true
	}
	data, err := os.ReadFile("/proc/version")
	return err == nil && strings.Contains(strings.ToLower(string(data)), "microsoft")
}

func wslExplorerPath() string {
	const explorer = "/mnt/c/Windows/explorer.exe"
	if st, err := os.Stat(explorer); err == nil && !st.IsDir() {
		return explorer
	}
	return ""
}
