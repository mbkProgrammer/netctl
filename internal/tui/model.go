package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"netctl/internal/config"
	"netctl/internal/syswin"
)

type uiMode int

const (
	modeMain uiMode = iota
	modeFilter
	modeAddDNS
	modeEditDNS
	modeEditProxy
	modeConfirmDelete
	modePickAdapter
	modeHelp
)

type statusKind int

const (
	statusInfo statusKind = iota
	statusSuccess
	statusWarn
	statusError
)

type latencyResult struct {
	Duration time.Duration
	Err      error
}

// Async tea.Msg types
type stateLoadedMsg struct {
	proxyStatus syswin.ProxyStatus
	adapters    []syswin.NetworkAdapter
	dnsList     []config.DNSItem
	cfg         config.ProxyConfig
	err         error
	notice      string
}

type actionDoneMsg struct {
	notice      string
	kind        statusKind
	err         error
	reloadState bool
}

type latencyDoneMsg struct {
	results map[string]latencyResult
}

type relaunchDoneMsg struct {
	err error
}

// Model is the root Bubble Tea model for netctl.
type Model struct {
	backend    SystemBackend
	configPath string
	dnsPath    string

	width  int
	height int
	mode   uiMode

	isAdmin     bool
	cfg         config.ProxyConfig
	proxyStatus syswin.ProxyStatus
	adapters    []syswin.NetworkAdapter
	adapterIdx  int
	dnsList     []config.DNSItem

	// DNS table selection & scroll
	dnsCursor       int
	dnsOffset       int
	adapterPickerIx int

	// Filtering
	filterInput textinput.Model
	filterQuery string

	// Forms (Add/Edit DNS & Edit Proxy)
	formInputs []textinput.Model
	formFocus  int
	editIndex  int // index in dnsList when editing or deleting
	formErr    string

	// Latency cache keyed by Primary IP
	latencies      map[string]latencyResult
	probingLatency bool

	// Status bar & spinner
	busy       bool
	busyLabel  string
	spinner    spinner.Model
	statusMsg  string
	statusType statusKind
}

// NewModel initializes the Bubble Tea TUI model.
func NewModel(backend SystemBackend, configPath, dnsPath string) Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(colorCyan)

	fi := textinput.New()
	fi.Placeholder = "Search DNS by name, IP, or note..."
	fi.CharLimit = 64
	fi.Width = 40

	return Model{
		backend:     backend,
		configPath:  configPath,
		dnsPath:     dnsPath,
		width:       100,
		height:      30,
		mode:        modeMain,
		isAdmin:     backend.IsAdmin(),
		filterInput: fi,
		latencies:   make(map[string]latencyResult),
		spinner:     sp,
		busy:        true,
		busyLabel:   "Loading proxy & network adapters...",
		statusMsg:   "Initializing...",
		statusType:  statusInfo,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		m.loadAllCmd(""),
	)
}

func (m Model) loadAllCmd(notice string) tea.Cmd {
	return func() tea.Msg {
		cfg, cfgErr := config.LoadProxyConfig(m.configPath)
		dnsList, dnsErr := config.LoadDNSList(m.dnsPath)
		proxySt, proxyErr := m.backend.GetProxyStatus()
		adapters, adErr := m.backend.ListAdapters()

		var errs []string
		if cfgErr != nil {
			errs = append(errs, cfgErr.Error())
		}
		if dnsErr != nil {
			errs = append(errs, dnsErr.Error())
		}
		if proxyErr != nil {
			errs = append(errs, proxyErr.Error())
		}
		if adErr != nil {
			errs = append(errs, adErr.Error())
		}

		var combined error
		if len(errs) > 0 {
			combined = fmt.Errorf("%s", strings.Join(errs, "; "))
		}

		return stateLoadedMsg{
			proxyStatus: proxySt,
			adapters:    adapters,
			dnsList:     dnsList,
			cfg:         cfg,
			err:         combined,
			notice:      notice,
		}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case spinner.TickMsg:
		if m.busy || m.probingLatency {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
		return m, nil

	case stateLoadedMsg:
		m.busy = false
		m.busyLabel = ""
		m.isAdmin = m.backend.IsAdmin()
		m.cfg = msg.cfg
		m.proxyStatus = msg.proxyStatus
		m.adapters = msg.adapters
		if msg.dnsList != nil {
			m.dnsList = msg.dnsList
		}
		m.syncSelectedAdapter()
		m.clampDNSCursor()

		if msg.err != nil {
			m.setStatus("Warning: "+msg.err.Error(), statusWarn)
		} else if msg.notice != "" {
			m.setStatus(msg.notice, statusSuccess)
		} else if m.statusMsg == "Initializing..." {
			if m.isAdmin {
				m.setStatus("Ready · Admin privileges active", statusSuccess)
			} else {
				m.setStatus("Ready · Proxy toggle works now; press 'u' to relaunch as Admin for DNS changes", statusInfo)
			}
		}
		return m, nil

	case actionDoneMsg:
		m.busy = false
		m.busyLabel = ""
		if msg.err != nil {
			m.setStatus(msg.err.Error(), statusError)
			return m, nil
		}
		if msg.reloadState {
			m.busy = true
			m.busyLabel = "Refreshing status..."
			return m, tea.Batch(m.spinner.Tick, m.loadAllCmd(msg.notice))
		}
		m.setStatus(msg.notice, msg.kind)
		return m, nil

	case latencyDoneMsg:
		m.probingLatency = false
		for ip, res := range msg.results {
			m.latencies[ip] = res
		}
		m.setStatus(fmt.Sprintf("Latency probe completed for %d DNS servers", len(msg.results)), statusSuccess)
		return m, nil

	case relaunchDoneMsg:
		if msg.err != nil {
			m.setStatus(msg.err.Error(), statusError)
			return m, nil
		}
		return m, tea.Quit

	case tea.KeyMsg:
		// Global Ctrl+C always exits cleanly.
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}

		switch m.mode {
		case modeMain:
			return m.updateMainKeys(msg)
		case modeFilter:
			return m.updateFilterKeys(msg)
		case modeAddDNS, modeEditDNS:
			return m.updateDNSFormKeys(msg)
		case modeEditProxy:
			return m.updateProxyFormKeys(msg)
		case modeConfirmDelete:
			return m.updateDeleteConfirmKeys(msg)
		case modePickAdapter:
			return m.updateAdapterPickerKeys(msg)
		case modeHelp:
			if msg.String() == "esc" || msg.String() == "?" || msg.String() == "q" || msg.String() == "enter" {
				m.mode = modeMain
			}
			return m, nil
		}
	}

	return m, nil
}

