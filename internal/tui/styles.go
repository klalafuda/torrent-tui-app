package tui

import (
	"time"

	"github.com/charmbracelet/lipgloss"
)

const (
	tickInterval  = 500 * time.Millisecond
	minTermWidth  = 60
	minTermHeight = 20
)

const (
	pieceEmpty    = '░'
	piecePartial  = '▒'
	pieceComplete = '█'
)

var (
	colorPrimary   = lipgloss.Color("#7B61FF")
	colorSecondary = lipgloss.Color("#04B575")
	colorAccent    = lipgloss.Color("#FF6B6B")
	colorDim       = lipgloss.Color("#626262")
	colorText      = lipgloss.Color("#FAFAFA")
	colorYellow    = lipgloss.Color("#FFD93D")
	colorCyan      = lipgloss.Color("#6FFFE9")
	colorOrange    = lipgloss.Color("#FF9F43")
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorText).
			Background(colorPrimary).
			Padding(0, 2).
			Align(lipgloss.Center)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(colorDim).
			Italic(true)

	statLabelStyle = lipgloss.NewStyle().
			Foreground(colorDim).
			Bold(true)

	statValueStyle = lipgloss.NewStyle().
			Foreground(colorText).
			Bold(true)

	speedStyle = lipgloss.NewStyle().
			Foreground(colorSecondary).
			Bold(true)

	peerStyle = lipgloss.NewStyle().
			Foreground(colorYellow).
			Bold(true)

	pieceCompleteStyle = lipgloss.NewStyle().Foreground(colorSecondary)
	pieceEmptyStyle    = lipgloss.NewStyle().Foreground(colorDim)
	piecePartialStyle  = lipgloss.NewStyle().Foreground(colorCyan)

	sectionTitleStyle = lipgloss.NewStyle().
				Foreground(colorPrimary).
				Bold(true)

	helpStyle = lipgloss.NewStyle().Foreground(colorDim)

	errorStyle = lipgloss.NewStyle().
			Foreground(colorAccent).
			Bold(true)

	completedStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorSecondary)

	pausedStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorOrange)

	filePickerTitleStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorText).
				Background(colorPrimary).
				Padding(0, 2).
				MarginBottom(1)

	overlayStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorAccent).
			Padding(1, 3).
			Align(lipgloss.Center)
)
