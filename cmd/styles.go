package cmd

import "github.com/charmbracelet/lipgloss"

var (
	wordStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFD700"))
	typeStyle    = lipgloss.NewStyle().Italic(true).Foreground(lipgloss.Color("#A78BFA"))
	headingStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#88AAFF"))
	warnStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFA500"))
)