func (m Model) updateMainKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	filtered := m.filteredDNSIndices()

	switch key {
	case "q":
		return m, tea.Quit

	case "?":
		m.mode = modeHelp
		return m, nil

	case "up", "k":
		if m.dnsCursor > 0 {
			m.dnsCursor--
			m.ensureCursorVisible()
		}
		return m, nil

	case "down", "j":
		if m.dnsCursor < len(filtered)-1 {
			m.dnsCursor++
			m.ensureCursorVisible()
		}
		return m, nil

	case "pgup":
		m.dnsCursor -= 5
		if m.dnsCursor < 0 {
			m.dnsCursor = 0
		}
		m.ensureCursorVisible()
		return m, nil

	case "pgdown":
		m.dnsCursor += 5
		if m.dnsCursor >= len(filtered) {
			m.dnsCursor = max(0, len(filtered)-1)
		}
		m.ensureCursorVisible()
		return m, nil

	case "home", "g":
		m.dnsCursor = 0
		m.dnsOffset = 0
		return m, nil

	case "end", "G":
		if len(filtered) > 0 {
			m.dnsCursor = len(filtered) - 1
			m.ensureCursorVisible()
		}
		return m, nil

	case "left", "h", "[":
		if len(m.adapters) > 1 {
			m.adapterIdx = (m.adapterIdx - 1 + len(m.adapters)) % len(m.adapters)
			m.persistSelectedAdapter()
			m.setStatus("Switched adapter to "+m.currentAdapter().Name, statusInfo)
		}
		return m, nil

	case "right", "l", "]":
		if len(m.adapters) > 1 {
			m.adapterIdx = (m.adapterIdx + 1) % len(m.adapters)
			m.persistSelectedAdapter()
			m.setStatus("Switched adapter to "+m.currentAdapter().Name, statusInfo)
		}
		return m, nil

	case "a":
		if len(m.adapters) == 0 {
			m.setStatus("No network adapters found", statusWarn)
			return m, nil
		}
		m.adapterPickerIx = m.adapterIdx
		m.mode = modePickAdapter
		return m, nil

	case "p", " ":
		if m.busy {
			return m, nil
		}
		target := !(m.proxyStatus.EnvEnabled && m.proxyStatus.SystemEnabled)
		return m.runToggleBothProxies(target)

	case "e":
		if m.busy {
			return m, nil
		}
		return m.runToggleEnvProxy(!m.proxyStatus.EnvEnabled)

	case "s":
		if m.busy {
			return m, nil
		}
		return m.runToggleSystemProxy(!m.proxyStatus.SystemEnabled)

	case "c":
		m.openProxyForm()
		return m, textinput.Blink

	case "enter":
		if m.busy {
			return m, nil
		}
		if len(filtered) == 0 {
			m.setStatus("No DNS preset selected", statusWarn)
			return m, nil
		}
		item := m.dnsList[filtered[m.dnsCursor]]
		return m.runApplyDNS(item)

	case "d":
		if m.busy {
			return m, nil
		}
		return m.runResetDHCP()

	case "f":
		if m.busy {
			return m, nil
		}
		return m.runFlushDNS()

	case "n":
		m.openDNSForm(modeAddDNS, -1, config.DNSItem{})
		return m, textinput.Blink

	case "m", "E":
		if len(filtered) == 0 {
			m.setStatus("No DNS entry to edit", statusWarn)
			return m, nil
		}
		idx := filtered[m.dnsCursor]
		m.openDNSForm(modeEditDNS, idx, m.dnsList[idx])
		return m, textinput.Blink

	case "x", "delete":
		if len(filtered) == 0 {
			m.setStatus("No DNS entry to delete", statusWarn)
			return m, nil
		}
		m.editIndex = filtered[m.dnsCursor]
		m.mode = modeConfirmDelete
		return m, nil

	case "/":
		m.mode = modeFilter
		m.filterInput.SetValue(m.filterQuery)
		m.filterInput.Focus()
		return m, textinput.Blink

	case "esc":
		if m.filterQuery != "" {
			m.filterQuery = ""
			m.filterInput.SetValue("")
			m.dnsCursor = 0
			m.dnsOffset = 0
			m.setStatus("Cleared DNS search filter", statusInfo)
		}
		return m, nil

	case "t":
		if m.probingLatency {
			return m, nil
		}
		return m.runProbeLatencies()

	case "r":
		if m.busy {
			return m, nil
		}
		m.busy = true
		m.busyLabel = "Reloading config, dns-list.json & system state..."
		return m, tea.Batch(m.spinner.Tick, m.loadAllCmd("Reloaded files & refreshed live status"))

	case "u":
		if m.isAdmin {
			m.setStatus("Already running as Administrator", statusInfo)
			return m, nil
		}
		m.setStatus("Requesting Administrator privileges (UAC)...", statusInfo)
		return m, func() tea.Msg {
			return relaunchDoneMsg{err: m.backend.RelaunchAsAdmin()}
		}
	}

	return m, nil
}

func (m Model) updateFilterKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m.filterQuery = strings.TrimSpace(m.filterInput.Value())
		m.filterInput.Blur()
		m.mode = modeMain
		m.clampDNSCursor()
		return m, nil
	case "esc":
		m.filterQuery = ""
		m.filterInput.SetValue("")
		m.filterInput.Blur()
		m.mode = modeMain
		m.clampDNSCursor()
		return m, nil
	}

	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.filterQuery = strings.TrimSpace(m.filterInput.Value())
	m.clampDNSCursor()
	return m, cmd
}

