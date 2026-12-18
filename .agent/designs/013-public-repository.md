# 013 — Public repository and release maintenance
Status: shipped
Date: 2026-12-19 · Session: S47

## Problem

The public checkout needs a license, contributor instructions, pre-merge checks, and downloadable releases tied to reviewed source. The build currently depends on files kept in the agent documentation tree.

## Constraints

- Preserve the desktop platform matrix, the shipped engine behavior, the existing upstream sync target, and all working-tree changes.
- Keep license notices, user data, and generated binaries separate from source inputs.
- Publish from matching version tags. Give the publishing job write access to contents.

## Current state

Windows and macOS builds are gated on a version bump. The Linux workflow checks the GUI module on pull requests. The client and server are independent Go modules. The Windows build and upstream sync both consume the patch under `.agent/local/`.

## Options

- Keep independent workflows and call reusable builds, or share one build matrix with a tag-only publishing job. Use one pipeline so checks and release packages use the same build code.
- Cache the generated engine binaries, or build them with the current source, platform and toolchain. Build fresh and retain dependency caching keyed by the three module sums.
- Keep local agent working files available, and put build inputs under `patches/`. Retain existing histories and use a short shared agent guide.

## Design

Check all desktop builds on PRs and main pushes. Run nested module tests on Linux amd64. Validate declared versions and match v-prefixed numeric release tags to the app version. Four platform builds upload six distribution files. A separate job verifies the complete asset list and generates checksums before creating a release.

Put the GPL text at the root and include it in releases. Ignore runtime configs and caches. Reapply the same patch from `patches/go-client/` in local builds and CI. Document clean checkout steps, release steps and private vulnerability reporting.

## Edge cases & failure modes

| Case | Expected behavior | Evidence |
|---|---|---|
| PR with unchanged version | Platform build and test jobs run | Triggers and job graph validated with actionlint |
| Tag differs from app or Wails metadata | Version check fails before builds | Matching tag and mismatched tag executed offline |
| Missing release asset | Publish stops before creating a release | Missing asset rejected, all six assets and hashes verified with a mock GitHub CLI |
| Clean checkout | Build embeds generated binaries and reads the committed license and Go sums | Linux build from an isolated source copy, checked both package licenses |
| Windows with Git Bash outside default path | Build discovers Bash through the Git installation on PATH | PowerShell syntax, Git Bash discovery and Windows amd64 cross-compilation |
| Upstream patch drift | Patch check fails before packaging | Forward and reverse patch checks and idempotent replay |

## Test plan

Workflow lint, offline release validation, patch replay, Ubuntu amd64 packaging and tests/vet in all three Go modules passed. The Windows amd64 client and GUI cross-compiled. Full Windows and macOS packaging, Linux arm64 execution, and release publication await the first remote workflow run.

## Migration / rollout

The existing Git history and agent notes stay in the repository. The patch files are relocated with their callers. A revert of this changeset restores the old workflows and patch paths.

## Work plan

| Slice | Delivers | Green when |
|---|---|---|
| 1 | Publication hygiene, patch relocation, common CI and release publishing | Linux build, module checks and workflow lint pass |

## Deviations

None.
