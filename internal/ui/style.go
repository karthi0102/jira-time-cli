package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	BoardStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("36"))  // teal
	taskStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("111")) // blue
	storyStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("77"))  // green
	bugStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("203")) // red
	leaveStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("176")) // purple
	otherStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("245")) // grey

	loggedStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("22")).Background(lipgloss.Color("194"))
	shortfallStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("88")).Background(lipgloss.Color("224"))
)

// TypeTag renders an issue type name as a short colored tag, e.g. "TASK", "BUG".
// Color is chosen by keyword match so custom Jira type names (e.g. "Sub-task",
// "Vacation", "Leave") still land in a sensible bucket.
func TypeTag(issueType string) string {
	if issueType == "" {
		return ""
	}
	tag := strings.ToUpper(issueType)
	switch {
	case strings.Contains(tag, "BUG"):
		return bugStyle.Render(tag)
	case strings.Contains(tag, "STORY"):
		return storyStyle.Render(tag)
	case strings.Contains(tag, "TASK"):
		return taskStyle.Render(tag)
	case strings.Contains(tag, "LEAVE"), strings.Contains(tag, "VACATION"), strings.Contains(tag, "PTO"), strings.Contains(tag, "TIME OFF"):
		return leaveStyle.Render(tag)
	default:
		return otherStyle.Render(tag)
	}
}

// LoggedChip renders a duration string highlighted green if it meets/exceeds
// expectedHours, red if it falls short.
func LoggedChip(label string, secs int, expectedHours float64) string {
	if float64(secs)/3600 >= expectedHours {
		return loggedStyle.Render(" " + label + " ")
	}
	return shortfallStyle.Render(" " + label + " ")
}
