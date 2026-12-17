package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorPrimary   = lipgloss.Color("#7C3AED") // Vibrant violet
	colorCyan      = lipgloss.Color("#22D3EE") // Neon cyan
	colorGreen     = lipgloss.Color("#10B981") // Emerald
	colorAmber     = lipgloss.Color("#F59E0B") // Amber
	colorRed       = lipgloss.Color("#EF4444") // Coral red
	colorText      = lipgloss.Color("#F3F4F6") // Off-white
	colorSubtext   = lipgloss.Color("#9CA3AF") // Cool gray
	colorMuted     = lipgloss.Color("#6B7280") // Dim gray
	colorBorder    = lipgloss.Color("#374151") // Slate border
	colorSurface   = lipgloss.Color("#1F2937") // Highlight bg
	colorActiveRow = lipgloss.Color("#312E81") // Selected row bg

	appContainerStyle = lipgloss.NewStyle().Padding(0, 1)

	headerTitleStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#FFFFFF")).
				Background(colorPrimary).
				Padding(0, 2)

	headerSubtitleStyle = lipgloss.NewStyle().
				Foreground(colorSubtext).
				PaddingLeft(1)

	badgeAdminStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#022C22")).
			Background(colorGreen).
			Padding(0, 1)

	badgeUserStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#451A03")).
			Background(colorAmber).
			Padding(0, 1)

	pillOnStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#022C22")).
			Background(colorGreen).
			Padding(0, 1)

	pillOffStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorSubtext).
			Background(lipgloss.Color("#374151")).
			Padding(0, 1)

	pillModeStaticStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#083344")).
				Background(colorCyan).
				Padding(0, 1)

	pillModeDHCPStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorText).
				Background(lipgloss.Color("#4B5563")).
				Padding(0, 1)

	cardStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	cardTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorCyan)

	labelStyle = lipgloss.NewStyle().
			Foreground(colorSubtext)

	valueStyle = lipgloss.NewStyle().
			Foreground(colorText)

	mutedStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	keyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorCyan)

	tableHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(colorSubtext).
				BorderStyle(lipgloss.NormalBorder()).
				BorderBottom(true).
				BorderForeground(colorBorder)

	selectedRowStyle = lipgloss.NewStyle().
				Background(colorActiveRow).
				Foreground(lipgloss.Color("#FFFFFF")).
				Bold(true)

	activeDNSMarkerStyle = lipgloss.NewStyle().
				Foreground(colorGreen).
				Bold(true)

	latencyFastStyle = lipgloss.NewStyle().Foreground(colorGreen)
	latencyMidStyle  = lipgloss.NewStyle().Foreground(colorAmber)
	latencySlowStyle = lipgloss.NewStyle().Foreground(colorRed)

	statusSuccessStyle = lipgloss.NewStyle().Foreground(colorGreen).Bold(true)
	statusWarnStyle    = lipgloss.NewStyle().Foreground(colorAmber).Bold(true)
	statusErrorStyle   = lipgloss.NewStyle().Foreground(colorRed).Bold(true)
	statusInfoStyle    = lipgloss.NewStyle().Foreground(colorCyan)

	modalBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorCyan).
			Padding(1, 2)

	modalTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorCyan).
			MarginBottom(1)

	footerStyle = lipgloss.NewStyle().
			Foreground(colorSubtext)
)
