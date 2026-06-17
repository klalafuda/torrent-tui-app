package tui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/klalafuda/torrent-tui/internal/engine"

	"github.com/charmbracelet/lipgloss"
	"github.com/dustin/go-humanize"
)

func (m Model) viewTorrentList() string {
	outerW := m.width - 2

	tableView := lipgloss.NewStyle().Width(outerW).Render(m.torrentTable.View())

	header := titleStyle.Width(outerW).Render("  Torrent TUI  ")

	count := len(m.eng.OrderedIDs())
	status := helpStyle.Render(fmt.Sprintf("  %d torrent(s) managed", count))

	help := helpStyle.Render(
		"  ↑/↓ navigate • enter details • a add • m magnet • p pause • r resume • d delete • q quit")

	content := lipgloss.JoinVertical(lipgloss.Left,
		header,
		"",
		tableView,
		status,
		help,
	)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func (m Model) viewTorrentDetails() string {
	snap, ok := m.eng.GetSnapshot(m.detailID)
	if !ok {
		return errorStyle.Render("Torrent not found")
	}

	w := m.width
	h := m.height

	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorDim).
		Padding(0, 1)

	outerW := w - 2

	status := snap.StatusString()
	var statusRendered string
	switch status {
	case "Seeding":
		statusRendered = completedStyle.Render(status + " ✓")
	case "Paused":
		statusRendered = pausedStyle.Render(status + " ⏸")
	default:
		statusRendered = status
	}

	name := snap.Name
	if len(name) > outerW-4 {
		name = name[:outerW-7] + "..."
	}

	header := titleStyle.Width(outerW).Render(name)
	infoLine := lipgloss.JoinHorizontal(lipgloss.Top,
		subtitleStyle.Render(fmt.Sprintf("  Status: %s", statusRendered)),
		helpStyle.Render("    "),
		helpStyle.Render(fmt.Sprintf("Saving to: %s", m.eng.GetSavePath(m.detailID))),
	)

	pct := snap.Progress()
	downloaded := humanize.IBytes(uint64(snap.CompletedBytes))
	total := humanize.IBytes(uint64(snap.TotalBytes))
	speedStr := humanize.IBytes(uint64(snap.DownloadSpeed)) + "/s"

	eta := "∞"
	if snap.DownloadSpeed > 0 && snap.TotalBytes > snap.CompletedBytes {
		remaining := float64(snap.TotalBytes-snap.CompletedBytes) / snap.DownloadSpeed
		if remaining < 86400 {
			hrs := int(remaining) / 3600
			mi := (int(remaining) % 3600) / 60
			s := int(remaining) % 60
			if hrs > 0 {
				eta = fmt.Sprintf("%dh %dm %ds", hrs, mi, s)
			} else if mi > 0 {
				eta = fmt.Sprintf("%dm %ds", mi, s)
			} else {
				eta = fmt.Sprintf("%ds", s)
			}
		}
	}
	if snap.TotalBytes > 0 && snap.CompletedBytes >= snap.TotalBytes {
		eta = "—"
	}

	leftOuter := outerW / 2
	rightOuter := outerW - leftOuter
	leftBoxW := leftOuter - 2
	rightBoxW := rightOuter - 2

	statsContent := lipgloss.JoinVertical(lipgloss.Left,
		sectionTitleStyle.Render("Statistics"),
		"",
		fmt.Sprintf("%s  %s / %s",
			statLabelStyle.Render("Downloaded:"),
			statValueStyle.Render(downloaded),
			statValueStyle.Render(total),
		),
		fmt.Sprintf("%s  %s",
			statLabelStyle.Render("Speed:     "),
			speedStyle.Render(speedStr),
		),
		fmt.Sprintf("%s  %s",
			statLabelStyle.Render("ETA:       "),
			statValueStyle.Render(eta),
		),
		fmt.Sprintf("%s  %s",
			statLabelStyle.Render("Peers:     "),
			peerStyle.Render(fmt.Sprintf("%d / %d", snap.ActivePeers, snap.TotalPeers)),
		),
		fmt.Sprintf("%s  %s",
			statLabelStyle.Render("Webseeds:  "),
			peerStyle.Render(fmt.Sprintf("%d", snap.Webseeds)),
		),
		fmt.Sprintf("%s  %s",
			statLabelStyle.Render("Pieces:    "),
			statValueStyle.Render(fmt.Sprintf("%d", snap.NumPieces)),
		),
	)

	statsBox := boxStyle.Width(leftBoxW).Render(statsContent)
	statsBoxH := lipgloss.Height(statsBox)

	graphH := max(statsBoxH-6, 2)
	graphW := max(rightBoxW-2, 10)
	sparkline, _ := renderBrailleGraph(snap.SpeedHistory, graphW, graphH)

	speedContent := lipgloss.JoinVertical(lipgloss.Left,
		sectionTitleStyle.Render("Speed"),
		"",
		sparkline,
		"",
		fmt.Sprintf("%s %s", statLabelStyle.Render("Now:"), speedStyle.Render(speedStr)),
	)

	speedBox := boxStyle.Width(rightBoxW).Height(statsBoxH - 2).Render(speedContent)

	topRow := lipgloss.JoinHorizontal(lipgloss.Top, statsBox, speedBox)

	fullBoxW := outerW - 2
	m.progress.Width = max(fullBoxW-4, 10)
	progressContent := lipgloss.JoinVertical(lipgloss.Left,
		sectionTitleStyle.Render("Progress"),
		"",
		m.progress.ViewAs(pct),
		fmt.Sprintf("  %s", statValueStyle.Render(fmt.Sprintf("%.1f%%", pct*100))),
	)
	progressBox := boxStyle.Width(fullBoxW).Render(progressContent)
	progressBoxH := lipgloss.Height(progressBox)

	help := helpStyle.Render(
		"  p pause • r resume • esc back • q quit")

	usedH := 1 + 1 + 1 + 1 + statsBoxH + 1 + progressBoxH + 1 + 1
	pieceBoxOuterH := max(h-usedH, 4)
	pieceBoxContentH := pieceBoxOuterH - 2
	pieceMapRows := max(pieceBoxContentH-2, 1)
	pieceCols := max(fullBoxW-2, 4)

	pieceMap := renderPieceMapFill(snap.Pieces, pieceCols, pieceMapRows)
	pieceBox := boxStyle.Width(fullBoxW).Height(pieceBoxContentH).Render(lipgloss.JoinVertical(lipgloss.Left,
		sectionTitleStyle.Render("Piece Map"),
		"",
		pieceMap,
	))

	content := lipgloss.JoinVertical(lipgloss.Left,
		header,
		"",
		infoLine,
		"",
		topRow,
		"",
		progressBox,
		"",
		pieceBox,
		help,
	)

	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, content)
}

