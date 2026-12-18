# WinDTT development

- Read [CONTRIBUTING.md](CONTRIBUTING.md) for builds from a clean checkout and the checks for all three Go modules. CI uses Go 1.26.
- The root module is the Wails app. `frontend/` contains its HTML, CSS and JavaScript. `internal/systemvpn/` and `cmd/windtt-system-vpn/` handle Linux system VPN.
- Keep upstream source boundaries intact. Desktop changes to `go_client/` need a matching patch in [patches/go-client/](patches/go-client/README.md). The sync workflow refreshes `server_src/` and `assets/deploy.sh`.
- Keep generated binaries, credentials, private configs and raw user logs out of commits. Preserve changes already present in the worktree.
- Use `gofmt` for Go changes. Test the affected module explicitly. Follow the workflow matrix for supported platforms.
- For ongoing work, [project state](.agent/STATE.md), [architecture](.agent/PROJECT.md) and [technical decisions](.agent/DECISIONS.md) provide additional context.
