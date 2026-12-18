# 012 — Linux VPN launcher with the existing routing rules
Status: shipped
Date: 2026-12-18 · Session: S45

## Problem

The system VPN with routing rules is reachable through a terminal flag or desktop action. The user wants a regular Ubuntu application-menu entry for it.

## Constraints

- D39–D41 define the Linux system VPN, its IPv4 transport, and its root helper.
- The routing tab owns destination exceptions and the default policy. Apply changes at Connect.
- Keep the existing instance lock and routes across engine restarts.

## Current state

The Debian package installs the regular WinDTT launcher. `--system-vpn --split` already applies saved CIDR rules to host traffic. `main.go` opened the helper before Wails.

## Options

- Launcher. A dedicated app-menu entry makes full VPN discoverable. Changing the regular entry would change the network mode for existing proxy users. Use a dedicated entry.
- Settings. An extra LAN field would overlap with the saved `cidr:… = direct` rule. Use the existing routing tab.
- Authorization. Launching the helper at Connect opens the settings before authorization. Opening it before the UI prompts immediately. Open it at Connect and retain it across tunnel generations.

## Design

Install `windtt-vpn.desktop` with `Exec=windtt --system-vpn --split`. In ČS mode, a direct CIDR rule sends the LAN subnet through the host routing table while the default policy directs IPv4 through WireGuard. The existing routing config persists the rule across launches.

The first protect request opens the helper before starting the engine. Stop restores routes. The helper is closed on GUI exit. A late start after shutdown is rejected.

## Edge cases & failure modes

| Case | Expected behavior | Covered by |
|---|---|---|
| No rules with ČS | Full IPv4 tunnel | Existing split policy tests |
| CIDR rule direct in ČS | LAN uses the host routing table and default IPv4 uses WireGuard | Launcher routing test and kernel split-policy test |
| Terminal LAN flag | Works for explicit on-link exceptions as before | Existing LAN flag and kernel LAN tests |
| Editing during protection | Saved rules apply after Stop and reconnect | Existing split lifecycle |
| Cancelled authorization | GUI remains open and Connect can be retried | `TestSystemVPNOpensHelperAtConnectAndAllowsRetry` |
| Helper or configure failure | Surface the error and retain the existing cleanup behavior | Mocked authorization failure and existing partial-protect rollback test |
| Lost engine or GUI | Keep the guard across engine restarts and restore networking on helper EOF | Generation test and helper close test. EOF continues to use the existing helper cleanup path. |

## Test plan

Launcher arguments, CIDR routing and helper lifecycle passed under `go test`. The kernel network test passed in an isolated namespace. Starting the packaged launcher with GIO in Xvfb opened the WinDTT window. Live authorization and VPS access are pending on the user's Ubuntu machine.

## Migration / rollout

Existing rules and profiles remain available. Rolling back removes the dedicated launcher.

## Work plan

| Slice | Delivers | Green when |
|---|---|---|
| 1 | Launch entry, existing routing tab, lazy helper, package | Backend, GUI and kernel verification pass |

## Deviations

The user asked about overlap with the routing tab. Removed the draft LAN input and reused saved routing rules.
