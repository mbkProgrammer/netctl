# netctl

> A fast, single-binary Windows TUI to toggle Proxy settings (Environment Variables + System WinINET) and switch Network Adapter DNS presets from a JSON list.

![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/Platform-Windows-0078D6?logo=windows&logoColor=white)
![TUI](https://img.shields.io/badge/TUI-Bubble%20Tea-FF69B4)

`netctl` replaces clunky `.bat` scripts and Windows Control Panel clicking with a sleek, keyboard-driven terminal dashboard built in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and native Win32 APIs.

---

## Preview

```text
 NETCTL  Windows Proxy & DNS TUI                                   ADMIN

╭─ PROXY CONTROL ─────────────────────────╮  ╭─ NETWORK ADAPTER (1/4) ─────────────────╮
│ Env Vars   [ ON ] http://127.0.0.1:10808│  │ Wi-Fi  ● Up                             │
│ WinINET    [ ON ] 127.0.0.1:10808       │  │ Intel(R) Wi-Fi 6 AX201                  │
│ ALL_PROXY  socks5://127.0.0.1:10808     │  │ DNS  [STATIC]  1.1.1.1, 1.0.0.1         │
│ [p] Both [e] Env [s] Sys [c] Config     │  │ [←/→] Switch [a] List [d] DHCP [f] Flush│
╰─────────────────────────────────────────╯  ╰─────────────────────────────────────────╯
╭─ DNS PRESETS · dns-list.json (10/10) ────────────────────────────────────────────────╮
│   NAME                 PRIMARY          SECONDARY        PING       NOTE             │
│ ──────────────────────────────────────────────────────────────────────────────────── │
│ ▸★Cloudflare           1.1.1.1          1.0.0.1          14 ms      Fast, privacy... │
│   Google Public DNS    8.8.8.8          8.8.4.4          22 ms      Reliable global  │
│   Quad9                9.9.9.9          149.112.112.112  31 ms      Security & ...   │
│   Shecan               178.22.122.100   185.51.200.2     19 ms      Anti-sanction    │
│                                                                                      │
│ [Enter] Apply DNS  [n] Add  [m] Edit  [x] Delete  [t] Ping All  [/] Search           │
╰──────────────────────────────────────────────────────────────────────────────────────╯
 ✓ Applied Cloudflare (1.1.1.1, 1.0.0.1) to Wi-Fi & flushed DNS cache
```

*(Tip: replace this preview with a screenshot of your terminal before publishing!)*

---

## Features

- **Dual Proxy Control**
  - **User Environment Variables** (`HKCU\Environment`): toggles `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY`, and `PROXY_ACTIVE`, then broadcasts `WM_SETTINGCHANGE` so new terminals inherit changes immediately.
  - **Windows System Proxy (WinINET)**: toggles `ProxyEnable`, `ProxyServer`, and `ProxyOverride`, and calls `InternetSetOptionW` so browsers and apps update live without restarting.
  - Toggle both together (`p` / `Space`), or toggle Env (`e`) and System (`s`) independently.
  - Edit proxy URLs & bypass list inline (`c`), persisted to `config.json`.
- **Network Adapter & DNS Switcher**
  - Reads Windows network adapters, link status (`Up`/`Down`), `Static` vs. `DHCP` mode, and active IPv4 DNS servers natively via Win32 `GetAdaptersAddresses` (instant, zero PowerShell lag, locale-independent).
  - Automatically prioritizes active physical adapters (e.g., `Wi-Fi`, `Ethernet`) over virtual switches (`vEthernet (WSL)`).
  - Apply any DNS preset with `Enter`, reset to **Automatic (DHCP)** with `d`, and flush Windows DNS cache with `f`.
- **Editable DNS Preset List (`dns-list.json`)**
  - Comes pre-populated with popular global and anti-sanction DNS servers (Cloudflare, Google, Quad9, OpenDNS, AdGuard, Shecan, Electro, Radar Game, 403.online, Begzar).
  - Add (`n`), edit (`m`), delete (`x`), or search (`/`) DNS entries directly inside the TUI with IPv4 validation — or edit `dns-list.json` in any text editor and press `r` to reload.
- **Built-in DNS Latency Tester (`t`)**
  - Sends lightweight concurrent UDP `:53` DNS queries to all presets and color-codes response times (`ms` / `timeout`). Works without Admin privileges.
- **One-Key UAC Admin Elevation (`u`)**
  - Toggling proxy settings, viewing adapters, editing `dns-list.json`, and testing latency work as a standard user.
  - When you need Administrator privileges to modify adapter DNS, press `u` to relaunch elevated via UAC.

---

## Installation & Build

### Prerequisites
- Windows 10 / 11
- [Go 1.22+](https://go.dev/dl/) (if building from source)

### Build from Source

```powershell
git clone https://github.com/mbkProgrammer/netctl.git
cd netctl
go build -ldflags="-s -w" -o netctl.exe .
```

### Run

```powershell
.\netctl.exe
```

Optional CLI flags:

```powershell
.\netctl.exe --config C:\path\to\config.json --dns-file C:\path\to\dns-list.json
```

If `config.json` or `dns-list.json` does not exist, `netctl` creates them automatically with sensible defaults next to the executable.

---

## Keyboard Shortcuts

| Key | Action |
|---|---|
| `p` / `Space` | Toggle **both** Env Vars and Windows System Proxy |
| `e` | Toggle Environment Variables proxy only |
| `s` | Toggle Windows System Proxy (WinINET) only |
| `c` | Configure proxy URLs and bypass list (`config.json`) |
| `↑` / `↓` (`k` / `j`) | Move selection in the DNS preset list |
| `Enter` | Apply selected DNS preset to active adapter *(Admin)* |
| `←` / `→` (`h` / `l`) | Cycle active network adapter |
| `a` | Open full network adapter picker |
| `d` | Reset active adapter DNS to Automatic (DHCP) *(Admin)* |
| `f` | Flush Windows DNS cache (`ipconfig /flushdns`) |
| `t` | Test UDP `:53` latency for all DNS presets |
| `n` | Add a new DNS preset to `dns-list.json` |
| `m` / `E` | Edit the selected DNS preset |
| `x` / `Delete` | Delete the selected DNS preset |
| `/` | Filter / search DNS presets (`Esc` clears) |
| `r` | Reload `config.json`, `dns-list.json`, and live system state |
| `u` | Relaunch `netctl` as Administrator (UAC prompt) |
| `?` | Open full keyboard shortcut help |
| `q` / `Ctrl+C` | Quit |

---

## Configuration Files

### `config.json`

```json
{
  "http_proxy": "http://127.0.0.1:10808",
  "https_proxy": "http://127.0.0.1:10808",
  "all_proxy": "socks5://127.0.0.1:10808",
  "system_proxy_server": "127.0.0.1:10808",
  "system_proxy_override": "localhost;127.*;10.*;192.168.*;<local>",
  "selected_adapter": "Wi-Fi"
}
```

### `dns-list.json`

```json
[
  {
    "name": "Cloudflare",
    "primary": "1.1.1.1",
    "secondary": "1.0.0.1",
    "note": "Fast, privacy-first DNS"
  },
  {
    "name": "Google Public DNS",
    "primary": "8.8.8.8",
    "secondary": "8.8.4.4",
    "note": "Reliable global DNS"
  }
]
```

> `secondary` and `note` are optional. Press `r` inside the TUI after editing either file externally.

---

## Project Structure

```text
.
├── main.go                     # CLI entrypoint and flags
├── config.json                 # Proxy addresses & selected adapter
├── dns-list.json               # Editable list of DNS presets
└── internal/
    ├── config/                 # JSON config/DNS loader, saver & IPv4 validation
    ├── syswin/                 # Native Windows Registry, WinINET, Win32 adapters, netsh & UAC
    └── tui/                    # Bubble Tea model, modals, latency probe & Lip Gloss theme
```

## Development & Tests

```powershell
go test -v ./...
```

---

## License

MIT License — feel free to use, modify, and share.
