# easyTTY

### *Where Consoles Connect.*

[![CI](https://github.com/skriptedd/easyTTY/actions/workflows/ci.yml/badge.svg)](https://github.com/skriptedd/easyTTY/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/skriptedd/easyTTY)](https://github.com/skriptedd/easyTTY/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

A modern PuTTY replacement for Windows: SSH, serial console, SFTP, and RDP in a single,
fast, uncluttered app built for network engineers and sysadmins.

**Bilingual UI (English & German):** Automatically follows your Windows system language
and can be switched anytime under *Settings → General → Language*.

> **AI-assisted development.** This project is built with AI assistance; see
> [Use of AI](#use-of-ai).

## At a Glance

| | |
|---|---|
| **Connect** | SSH, Telnet, Serial console, Console servers, embedded RDP tabs, Quick Connect |
| **Organize** | Hierarchical folders, device icons, protocol badges, `#prod` red tags, search, Recent |
| **Work** | Tabs, draggable split layouts (resizable dividers, up to 6 panes), safe multi-line paste |
| **Files** | Side-by-side SFTP browser, built-in Firmware Server (TFTP, HTTP, SCP/SFTP) |
| **Network** | **Ping & Scan** (Net & Port Scan + Continuous Ping `ping -t` with live history), Subnet Calculator, Packet Capture (`.pcap`/`.pcapng` + TLS decryption) |
| **Monitor** | Live Linux/Cisco Server Status, Config Diff, timestamped session logs |
| **Automate** | Scheduled command tasks with backup diffs, optional AI access via MCP with approval gate |
| **Migrate** | Import from PuTTY, SecureCRT, and `~/.ssh/config`, credential-free sharing, portable mode |

## Installation

Requires Windows 10 or 11 (64-bit). WebView2 is preinstalled on modern Windows systems.

1. Download the latest release from [Releases](https://github.com/skriptedd/easyTTY/releases).
2. Run `easyTTY-<version>.exe` — no installer required.
3. Because the binary is not code-signed, Windows SmartScreen may warn on first launch:
   click **More info** → **Run anyway**.

For machines without admin rights, download `easyTTY-<version>-portable.zip`, extract it,
and run `easyTTY.exe` — all data stays in `easyTTY-data` next to the binary.

Full setup instructions, checksums, troubleshooting, building from source, and uninstall
details are in **[docs/INSTALL.md](docs/INSTALL.md)**.

## Migrating from PuTTY

1. Open **Settings → Sessions & Import → Import PuTTY**. Sessions are imported from the
   Windows Registry with device icons and protocol colors automatically assigned.
2. Passwords are stored encrypted with Windows DPAPI; existing `~/.ssh/known_hosts`
   entries are read automatically.
3. Familiar muscle memory stays intact: copy on select, right-click to paste, plus smart
   `Ctrl+C` (copies selection, otherwise sends `^C`) and `Ctrl+V` (safe paste).

| PuTTY | easyTTY |
|---|---|
| Saved Sessions | Folder tree on the left, one-click import |
| Pageant | Windows OpenSSH Agent or OpenSSH key files (convert `.ppk` first) |
| PSCP, PSFTP | Built-in SFTP browser per SSH tab (`Alt+B`) |
| Change Settings | Right-click session → Edit (`F2`) |
| Serial | Protocol `Serial`, auto-detects USB console cables |
| Special Command → Break | Break button in tab bar, `Alt+R`, `Ctrl+Break`, or tab context menu |
| Session Log | Automatic plain-text log with timestamps per line |

SecureCRT sessions and `~/.ssh/config` (including `ProxyJump`) can be imported the same way.

## Features

### Connect

- **SSH**: Password, keyboard-interactive, passphrase-protected keys, Windows OpenSSH Agent, default keys (`~/.ssh/id_*`).
- **Jump Hosts & Port Forwarding**: Chain up to 3 saved SSH sessions as jump hosts (`ssh -J`) and configure local port forwards on `127.0.0.1` (`ssh -L`).
- **Host Keys**: Trust-on-first-use with fingerprint prompt and prominent changed-key warnings showing the previous key.
- **Telnet**: For legacy switches and console servers with auto-login (unencrypted — local lab/management networks only).
- **Startup Commands**: Per session or folder (e.g., `terminal length 0`), automatically entering `enable` when needed.
- **Serial**: COM port, baud rate, data bits, parity, stop bits, break signal, USB console adapter detection, optional wake-up Enter.
- **Console Servers & Legacy Gear** (Opengear, Avocent, Lantronix): Port selection in username (`admin:6`) and automatic legacy cipher/KEX fallback (CBC, SHA-1) only when required.
- **Embedded RDP**: Runs native Windows Remote Desktop inside tabs with dynamic resolution, per-session clipboard toggle, optional drive sharing, or external `mstsc` launch.
- **Local Shell**: PowerShell, PowerShell 7, or cmd tab (`Alt+Shift+T`), strictly isolated from MCP and scheduled tasks.
- **Encrypted Credentials**: Stored via Windows DPAPI; see [SECURITY.md](SECURITY.md).

### Work

- **Terminal**: `xterm.js` with WebGL acceleration, truecolor, Unicode, search (`Alt+F`), and zoom.
- **Tabs & Resizable Split Layouts**: Drag tabs to split or reorder, resize any column or row divider by dragging (double-click to reset), zoom active pane (`Alt+G`), and save reusable folder layouts (up to 6 panes). Broadcast input (`Alt+X`) sends keystrokes to all panes in a split and automatically pauses with a side-by-side diff if one device reports an error.
- **Safe Multi-Line Paste**: Sends large configs line-by-line waiting for device echo, with preview, progress bar, abort, and automatic pause on CLI errors (`% Invalid input`, `syntax error`, etc.) showing the exact error column.
- **First-Run Onboarding & Demo Tree**: 3-step guided setup (Language & Logging → Keyboard-First workflow → Folder/Tag/Naming structure) with an optional 5-device demo folder that can be removed in one click.
- **Identities & Folder Defaults**: Store credentials once and reuse them across sessions or folders; `#prod` tags automatically highlight tabs and panes in red and guard destructive commands.
- **Command Snippets (`Alt+Shift+S`)**: Reusable command templates with interactive `{{placeholders}}` and automatic `{{session}}`, `{{host}}`, `{{date}}` variables.

### Network Tools & Files

- **Ping & Scan (`Alt+P`)**:
  - **Net & Port Scan**: Ping single IPs, ranges (`10.0.0.1-50`), subnets (`10.0.0.0/24`), wildcards (`10.0.0.*`), and hostnames (up to 4,096 addresses, 64 concurrent, no admin rights required) with optional TCP port checks (up to 8 ports) and Excel export.
  - **Continuous Ping (`ping -t`)**: Dedicated continuous ping mode for specific IPs at 1 s+ intervals with live 40-ping latency/loss sparkline bars, `Min / Avg / Max ms`, packet loss %, background monitoring, and timestamped outage/recovery event log.
- **Subnet Calculator (`Alt+Shift+M`)**: CIDR, netmask, and Cisco wildcard math, binary view, subnet splitting, ready-to-copy Cisco lines, and one-click handoff to **Ping & Scan** (without auto-starting so you can choose subnet, single IP, or Continuous Ping).
- **Packet Capture (`Alt+Shift+C`)**: Read-only `.pcap` / `.pcapng` / `.snoop` / `.gz` analyzer (no Npcap/driver needed) with one-click Port Check (LLDP/CDP neighbors, VLANs, DHCP, STP, HSRP/VRRP, storms, loops, duplicate IPs, TCP issues), fast packet filters, hex view, and TLS 1.2/1.3 decryption (`SSLKEYLOGFILE` or RSA key).
- **Firmware Server (`Alt+Shift+F`)**: Built-in read-only TFTP, HTTP, and SCP/SFTP server with ready-to-paste switch copy commands and optional TFTP config upload.
- **SFTP Browser (`Alt+B`)**: Side-by-side local/remote file browser per SSH tab with drag & drop, recursive search, and safe atomic overwrite prompts.

### Automate & Share

- **Tasks & Schedules (`Alt+A`)**: Run command batches across multiple devices manually or on a schedule, with automatic paging, config backup diffs, and `#prod` confirmation.
- **AI Access via MCP** (disabled by default): Localhost-only (`127.0.0.1`) bearer-token MCP server with explicit in-app approval for every device action.
- **Credential-Free Sharing**: Export/import sessions, folders, layouts, and settings as `.easytty.json` without usernames, passwords, or local paths.

## Keyboard Shortcuts

Press **`Alt+K`** anytime to view all shortcuts. Alt-layer shortcuts can be disabled in Settings if you prefer `Alt` to pass through to bash/vim.

| Shortcut | Action |
|---|---|
| `Alt+T`, `Alt+Enter` | Quick Connect (`user@host:port`) |
| `Alt+W` | Close active tab / pane |
| `Alt+G` | Maximize / restore active split pane |
| `Alt+Arrows` | Switch adjacent pane or tab |
| `Alt+1 … 9` | Jump to tab bar entry 1–9 |
| `Ctrl+Tab` / `Ctrl+Shift+Tab` | Next / previous tab bar entry |
| `Alt+S` | Toggle sidebar |
| `Alt+E` | Focus session tree (`Esc` returns to terminal) |
| `Alt+B` | Toggle / focus SFTP browser |
| `Alt+F` | Find in terminal |
| `Alt+P` | Ping & Scan (Net & Port Scan / Continuous Ping) |
| `Alt+Shift+M` | Subnet Calculator |
| `Alt+Shift+C` | Packet Capture |
| `Alt+Shift+F` | Firmware Server |
| `Alt+A` | Tasks & Schedules |
| `Alt+Shift+S` | Command Snippets |
| `Alt+Shift+T` | Local PowerShell tab |
| `Alt+R`, `Ctrl+Break` | Send serial/SSH break |
| `Ctrl+C` / `Ctrl+V` | Copy selection (else `^C`) / safe paste |

## Documentation

| Document | Contents |
|---|---|
| [docs/INSTALL.md](docs/INSTALL.md) | Installation, updates, troubleshooting, building from source |
| [docs/API.md](docs/API.md) | Backend methods, events, MCP tools, network protocols, file formats |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Architecture, services, and module boundaries |
| [SECURITY.md](SECURITY.md) | Security model and vulnerability reporting |
| [CONTRIBUTING.md](CONTRIBUTING.md) | Contributing guidelines, testing, and release workflow |
| [CHANGELOG.md](CHANGELOG.md) | Release history |
| [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) | Third-party libraries and licenses |

## Use of AI

easyTTY is developed with AI assistance. Significant parts of the code, tests, and
documentation were written with AI coding assistants under maintainer direction and
review. All changes are verified by automated tests and CI; still, treat AI-assisted
software with the same care as any production network tool and please report issues.

The optional in-app **AI Access (MCP)** is disabled by default and never sends data to
external AI services on its own.

## License

[MIT](LICENSE) © 2026 skriptedd. Maintainer: skriptedd.
