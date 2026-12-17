package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"

	"netctl/internal/config"
	"netctl/internal/tui"
)

func main() {
	baseDir := config.ResolveBaseDir()

	configPath := flag.String("config", filepath.Join(baseDir, "config.json"), "Path to proxy config JSON file")
	dnsPath := flag.String("dns-file", filepath.Join(baseDir, "dns-list.json"), "Path to DNS presets JSON file")
	flag.Parse()

	model := tui.NewModel(tui.WindowsBackend{}, *configPath, *dnsPath)
	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running netctl TUI: %v\n", err)
		os.Exit(1)
	}
}
