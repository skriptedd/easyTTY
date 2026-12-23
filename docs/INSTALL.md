# Installation

## Requirements

| | |
|---|---|
| Operating system | Windows 10 or 11 (64-bit) |
| WebView2 Runtime | Preinstalled on Windows 11 and modern Windows 10 |
| Admin privileges | Not required |
| Embedded RDP tabs | Built-in Windows Remote Desktop client (preinstalled) |
| Serial console | Driver for your USB console cable (FTDI, Prolific, CH340, …) |

macOS and Linux are not supported.

## Option 1: Standard Executable

1. Open [Releases](https://github.com/skriptedd/easyTTY/releases).
2. Download `easyTTY-<version>.exe`.
3. Place it in a permanent folder such as `C:\Tools\easyTTY\`.
4. Double-click to launch. On first run, the 3-step onboarding tutorial helps you choose
   language & logging, learn keyboard-first controls, and optionally create a 1-click
   deletable example folder structure.

No installer is needed. Data is stored in `%APPDATA%\easyTTY`; logs and firmware images
default to `Documents\easyTTY`.

## Option 2: Portable Version

Ideal for locked-down work laptops or USB drives:

1. Download `easyTTY-<version>-portable.zip`.
2. Extract it anywhere.
3. Run `easyTTY.exe`.

As long as `easyTTY.portable` sits next to `easyTTY.exe`, all data stays in
`easyTTY-data` alongside the binary. Saved passwords are encrypted with Windows DPAPI
and bound to your Windows user account.

If the portable folder lives inside OneDrive, sessions and settings remain synced while
the WebView2 browser cache is automatically placed in
`%LOCALAPPDATA%\easyTTY\portable-webview` so OneDrive does not lock open cache files.

## Verifying Downloads

Every release includes `SHA256SUMS.txt` and its Ed25519 signature `SHA256SUMS.txt.sig`:

```powershell
Get-FileHash .\easyTTY-0.4.0.exe -Algorithm SHA256
```

The built-in updater verifies both the Ed25519 signature and the SHA-256 hash
automatically.

## Windows SmartScreen Warnings

Because the executable is not Authenticode code-signed, SmartScreen may warn on first
launch: click **More info** → **Run anyway**.

## Updates

easyTTY checks the GitHub Release page on startup (configurable under *Settings → AI &
Updates*) and offers a one-click in-app update:

- Verifies `SHA256SUMS.txt.sig` (Ed25519) and the binary's SHA-256 checksum.
- Backs up sessions, settings, `known_hosts`, and tasks to `backups\<version>_<date>`.
- Keeps the previous executable as `easyTTY.old.exe` (with automatic rename-fallback if
  another process holds a handle on `easyTTY.exe`).

**Rolling back:** close easyTTY, delete `easyTTY.exe`, and rename `easyTTY.old.exe` back
to `easyTTY.exe`.

## Backup & Migration

- **Full backup:** copy `%APPDATA%\easyTTY`.
- **Move to another PC:** use *Settings → Sessions & Import → Export all…* (excludes
  credentials and local paths) and import on the new machine.

## Uninstall

1. Close easyTTY and delete `easyTTY.exe`.
2. Delete `%APPDATA%\easyTTY` and `%APPDATA%\easyTTY.exe`.
3. Optionally delete `Documents\easyTTY` (logs, saved configs, firmware images).

easyTTY does not modify the Windows Registry.

## Troubleshooting

| Issue | Fix |
|---|---|
| SmartScreen warning | Compare hash with `SHA256SUMS.txt`, then click **More info** → **Run anyway** |
| Blank window / won't start | Install the [Microsoft WebView2 Runtime](https://developer.microsoft.com/microsoft-edge/webview2/) |
| "Host key changed" warning | Confirm only if the server was reinstalled or moved; otherwise abort |
| `.ppk` key not accepted | Export as OpenSSH key in PuTTYgen (*Conversions → Export OpenSSH key*) |
| COM port missing | Check USB-serial driver in Device Manager and refresh port list |
| Garbled serial output | Check baud rate (Cisco consoles typically use `9600`) |
| Firmware Server unreachable | Check Windows Firewall notice in the dialog; TFTP uses UDP 69 |
| Alt shortcuts conflict with bash/vim | Disable *Use Alt shortcuts* under *Settings → General* |

## Building from Source

Requires [Go](https://go.dev/dl/) 1.27.5+ and Git. No Node.js build step, CGO, or Wails
CLI is required — `frontend/dist` is hand-written native ES modules.

```powershell
git clone https://github.com/skriptedd/easyTTY.git
cd easyTTY
.\build.ps1
```

Output: `build\bin\easyTTY.exe`.

Or build directly without the script:

```powershell
go run github.com/tc-hib/go-winres@v0.3.3 make --in winres\winres.json
go build -tags desktop,production -trimpath -ldflags "-w -s -H windowsgui" -o build\bin\easyTTY.exe .
```

Run tests:

```powershell
go test ./...
```