func (m *Model) openDNSForm(mode uiMode, editIdx int, existing config.DNSItem) {
	m.mode = mode
	m.editIndex = editIdx
	m.formErr = ""
	m.formFocus = 0

	placeholders := []string{
		"e.g. Cloudflare",
		"e.g. 1.1.1.1",
		"e.g. 1.0.0.1 (optional)",
		"e.g. Fast privacy DNS (optional)",
	}
	values := []string{existing.Name, existing.Primary, existing.Secondary, existing.Note}

	m.formInputs = make([]textinput.Model, 4)
	for i := range m.formInputs {
		ti := textinput.New()
		ti.Placeholder = placeholders[i]
		ti.SetValue(values[i])
		ti.CharLimit = 96
		ti.Width = 44
		if i == 0 {
			ti.Focus()
		}
		m.formInputs[i] = ti
	}
}

func (m Model) updateDNSFormKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeMain
		m.formErr = ""
		return m, nil

	case "tab", "down":
		m.cycleFormFocus(1)
		return m, nil

	case "shift+tab", "up":
		m.cycleFormFocus(-1)
		return m, nil

	case "ctrl+s":
		return m.submitDNSForm()

	case "enter":
		if m.formFocus < len(m.formInputs)-1 {
			m.cycleFormFocus(1)
			return m, nil
		}
		return m.submitDNSForm()
	}

	var cmd tea.Cmd
	m.formInputs[m.formFocus], cmd = m.formInputs[m.formFocus].Update(msg)
	return m, cmd
}

func (m Model) submitDNSForm() (tea.Model, tea.Cmd) {
	item := config.DNSItem{
		Name:      strings.TrimSpace(m.formInputs[0].Value()),
		Primary:   strings.TrimSpace(m.formInputs[1].Value()),
		Secondary: strings.TrimSpace(m.formInputs[2].Value()),
		Note:      strings.TrimSpace(m.formInputs[3].Value()),
	}
	if err := config.ValidateDNSItem(item); err != nil {
		m.formErr = err.Error()
		return m, nil
	}

	updated := make([]config.DNSItem, len(m.dnsList))
	copy(updated, m.dnsList)

	var verb string
	if m.mode == modeAddDNS {
		updated = append(updated, item)
		verb = "Added"
	} else if m.editIndex >= 0 && m.editIndex < len(updated) {
		updated[m.editIndex] = item
		verb = "Updated"
	}

	if err := config.SaveDNSList(m.dnsPath, updated); err != nil {
		m.formErr = "Failed saving file: " + err.Error()
		return m, nil
	}

	m.dnsList = updated
	if m.mode == modeAddDNS {
		m.filterQuery = ""
		m.filterInput.SetValue("")
		m.dnsCursor = len(m.dnsList) - 1
		m.ensureCursorVisible()
	}
	m.mode = modeMain
	m.formErr = ""
	m.setStatus(fmt.Sprintf("%s %q (%s) and saved to %s", verb, item.Name, item.Primary, filepath.Base(m.dnsPath)), statusSuccess)
	return m, nil
}

func (m *Model) openProxyForm() {
	m.mode = modeEditProxy
	m.formErr = ""
	m.formFocus = 0

	placeholders := []string{
		"http://127.0.0.1:10808",
		"socks5://127.0.0.1:10808",
		"127.0.0.1:10808",
		"localhost;127.0.0.1;<local>",
	}
	values := []string{
		m.cfg.HTTPProxy,
		m.cfg.AllProxy,
		m.cfg.SystemProxyServer,
		m.cfg.SystemProxyOverride,
	}

	m.formInputs = make([]textinput.Model, 4)
	for i := range m.formInputs {
		ti := textinput.New()
		ti.Placeholder = placeholders[i]
		ti.SetValue(values[i])
		ti.CharLimit = 256
		ti.Width = 50
		if i == 0 {
			ti.Focus()
		}
		m.formInputs[i] = ti
	}
}

func (m Model) updateProxyFormKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeMain
		m.formErr = ""
		return m, nil

	case "tab", "down":
		m.cycleFormFocus(1)
		return m, nil

	case "shift+tab", "up":
		m.cycleFormFocus(-1)
		return m, nil

	case "ctrl+s":
		return m.submitProxyForm()

	case "enter":
		if m.formFocus < len(m.formInputs)-1 {
			m.cycleFormFocus(1)
			return m, nil
		}
		return m.submitProxyForm()
	}

	var cmd tea.Cmd
	m.formInputs[m.formFocus], cmd = m.formInputs[m.formFocus].Update(msg)
	return m, cmd
}

func (m Model) submitProxyForm() (tea.Model, tea.Cmd) {
	httpVal := strings.TrimSpace(m.formInputs[0].Value())
	allVal := strings.TrimSpace(m.formInputs[1].Value())
	sysVal := strings.TrimSpace(m.formInputs[2].Value())
	bypassVal := strings.TrimSpace(m.formInputs[3].Value())

	if httpVal == "" && allVal == "" && sysVal == "" {
		m.formErr = "At least one proxy address must be provided"
		return m, nil
	}

	newCfg := m.cfg
	newCfg.HTTPProxy = httpVal
	newCfg.HTTPSProxy = httpVal
	newCfg.AllProxy = allVal
	newCfg.SystemProxyServer = sysVal
	newCfg.SystemProxyOverride = bypassVal

	if err := config.SaveProxyConfig(m.configPath, newCfg); err != nil {
		m.formErr = "Failed saving config: " + err.Error()
		return m, nil
	}

	m.cfg = newCfg
	m.mode = modeMain
	m.formErr = ""

	// If proxy is currently active, re-apply updated addresses immediately.
	envOn := m.proxyStatus.EnvEnabled
	sysOn := m.proxyStatus.SystemEnabled
	if envOn || sysOn {
		m.busy = true
		m.busyLabel = "Saving & re-applying active proxy settings..."
		return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
			if envOn {
				if err := m.backend.SetEnvProxy(true, newCfg); err != nil {
					return actionDoneMsg{err: err}
				}
			}
			if sysOn {
				if err := m.backend.SetSystemProxy(true, newCfg); err != nil {
					return actionDoneMsg{err: err}
				}
			}
			return actionDoneMsg{
				notice:      "Saved config.json and re-applied active proxy settings",
				kind:        statusSuccess,
				reloadState: true,
			}
		})
	}

	m.setStatus("Saved proxy settings to "+filepath.Base(m.configPath), statusSuccess)
	return m, nil
}

