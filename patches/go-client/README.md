# Desktop changes to the upstream Go client

`go_client/` is mirrored from [SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android).
The patch preserves Windows support, the desktop RAW connection mode, and the desktop fixes for TURN startup and recovery when the upstream source is refreshed.

The committed `go_client/` already includes the patch. From the repository root, `bash patches/go-client/apply.sh` checks the current state and applies the patch to an unmodified upstream tree. The check fails if upstream changes invalidate the patch.

When modifying the desktop layer, update both its implementation in `go_client/` and `go-client-local.patch`. Verify with `git apply --check --reverse patches/go-client/go-client-local.patch` and test the client on Linux.
