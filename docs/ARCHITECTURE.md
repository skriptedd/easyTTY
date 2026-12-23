# Architecture

easyTTY is service-oriented: each domain owns a focused Go package under `internal/`
with its own state, interface, and tests. The root `main` package (`App`) is a thin
Wails facade that wires services together and exposes methods and events to the UI.

```
┌───────────────────────────────────────────────────────────┐
│ Frontend  frontend/dist (HTML, CSS, Vanilla JS, xterm.js) │
└───────────────┬───────────────────────────▲───────────────┘
       Methods  │ window.go.main.App        │ Events
┌───────────────▼───────────────────────────┴───────────────┐
│ App  (root package: Wails facade, dialogs, wiring)        │
└─┬─────┬──────┬──────┬───────┬───────┬───────┬───────┬─────┘
  │     │      │      │       │       │       │       │
store terminal conn transfer rdpview automation fwserver mcpserver
  │                                     │                │
  │                                     └── approval ────┘
fsutil  (domain-free helpers shared across services)
```

### Core Rules

- Dependencies flow strictly downward; no cycles.
- Services do not know about the UI — they communicate via callbacks or narrow interfaces
  (`Emitter`, `approval.Notifier`, `mcpserver.Backend`).
- Each service owns its own state and locking.
- Persistent writes use `fsutil.WriteAtomic` so crashes never corrupt files.
- All external inputs (device output, imports, captures, MCP requests) are treated as
  untrusted and validated at the boundary.

## Backend Services

| Service | Package | Responsibility | Persistent State |
|---|---|---|---|
| Sessions | `internal/store` | Sessions, folders, layouts, settings, export/import, DPAPI | `sessions.json`, `settings.json` |
| Terminal | `internal/terminal` | Output pump with batching, flow control, paced paste, session logs | Active tab streams |
| Connections | `internal/conn` | SSH, Telnet, Serial, local shell, host keys, agent, target parser | `known_hosts` |
| File Transfer | `internal/transfer` | SFTP browser, upload/download, local filesystem helpers | None |
| Remote Desktop | `internal/rdpview`, `internal/rdp` | Embedded ActiveX RDP control, external `mstsc` launch | Views on dedicated STA thread |
| Automation | `internal/automation` | Tasks, scheduler, CLI command runner | `tasks.json`, `runs/` |
| Approval | `internal/approval` | AI/MCP permission gate, 15-minute scoped grants | Pending approvals |
| MCP Server | `internal/mcpserver` | Localhost HTTP MCP endpoint & stdio bridge, bearer auth | Listener |
| Firmware Server | `internal/fwserver` | TFTP, HTTP, and SCP/SFTP server + optional TFTP config upload | Running server |
| Server Status | `internal/status` | Load, RAM, disk, and process parsers for Linux & Cisco IOS/IOS-XE | None |
| Packet Capture | `internal/capture` | `.pcap`/`.pcapng`/`.snoop`/`.gz` reader, Port Check, filter, TLS decryption | Loaded capture |
| Ping & Scan | `internal/ping` | Concurrent ICMP ping + TCP port checks + Continuous Ping stats/history | Active scan/watch |
| Updates | `internal/update` | GitHub Release checker, SHA-256 & Ed25519 verification, safe exe swap | None |
| Config Diff | `internal/textdiff` | Line-based diff for saved running-configs | None |
| Importers | `internal/putty`, `internal/securecrt`, `internal/sshconfig` | Third-party session import | None |
| Helpers | `internal/fsutil` | Atomic file writes, IDs | None |

`internal/sshtest` provides an in-process SSH test server; `internal/apicontract` verifies
that every bound `*App` method, MCP tool, and Wails event is documented in [API.md](API.md).

## Frontend

Build-free native ES modules in `frontend/dist/` (source code, despite the directory name):

| Module | Responsibility |
|---|---|
| `js/i18n.js` | Bilingual DE/EN translation engine + live DOM switching |
| `js/tutorial.js` | 1-click demo folder structure for first-run onboarding |
| `js/tab.js`, `js/rdpTab.js` | Terminal and embedded RDP tabs |
| `js/tabs.js`, `js/layouts.js`, `js/tabBlocks.js` | TabManager, resizable split layouts, tabbar blocks |
| `js/tree.js` | Virtualized session/folder tree with tags and zoom |
| `js/dialogs.js`, `js/settingsDialog.js`, `js/prompts.js`, `js/bulkEdit.js` | Dialogs, settings, and onboarding wizard |
| `js/ping.js`, `js/subnet.js`, `js/capture.js`, `js/captureTLS.js`, `js/firmware.js`, `js/tasks.js` | Network, diagnostic, and automation tools |
| `js/keys.js`, `js/shortcuts.js` | Keyboard shortcut layer and cheat sheet |
| `js/api.js`, `js/ui.js` | Wails RPC wrapper, DOM builder (`h()`), modals, menus, toasts |

All text enters the DOM via `textContent` (never raw HTML), enforced alongside a strict
Content Security Policy in `index.html`.
