# State — the single source of "now". Rewritten IN FULL at every session END. Cap: 40 lines.
<!-- History belongs in journal/. Contradicts git log/journal? Trust git, note the crash there. -->

Session: 37
Focus: WinDTT — Wails GUI client for a WireGuard/RAW-over-VK-TURN tunnel on Windows, macOS and Linux
Active: none. S37 captured three WinDTT interface screenshots on Ubuntu 26.04 and added them
        to the README. The routing example uses documentation-only domains and addresses.
Next: (1) Linux native GNOME tray and live VK/VPS smoke; (2) run Linux ARM64 CI;
      (3) continue issue #13 live VPS and fresh-export smoke; (4) macOS run-check;
      (5) maintenance due: archive stale DECISIONS.
Blocked: live VK/VPS, ARM64, interactive GNOME shell and macOS unavailable on this host

## Watch-outs (≤5 — things the next session must know; prune ruthlessly)
- VK Teams is default (`Config.VKTeams` true when the key is absent): engine gets `-vk-auth teams
  -teams-cache <baseDir>/teams_creds.json` and makes the call; no VK login/liveness/`vk:ended`.
  Account/anonymous only when `vk_teams=false`; Teams `-n` clamped 9..54 step 9 (9 = one call).
- `unified` obfs is opt-in (audio stays default) and needs a v1.5.1+ VPS for video; older servers
  negotiate audio-only. RAW MTU is 1280 (upstream v1.5.1).
- go_client/server_src are v1.5.1; `.agent/local/go-client-local/` re-applies `-mode raw`, RAWCONF +
  bound localPort, Windows listen/tun_fd fallbacks. Upstream does not compile on Windows — never
  drop the layer.
- RAW is NOT TUN on desktop: `raw.go` pumps raw IP over UDP to go_client `-mode raw`; VPS needs
  `-listen-raw` (deploy WDTT_RAW_PORT=56003). IPv6 is address-only (`peeraddr.go` normalizes VPS
  addresses, IPv6 DNS dropped); tunnel/server stay IPv4 (I29).
- `TunnelStart`/`startTunnelLocked`/`startTunnelIfAllowed` carry connMode, rawPort, vkAuth,
  accountPerHash, vkCredsFile — update all restart paths together (restartTunnel, restartAfterExit,
  wake); async tails need withTunnelGen.

## Recently shipped (≤3 one-liners; anything older lives in the journal)
- S37: README gallery for connection, proxy and routing screens on Ubuntu 26.04.
- S36: Ubuntu 26.04 Linux/amd64 .deb and .tar.gz, GNOME proxy, VK WebKitGTK dialogs, XDG storage,
  tray support and GitHub Actions for Linux amd64/arm64.
- S35: v0.3.8.2 — `handleCritical` passes `gen`; `tunnelStopGeneration` checks generation and sets
  the stop gate under one `tunnelMu` section so stale goroutines cannot stop a new connection.

## Recently audited (cleared — stop re-litigating)
- S31: hostile review of the routing-text diff; 2 real issues fixed (stale textarea after config
  import, suggestion click after the blur timer) + 5 nits; build/vet/test re-verified.