func renderBrailleGraph(history []float64, width, height int) (string, float64) {
	if len(history) < 2 {
		placeholder := helpStyle.Render("  Collecting data...")
		lines := []string{placeholder}
		for i := 1; i < height; i++ {
			lines = append(lines, "")
		}
		return strings.Join(lines, "\n"), 0
	}

	points := width * 2
	data := resampleData(history, points)

	peak := float64(0)
	for _, v := range data {
		if v > peak {
			peak = v
		}
	}
	if peak == 0 {
		peak = 1
	}

	totalDotRows := height * 4

	dotHeights := make([]int, len(data))
	for i, v := range data {
		h := int(math.Round((v / peak) * float64(totalDotRows-1)))
		if h >= totalDotRows {
			h = totalDotRows - 1
		}
		dotHeights[i] = h
	}

	grid := make([]map[int]bool, totalDotRows)
	for r := range grid {
		grid[r] = make(map[int]bool)
	}

	for i := 0; i < len(dotHeights); i++ {
		grid[dotHeights[i]][i] = true
		if i+1 < len(dotHeights) {
			lo, hi := dotHeights[i], dotHeights[i+1]
			if lo > hi {
				lo, hi = hi, lo
			}
			for r := lo; r <= hi; r++ {
				grid[r][i] = true
			}
		}
	}

	dotStyle := func(dotRow int) lipgloss.Style {
		pos := float64(dotRow) / float64(totalDotRows)
		if pos > 0.65 {
			return lipgloss.NewStyle().Foreground(colorSecondary)
		} else if pos > 0.3 {
			return lipgloss.NewStyle().Foreground(colorCyan)
		}
		return lipgloss.NewStyle().Foreground(colorDim)
	}

	var lines []string
	for charRow := 0; charRow < height; charRow++ {
		bottomCharRow := height - 1 - charRow
		baseDot := bottomCharRow * 4

		var b strings.Builder
		for col := 0; col < len(dotHeights)-1; col += 2 {
			ch, topDot := brailleLineChar(grid, col, baseDot)
			style := dotStyle(topDot)
			b.WriteString(style.Render(string(ch)))
		}
		lines = append(lines, b.String())
	}
	return strings.Join(lines, "\n"), peak
}

