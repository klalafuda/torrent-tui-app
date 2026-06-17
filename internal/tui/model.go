package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/klalafuda/torrent-tui/internal/engine"

	"github.com/charmbracelet/bubbles/filepicker"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/dustin/go-humanize"
)

const (
	stateTorrentList = iota
	stateTorrentDetails
	stateConfirmDelete
	stateAddFilePicker
	stateAddSavePrompt
	stateAddMagnetInput
	stateFetchingMagnet
)

type tickMsg time.Time

type torrentAddedMsg struct{ id string }
type torrentErrorMsg struct{ err error }

type savePromptReadyMsg struct {
	defaultName string
	defaultDir  string
}

type magnetMetaFetchedMsg struct {
	magnetURI   string
	displayName string
}

type magnetMetaErrorMsg struct{ err error }
type torrentsRestoredMsg struct{ ids []string }

type Model struct {
	state  int
	width  int
	height int

	eng *engine.Engine

	torrentTable table.Model

	detailID string
	progress progress.Model

	deleteID string

	filePicker     filepicker.Model
	filePickerErr  string
	addTorrentPath string

	magnetInput  textinput.Model
	addMagnetURI string

	saveDirInput  textinput.Model
	saveNameInput textinput.Model
	saveField     int
}

func NewModel(eng *engine.Engine, torrentPath, magnetURI string) Model {
	columns := []table.Column{
		{Title: "Name", Width: 30},
		{Title: "Size", Width: 12},
		{Title: "Progress", Width: 10},
		{Title: "Speed", Width: 14},
		{Title: "Peers", Width: 8},
		{Title: "Status", Width: 12},
	}
	t := table.New(
		table.WithColumns(columns),
		table.WithRows([]table.Row{}),
		table.WithFocused(true),
		table.WithHeight(10),
	)
	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(colorDim).
		BorderBottom(true).
		Bold(true).
		Foreground(colorPrimary)
	s.Selected = s.Selected.
		Foreground(colorText).
		Background(colorPrimary).
		Bold(true)
	t.SetStyles(s)

	fp := filepicker.New()
	fp.AllowedTypes = []string{".torrent"}
	fp.ShowHidden = false
	fp.ShowSize = true
	fp.ShowPermissions = false
	if cwd, err := os.Getwd(); err == nil {
		fp.CurrentDirectory = cwd
	}

	prog := progress.New(
		progress.WithGradient("#7B61FF", "#04B575"),
		progress.WithWidth(50),
		progress.WithoutPercentage(),
	)

	magnetIn := textinput.New()
	magnetIn.Prompt = "  "
	magnetIn.Placeholder = "magnet:?xt=urn:btih:..."
	magnetIn.CharLimit = 2048
	magnetIn.PromptStyle = lipgloss.NewStyle().Foreground(colorPrimary)
	magnetIn.TextStyle = lipgloss.NewStyle().Foreground(colorText)

	dirInput := textinput.New()
	dirInput.Prompt = "  "
	dirInput.Placeholder = "e.g. /home/user/Downloads"
	dirInput.CharLimit = 256
	dirInput.PromptStyle = lipgloss.NewStyle().Foreground(colorPrimary)
	dirInput.TextStyle = lipgloss.NewStyle().Foreground(colorText)

	nameInput := textinput.New()
	nameInput.Prompt = "  "
	nameInput.Placeholder = "e.g. archlinux.iso"
	nameInput.CharLimit = 256
	nameInput.PromptStyle = lipgloss.NewStyle().Foreground(colorPrimary)
	nameInput.TextStyle = lipgloss.NewStyle().Foreground(colorText)

	m := Model{
		state:         stateTorrentList,
		eng:           eng,
		torrentTable:  t,
		filePicker:    fp,
		magnetInput:   magnetIn,
		progress:      prog,
		saveDirInput:  dirInput,
		saveNameInput: nameInput,
	}

	if magnetURI != "" {
		m.addMagnetURI = magnetURI
		m.state = stateFetchingMagnet
	} else if torrentPath != "" {
		m.addTorrentPath = torrentPath
		m.state = stateAddSavePrompt
	}

	return m
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{tickCmd(), restoreTorrentsCmd(m.eng), m.filePicker.Init()}
	if m.addMagnetURI != "" {
		cmds = append(cmds, fetchMagnetInfoCmd(m.eng, m.addMagnetURI))
	} else if m.addTorrentPath != "" {
		cmds = append(cmds, prepareSavePromptCmd(m.addTorrentPath))
	}
	return tea.Batch(cmds...)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.filePicker.Height = msg.Height - 8
		m.progress.Width = min(msg.Width-20, 60)
		m.torrentTable.SetHeight(max(msg.Height-6, 5))
		outerW := msg.Width - 2
		m.torrentTable.SetWidth(outerW)
		fixedW := 12 + 10 + 14 + 8 + 12
		nameW := max(outerW-fixedW-12, 10)
		m.torrentTable.SetColumns([]table.Column{
			{Title: "Name", Width: nameW},
			{Title: "Size", Width: 12},
			{Title: "Progress", Width: 10},
			{Title: "Speed", Width: 14},
			{Title: "Peers", Width: 8},
			{Title: "Status", Width: 12},
		})

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			m.eng.SaveState()
			m.eng.Shutdown()
			return m, tea.Quit
		}

	case tickMsg:
		m.eng.PollAll()
		m.rebuildTable()
		cmds = append(cmds, tickCmd())

	case torrentsRestoredMsg:

	case torrentAddedMsg:
		m.state = stateTorrentList
		m.addTorrentPath = ""
		m.addMagnetURI = ""
		m.eng.SaveState()

	case torrentErrorMsg:
		m.state = stateTorrentList

	case magnetMetaFetchedMsg:
		m.addMagnetURI = msg.magnetURI
		dir, _ := os.Getwd()
		m.saveDirInput.SetValue(dir)
		m.saveNameInput.SetValue(msg.displayName)
		m.saveDirInput.Focus()
		m.saveField = 0
		m.state = stateAddSavePrompt

	case magnetMetaErrorMsg:
		m.addMagnetURI = ""
		m.state = stateTorrentList

	case savePromptReadyMsg:
		dir := msg.defaultDir
		if dir == "" {
			dir, _ = os.Getwd()
		}
		m.saveDirInput.SetValue(dir)
		m.saveNameInput.SetValue(msg.defaultName)
		m.saveDirInput.Focus()
		m.saveField = 0
		m.state = stateAddSavePrompt

	case progress.FrameMsg:
		pm, cmd := m.progress.Update(msg)
		m.progress = pm.(progress.Model)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	switch m.state {
	case stateTorrentList:
		cmds = append(cmds, m.updateTorrentList(msg)...)
	case stateTorrentDetails:
		cmds = append(cmds, m.updateTorrentDetails(msg)...)
	case stateConfirmDelete:
		cmds = append(cmds, m.updateConfirmDelete(msg)...)
	case stateAddFilePicker:
		cmds = append(cmds, m.updateAddFilePicker(msg)...)
	case stateAddSavePrompt:
		cmds = append(cmds, m.updateAddSavePrompt(msg)...)
	case stateAddMagnetInput:
		cmds = append(cmds, m.updateMagnetInput(msg)...)
	case stateFetchingMagnet:
		cmds = append(cmds, m.updateFetchingMagnet(msg)...)
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) updateTorrentList(msg tea.Msg) []tea.Cmd {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "q":
			m.eng.SaveState()
			m.eng.Shutdown()
			return []tea.Cmd{tea.Quit}
		case "enter":
			if row := m.torrentTable.SelectedRow(); row != nil {
				ids := m.eng.OrderedIDs()
				idx := m.torrentTable.Cursor()
				if idx >= 0 && idx < len(ids) {
					m.detailID = ids[idx]
					m.state = stateTorrentDetails
				}
			}
			return nil
		case "a":
			m.state = stateAddFilePicker
			m.filePickerErr = ""
			return []tea.Cmd{m.filePicker.Init()}
		case "m":
			m.magnetInput.SetValue("")
			m.magnetInput.Focus()
			m.state = stateAddMagnetInput
			return nil
		case "d":
			if row := m.torrentTable.SelectedRow(); row != nil {
				ids := m.eng.OrderedIDs()
				idx := m.torrentTable.Cursor()
				if idx >= 0 && idx < len(ids) {
					m.deleteID = ids[idx]
					m.state = stateConfirmDelete
				}
			}
			return nil
		case "p":
			ids := m.eng.OrderedIDs()
			idx := m.torrentTable.Cursor()
			if idx >= 0 && idx < len(ids) {
				m.eng.PauseTorrent(ids[idx])
			}
			return nil
		case "r":
			ids := m.eng.OrderedIDs()
			idx := m.torrentTable.Cursor()
			if idx >= 0 && idx < len(ids) {
				m.eng.ResumeTorrent(ids[idx])
			}
			return nil
		}
	}

	var cmd tea.Cmd
	m.torrentTable, cmd = m.torrentTable.Update(msg)
	if cmd != nil {
		return []tea.Cmd{cmd}
	}
	return nil
}

