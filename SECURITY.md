# Security

## Reporting a Vulnerability

Please do not open public issues for security vulnerabilities. Use GitHub's
**Security → Report a vulnerability** feature with reproduction steps and the affected
version. Only the latest release is maintained.

## Security Model

easyTTY runs as a standard user application under your Windows account and does not
require administrator privileges. Code already executing under your Windows account is
outside the threat model.

### Passwords

- Stored per session in `sessions.json`, encrypted with Windows DPAPI.
- Bound to your Windows user account (no separate master password).
- Cannot be decrypted on another PC or user account; easyTTY prompts again if moved.
- Never sent to the webview UI (only a boolean `hasPassword` flag).
- Exports exclude passwords, usernames, key paths, and log paths.
- One-time codes (OTP) and SSH key passphrases are never stored.

### SSH

- Host key verification cannot be disabled.
- Unknown host keys require explicit confirmation; changed keys trigger a prominent
  warning showing the previous key. Unattended tasks abort in both cases.
- Known hosts are pinned to their negotiated key types.
- Legacy algorithms (CBC, 3DES, SHA-1, DSA) are offered behind modern algorithms so
  old network gear stays reachable without allowing downgrade attacks on known hosts.
- SSH agent forwarding and X11 forwarding are never enabled.

### AI Access (MCP)

Disabled by default. When enabled:

- Listens on `127.0.0.1` only and requires a bearer token stored in `settings.json`.
- Every command sent to a device or task modification requires explicit in-app approval.
  A 15-minute grant is scoped to the exact client and command payload.
- Reading open terminal output requires explicitly enabling "Read open tabs".
- Auto-approving read-only `show` commands is disabled by default (note that
  `show running-config` may contain secrets).
- Commands containing control or invisible characters are rejected.

### Firmware Server

Only runs while explicitly started. Serves files read-only unless "Accept configs" is
enabled, in which case TFTP clients may upload up to 64 MB into the configured config
directory (never overwriting existing files; config dir cannot be inside the firmware
dir). **HTTP and TFTP have no authentication** — bind to a specific interface and a
folder containing only firmware images.

### Jump Hosts & Port Forwarding

- Each jump host verifies its own host key and uses its own saved credentials.
- Local port forwards bind to `127.0.0.1` only.
- SSH agent forwarding is never used.

### Importing Third-Party Files

Imported sessions strip usernames, passwords, local paths, and RDP drive sharing.
Imported settings never modify AI, logging, or security switches. Always review
imported host targets before connecting.

### Session Logs

Enabled by default and capture all echoed device output (including configs with hashes
or SNMP strings). Non-echoed input such as passwords is not logged. If your Documents
folder syncs to OneDrive, change the log folder in Settings if you want logs kept local.

### Packet Capture & TLS Decryption

- Reads local `.pcap`/`.pcapng`/`.snoop`/`.gz` files read-only with no kernel driver
  or Npcap required.
- Built-in limits (max 500,000 listed packets, 2,000 TLS sessions, 128 MB reassembly)
  and fuzz tests guard against malformed captures.
- Loaded keylog files and RSA keys stay in memory only and are never saved or exported.

### Releases & Updates

- Binaries are not Windows Authenticode code-signed; verify via `SHA256SUMS.txt`.
- Startup update checks query only the GitHub Release endpoint (no telemetry) and can
  be disabled in Settings.
- Every release signs `SHA256SUMS.txt` with an Ed25519 key (`SHA256SUMS.txt.sig`)
  verified against the public key embedded in `easyTTY.exe`.
- Before applying an update, easyTTY backs up sessions, settings, host keys, and tasks
  into `backups/` and retains `easyTTY.old.exe`.
- DLLs are loaded strictly from `System32`.
- Dependencies are pinned in `go.sum` and scanned in CI with `govulncheck`.
