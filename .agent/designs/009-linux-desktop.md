# 009 — Linux desktop
Status: shipped
Date: 2026-12-17 · Session: S36

## Problem
Ship the existing desktop client for Linux, including Ubuntu 26.04, with the GUI, tunnel engine, local proxies and desktop integration.

## Constraints
Keep Wails v2 and the mirrored engine modules. Run the application as the desktop user. Preserve proxy rollback and the existing Windows/macOS build inputs.

## Current state
`main.go` embeds the engine and VPS executable. `app.go` expects a writable executable directory. Linux currently uses the fallback proxy, tray and VK window implementations.

## Options
- Use native Wails/WebKitGTK instead of adding a second GUI stack. Build against WebKitGTK 4.1.
- Put Linux settings in the user's configuration directory instead of keeping them next to the executable, so distro packages can install the executable under /usr.
- Use GNOME GSettings for desktop proxying and Ayatana AppIndicator for the tray. Manual SOCKS/HTTP settings work independently of desktop integration.

## Design
Build the native sidecar and Linux/amd64 VPS executable before the GUI. Produce a portable archive and a Debian package. On Linux, resolve configuration with `os.UserConfigDir` and extract the client into a private temporary directory. Reuse shared proxy snapshot/restore and the existing VK WebView scripts. Run GTK work in Wails' GLib main context.

## Edge cases & failure modes
| Case | Expected behavior | Evidence |
|---|---|---|
| Empty or custom user configuration directory | Default or XDG path, created with user permissions | `TestLinuxPathsAndInstanceLock` and package smoke |
| Invalid endpoint or incomplete proxy snapshot | Fail before writing desktop settings | `TestGNOMEProxyRoundTrip` |
| Missing schemas or tray host | Local SOCKS/HTTP and normal window close remain usable | Package opens under Xvfb without a tray host; `sysProxySupported` gates GNOME control |
| Repeated toggles or overlapping shutdown | Proxy snapshot and settings transitions serialized | `sysProxyMu` covers the full enable/disable transaction; package smoke rejects a second process |
| Proxy changed before crash | Saved snapshot restores on next launch | Package smoke restores dconf keyfile state from a saved snapshot |
| VK window closed, timed out or load failed | Return an error to the existing caller | `TestLinuxWebViewBridge` covers success, native error message, malformed token and timeout |

## Test plan
Root tests and vet, nested engine tests, package build, isolated dconf and native window smoke tests under Ubuntu 26.04.

## Migration / rollout
Linux has no prior supported config location. Removing the package leaves user data intact. Disable system proxy before reverting to a build without GNOME integration.

## Work plan
| Slice | Delivers | Green when |
|---|---|---|
| 1 | Linux desktop integration and packages | Root tests, package and GUI smoke succeed |

## Deviations
Live VK, a remote VPS, ARM64 and an interactive GNOME shell were unavailable locally. The initial Linux port scope and design were implemented directly from the user request.