func (m Model) updateDeleteConfirmKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y", "enter":
		if m.editIndex >= 0 && m.editIndex < len(m.dnsList) {
			removed := m.dnsList[m.editIndex]
			updated := append([]config.DNSItem{}, m.dnsList[:m.editIndex]...)
			updated = append(updated, m.dnsList[m.editIndex+1:]...)
			if err := config.SaveDNSList(m.dnsPath, updated); err != nil {
				m.setStatus("Failed saving DNS list: "+err.Error(), statusError)
			} else {
				m.dnsList = updated
				m.clampDNSCursor()
				m.setStatus(fmt.Sprintf("Deleted %q from %s", removed.Name, filepath.Base(m.dnsPath)), statusSuccess)
			}
		}
		m.mode = modeMain
		return m, nil

	case "n", "N", "esc":
		m.mode = modeMain
		return m, nil
	}
	return m, nil
}

func (m Model) updateAdapterPickerKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.mode = modeMain
		return m, nil
	case "up", "k":
		if m.adapterPickerIx > 0 {
			m.adapterPickerIx--
		}
		return m, nil
	case "down", "j":
		if m.adapterPickerIx < len(m.adapters)-1 {
			m.adapterPickerIx++
		}
		return m, nil
	case "enter":
		if m.adapterPickerIx >= 0 && m.adapterPickerIx < len(m.adapters) {
			m.adapterIdx = m.adapterPickerIx
			m.persistSelectedAdapter()
			m.setStatus("Selected adapter: "+m.currentAdapter().Name, statusSuccess)
		}
		m.mode = modeMain
		return m, nil
	}
	return m, nil
}

func (m *Model) cycleFormFocus(delta int) {
	m.formInputs[m.formFocus].Blur()
	m.formFocus = (m.formFocus + delta + len(m.formInputs)) % len(m.formInputs)
	m.formInputs[m.formFocus].Focus()
}

// --- Async Commands ---

func (m Model) runToggleBothProxies(enable bool) (tea.Model, tea.Cmd) {
	m.busy = true
	if enable {
		m.busyLabel = "Enabling Env & System Proxy..."
	} else {
		m.busyLabel = "Disabling Env & System Proxy..."
	}
	cfg := m.cfg
	return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
		if err := m.backend.SetBothProxies(enable, cfg); err != nil {
			return actionDoneMsg{err: err}
		}
		notice := "Proxy DISABLED (Env + Windows System Proxy)"
		if enable {
			notice = fmt.Sprintf("Proxy ENABLED (Env: %s | System: %s) · New terminals inherit Env vars", cfg.HTTPProxy, cfg.SystemProxyServer)
		}
		return actionDoneMsg{notice: notice, kind: statusSuccess, reloadState: true}
	})
}

func (m Model) runToggleEnvProxy(enable bool) (tea.Model, tea.Cmd) {
	m.busy = true
	if enable {
		m.busyLabel = "Enabling Env Proxy..."
	} else {
		m.busyLabel = "Disabling Env Proxy..."
	}
	cfg := m.cfg
	return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
		if err := m.backend.SetEnvProxy(enable, cfg); err != nil {
			return actionDoneMsg{err: err}
		}
		notice := "Environment proxy DISABLED (HTTP_PROXY / HTTPS_PROXY / ALL_PROXY cleared)"
		if enable {
			notice = fmt.Sprintf("Environment proxy ENABLED (%s) · Restart terminals to inherit", cfg.HTTPProxy)
		}
		return actionDoneMsg{notice: notice, kind: statusSuccess, reloadState: true}
	})
}

func (m Model) runToggleSystemProxy(enable bool) (tea.Model, tea.Cmd) {
	m.busy = true
	if enable {
		m.busyLabel = "Enabling Windows System Proxy..."
	} else {
		m.busyLabel = "Disabling Windows System Proxy..."
	}
	cfg := m.cfg
	return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
		if err := m.backend.SetSystemProxy(enable, cfg); err != nil {
			return actionDoneMsg{err: err}
		}
		notice := "Windows System Proxy (WinINET) DISABLED"
		if enable {
			notice = fmt.Sprintf("Windows System Proxy (WinINET) ENABLED (%s)", cfg.SystemProxyServer)
		}
		return actionDoneMsg{notice: notice, kind: statusSuccess, reloadState: true}
	})
}

func (m Model) runApplyDNS(item config.DNSItem) (tea.Model, tea.Cmd) {
	ad := m.currentAdapter()
	if ad == nil {
		m.setStatus("No network adapter available", statusError)
		return m, nil
	}
	m.busy = true
	m.busyLabel = fmt.Sprintf("Applying %s DNS to %s...", item.Name, ad.Name)
	adapterName := ad.Name
	return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
		if err := m.backend.SetDNS(adapterName, item.Primary, item.Secondary); err != nil {
			return actionDoneMsg{err: err}
		}
		_ = m.backend.FlushDNS()
		pair := item.Primary
		if item.Secondary != "" {
			pair += ", " + item.Secondary
		}
		return actionDoneMsg{
			notice:      fmt.Sprintf("Applied %s (%s) to %s & flushed DNS cache", item.Name, pair, adapterName),
			kind:        statusSuccess,
			reloadState: true,
		}
	})
}