func (m *Model) updateTorrentDetails(msg tea.Msg) []tea.Cmd {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "esc", "backspace":
			m.state = stateTorrentList
			return nil
		case "q":
			m.eng.SaveState()
			m.eng.Shutdown()
			return []tea.Cmd{tea.Quit}
		case "p":
			m.eng.PauseTorrent(m.detailID)
			return nil
		case "r":
			m.eng.ResumeTorrent(m.detailID)
			return nil
		}
	}
	return nil
}

func (m *Model) updateConfirmDelete(msg tea.Msg) []tea.Cmd {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "y", "Y":
			m.eng.RemoveTorrent(m.deleteID)
			m.eng.SaveState()
			m.deleteID = ""
			m.state = stateTorrentList
			return nil
		case "n", "N", "esc":
			m.deleteID = ""
			m.state = stateTorrentList
			return nil
		}
	}
	return nil
}

func (m *Model) updateAddFilePicker(msg tea.Msg) []tea.Cmd {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		if keyMsg.String() == "esc" {
			m.state = stateTorrentList
			return nil
		}
	}

	var cmd tea.Cmd
	m.filePicker, cmd = m.filePicker.Update(msg)

	var cmds []tea.Cmd
	if cmd != nil {
		cmds = append(cmds, cmd)
	}

	if didSelect, path := m.filePicker.DidSelectFile(msg); didSelect {
		m.addTorrentPath = path
		cmds = append(cmds, prepareSavePromptCmd(path))
	}
	if didSelect, path := m.filePicker.DidSelectDisabledFile(msg); didSelect {
		m.filePickerErr = fmt.Sprintf("Cannot open %s — only .torrent files allowed", filepath.Base(path))
	}

	return cmds
}

