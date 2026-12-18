# 010 — Linux system VPN
Status: shipped (local Linux/amd64 build)

## Problem
Route the Ubuntu host's IPv4 traffic, including DNS, through the WinDTT tunnel.

## Constraints
The embedded engine and existing VPS speak IPv4. Full mode is opt-in and needs administrative approval to change Linux networking. Keep engine/server sources mirrored and maintain the existing unprivileged mode.

## Current state
The engine writes a standard WireGuard config with a loopback endpoint. The desktop currently consumes it in a userspace netstack. The existing lifecycle already identifies the engine generation and handles restarts independently of the frontend.

## Options
- Kernel WireGuard with the server-issued keys handles IP packets including UDP and ICMP. A SOCKS-to-TUN bridge would retain the existing TCP proxy's protocol limitations.
- Mark WinDTT's control sockets at creation from a dedicated cgroup. Static endpoint routes cannot keep up with relay rotation. Marking after connect can leave a source address selected from the tunnel.
- Keep routing and filtering in a root-owned companion launched via polkit. The GUI and engine run as the user; the companion accepts only bounded WireGuard settings on its inherited pipe.

## Design
Launch the full mode with the packaged desktop action or CLI flag. Prepare the socket-marking cgroup before starting network clients. Reserve a WireGuard device, policy routing table, and nftables table. Use a single kernel WireGuard device and the existing loopback endpoint. Route IPv4 and DNS into it and reject external IPv6 for ordinary applications. Keep the network guard in place through a reconnect. Stop returns to regular routing and releases the WireGuard interface; process exit also closes the root helper pipe.

## Failure cases
| Case | Expected behavior | Evidence |
|---|---|---|
| Authorization declined or Linux prerequisite absent | Full mode exits before changing routes | Helper checks PolicyKit caller and tools before attaching or receiving a protect request |
| Malformed WireGuard config or shell hooks | Reject before applying the configuration | TestConfigOnlyAcceptsLoopbackFullTunnel |
| Concurrent start or reserved network names already used | Refuse to replace another session | TestReservedPolicyIsNeverOverwritten and exclusive helper flock |
| Tunnel starting or restarting | Reject protected traffic until WireGuard carries it | TestLinuxKernelFullTunnel and TestSystemVPNProtectsAcrossEngineGenerations |
| IPv6 or physical route fallback | Reject external traffic from ordinary processes | Isolated kernel tests: IPv6 route rejected, IPv4 route through WireGuard, control socket marked before route selection |
| Partial setup or helper pipe closed | Remove the session's routes, DNS, interface and firewall | Rollback tests plus isolated cleanup; EOF and termination share the cleanup path |
| Old engine generation reports a config after stop | Ignore it | TestSystemVPNProtectsAcrossEngineGenerations |

## Test plan
Unit-test bounded configuration and controller transitions. Exercise kernel rules, fresh marked sockets and cleanup in an isolated Linux network namespace. Build Linux packages and run the existing tests.

## Migration / rollout
Existing profiles still use the same WireGuard settings. The packaged full mode is separate and does not migrate system network settings.

## Work plan
1. Build the companion, root-side tests and packaged entry point.
2. Connect the existing WireGuard config lifecycle, verify and describe usage.

## Deviations
IPv6 is blocked while full mode is active because the current server protocol only supplies IPv4. Full mode requires WireGuard and VK Teams. Account VK uses the desktop resolver during recovery, so it remains in the proxy mode. The Ubuntu test used two local kernel WireGuard endpoints. A live VK Teams relay, remote VPS, graphical PolicyKit prompt and ARM64 were outside the available environment.

## Optional LAN exception
The Linux 0.3.10 command accepts one explicit IPv4 prefix with `--lan`. The helper requires a kernel connected route and verifies that the entire prefix belongs to an active interface with an IPv4 address. A separate routing table sends that prefix directly to the interface without a gateway. The firewall permits the same prefix only on that interface. The exception survives an engine reconnect and is removed on Stop or during recovery. The isolated kernel test checks direct LAN traffic before and after WireGuard setup, the outside route and removal of the LAN rule.