func (m Model) runResetDHCP() (tea.Model, tea.Cmd) {
	ad := m.currentAdapter()
	if ad == nil {
		m.setStatus("No network adapter available", statusError)
		return m, nil
	}
	m.busy = true
	m.busyLabel = fmt.Sprintf("Resetting %s DNS to DHCP...", ad.Name)
	adapterName := ad.Name
	return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
		if err := m.backend.SetDHCP(adapterName); err != nil {
			return actionDoneMsg{err: err}
		}
		_ = m.backend.FlushDNS()
		return actionDoneMsg{
			notice:      fmt.Sprintf("Reset %s DNS to Automatic (DHCP) & flushed cache", adapterName),
			kind:        statusSuccess,
			reloadState: true,
		}
	})
}

func (m Model) runFlushDNS() (tea.Model, tea.Cmd) {
	m.busy = true
	m.busyLabel = "Flushing Windows DNS cache..."
	return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
		if err := m.backend.FlushDNS(); err != nil {
			return actionDoneMsg{err: err}
		}
		return actionDoneMsg{
			notice: "Windows DNS resolver cache flushed",
			kind:   statusSuccess,
		}
	})
}

func (m Model) runProbeLatencies() (tea.Model, tea.Cmd) {
	if len(m.dnsList) == 0 {
		m.setStatus("No DNS entries to test", statusWarn)
		return m, nil
	}
	m.probingLatency = true
	m.setStatus("Probing DNS latency (UDP :53)...", statusInfo)

	ips := make([]string, 0, len(m.dnsList))
	seen := make(map[string]bool)
	for _, item := range m.dnsList {
		if item.Primary != "" && !seen[item.Primary] {
			seen[item.Primary] = true
			ips = append(ips, item.Primary)
		}
	}

	return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
		results := make(map[string]latencyResult, len(ips))
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, ip := range ips {
			wg.Add(1)
			go func(target string) {
				defer wg.Done()
				dur, err := m.backend.ProbeDNSLatency(target, 1500*time.Millisecond)
				mu.Lock()
				results[target] = latencyResult{Duration: dur, Err: err}
				mu.Unlock()
			}(ip)
		}
		wg.Wait()
		return latencyDoneMsg{results: results}
	})
}

// --- Helpers ---

func (m *Model) setStatus(msg string, kind statusKind) {
	m.statusMsg = msg
	m.statusType = kind
}

func (m *Model) syncSelectedAdapter() {
	if len(m.adapters) == 0 {
		m.adapterIdx = 0
		return
	}
	if m.cfg.SelectedAdapter != "" {
		for i, ad := range m.adapters {
			if strings.EqualFold(ad.Name, m.cfg.SelectedAdapter) {
				m.adapterIdx = i
				return
			}
		}
	}
	if m.adapterIdx >= len(m.adapters) {
		m.adapterIdx = 0
	}
}

func (m *Model) persistSelectedAdapter() {
	ad := m.currentAdapter()
	if ad == nil {
		return
	}
	m.cfg.SelectedAdapter = ad.Name
	_ = config.SaveProxyConfig(m.configPath, m.cfg)
}

func (m Model) currentAdapter() *syswin.NetworkAdapter {
	if len(m.adapters) == 0 || m.adapterIdx < 0 || m.adapterIdx >= len(m.adapters) {
		return nil
	}
	ad := m.adapters[m.adapterIdx]
	return &ad
}

func (m Model) filteredDNSIndices() []int {
	if m.filterQuery == "" {
		res := make([]int, len(m.dnsList))
		for i := range m.dnsList {
			res[i] = i
		}
		return res
	}
	q := strings.ToLower(m.filterQuery)
	var res []int
	for i, item := range m.dnsList {
		if strings.Contains(strings.ToLower(item.Name), q) ||
			strings.Contains(strings.ToLower(item.Primary), q) ||
			strings.Contains(strings.ToLower(item.Secondary), q) ||
			strings.Contains(strings.ToLower(item.Note), q) {
			res = append(res, i)
		}
	}
	return res
}

func (m *Model) clampDNSCursor() {
	n := len(m.filteredDNSIndices())
	if n == 0 {
		m.dnsCursor = 0
		m.dnsOffset = 0
		return
	}
	if m.dnsCursor >= n {
		m.dnsCursor = n - 1
	}
	if m.dnsCursor < 0 {
		m.dnsCursor = 0
	}
	m.ensureCursorVisible()
}

func (m *Model) ensureCursorVisible() {
	visible := m.dnsVisibleRows()
	if m.dnsCursor < m.dnsOffset {
		m.dnsOffset = m.dnsCursor
	}
	if m.dnsCursor >= m.dnsOffset+visible {
		m.dnsOffset = m.dnsCursor - visible + 1
	}
	if m.dnsOffset < 0 {
		m.dnsOffset = 0
	}
}

func (m Model) dnsVisibleRows() int {
	// Reserve vertical space for header, top cards, panel chrome, status, and footer.
	reserved := 17
	if m.width < 88 {
		reserved = 24
	}
	rows := m.height - reserved
	if rows < 4 {
		return 4
	}
	if rows > 20 {
		return 20
	}
	return rows
}

func (m Model) matchesActiveDNS(item config.DNSItem) bool {
	ad := m.currentAdapter()
	if ad == nil || ad.IsDHCP || len(ad.DNSServers) == 0 {
		return false
	}
	if ad.DNSServers[0] != item.Primary {
		return false
	}
	if item.Secondary == "" {
		return len(ad.DNSServers) == 1
	}
	return len(ad.DNSServers) >= 2 && ad.DNSServers[1] == item.Secondary
}

// --- Rendering ---

func (m Model) View() string {
	innerWidth := m.width - 2
	if innerWidth < 60 {
		innerWidth = 60
	}

	switch m.mode {
	case modeAddDNS, modeEditDNS:
		return appContainerStyle.Render(m.renderHeader(innerWidth) + "\n\n" + m.renderDNSFormModal())
	case modeEditProxy:
		return appContainerStyle.Render(m.renderHeader(innerWidth) + "\n\n" + m.renderProxyFormModal())
	case modeConfirmDelete:
		return appContainerStyle.Render(m.renderHeader(innerWidth) + "\n\n" + m.renderDeleteModal())
	case modePickAdapter:
		return appContainerStyle.Render(m.renderHeader(innerWidth) + "\n\n" + m.renderAdapterPickerModal())
	case modeHelp:
		return appContainerStyle.Render(m.renderHeader(innerWidth) + "\n\n" + m.renderHelpModal())
	}

	var sections []string
	sections = append(sections, m.renderHeader(innerWidth))
	sections = append(sections, m.renderTopCards(innerWidth))
	sections = append(sections, m.renderDNSPanel(innerWidth))
	sections = append(sections, m.renderStatusBar())
	sections = append(sections, m.renderFooter())

	return appContainerStyle.Render(strings.Join(sections, "\n"))
}

