// Package ui contains the small interactive pieces of `jt log`.
package ui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/karthi/jira-time-cli/internal/dates"
)

var accent = lipgloss.NewStyle().Bold(true)

func init() {
	// Skip lipgloss's automatic terminal background-color query (OSC 11) on first
	// render. Some terminals/multiplexers answer it slowly or not at all, and the
	// query response can arrive interleaved with real keypresses and desync input
	// (arrow keys silently doing nothing). We only use Bold(), never adaptive
	// colors, so the actual background value doesn't matter.
	lipgloss.SetHasDarkBackground(true)
}

// ErrAborted is returned when the user cancels (esc / ctrl+c / q).
var ErrAborted = fmt.Errorf("aborted")

type stepperModel struct {
	date    time.Time
	done    bool
	aborted bool
}

func (m stepperModel) Init() tea.Cmd { return nil }

func (m stepperModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "left", "h":
			m.date = m.date.AddDate(0, 0, -1) // every day steps, weekends included
		case "right", "l":
			m.date = m.date.AddDate(0, 0, 1)
		case "enter":
			m.done = true
			return m, tea.Quit
		case "esc", "ctrl+c", "q":
			m.aborted = true
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m stepperModel) View() string {
	if m.done || m.aborted {
		return ""
	}
	return fmt.Sprintf("Date: ◀ %s ▶   (←/→ change day, enter confirm, esc cancel)\n",
		accent.Render(dates.DayLabel(m.date)))
}

// PickDate runs the stepper starting at `start` (usually today).
func PickDate(start time.Time) (time.Time, error) {
	final, err := tea.NewProgram(stepperModel{date: start}, tea.WithInputTTY()).Run()
	if err != nil {
		return time.Time{}, err
	}
	m := final.(stepperModel)
	if m.aborted {
		return time.Time{}, ErrAborted
	}
	fmt.Printf("Date: %s\n", dates.DayLabel(m.date))
	return m.date, nil
}
