# torrent-tui

A terminal BitTorrent client with a TUI built on [Bubble Tea](https://github.com/charmbracelet/bubbletea) and the [anacrolix/torrent](https://github.com/anacrolix/torrent) engine.

## Features

- Manage multiple torrents at once in an interactive table.
- Add torrents from a `.torrent` file (built-in file picker) or a magnet link.
- Per-torrent details view: live download/upload speed, ETA, peers, webseeds.
- Braille speed graph and a colored piece map showing download progress.
- Pause / resume individual torrents.
- State is persisted between runs — open torrents are restored on the next launch.
- Resumes partially downloaded files when the target already exists on disk.

## Build

Requires Go 1.25+.

```sh
go build -o torrent-tui ./cmd/torrent-tui
```

## Usage

```
torrent-tui [options] [file.torrent]

Options:
  -m, --magnet <uri>   Add a torrent from a magnet link
  -h, --help           Show this help

Examples:
  torrent-tui                                    Launch the client
  torrent-tui ubuntu.iso.torrent                 Add and download a torrent
  torrent-tui -m "magnet:?xt=urn:btih:..."       Add a magnet link
```

### Key bindings

| Key            | Action                          |
| -------------- | ------------------------------- |
| `↑` / `↓`      | Navigate the torrent list       |
| `enter`        | Open torrent details            |
| `a`            | Add a `.torrent` file           |
| `m`            | Add a magnet link               |
| `p` / `r`      | Pause / resume the torrent      |
| `d`            | Remove the torrent from the list |
| `esc`          | Go back                         |
| `q` / `ctrl+c` | Quit                            |

Downloaded data and state are stored in:

- Linux: `~/.local/share/torrent-tui/`
- macOS: `~/Library/Application Support/torrent-tui/`

## Project layout

```
cmd/torrent-tui      CLI entry point and argument parsing
internal/engine      Torrent engine: wraps anacrolix/torrent, polling, persistence
internal/tui         Bubble Tea model, views, and styles
```