func (m *Model) updateAddSavePrompt(msg tea.Msg) []tea.Cmd {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "esc":
			if m.addMagnetURI != "" {
				m.addMagnetURI = ""
				m.state = stateTorrentList
			} else {
				m.state = stateAddFilePicker
				return []tea.Cmd{m.filePicker.Init()}
			}
			return nil
		case "tab", "shift+tab":
			if m.saveField == 0 {
				m.saveField = 1
				m.saveDirInput.Blur()
				m.saveNameInput.Focus()
			} else {
				m.saveField = 0
				m.saveNameInput.Blur()
				m.saveDirInput.Focus()
			}
			return nil
		case "enter":
			dir := strings.TrimSpace(m.saveDirInput.Value())
			name := strings.TrimSpace(m.saveNameInput.Value())
			if dir == "" || name == "" {
				return nil
			}
			if m.addMagnetURI != "" {
				magnetURI := m.addMagnetURI
				eng := m.eng
				return []tea.Cmd{func() tea.Msg {
					id, err := eng.AddMagnet(magnetURI, dir, name)
					if err != nil {
						return torrentErrorMsg{err}
					}
					return torrentAddedMsg{id: id}
				}}
			}
			torrentPath := m.addTorrentPath
			eng := m.eng
			return []tea.Cmd{func() tea.Msg {
				id, err := eng.AddTorrent(torrentPath, dir, name)
				if err != nil {
					return torrentErrorMsg{err}
				}
				return torrentAddedMsg{id: id}
			}}
		}
	}

	var cmd tea.Cmd
	if m.saveField == 0 {
		m.saveDirInput, cmd = m.saveDirInput.Update(msg)
	} else {
		m.saveNameInput, cmd = m.saveNameInput.Update(msg)
	}
	if cmd != nil {
		return []tea.Cmd{cmd}
	}
	return nil
}