func (m Model) renderHeader(width int) string {
	left := headerTitleStyle.Render("NETCTL") + headerSubtitleStyle.Render("Windows Proxy & DNS TUI")
	var right string
	if m.isAdmin {
		right = badgeAdminStyle.Render("ADMIN")
	} else {
		right = badgeUserStyle.Render("STANDARD USER · [u] Admin")
	}
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) renderTopCards(width int) string {
	if width >= 88 {
		leftW := (width - 2) / 2
		rightW := width - 2 - leftW
		leftCard := m.renderProxyCard(leftW)
		rightCard := m.renderAdapterCard(rightW)
		return lipgloss.JoinHorizontal(lipgloss.Top, leftCard, "  ", rightCard)
	}
	return m.renderProxyCard(width) + "\n" + m.renderAdapterCard(width)
}

func (m Model) renderProxyCard(cardWidth int) string {
	contentW := cardWidth - 4
	if contentW < 28 {
		contentW = 28
	}

	envPill := pillOffStyle.Render("OFF")
	envDetail := mutedStyle.Render("not set (" + truncate(m.cfg.HTTPProxy, contentW-18) + ")")
	if m.proxyStatus.EnvEnabled {
		envPill = pillOnStyle.Render("ON ")
		activeAddr := m.proxyStatus.HTTPProxy
		if activeAddr == "" {
			activeAddr = m.proxyStatus.AllProxy
		}
		envDetail = valueStyle.Render(truncate(activeAddr, contentW-18))
	}

	sysPill := pillOffStyle.Render("OFF")
	sysDetail := mutedStyle.Render("disabled (" + truncate(m.cfg.SystemProxyServer, contentW-20) + ")")
	if m.proxyStatus.SystemEnabled {
		sysPill = pillOnStyle.Render("ON ")
		sysDetail = valueStyle.Render(truncate(m.proxyStatus.SystemServer, contentW-18))
	}

	socksLabel := m.cfg.AllProxy
	if m.proxyStatus.EnvEnabled && m.proxyStatus.AllProxy != "" {
		socksLabel = m.proxyStatus.AllProxy
	}

	lines := []string{
		cardTitleStyle.Render("PROXY CONTROL"),
		fmt.Sprintf("%s %s  %s", labelStyle.Render("Env Vars  "), envPill, envDetail),
		fmt.Sprintf("%s %s  %s", labelStyle.Render("WinINET   "), sysPill, sysDetail),
		fmt.Sprintf("%s %s", labelStyle.Render("ALL_PROXY "), mutedStyle.Render(truncate(socksLabel, contentW-11))),
		fmt.Sprintf("%s %s  %s %s  %s %s  %s %s",
			keyStyle.Render("[p]"), labelStyle.Render("Both"),
			keyStyle.Render("[e]"), labelStyle.Render("Env"),
			keyStyle.Render("[s]"), labelStyle.Render("Sys"),
			keyStyle.Render("[c]"), labelStyle.Render("Config"),
		),
	}

	return cardStyle.Width(cardWidth - 2).Render(strings.Join(lines, "\n"))
}

func (m Model) renderAdapterCard(cardWidth int) string {
	contentW := cardWidth - 4
	if contentW < 28 {
		contentW = 28
	}

	ad := m.currentAdapter()
	if ad == nil {
		lines := []string{
			cardTitleStyle.Render("NETWORK ADAPTER"),
			mutedStyle.Render("No active IPv4 network adapters detected."),
			"",
			"",
			fmt.Sprintf("%s %s  %s %s", keyStyle.Render("[r]"), labelStyle.Render("Reload"), keyStyle.Render("[f]"), labelStyle.Render("Flush DNS")),
		}
		return cardStyle.Width(cardWidth - 2).Render(strings.Join(lines, "\n"))
	}

	title := fmt.Sprintf("NETWORK ADAPTER (%d/%d)", m.adapterIdx+1, len(m.adapters))
	statusDot := statusWarnStyle.Render("○ " + ad.Status)
	if ad.IsUp {
		statusDot = statusSuccessStyle.Render("● Up")
	}

	modePill := pillModeStaticStyle.Render("STATIC")
	if ad.IsDHCP {
		modePill = pillModeDHCPStyle.Render("DHCP")
	}

	dnsText := "(none)"
	if len(ad.DNSServers) > 0 {
		dnsText = strings.Join(ad.DNSServers, ", ")
	}

	lines := []string{
		cardTitleStyle.Render(title),
		fmt.Sprintf("%s  %s", valueStyle.Bold(true).Render(truncate(ad.Name, contentW-12)), statusDot),
		mutedStyle.Render(truncate(ad.Description, contentW)),
		fmt.Sprintf("%s %s  %s", labelStyle.Render("DNS "), modePill, valueStyle.Render(truncate(dnsText, contentW-14))),
		fmt.Sprintf("%s %s  %s %s  %s %s  %s %s",
			keyStyle.Render("[←/→]"), labelStyle.Render("Switch"),
			keyStyle.Render("[a]"), labelStyle.Render("List"),
			keyStyle.Render("[d]"), labelStyle.Render("DHCP"),
			keyStyle.Render("[f]"), labelStyle.Render("Flush"),
		),
	}

	return cardStyle.Width(cardWidth - 2).Render(strings.Join(lines, "\n"))
}

