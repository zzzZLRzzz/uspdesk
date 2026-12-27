package platform

import "testing"

func commandNames(cmds []browserCommand) []string {
	names := make([]string, len(cmds))
	for i, c := range cmds {
		names[i] = c.name
	}
	return names
}

func TestBrowserCommands(t *testing.T) {
	const target = "http://127.0.0.1:1234/"

	win := browserCommands("windows", target, false, "")
	if len(win) != 1 || win[0].name != "rundll32" || win[0].args[1] != target {
		t.Fatalf("windows commands = %+v", win)
	}

	mac := browserCommands("darwin", target, false, "")
	if len(mac) != 1 || mac[0].name != "open" || mac[0].args[0] != target {
		t.Fatalf("darwin commands = %+v", mac)
	}

	linux := browserCommands("linux", target, false, "")
	names := commandNames(linux)
	if len(names) != 3 || names[0] != "xdg-open" || names[1] != "gio" || names[2] != "sensible-browser" {
		t.Fatalf("linux commands = %v", names)
	}

	wsl := browserCommands("linux", target, true, "/mnt/c/Windows/explorer.exe")
	wslNames := commandNames(wsl)
	if len(wslNames) < 4 || wslNames[0] != "wslview" || wslNames[1] != "/mnt/c/Windows/explorer.exe" || wslNames[2] != "xdg-open" {
		t.Fatalf("wsl commands = %v", wslNames)
	}
	if wsl[1].args[0] != target {
		t.Fatalf("wsl explorer args = %v", wsl[1].args)
	}

	wslNoExplorer := browserCommands("linux", target, true, "")
	noExplorerNames := commandNames(wslNoExplorer)
	if len(noExplorerNames) < 4 || noExplorerNames[1] != "explorer.exe" {
		t.Fatalf("wsl fallback commands = %v", noExplorerNames)
	}
}
