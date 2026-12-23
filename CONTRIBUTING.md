# Contributing

Bug reports and feature ideas are welcome via GitHub Issues.
For security vulnerabilities, please follow [SECURITY.md](SECURITY.md).

## Development Setup

You need Windows, Go 1.27.5 or newer, and Git. No Node.js build step is required (the
frontend uses native ES modules). See [docs/INSTALL.md](docs/INSTALL.md) for details.

```powershell
go test ./...
go run ./tools/devsshd
go build -tags dev -o build\bin\easyTTY-dev.exe .
.\build\bin\easyTTY-dev.exe -devserver localhost:34115 -assetdir frontend\dist
```

`devsshd` starts a local SSH test server on `127.0.0.1:2222` with username and password `test`.

## Guidelines

- Run before committing: `gofmt -l .`, `go vet ./...`, `go test ./...`.
- Add unit or regression tests for new features and bug fixes.
- Follow [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): domain logic belongs in services
  under `internal/`, not in `App`.
- Document new bound backend methods, events, and MCP tools in [docs/API.md](docs/API.md)
  (enforced by `internal/apicontract`).
- UI supports German and English (`frontend/dist/js/i18n.js`); code and comments are English.
- Use `icon()` from `ui.js` for UI icons — never raw unicode symbols.
- Insert text into the DOM via `textContent` / `h()`, never raw HTML.
- Commit prefixes: `feat:`, `fix:`, `refactor:`, `docs:`, `test:`, `chore:`.

AI tools are welcome. Contributors remain responsible for understanding and verifying
every change they submit.

## Testing

| Area | How it is tested |
|---|---|
| Services under `internal/` | Unit and integration tests, SSH against `internal/sshtest` |
| API contract | `internal/apicontract` checks frontend, backend, and `docs/API.md` |
| Root package | Windows-only tests |
| RDP | Unit tests; real ActiveX control smoke test with `EASYTTY_RDP_SMOKE=1` |
| Frontend logic | `node --test frontend/tests/*.test.mjs` in CI |

## Releases

Push a version tag and GitHub Actions builds the Windows executable, portable ZIP,
signed `SHA256SUMS.txt`, and GitHub Release:

```bash
git tag v0.4.0
git push origin v0.4.0
```