func (m Model) renderDNSPanel(width int) string {
	contentW := width - 4
	if contentW < 54 {
		contentW = 54
	}

	filtered := m.filteredDNSIndices()

	// Panel title + file info + optional filter bar
	fileLabel := filepath.Base(m.dnsPath)
	title := cardTitleStyle.Render(fmt.Sprintf("DNS PRESETS · %s (%d/%d)", fileLabel, len(filtered), len(m.dnsList)))
	var headerExtra string
	if m.mode == modeFilter {
		headerExtra = "  " + keyStyle.Render("/") + " " + m.filterInput.View()
	} else if m.filterQuery != "" {
		headerExtra = "  " + statusInfoStyle.Render(fmt.Sprintf("filter: %q [esc clear]", m.filterQuery))
	} else if m.probingLatency {
		headerExtra = "  " + m.spinner.View() + " " + statusInfoStyle.Render("probing latency...")
	}

	// Column widths
	nameW := 20
	ipW := 16
	latW := 10
	noteW := contentW - (4 + nameW + ipW + ipW + latW + 4)
	if noteW < 10 {
		noteW = 10
		nameW = max(12, contentW-(4+ipW+ipW+latW+noteW+4))
	}

	colHeader := fmt.Sprintf("  %-*s %-*s %-*s %-*s %s",
		nameW, "NAME",
		ipW, "PRIMARY",
		ipW, "SECONDARY",
		latW, "PING",
		"NOTE",
	)

	var rows []string
	rows = append(rows, title+headerExtra)
	rows = append(rows, tableHeaderStyle.Width(contentW).Render(colHeader))

	visible := m.dnsVisibleRows()
	if len(filtered) == 0 {
		rows = append(rows, mutedStyle.Render("  No DNS presets match. Press [n] to add one or [esc] to clear filter."))
	} else {
		end := min(len(filtered), m.dnsOffset+visible)
		for rowPos := m.dnsOffset; rowPos < end; rowPos++ {
			idx := filtered[rowPos]
			item := m.dnsList[idx]
			isSel := rowPos == m.dnsCursor
			isActive := m.matchesActiveDNS(item)

			prefix := "  "
			if isSel && isActive {
				prefix = "▸★"
			} else if isSel {
				prefix = "▸ "
			} else if isActive {
				prefix = " ★"
			}

			sec := item.Secondary
			if sec == "" {
				sec = "—"
			}

			latStr, latStyled := m.formatLatency(item.Primary, latW)

			if isSel {
				line := fmt.Sprintf("%s%-*s %-*s %-*s %-*s %s",
					prefix,
					nameW, truncate(item.Name, nameW),
					ipW, truncate(item.Primary, ipW),
					ipW, truncate(sec, ipW),
					latW, latStr,
					truncate(item.Note, noteW),
				)
				rows = append(rows, selectedRowStyle.Width(contentW).Render(line))
			} else {
				prefixRendered := prefix
				if isActive {
					prefixRendered = activeDNSMarkerStyle.Render(prefix)
				}
				line := fmt.Sprintf("%s%-*s %-*s %-*s %s %s",
					prefixRendered,
					nameW, truncate(item.Name, nameW),
					ipW, truncate(item.Primary, ipW),
					ipW, truncate(sec, ipW),
					latStyled,
					mutedStyle.Render(truncate(item.Note, noteW)),
				)
				rows = append(rows, line)
			}
		}

		if len(filtered) > visible {
			scrollInfo := mutedStyle.Render(fmt.Sprintf("  Showing %d-%d of %d (↑/↓ to scroll)", m.dnsOffset+1, end, len(filtered)))
			rows = append(rows, scrollInfo)
		}
	}

	actionRow := fmt.Sprintf("%s %s  %s %s  %s %s  %s %s  %s %s  %s %s",
		keyStyle.Render("[Enter]"), labelStyle.Render("Apply DNS"),
		keyStyle.Render("[n]"), labelStyle.Render("Add"),
		keyStyle.Render("[m]"), labelStyle.Render("Edit"),
		keyStyle.Render("[x]"), labelStyle.Render("Delete"),
		keyStyle.Render("[t]"), labelStyle.Render("Ping All"),
		keyStyle.Render("[/]"), labelStyle.Render("Search"),
	)
	rows = append(rows, "", actionRow)

	return cardStyle.Width(width - 2).Render(strings.Join(rows, "\n"))
}

func (m Model) formatLatency(ip string, width int) (plain string, styled string) {
	res, ok := m.latencies[ip]
	if !ok {
		plain = "—"
		return plain, mutedStyle.Render(fmt.Sprintf("%-*s", width, plain))
	}
	if res.Err != nil {
		plain = "timeout"
		return plain, latencySlowStyle.Render(fmt.Sprintf("%-*s", width, plain))
	}
	ms := res.Duration.Milliseconds()
	if ms < 1 {
		ms = 1
	}
	plain = fmt.Sprintf("%d ms", ms)
	padded := fmt.Sprintf("%-*s", width, plain)
	switch {
	case ms < 60:
		return plain, latencyFastStyle.Render(padded)
	case ms < 150:
		return plain, latencyMidStyle.Render(padded)
	default:
		return plain, latencySlowStyle.Render(padded)
	}
}

func (m Model) renderStatusBar() string {
	if m.busy {
		return fmt.Sprintf(" %s %s", m.spinner.View(), statusInfoStyle.Render(m.busyLabel))
	}
	switch m.statusType {
	case statusSuccess:
		return " " + statusSuccessStyle.Render("✓ "+m.statusMsg)
	case statusWarn:
		return " " + statusWarnStyle.Render("⚠ "+m.statusMsg)
	case statusError:
		return " " + statusErrorStyle.Render("✗ "+m.statusMsg)
	default:
		return " " + statusInfoStyle.Render("• "+m.statusMsg)
	}
}

func (m Model) renderFooter() string {
	items := []string{
		keyStyle.Render("[p]") + " Proxy",
		keyStyle.Render("[Enter]") + " Set DNS",
		keyStyle.Render("[d]") + " DHCP",
		keyStyle.Render("[r]") + " Reload",
		keyStyle.Render("[?]") + " Help",
		keyStyle.Render("[q]") + " Quit",
	}
	if !m.isAdmin {
		items = append(items[:4], append([]string{keyStyle.Render("[u]") + " Admin"}, items[4:]...)...)
	}
	return " " + footerStyle.Render(strings.Join(items, "  ·  "))
}

