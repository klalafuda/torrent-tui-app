package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/klalafuda/torrent-tui/internal/engine"
	"github.com/klalafuda/torrent-tui/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
)

func dataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "torrent-tui")
	}
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "torrent-tui")
	}
	return filepath.Join(home, ".local", "share", "torrent-tui")
}

const helpText = `torrent-tui — a terminal BitTorrent client

Usage:
  torrent-tui [options] [file.torrent]

Options:
  -m, --magnet <uri>   Add a torrent from a magnet link
  -h, --help           Show this help

Examples:
  torrent-tui                                    Launch the client
  torrent-tui ubuntu.iso.torrent                 Add and download a torrent
  torrent-tui -m "magnet:?xt=urn:btih:..."       Add a magnet link

Data is stored in ` + "`" + `~/.local/share/torrent-tui/` + "`" + ` (Linux)
             or ` + "`" + `~/Library/Application Support/torrent-tui/` + "`" + ` (macOS).
`

func main() {
	var torrentPath, magnetURI string

	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-h", "--help":
			fmt.Print(helpText)
			os.Exit(0)
		case "-m", "--magnet":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "Error: --magnet requires an argument")
				os.Exit(1)
			}
			i++
			magnetURI = args[i]
		default:
			if torrentPath != "" {
				fmt.Fprintln(os.Stderr, "Error: only one .torrent file can be specified")
				os.Exit(1)
			}
			torrentPath = args[i]
		}
	}

	if torrentPath != "" {
		if _, err := os.Stat(torrentPath); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	}

	eng, err := engine.NewEngine(dataDir())
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create engine: %v\n", err)
		os.Exit(1)
	}

	m := tui.NewModel(eng, torrentPath, magnetURI)
	p := tea.NewProgram(m, tea.WithAltScreen())

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
