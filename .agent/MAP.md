# Map — where things live. First stop when locating code; grep comes after, wholesale reading never.
<!-- One line per module: `path — what it is; entry: <file>`. Update on any structure change.
     Cap 120 lines: when over, collapse a subtree into .agent/areas/<x>.md and keep one line here
     pointing at it. `(?)` marks unverified bootstrap guesses — verify on first visit, then remove. -->

/ (root module `wdtt`) — Wails GUI app: backend + go:embed of frontend & binaries
  - app.go — backend: tunnel lifecycle, config/profiles, deploy, watchdog; entry: main.go; version const AppVersion
  - log_sanitize.go — log-export sanitizer (secrets/links/paths/device IDs/endpoint placeholders); used only by writeLogExport
  - proxy.go — SOCKS5 + HTTP proxies over WireGuard netstack (gvisor); no admin rights
  - raw.go — desktop RAW bridge: gvisor netstack ⇄ engine local UDP (no TUN/admin)
  - peeraddr.go — VPS address parsing/normalisation for connect + deploy (peerHost, normalizePeerAddr, deployHostPort)
  - vk_auth.go — VK web-login token, API join, TURN creds cache/injection
  - vk_login_webview_{windows,darwin,other}.go, webview_linux.{go,c} — native VK login and GTK bridge
  - ruleset_manager.go — rule-based routing (domain/cidr/ip + geosite/geoip dat files)
  - ruleset_text.go — routing rules ⇄ editable text (format/parse behind the Routing tab's text mode)
  - system_proxy.go — system proxy lifecycle and crash recovery
  - syscall_{windows,darwin,linux,unix}.go — WinINET, networksetup, GNOME GSettings and fallbacks
  - captcha_interceptor.go + captcha_webview_{windows,darwin,other}.go + webview_linux.{go,c} — manual VK captcha window
  - tray_{common,windows,darwin,linux,stub,icon}.go + tray_linux.c — system tray
  - instance_{linux,other}.go — Linux user-data directory and single-instance lock
  - app_test.go, tunnel_gen_test.go, stop_test.go, parse_test.go, teams_test.go, ruleset_manager_test.go, ruleset_text_test.go, log_sanitize_test.go, log_stream_test.go — unit tests
  - testdata/log_export_037_synthetic.txt, testdata/log_export_038_synthetic.txt — synthetic log fixtures (no real user data) for the export sanitizer
frontend/ — vanilla HTML/CSS/JS UI (no framework, no bundler); entry: index.html
go_client/ — tunnel engine, AUTO-SYNCED from upstream — DO NOT EDIT; entry: main.go
server_src/ — Linux server (wdtt-server), AUTO-SYNCED — DO NOT EDIT; entry: main.go; Linux-only
assets/ — embedded runtime assets: deploy.sh (synced), server/wdtt-server (build artifact stub in repo)
build/ — Wails scaffolding, Linux launcher + build/bin output; Linux build: build-linux.sh
tools/icon — icon generator (module, no tests)
.github/workflows/ — build.yml (Windows/macOS) · build-linux.yml (Linux) · sync.yml (upstream auto-sync → PR)
.agent/ — agent harness: state, workflows, designs, journal (human manual: .agent/README.md)
