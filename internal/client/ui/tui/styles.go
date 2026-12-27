// Package tui реализует интерактивный терминальный интерфейс пользователя GophKeeper на базе bubbletea.
package tui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/ioncode/gophkeeper/internal/domain"
)

type screenState uint8

const (
	screenAuth screenState = iota
	screenList
	screenDetail
	screenCreate
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FAFAFA")).
			Background(lipgloss.Color("#5A4FCF")).
			Padding(0, 1)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#A0A0B0"))

	selectedRowStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#7D56F4"))

	otpCodeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#04B575")).
			Border(lipgloss.RoundedBorder()).
			Padding(0, 2)

	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF5F87")).
			Bold(true)

	statusStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#888899")).
			MarginTop(1)
)

func formatItemType(t domain.ItemType) string {
	switch t {
	case domain.ItemTypeCredential:
		return "[PASS]"
	case domain.ItemTypeText:
		return "[TEXT]"
	case domain.ItemTypeBinary:
		return "[FILE]"
	case domain.ItemTypeCard:
		return "[CARD]"
	case domain.ItemTypeOTP:
		return "[OTP ]"
	default:
		return "[????]"
	}
}
