package ui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/karthi/jira-time-cli/internal/jira"
)

type pickerModel struct {
	header  string
	issues  []jira.Issue
	cursor  int
	done    bool
	aborted bool
}

func (m pickerModel) Init() tea.Cmd { return nil }

func (m pickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.issues)-1 {
				m.cursor++
			}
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

func (m pickerModel) View() string {
	if m.done || m.aborted {
		return ""
	}
	s := m.header + "\n\n"
	for i, is := range m.issues {
		cursor := "  "
		if i == m.cursor {
			cursor = "❯ "
		}
		line := fmt.Sprintf("%s%-12s %-6s %s", cursor, is.Key, TypeTag(is.Fields.IssueType.Name), is.Fields.Summary)
		if i == m.cursor {
			line = accent.Render(line)
		}
		s += line + "\n"
	}
	return s + "\n(↑/↓ move, enter select, esc cancel)\n"
}

// PickIssue shows a header (sprint name + dates) and a selectable issue list.
func PickIssue(header string, issues []jira.Issue) (jira.Issue, error) {
	if len(issues) == 0 {
		return jira.Issue{}, fmt.Errorf("no issues to pick from")
	}
	final, err := tea.NewProgram(pickerModel{header: header, issues: issues}, tea.WithInputTTY()).Run()
	if err != nil {
		return jira.Issue{}, err
	}
	m := final.(pickerModel)
	if m.aborted {
		return jira.Issue{}, ErrAborted
	}
	sel := m.issues[m.cursor]
	fmt.Printf("Issue: %s %s\n", sel.Key, sel.Fields.Summary)
	return sel, nil
}
