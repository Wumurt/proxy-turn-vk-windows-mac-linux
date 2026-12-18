# State — the single source of "now". Rewritten IN FULL at every session END. Cap: 40 lines.
<!-- History belongs in journal/. Contradicts git log/journal? Trust git, note the crash there. -->

Session: 48
Focus: WinDTT — Wails GUI client for a WireGuard/RAW-over-VK-TURN tunnel on Windows, macOS and Linux
Active: S48 preparing the v0.3.16 publication for Wumurt/proxy-turn-vk-windows-mac-linux.
Next: (1) Run the shared workflow on GitHub and verify the first tagged release; (2) Verify live VPN launcher authorization and startup timing;
      (3) continue issue #13 live VPS and fresh-export smoke; (4) macOS run-check;
      (5) maintenance due: archive stale DECISIONS.
Blocked: live VK/VPS, ARM64, interactive GNOME shell and macOS unavailable on this host

## Watch-outs (≤5 — things the next session must know; prune ruthlessly)
- VK Teams is default (`Config.VKTeams` true when the key is absent): engine gets `-vk-auth teams
  -teams-cache <baseDir>/teams_creds.json` and makes the call; no VK login/liveness/`vk:ended`.
  Account/anonymous only when `vk_teams=false`; Teams `-n` clamped 9..54 step 9 (9 = one call).
- `unified` obfs is opt-in (audio stays default) and needs a v1.5.1+ VPS for video; older servers
  negotiate audio-only. RAW MTU is 1280 (upstream v1.5.1).
- go_client/server_src are v1.5.1; `patches/go-client/` re-applies `-mode raw`, RAWCONF +
  bound localPort, Windows listen/tun_fd fallbacks. Upstream does not compile on Windows — never
  drop the layer.
- RAW is NOT TUN on desktop: `raw.go` pumps raw IP over UDP to go_client `-mode raw`; VPS needs
  `-listen-raw` (deploy WDTT_RAW_PORT=56003). IPv6 is address-only (`peeraddr.go` normalizes VPS
  addresses, IPv6 DNS dropped); tunnel/server stay IPv4 (I29).
- `TunnelStart`/`startTunnelLocked`/`startTunnelIfAllowed` carry connMode, rawPort, vkAuth,
  accountPerHash, vkCredsFile — update all restart paths together (restartTunnel, restartAfterExit,
  wake); async tails need withTunnelGen.

## Recently shipped (≤3 one-liners; anything older lives in the journal)
- S47: added GPL-3.0, runtime ignores, contributor instructions and version-tag releases backed by platform checks.
- S45: 0.3.16 packages the separate system VPN launcher and authorizes the helper at Connect.
- S44: 0.3.15 prefers active TURN paths at startup and cuts silent DTLS attempts short when another path works.

## Recently audited (cleared — stop re-litigating)
- S31: hostile review of the routing-text diff; 2 real issues fixed (stale textarea after config
  import, suggestion click after the blur timer) + 5 nits; build/vet/test re-verified.