func (m *Model) updateMagnetInput(msg tea.Msg) []tea.Cmd {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "esc":
			m.state = stateTorrentList
			return nil
		case "enter":
			uri := strings.TrimSpace(m.magnetInput.Value())
			if uri == "" || !strings.HasPrefix(uri, "magnet:") {
				return nil
			}
			m.addMagnetURI = uri
			m.magnetInput.SetValue("")
			m.state = stateFetchingMagnet
			return []tea.Cmd{fetchMagnetInfoCmd(m.eng, uri)}
		}
	}
	var cmd tea.Cmd
	m.magnetInput, cmd = m.magnetInput.Update(msg)
	if cmd != nil {
		return []tea.Cmd{cmd}
	}
	return nil
}

func (m *Model) updateFetchingMagnet(msg tea.Msg) []tea.Cmd {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		if keyMsg.String() == "esc" {
			m.addMagnetURI = ""
			m.state = stateTorrentList
			return nil
		}
	}
	return nil
}

func (m Model) View() string {
	if m.width < minTermWidth || m.height < minTermHeight {
		msg := errorStyle.Render("Terminal too small") + "\n" +
			helpStyle.Render(fmt.Sprintf("Need at least %d×%d", minTermWidth, minTermHeight))
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, msg)
	}

	switch m.state {
	case stateTorrentList:
		return m.viewTorrentList()
	case stateTorrentDetails:
		return m.viewTorrentDetails()
	case stateConfirmDelete:
		return m.viewConfirmDelete()
	case stateAddFilePicker:
		return m.viewAddFilePicker()
	case stateAddSavePrompt:
		return m.viewAddSavePrompt()
	case stateAddMagnetInput:
		return m.viewMagnetInput()
	case stateFetchingMagnet:
		return m.viewFetchingMagnet()
	default:
		return "Unknown state"
	}
}

func (m *Model) rebuildTable() {
	snaps := m.eng.OrderedSnapshots()
	ids := m.eng.OrderedIDs()
	rows := make([]table.Row, 0, len(snaps))
	for i, snap := range snaps {
		_ = ids[i]

		sizeStr := "—"
		if snap.TotalBytes > 0 {
			sizeStr = humanize.IBytes(uint64(snap.TotalBytes))
		}

		pctStr := "0.0%"
		if snap.TotalBytes > 0 {
			pctStr = fmt.Sprintf("%.1f%%", snap.Progress()*100)
		}

		speedStr := "—"
		if !snap.Paused && snap.DownloadSpeed > 0 {
			speedStr = humanize.IBytes(uint64(snap.DownloadSpeed)) + "/s"
		}

		peersStr := fmt.Sprintf("%d", snap.ActivePeers)
		status := snap.StatusString()

		name := snap.Name
		if name == "" {
			name = "(loading...)"
		}

		rows = append(rows, table.Row{name, sizeStr, pctStr, speedStr, peersStr, status})
	}
	m.torrentTable.SetRows(rows)
}

func tickCmd() tea.Cmd {
	return tea.Tick(tickInterval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func restoreTorrentsCmd(eng *engine.Engine) tea.Cmd {
	return func() tea.Msg {
		ids := eng.RestoreAll()
		return torrentsRestoredMsg{ids: ids}
	}
}

func prepareSavePromptCmd(torrentPath string) tea.Cmd {
	return func() tea.Msg {
		name, dir := engine.ParseTorrentDefaults(torrentPath)
		return savePromptReadyMsg{
			defaultName: name,
			defaultDir:  dir,
		}
	}
}

func fetchMagnetInfoCmd(eng *engine.Engine, magnetURI string) tea.Cmd {
	return func() tea.Msg {
		name, err := eng.FetchMagnetInfo(magnetURI)
		if err != nil {
			return magnetMetaErrorMsg{err}
		}
		return magnetMetaFetchedMsg{
			magnetURI:   magnetURI,
			displayName: name,
		}
	}
}
