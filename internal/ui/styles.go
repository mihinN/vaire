package ui

import "github.com/charmbracelet/lipgloss"

var (
	titleStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62"))
	helpStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	dimStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	headStyle      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("111"))
	cmdStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("178"))
	okStyle        = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	errStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	btnStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("111"))
	selStyle       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62"))
	linkStyle      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("215")).Background(lipgloss.Color("237"))
	tabStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("250")).Background(lipgloss.Color("236"))
	tabActiveStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62"))
)