func brailleLineChar(grid []map[int]bool, col, baseDot int) (rune, int) {
	leftBits := [4]rune{0x40, 0x04, 0x02, 0x01}
	rightBits := [4]rune{0x80, 0x20, 0x10, 0x08}

	var bits rune
	topDot := baseDot
	for dot := 0; dot < 4; dot++ {
		dotRow := baseDot + dot
		if dotRow < len(grid) {
			if grid[dotRow][col] {
				bits |= leftBits[dot]
				if dotRow > topDot {
					topDot = dotRow
				}
			}
			if grid[dotRow][col+1] {
				bits |= rightBits[dot]
				if dotRow > topDot {
					topDot = dotRow
				}
			}
		}
	}
	return rune(0x2800) | bits, topDot
}

func resampleData(src []float64, n int) []float64 {
	if len(src) == 0 {
		return make([]float64, n)
	}
	if len(src) == 1 {
		out := make([]float64, n)
		for i := range out {
			out[i] = src[0]
		}
		return out
	}
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		pos := float64(i) * float64(len(src)-1) / float64(n-1)
		idx := int(pos)
		frac := pos - float64(idx)
		if idx >= len(src)-1 {
			out[i] = src[len(src)-1]
		} else {
			out[i] = src[idx]*(1-frac) + src[idx+1]*frac
		}
	}
	return out
}

func (m Model) viewConfirmDelete() string {
	bg := m.viewTorrentList()

	snap, ok := m.eng.GetSnapshot(m.deleteID)
	name := m.deleteID
	if ok {
		name = snap.Name
	}
	if len(name) > 40 {
		name = name[:37] + "..."
	}

	prompt := lipgloss.JoinVertical(lipgloss.Center,
		errorStyle.Render("Delete Torrent"),
		"",
		statValueStyle.Render(name),
		"",
		helpStyle.Render("Remove this torrent from the list?"),
		helpStyle.Render("(downloaded data is kept on disk)"),
		"",
		fmt.Sprintf("%s / %s",
			lipgloss.NewStyle().Foreground(colorAccent).Bold(true).Render("[Y]es"),
			lipgloss.NewStyle().Foreground(colorSecondary).Bold(true).Render("[N]o"),
		),
	)

	overlay := overlayStyle.Render(prompt)
	overlayW := lipgloss.Width(overlay)
	overlayH := lipgloss.Height(overlay)

	x := max(0, (m.width-overlayW)/2)
	y := max(0, (m.height-overlayH)/2)

	bgLines := strings.Split(bg, "\n")
	olLines := strings.Split(overlay, "\n")

	for i, olLine := range olLines {
		row := y + i
		if row >= 0 && row < len(bgLines) {
			bgLine := bgLines[row]
			padded := bgLine
			lineW := lipgloss.Width(padded)
			if lineW < x+overlayW {
				padded += strings.Repeat(" ", x+overlayW-lineW)
			}
			bgLines[row] = strings.Repeat(" ", x) + olLine
		}
	}
	return strings.Join(bgLines, "\n")
}

func (m Model) viewAddFilePicker() string {
	var b strings.Builder

	title := filePickerTitleStyle.Render("  Select a .torrent File  ")
	b.WriteString("  " + title + "\n\n")

	pickerView := func() (view string) {
		defer func() {
			if r := recover(); r != nil {
				view = helpStyle.Render("  Loading directory...")
			}
		}()
		return m.filePicker.View()
	}()
	b.WriteString(pickerView)
	b.WriteString("\n\n")

	if m.filePickerErr != "" {
		b.WriteString("  " + errorStyle.Render("⚠  "+m.filePickerErr) + "\n")
	}

	b.WriteString(helpStyle.Render(
		"  ↑/↓ navigate • enter select • backspace back • esc cancel"))

	return b.String()
}