// --- Modals ---

func (m Model) renderDNSFormModal() string {
	title := "ADD NEW DNS ENTRY (dns-list.json)"
	if m.mode == modeEditDNS {
		title = "EDIT DNS ENTRY (dns-list.json)"
	}
	labels := []string{"Name", "Primary IPv4", "Secondary IPv4", "Note"}

	var lines []string
	lines = append(lines, modalTitleStyle.Render(title))
	for i, lbl := range labels {
		prefix := "  "
		if i == m.formFocus {
			prefix = keyStyle.Render("▸ ")
		}
		lines = append(lines, fmt.Sprintf("%s%s", prefix, labelStyle.Render(lbl)))
		lines = append(lines, "  "+m.formInputs[i].View())
	}
	if m.formErr != "" {
		lines = append(lines, "", statusErrorStyle.Render("✗ "+m.formErr))
	}
	lines = append(lines, "", mutedStyle.Render("Tab/↑/↓ Navigate · Enter Next/Save · Ctrl+S Save · Esc Cancel"))
	return modalBoxStyle.Render(strings.Join(lines, "\n"))
}

func (m Model) renderProxyFormModal() string {
	labels := []string{
		"HTTP & HTTPS Proxy (Env vars)",
		"ALL_PROXY (SOCKS5 Env var)",
		"Windows System Proxy (WinINET host:port)",
		"System Proxy Bypass List",
	}

	var lines []string
	lines = append(lines, modalTitleStyle.Render("CONFIGURE PROXY SETTINGS (config.json)"))
	for i, lbl := range labels {
		prefix := "  "
		if i == m.formFocus {
			prefix = keyStyle.Render("▸ ")
		}
		lines = append(lines, fmt.Sprintf("%s%s", prefix, labelStyle.Render(lbl)))
		lines = append(lines, "  "+m.formInputs[i].View())
	}
	if m.formErr != "" {
		lines = append(lines, "", statusErrorStyle.Render("✗ "+m.formErr))
	}
	lines = append(lines, "", mutedStyle.Render("Tab/↑/↓ Navigate · Enter Next/Save · Ctrl+S Save · Esc Cancel"))
	return modalBoxStyle.Render(strings.Join(lines, "\n"))
}

func (m Model) renderDeleteModal() string {
	item := m.dnsList[m.editIndex]
	lines := []string{
		modalTitleStyle.Render("DELETE DNS PRESET"),
		fmt.Sprintf("Remove %s (%s) from %s?",
			valueStyle.Bold(true).Render(item.Name),
			item.Primary,
			filepath.Base(m.dnsPath),
		),
		"",
		fmt.Sprintf("%s Confirm Delete   %s Cancel", keyStyle.Render("[y / Enter]"), keyStyle.Render("[n / Esc]")),
	}
	return modalBoxStyle.Render(strings.Join(lines, "\n"))
}

func (m Model) renderAdapterPickerModal() string {
	var lines []string
	lines = append(lines, modalTitleStyle.Render("SELECT NETWORK ADAPTER"))
	for i, ad := range m.adapters {
		status := "Down"
		if ad.IsUp {
			status = "Up  "
		}
		mode := "Static"
		if ad.IsDHCP {
			mode = "DHCP  "
		}
		dns := "(none)"
		if len(ad.DNSServers) > 0 {
			dns = strings.Join(ad.DNSServers, ", ")
		}
		row := fmt.Sprintf("%-22s  %-4s  %-6s  %s", truncate(ad.Name, 22), status, mode, dns)
		if i == m.adapterPickerIx {
			lines = append(lines, selectedRowStyle.Render("▸ "+row))
		} else {
			lines = append(lines, "  "+row)
		}
	}
	lines = append(lines, "", mutedStyle.Render("↑/↓ Navigate · Enter Select · Esc Cancel"))
	return modalBoxStyle.Render(strings.Join(lines, "\n"))
}

func (m Model) renderHelpModal() string {
	lines := []string{
		modalTitleStyle.Render("NETCTL · KEYBOARD SHORTCUTS & FILES"),
		"",
		cardTitleStyle.Render("Proxy Controls"),
		"  p / Space   Toggle BOTH Env Vars & Windows System Proxy",
		"  e           Toggle Env Vars only (HTTP_PROXY, HTTPS_PROXY, ALL_PROXY, PROXY_ACTIVE)",
		"  s           Toggle Windows System Proxy (WinINET) only",
		"  c           Edit proxy addresses & bypass list (saved to config.json)",
		"",
		cardTitleStyle.Render("Network Adapter & DNS"),
		"  ↑ / ↓ (j/k) Move selection in DNS presets list",
		"  Enter       Apply selected DNS preset to active adapter (requires Admin)",
		"  ← / → (h/l) Switch active network adapter",
		"  a           Open full network adapter picker",
		"  d           Reset active adapter DNS to Automatic (DHCP)",
		"  f           Flush Windows DNS cache (ipconfig /flushdns)",
		"  t           Test UDP :53 latency for all DNS presets",
		"",
		cardTitleStyle.Render("DNS List File Management"),
		"  n           Add new DNS preset to dns-list.json",
		"  m / E       Edit selected DNS preset in dns-list.json",
		"  x / Del     Delete selected DNS preset from dns-list.json",
		"  /           Filter / search DNS presets",
		"  r           Reload dns-list.json, config.json & live Windows state",
		"  u           Relaunch app as Administrator (UAC prompt)",
		"",
		cardTitleStyle.Render("Files"),
		"  Config:     " + m.configPath,
		"  DNS List:   " + m.dnsPath,
		"",
		mutedStyle.Render("Press Esc, Enter, or ? to close help"),
	}
	return modalBoxStyle.Render(strings.Join(lines, "\n"))
}

func truncate(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return string(r[:maxLen])
	}
	return string(r[:maxLen-1]) + "…"
}
