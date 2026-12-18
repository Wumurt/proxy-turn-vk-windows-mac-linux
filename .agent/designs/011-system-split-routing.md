# 011 — System split routing and VK DNS fallback
Status: shipped (local Linux/amd64 build)

## Problem
WinDTT's routing tab previously governed proxy traffic only. On Linux the sidecar used its public DNS preset without the network fallback supplied by Android.

## Constraints
Retain the existing proxy and full VPN behaviors. The system split mode is opt-in. The server and kernel tunnel support IPv4. Marked control-plane connections must retain their physical path during reconnect.

## Current state
The routing tab stores ordered rules and a default policy. The privileged helper already owns the WireGuard interface, firewall, policy routes and cgroup socket marks. qWDTT resolves explicit website exceptions to IPv4 addresses and filters individual Android apps.

## Design and options
- Reuse the routing tab's policies in a separate `--split` mode. Kernel destination rules select routes before source addresses are chosen. The explicit supported rules are IPv4 IP/CIDR and hostnames resolved at Connect, with the root hostname and www considered for suffix entries. Proxy-only rules remain available to the original proxy.
- Linux app launch assigns a socket mark through a scoped, authorized helper. The launcher leaves the program unprivileged. The proxy-launch guard remains separate from the main VPN session and rejects physical egress while the scoped program remains active.
- Read resolvectl link DNS and avoid VPN/stub resolvers. Pass it to the sidecar as `-dns-fallback` with its existing operator preset. When no network resolver is known, use the existing Yandex DoH preset.

## Failure cases
| Case | Expected behavior | Evidence |
|---|---|---|
| An explicit domain cannot resolve | Abort Connect and identify the unresolved hostname | Rule compilation returns a named resolver error before protect |
| Conflicting or duplicate addresses | First matching configured rule wins | TestResolveSplitRulesUsesFirstMatchingIPv4 |
| Invalid, unsupported or oversized rules | Reject before changing kernel routes | Compiler and privileged SplitConfig validation run before installing routes |
| Route collision or partial activation | Restore only resources installed by WinDTT | TestReservedPolicyIsNeverOverwritten and TestPartialProtectRollsBackBeforeRemovingFirewall |
| Control or selected per-app connections | Apply mark before source selection | Isolated kernel tests inspect route/source and marks on new sockets |
| Stop or helper pipe exhaustion | Restore ordinary host routes, with a separate guard for proxy-launched apps | Kernel tests cover both defaults, Stop and a surviving descendant |

## Test plan
Unit-test DNS discovery and rule compilation. Test policy routing for both defaults and both marks in an isolated Ubuntu network. Build and verify the amd64 package.

## Migration
Use the existing saved rules when explicitly starting `--system-vpn --split`. The unprivileged proxy reads the same rules as before.

## Deviations
Kernel hostname rules act on resolved addresses and can affect hosts sharing an address. In whitelist mode the host resolver follows the normal network path. Application selection is at launch, since Ubuntu lacks Android's per-package VPN API.