func (m Model) viewAddSavePrompt() string {
	w := max(m.width, 60)
	h := max(m.height, 24)

	title := filePickerTitleStyle.Render("  Save Download  ")
	var selectedLabel string
	if m.addMagnetURI != "" {
		uri := m.addMagnetURI
		if len(uri) > 60 {
			uri = uri[:57] + "..."
		}
		selectedLabel = helpStyle.Render("Source: ") + statValueStyle.Render(uri)
	} else {
		selectedLabel = helpStyle.Render("Torrent: ") +
			statValueStyle.Render(filepath.Base(m.addTorrentPath))
	}

	resumeHint := ""
	dir := strings.TrimSpace(m.saveDirInput.Value())
	name := strings.TrimSpace(m.saveNameInput.Value())
	if dir != "" && name != "" {
		target := filepath.Join(dir, name)
		if info, err := os.Stat(target); err == nil && info.Size() > 0 {
			resumeHint = completedStyle.Render(
				fmt.Sprintf("  Existing file found (%s) — download will resume",
					humanize.IBytes(uint64(info.Size()))))
		}
	}

	inputW := min(w-12, 70)
	active := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorPrimary).
		Padding(0, 1).Width(inputW)
	inactive := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorDim).
		Padding(0, 1).Width(inputW)

	var dirBox, nameBox string
	if m.saveField == 0 {
		dirBox = active.Render(m.saveDirInput.View())
		nameBox = inactive.Render(m.saveNameInput.View())
	} else {
		dirBox = inactive.Render(m.saveDirInput.View())
		nameBox = active.Render(m.saveNameInput.View())
	}

	parts := []string{
		title, "", selectedLabel, "",
		statLabelStyle.Render("  Save to directory:"), dirBox, "",
		statLabelStyle.Render("  File name:"), nameBox,
	}
	if resumeHint != "" {
		parts = append(parts, "", resumeHint)
	}
	parts = append(parts, "",
		helpStyle.Render("  tab switch field • enter start • esc cancel"))

	content := lipgloss.JoinVertical(lipgloss.Left, parts...)
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorPrimary).
		Padding(1, 3).
		Render(content)

	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) viewMagnetInput() string {
	w := max(m.width, 60)
	h := max(m.height, 24)

	title := filePickerTitleStyle.Render("  Add Magnet Link  ")

	inputW := min(w-12, 80)
	inputBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorPrimary).
		Padding(0, 1).Width(inputW).
		Render(m.magnetInput.View())

	content := lipgloss.JoinVertical(lipgloss.Left,
		title, "",
		statLabelStyle.Render("  Magnet URI:"), inputBox, "",
		helpStyle.Render("  enter confirm • esc cancel"),
	)

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorPrimary).
		Padding(1, 3).
		Render(content)

	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) viewFetchingMagnet() string {
	w := max(m.width, 60)
	h := max(m.height, 24)

	title := filePickerTitleStyle.Render("  Add Magnet Link  ")

	content := lipgloss.JoinVertical(lipgloss.Left,
		title, "",
		statValueStyle.Render("  Fetching torrent metadata..."), "",
		helpStyle.Render("  Connecting to peers to retrieve"),
		helpStyle.Render("  file information. This may take a moment."), "",
		helpStyle.Render("  esc cancel"),
	)

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorPrimary).
		Padding(1, 3).
		Render(content)

	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
}

func renderPieceMapFill(pieces []engine.PieceStatus, cols, rows int) string {
	if len(pieces) == 0 {
		return pieceEmptyStyle.Render("Waiting for metadata...")
	}
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}

	totalCells := cols * rows
	var b strings.Builder
	for row := 0; row < rows; row++ {
		if row > 0 {
			b.WriteByte('\n')
		}
		for col := 0; col < cols; col++ {
			cellIdx := row*cols + col
			start := cellIdx * len(pieces) / totalCells
			end := (cellIdx + 1) * len(pieces) / totalCells
			if end <= start {
				end = start + 1
			}
			if start >= len(pieces) {
				start = len(pieces) - 1
			}
			if end > len(pieces) {
				end = len(pieces)
			}

			complete, partial := 0, 0
			for _, ps := range pieces[start:end] {
				switch ps {
				case engine.PsComplete:
					complete++
				case engine.PsPartial:
					partial++
				}
			}
			count := end - start
			if complete == count {
				b.WriteString(pieceCompleteStyle.Render(string(pieceComplete)))
			} else if complete > 0 || partial > 0 {
				b.WriteString(piecePartialStyle.Render(string(piecePartial)))
			} else {
				b.WriteString(pieceEmptyStyle.Render(string(pieceEmpty)))
			}
		}
	}
	return b.String()
}
