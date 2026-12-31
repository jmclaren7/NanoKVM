# Fork notes

This repository is a fork of [sipeed/NanoKVM](https://github.com/sipeed/NanoKVM).
This file is the single source of truth for how the fork differs from upstream:
what was changed, why, and how to carry each change across an upstream sync.

If a change to the fork is not recorded here, it is not finished.

The fork is NanoKVM firmware without the on-device AI agent, with security fixes
and current dependencies, that updates from its own GitHub Releases instead of
upstream's servers.

## Goals

1. **Remove AI features.** The on-device AI agent (PicoClaw) and everything that
   exists only to support it are removed.
2. **Clean up and secure the code.** Fix security weaknesses, reduce attack
   surface, remove vendor-specific leftovers, and tidy the build.
3. **Add select features.** A small number of features, added deliberately and
   tracked like every other change.

Non-goals: supporting hardware other than what upstream supports, or diverging
from upstream further than the goals above require.

## Decisions

| Date       | Decision |
| ---------- | -------- |
| 2026-12-18 | AI removal covers **PicoClaw only**. The MCP server stays. |
| 2026-12-18 | Upstream is tracked by **rebasing** the fork's changes onto `upstream/main`. Replaced on 2026-12-31. |
| 2026-12-18 | Work is tracked in this repository's GitHub issues. Security issues are filed publicly, describing the weakness, its location and the fix, without step-by-step exploitation detail. |
| 2026-12-18 | Devices take online updates from this repository's GitHub Releases. The "preview updates" channel is removed. |
| 2026-12-18 | Release versions continue upstream's `MAJOR.MINOR.PATCH` numbering and start above the upstream base (2.5.4), for example 2.6.0. |
| 2026-12-28 | SSH is off on new installations. An update leaves it as it is on a device. |
| 2026-12-28 | The controlled machine cannot reach the web UI or SSH over the virtual USB network unless an administrator allows it. |
| 2026-12-28 | New installations use HTTPS with a self-signed certificate. An update keeps the protocol of a device and asks its administrator once. |
| 2026-12-29 | Every push to `main` is published as a prerelease with the update package and the SD card image. Versions are numbered automatically, and a stable release is a promoted prerelease. |
| 2026-12-31 | The fork opens nothing in the upstream repository: no issues, pull requests, comments or security reports. |
| 2026-12-31 | Upstream is brought in by **merging** it through a pull request. The result is reviewed and tested before it is on `main`, and no published commit changes. |

## Relationship to upstream

| | |
| --- | --- |
| Upstream | `https://github.com/sipeed/NanoKVM` (`main`) |
| Fork | `https://github.com/jmclaren7/NanoKVM` (`main`) |
| Current upstream base | `e8fb970` — `fix(hostname): accept only a plain host name and keep it out of the boot script's sed` (2026-12-29) |
| Last sync | 2026-12-31, merge of `e8fb970` with three commits. Before that, 2026-12-25, rebase onto `432e850` |
| Picked since that base | none |
| Upstream last reviewed | 2026-12-31, up to `e8fb970` |

The fork's `main` contains every upstream commit up to the base, and
`git diff <base> main` shows everything in which the fork differs. Update the
table with every sync, and clear the "Picked since that base" row.

## How changes are made

- Every change starts as a GitHub issue. Labels: `security`, `ai-removal`,
  `cleanup`, `feature`, `upstream`.
- One issue, one pull request, one commit on `main` (squash merge). Small,
  self-contained commits are easy to find again when a sync conflicts with one.
  Only an upstream sync is merged with a merge commit.
- The same pull request adds or updates the change's entry in the
  [change register](#change-register) below.
- Prefer deleting or adding whole files over editing upstream files in place,
  and prefer small, local edits over reformatting. Every line the fork touches
  in an upstream file is a possible conflict later.
- Do not rewrite upstream files for style. Cleanup has to earn its conflict
  cost.

## Syncing with upstream

**When:** every Monday, the Upstream Report workflow lists new upstream commits
in an issue here. Take over a security fix that applies to the fork at once, and
everything else with the next upstream release or after a month, whichever is
first. If none of the commits is needed, close the issue. `scripts/upstream-report.sh`
prints the same report at any time.

**Leave no trace upstream.** GitHub shows a mention in the upstream repository
when a commit, issue or pull request here names one of its issues, as
`sipeed/NanoKVM#` with a number or by its address. Leave these out of commit
messages, and put them in backticks elsewhere. Upstream's own commits keep their
hash in a merge, so their messages do no harm. A picked commit gets a new hash,
see below.

One-time setup, for reading only:

```bash
git remote add upstream https://github.com/sipeed/NanoKVM.git
git remote set-url --push upstream no-push
git config remote.upstream.tagOpt --no-tags
```

Before each sync, run `scripts/upstream-report.sh` and read every new commit
(`git show <commit>`). Look for new AI features, network endpoints, outbound
connections and prebuilt binaries, and file issues here for anything that
conflicts with the goals. The report has two lists that need the most care:

- **Conflicts.** Git stops at these files.
- **Comes in without a conflict.** Git says nothing about these files, even where
  they undo a change of the fork: a deleted file that upstream added again, or a
  second limit for something that the fork limits already. A file with conflicts
  can hold such parts too.

Each sync is a merge on a branch, never on `main`:

```bash
git fetch upstream
git switch -c upstream-sync origin/main
git merge --no-commit --no-ff upstream/main
```

Then, for each conflict:

1. Find the entry of the file in the change register.
2. Follow its "Carrying it forward" note. If upstream rewrote the area, take
   upstream's version and **reimplement** the change against the new code using
   the entry's description, rather than forcing the old lines in.
3. Re-check that the entry's "Verify" step still passes.

Before committing the merge:

1. Read `git diff origin/main`. It is everything that the sync changes in the
   fork. A line in it that nobody decided to take over has to go.
2. Go through the entries of the change register for the files in that diff, and
   confirm that they still hold. Run `scripts/ci/check-removed.sh`: it finds
   PicoClaw, links to the vendor, upstream's workflows and the factory hooks. Run
   `scripts/ci/check-binaries.py` too: it lists every binary that upstream
   changed or added.
3. Record in the entries what was left out and why, and update the table under
   "Relationship to upstream".
4. Build and test.

Open a pull request and merge it with **Create a merge commit**. Squashing it or
rebasing it would lose the link to upstream's commits, and the next sync would
bring the same conflicts again.

Upstream's commit messages arrive on `main` as they are. The report lists those
that would close an issue here, because they say `Fixes` with a number. Reopen it
after the merge.

### Taking a single upstream commit

To get one fix without the commits before it:

1. Review it as before a sync.
2. `git cherry-pick -x <commit>`, without changing the code. Take references to
   issues out of its message.
3. Add the commit to "Picked since that base".
4. Merge the pull request with **Rebase and merge**, which keeps upstream's
   author. The next sync finds the same change on both sides and leaves it alone.

A picked commit is upstream's change, so it gets no change-register entry.

## Releases and updates

- When somebody looks for an update, a device running this fork checks
  `https://github.com/jmclaren7/NanoKVM/releases/latest/download/latest.json`,
  the manifest attached to the GitHub Release marked "latest", and downloads
  the package named there from the same place.
- Every push to `main` is published as a prerelease that holds the update package
  and the SD card image. Devices are not offered it. Install the package with
  offline update, or flash the image, to test it.
- To release: run **NanoKVM Promote** with the version of a tested prerelease. It
  marks the release latest. From that moment every device running the fork is
  offered it at its next check. The automatic check is off unless somebody turned
  it on in the browser they use.
- Versions are `<series>.<number of the release run>`. The series, for example 2.6,
  is in `scripts/release-series.txt`; edit it to move to 2.7.
- Prereleases are deleted, with their tags, once they are older than 5 days and no
  longer among the 5 newest. Stable releases stay.
- Versions must only go up. The device refuses an online update to a lower
  version, and the settings page offers an update only when the release is
  newer than what is installed. Offline update can still install any version.
- A stock device moves to the fork by offline update of a fork package, or by
  flashing a fork image. After that it follows the fork's releases.
- Update packages are not signed yet (issue #12). The package is checked
  against the SHA-512 in the manifest, and both come from GitHub over HTTPS.

## Workflows

| Workflow | Runs on | Purpose |
| --- | --- | --- |
| Checks (`checks.yml`) | every pull request, pushes to `main` | `go vet`, Go tests, web lint and build, `govulncheck` and `pnpm audit`, and checks that removed things stay removed, that this table is complete and that the prebuilt binaries are the recorded ones. Fork addition. |
| NanoKVM Build (`build.yml`) | pull requests that touch code, every release, manual | Builds the update package, then a flashable `.img.xz` with it. Publishes nothing. |
| NanoKVM Release (`release.yml`) | pushes to `main` | Runs NanoKVM Build, publishes the result as a prerelease and deletes old prereleases. Stores a newly built base system in `ghcr.io/jmclaren7/nanokvm-base`. |
| NanoKVM Promote (`promote.yml`) | manual | Makes a prerelease the stable release that devices are offered. |
| Builder Image (`builder-image.yml`) | manual, changes under `docker/` | Builds the toolchain image `ghcr.io/jmclaren7/nanokvm-builder`. Package builds use a new one only after it is pinned. |
| Upstream Report (`upstream.yml`) | every Monday, manual | Lists new upstream commits in an issue of this repository, if there are any. Changes no code and writes nothing to upstream. Fork addition. |

One-time setup on the fork: enable Actions. Package builds use the image named in
`scripts/builder-image.txt`. "Changing the builder image" in `scripts/README.md`
says how to replace it.

## Change register

Every difference from upstream, in the order they were made. Each entry records
enough to re-apply the change by hand. Older entries say "rebase" for a sync.

Entry template:

```markdown
### F-NNN — Short title

- **Issue:** #N
- **Status:** planned | in progress | done
- **Why:** the reason the fork carries this change.
- **What:** what was changed, in terms that survive upstream refactors.
- **Touches:** files and directories added, removed or edited.
- **Carrying it forward:** what to expect in a sync and how to reimplement.
- **Verify:** how to check the change is still in effect.
```

### F-001 — Fork documentation

- **Issue:** none (bootstrap).
- **Status:** done
- **Why:** the fork needs a durable record of its changes.
- **What:** added `FORK.md`; added a note at the top of `README.md` that
  describes the fork and links here.
- **Touches:** `FORK.md` (new), `README.md` (one block inserted directly under
  the title).
- **Carrying it forward:** `FORK.md` never conflicts. If upstream edits the top
  of `README.md`, keep upstream's version and re-insert the note under the
  title.
- **Verify:** `README.md` opens with the fork note and the link to `FORK.md`
  resolves.

### F-002 — Online update from the fork's releases

- **Issue:** #11, and the first parts of #12.
- **Status:** done
- **Why:** upstream's updater installs upstream firmware, which would replace a
  fork build and undo every change in this register.
- **What:**
  - The default update source is this repository's GitHub Release marked
    latest, in the server and in the settings page.
  - The preview-updates channel is removed: its API routes, its server file
    and its switch in the settings page.
  - The server refuses an online update to a lower version, a custom update
    server that is not HTTPS, and a redirect from HTTPS to HTTP.
  - "No release published yet" is reported as up to date, not as an error.
  - The legacy updater script is no longer shipped, and the copy on a device
    is deleted during install.
- **Touches:**
  - Edited: `server/service/application/service.go`, `version.go`,
    `update.go`, `update_server.go`; `server/utils/http.go`;
    `server/router/application.go`; `server/proto/application.go`;
    `web/src/pages/desktop/menu/settings/update/index.tsx`,
    `custom-server.tsx`, `offline.tsx`; `web/src/api/application.ts`;
    `web/src/i18n/locales/en.ts` (one string);
    `support/sg2002/kvm_system/main/lib/system_init/system_init.cpp` (one
    line); `scripts/compare-release.sh`; `scripts/README.md`;
    `server/README.md`.
  - Deleted: `server/service/application/preview.go`,
    `web/src/pages/desktop/menu/settings/update/preview.tsx`,
    `kvmapp/system/update-nanokvm.py`.
  - Added: `server/service/application/update_source_test.go`, tests in
    `server/utils/http_test.go`.
- **Left as is:** the unused `settings.update.preview*` strings in the locale
  files, and "HTTP or HTTPS" in the non-English URL hint. Editing 24 locale
  files costs more in rebase conflicts than it is worth.
- **Carrying it forward:**
  - If upstream changes `StableURL` or adds another update source, keep the
    fork's URL. `TestStableURLIsTheForkReleaseFeed` fails if the upstream URL
    comes back.
  - If upstream restores `preview.go` or the preview routes, delete them again.
  - `system_init.cpp` must not copy `update-nanokvm.py`: the file no longer
    exists, and a failed copy aborts the install migration.
  - If the hunks no longer apply, reimplement from the "What" list.
- **Verify:** `scripts/ci/go-test.sh` passes;
  `grep -rn cdn.sipeed.com server/service/application web/src` shows only the
  `legacyUpstreamURL` constant and its test.

### F-003 — Workflows for the fork

- **Issue:** #32
- **Status:** done
- **Why:** upstream's workflows assume upstream's secrets and CDN, and nothing
  ran the tests on pull requests.
- **What:**
  - Deleted the issue-tracker workflow, which posted issue contents to an API
    defined by upstream's secrets.
  - Added the Checks workflow, with a host stand-in for the riscv64-only
    `libkvm.so` so every Go package can be tested on a build machine.
  - The package build logs in to the container registry for pull requests
    from this repository, so the builder image can stay private.
  - Release notes, summaries and comments describe GitHub Releases as the
    update source in place of the upstream CDN.
- **Touches:**
  - Deleted: `.github/workflows/issue-tracker.yml`.
  - Added: `.github/workflows/checks.yml`, `scripts/ci/go-test.sh`,
    `scripts/ci/libkvm_stub.c`.
  - Kept, with edits: `.github/workflows/package.yml`, `release.yml`,
    `create-tag.yml`, since replaced by F-036. Deleted: upstream's
    `full-image.yml`.
  - Edited: `scripts/README.md`.
- **Carrying it forward:**
  - Delete `issue-tracker.yml` again if upstream changes it.
  - Upstream deleted `create-tag.yml`, `package.yml` and `release.yml` in
    `432e850` and restored them in `8c83566`. The fork has its own `release.yml`.
    The other two come back without a conflict; delete them. This commit also
    deletes upstream's `full-image.yml`, which publishes a `canary` release on
    every push to `main`. The fork has its own workflow for that (F-036).
  - `scripts/README.md` describes these workflows. On conflict keep the fork's
    version.
  - When upstream changes `server/include/kvm_vision.h`, update
    `scripts/ci/libkvm_stub.c` to match; the compiler reports any mismatch.
- **Verify:** the Checks workflow is green on a pull request;
  `scripts/ci/check-removed.sh` compares `.github/workflows` with the Workflows
  table.

### F-004 — Go toolchain, dependency updates and vulnerability scanning

- **Issue:** #37
- **Status:** done
- **Why:** releases were built with Go 1.25.0, which has known vulnerabilities
  in code the server calls, and nothing checked for new ones.
- **What:**
  - Go 1.27.5 in `server/go.mod` and in the builder image, whose Go download
    is now checked against its published SHA-256.
  - Newer Go modules: `golang.org/x/*`, the `pion` WebRTC stack, `viper`,
    `protobuf`, the `gin-gonic/contrib` and `rs/cors` wrappers, `gin` 1.10.1.
  - Newer web packages: `vite`, `semver`, `react-i18next`,
    `postcss-selector-parser` 6.1.6 (2026-12-25, GHSA-67xj-gfww-g738),
    `minimatch` 11.0.25 (2026-12-30, GHSA-p9q2-3w37-w9wr), and `js-yaml` 4.3.3
    (2026-12-30, GHSA-2xrw-5p2q-h55j).
  - The `websocket` npm package is gone. In a browser it only returned the
    native `WebSocket`, which the code now uses directly.
  - The Checks workflow runs `govulncheck` and `pnpm audit`, and Dependabot
    proposes grouped updates once a month.
- **Held back on purpose:** `gin` below 1.11 and `validator` at 10.20.0. The
  newer releases grew the server binary from 18 MB to 31 MB, too much for a
  device with 256 MB of memory, and fix no known vulnerability.
- **Touches:**
  - Edited: `server/go.mod`, `server/go.sum`, `docker/Dockerfile`,
    `web/package.json`, `web/pnpm-lock.yaml`, `web/pnpm-workspace.yaml`,
    `web/src/lib/websocket.ts`,
    `web/src/pages/desktop/screen/h264-webrtc.tsx`,
    `.github/workflows/checks.yml`.
  - Added: `.github/dependabot.yml`.
- **Carrying it forward:**
  - Expect conflicts in `go.mod`, `go.sum`, `package.json` and the lockfile
    whenever upstream changes a dependency. Keep the newer version of each
    entry, then regenerate with `go mod tidy` and `pnpm install`.
  - Keep `GO_VERSION` in `docker/Dockerfile` equal to the `go` line in
    `server/go.mod`, and update both hashes with it.
  - If upstream uses the `websocket` package in a new place, switch it to the
    native `WebSocket`.
- **Verify:** `govulncheck ./...` in `server/` and `pnpm audit` in `web/`
  report nothing; `grep -rn "from 'websocket'" web/src` finds nothing.

### F-005 — PicoClaw removed from the web UI

- **Issue:** #2 (step 1 of #6)
- **Status:** done
- **Why:** goal 1. This is the first of four steps; F-006 and F-007 are the
  rest. Do not publish a release from a commit between them.
- **What:**
  - The chat sidebar, its menu entry and icon, the action overlay, the keyboard
    pause while the agent has control, and the API, state and storage modules
    behind them.
  - The `ai` permission and the AI control mode in the UI. The MCP settings
    page needs only "enabled" and "transitioning" from the server.
  - The confirmation for turning MCP on shows the existing security warning in
    place of the text about stopping PicoClaw.
  - In every locale file: the `picoclaw` namespace, the two `ai` permission
    strings and `settings.mcp.enableConfirmDesc`.
  - The `react-markdown` and `remark-gfm` packages.
- **Touches:**
  - Deleted: `web/src/pages/desktop/picoclaw/`,
    `web/src/pages/desktop/menu/picoclaw/`, `web/src/api/picoclaw.ts`,
    `web/src/jotai/picoclaw.ts`, `web/src/jotai/ai-control.ts`,
    `web/src/lib/picoclaw-gateway.ts`, `web/src/lib/picoclaw-storage.ts`, and
    two icons only PicoClaw used.
  - Edited: `index.tsx` in `web/src/pages/desktop/`, its `menu/`, `keyboard/`
    and `menu/settings/mcp/`; `menu/settings/appearance/menu-icons.tsx`;
    `web/src/api/auth.ts`, `mcp.ts`; `web/src/lib/permissions.ts`;
    `web/src/mocks/browser.ts`; `web/src/assets/styles/index.css`; all 24
    locale files; `web/package.json` and the lockfile.
- **Carrying it forward:**
  - When upstream changes a deleted file, delete it again.
  - In the locale files, take upstream's version and remove the keys listed
    above again.
  - `web/src/pages/desktop/index.tsx` no longer has a splitter; the screen
    fills the window directly.
- **Verify:** `grep -rni picoclaw web/src web/package.json` finds nothing.

### F-006 — PicoClaw removed from the server

- **Issue:** #3 and #4 (steps 2 and 3 of #6). One pull request for both, as an
  exception to the rule above: #3 alone would have needed temporary code to keep
  the PicoClaw package compiling until #4 deleted it.
- **Status:** done
- **Why:** goal 1. The agent ran as root, acted on what the target's screen
  showed, and sent screenshots to an outside model.
- **What:**
  - The PicoClaw service and its routes under `/api/picoclaw`.
  - `/api/ai/control/*`. `/api/mcp/config` is the only switch for MCP.
  - The AI control mode is `off` or `mcp`, and defaults to `off`. A stored
    `picoclaw` is read as `off` and the file is rewritten.
  - The `ai` permission. An account that still stores it loads normally and the
    grant does nothing. It used to imply `console.view`, so an account whose
    only grant was `ai` can no longer open the console.
  - The internal loopback token, the route it guarded
    (`POST /api/internal/usb/recover`) and, in HTTPS mode, the plain-HTTP
    exception for local callers and the extra listener on 127.0.0.1 for a server
    bound to one address. The HTTP port now only redirects to HTTPS. The
    signed-in `POST /api/hid/reset` still resets USB.
  - The MJPEG latest-frame cache and other helpers only PicoClaw used.
  - `/etc/kvm` is created with mode 0755. Creating the token did that before;
    `config.create()` asked for 0644.
- **Touches:**
  - Deleted: `server/service/picoclaw/`, `server/router/picoclaw.go`,
    `server/router/control.go`, `server/config/picoclaw_internal.go`,
    `server/middleware/loopback_http.go`.
  - Added: `server/middleware/https_redirect.go` (the redirect, moved from
    `loopback_http.go`) and its test.
  - Edited, in `server/`: `main.go`; `router/` (`router.go`, `mcp.go`,
    `hid.go`); `middleware/` (`jwt.go`, `session.go`);
    `authn/permissions.go`; `config/config.go`; `service/` (`auth/users.go`,
    `controlmode/manager.go`, `hid/status.go`, `mcp/service.go`,
    `stream/mjpeg/`, `vm/hdmi.go`, `ws/client.go`); the tests of these packages
    and of `service/inputcontrol`; `README.md`, `README_ZH.md`.
- **Carrying it forward:**
  - When upstream changes a deleted file, delete it again. If the change is to
    the redirect in `loopback_http.go`, apply it to `https_redirect.go`.
  - `mcpservice.NewService` takes only the control manager and the HID release
    function. Drop any new PicoClaw callback upstream adds.
  - Keep `legacyModePicoclaw` in `controlmode/manager.go`: devices upgraded from
    upstream firmware have that value stored.
- **Verify:** `scripts/ci/go-test.sh` passes, and `grep -rnil picoclaw server`
  lists only `service/controlmode/manager.go` and its test.

### F-007 — PicoClaw removed from the package and from devices

- **Issue:** #5 (step 4 of #6)
- **Status:** done. Not yet tried on a device.
- **Why:** goal 1. An updated device would otherwise keep running the agent,
  with no UI left to stop it, and keep the model API keys it stored.
- **What:**
  - The package no longer ships the agent profiles, the `kvm-control` skill or
    the `S96picoclaw` init script.
  - `kvmapp/system/remove-picoclaw.sh` stops the agent and deletes the program,
    its data in `/root/.picoclaw` (settings, API keys, chat history,
    screenshots), its state in `/etc/kvm`, its init script, and the copies the
    updater keeps in `/root/old`.
  - `kvm_system` runs that script in its install migration, once per installed
    package. A failure is not fatal: the KVM starts anyway, and the next update
    tries again.
- **Touches:**
  - Deleted: `kvmapp/picoclaw/`, `kvmapp/system/init.d/S96picoclaw`.
  - Added: `kvmapp/system/remove-picoclaw.sh`.
  - Edited: `support/sg2002/kvm_system/main/lib/system_init/system_init.cpp`
    (two lines), `scripts/package.sh` (a comment),
    `server/hardware/lontium/README.md` (one line), `CHANGELOG.md` (a new
    section at the top).
- **Carrying it forward:**
  - When upstream changes a deleted file, delete it again.
  - If upstream's PicoClaw starts storing files elsewhere, add the paths to the
    script: a stock device that moves to the fork may have them.
  - The script can go once no device moves to the fork from a build that had
    PicoClaw.
- **Verify:** `scripts/ci/check-removed.sh` passes; it lists the files that may
  still name PicoClaw. On a device that ran PicoClaw, after
  an update, `pidof picoclaw` prints nothing and `/root/.picoclaw` is gone.

### F-008 — Flashable SD card image

- **Issue:** #46
- **Status:** done. Not yet tried on a device.
- **Why:** the fork could only be installed over a running system. Upstream
  added an image build in `432e850` (2026-12-22), but it publishes a `canary`
  release on every push to `main` and replaces the package, tag and release
  workflows that the fork's updates depend on.
- **What:**
  - The NanoKVM Build workflow builds the update package, builds the base system
    from Sipeed's SDK and merges the package into it with the SDK's
    `kvm/merge_nanokvm_app.sh`. F-036 says when it runs.
  - The SDK is pinned to a commit and the vendor's toolchain to a SHA-256.
    Upstream follows a branch and does not check the download.
  - A built base system is stored in the container registry, by
    `scripts/ci/base-store.sh`, under a tag made from the SDK commit, the toolchain
    and `scripts/ci/base-system.sh`. GitHub's cache alone was not enough: it drops
    what has not been used for 7 days. Only the release run on `main` can write to
    the registry. Upstream's other caches (ccache, buildroot downloads, apt) are
    left out. The step that builds it does not see the `VERSION` of the image,
    which would otherwise end up in the stored copy.
  - A manual run can build the base system on a self-hosted runner, in an Ubuntu
    chroot made by `scripts/ci/base-system.sh`. The other jobs, and everything
    on pull requests, stay on GitHub's runners. The chroot is kept between
    builds and holds a compiler cache.
  - `scripts/verify-image.sh` checks the finished image. Beyond upstream's
    checks, it requires that PicoClaw is absent and that the server can be
    loaded: Ubuntu's `riscv64-linux-gnu-strip` damages it and reports success,
    so merging must use the vendor's `strip`.
- **Touches:**
  - Added: the `base` and `image` jobs of `.github/workflows/build.yml`,
    `scripts/verify-image.sh`, `scripts/ci/base-system.sh`,
    `scripts/ci/base-store.sh`, the `store-base` job of `release.yml`.
  - Edited: `scripts/README.md`.
- **Left as is:** what the SDK puts in the base system, including its bundled
  `frpc` 0.59.0 and Tailscale 1.80.2.
- **Carrying it forward:**
  - The fork's jobs replace upstream's `full-image.yml`, which the F-003 commit
    deletes. When upstream changes its file, delete it again in that commit,
    then look through the change for fixes to the build steps. Upstream's
    version at `432e850` was checked on 2026-12-25.
  - To update the base system, review the SDK's `NanoKVM` branch from `SDK_SHA`
    onwards, then change `SDK_SHA`. The pull request builds a test image.
- **Verify:** a run of the workflow is green and its artifact holds an
  `.img.xz`; flashed to a card, the device boots and reports the version.

### F-009 — Pinned and verified Tailscale download

- **Issue:** #21
- **Status:** done. Not yet tried on a device.
- **Why:** the installer ran a download as root that only TLS vouched for, and
  unpacked it with a helper that followed links and did not confine paths.
- **What:**
  - The installer downloads one Tailscale version. Its version, archive size and
    SHA-256 are in `release.go`, and nothing is unpacked before they match.
  - A strict extractor writes only `tailscale` and `tailscaled`. It refuses an
    archive with links, devices, paths outside the archive's own directory,
    duplicates, or more than 96 MiB unpacked.
  - The install checks free space first (133 MiB), has a time limit (20 minutes,
    or 1 minute without data), runs one at a time and removes what an interrupted
    one left.
  - The settings page waits 25 minutes for the install instead of 1.
  - Installing leaves a Tailscale that is there alone, whatever its version. F-038
    adds an update.
- **Touches:**
  - Added, in `server/service/extensions/tailscale/`: `release.go`,
    `archive.go`, `archive_test.go`, `install_test.go`.
  - Edited: `install.go` (mostly rewritten) and `service.go` (the `Install`
    handler) in the same directory; `web/src/api/extensions/tailscale.ts`.
  - Deleted: `server/utils/untar.go`, `server/utils/unzip.go`.
- **Carrying it forward:**
  - Tailscale's security fixes reach devices only when the pin moves. Look at it
    before each release. `release.go` says how to move it.
  - When upstream changes `install.go`, keep the fork's version and take over
    only what is not about downloading or unpacking.
  - If upstream starts using `UnTarGz` or `Unzip` elsewhere, give that caller an
    extractor with the same checks instead of restoring the files.
- **Verify:** `scripts/ci/go-test.sh ./service/extensions/...` passes, and
  `grep -rn "tailscale_latest\|UnTarGz" server` finds nothing.

### F-010 — Check that PicoClaw stays removed

- **Issue:** #6
- **Status:** done
- **Why:** an upstream sync can bring PicoClaw back without a conflict, for example in a new file.
- **What:** `scripts/ci/check-removed.sh` fails when PicoClaw is named in the path or contents of a tracked file that is not on its list. The list holds the number of lines each file may have. The "Repository contents" job of the Checks workflow runs it.
- **Touches:**
  - Added: `scripts/ci/check-removed.sh`.
  - Edited: `.github/workflows/checks.yml` (one job and the header comment).
- **Carrying it forward:** no upstream file is touched. When the check fails after a sync, follow the notes in F-005 to F-007. Change the list only for an intended use, together with the "Verify" step of F-007.
- **Verify:** `scripts/ci/check-removed.sh` passes, and fails after `echo picoclaw > x && git add x`.

### F-011 — Prebuilt binaries recorded and checked

- **Issue:** #36
- **Status:** done. Open: building the kernel and `lontium_hdmi.ko` from the SDK, and dropping the tracked `libkvm.so` and `libkvm_mmf.so`.
- **Why:** nobody can review these files, they run as root or in the kernel, and an upstream sync could replace one unnoticed.
- **What:**
  - `docs/prebuilt-binaries.md` records the hash, size, origin and last upstream commit of every binary.
  - `scripts/ci/check-binaries.py` compares it with the repository in the Checks workflow. It finds binaries by content.
  - The committed `nanokvm_update_edid` tool is gone. The release build compiles it, and `package.sh` requires a riscv64 build of it.
- **Touches:**
  - Added: `docs/prebuilt-binaries.md`, `scripts/ci/check-binaries.py`.
  - Deleted: `tools/nanokvm_update_edid/nanokvm_update_edid`.
  - Edited: `.github/workflows/checks.yml` (one step), `.gitignore` (one line), `scripts/package.sh` (the checks for the tool).
- **Carrying it forward:**
  - When upstream changes a binary, the check fails after the rebase. Find the reason and origin of the new file, then update its row.
  - When upstream changes the committed EDID tool, delete it again.
  - Upstream's modules and boot image come from the `NanoKVM` branch of `sipeed/LicheeRV-Nano-Build`. Compare the source there when they change.
- **Verify:** `scripts/ci/check-binaries.py` passes, and fails after `printf x >> server/dl_lib/libisp.so`.
- **See also:** F-041 removed 25 of the libraries.

### F-012 — Hostname validation

- **Issue:** #19
- **Status:** done. Not yet tried on a device.
- **Why:** any text was accepted as the hostname. A value with line breaks
  added entries to `/etc/hosts`, and `S10uuid` used the stored value unquoted
  in shell commands and in a `sed` expression.
- **What:**
  - The server accepts one RFC 1123 label. The settings page checks the same
    pattern and shows errors.
  - The server and `S10uuid` rewrite only the `127.0.1.1` line of `/etc/hosts`,
    by whole field, and add it if it is missing.
  - `S10uuid` reduces a stored name or prefix to safe characters and falls back
    to the generated name. It keeps dots and underscores, which the server no
    longer accepts, so that upgraded devices keep their name.
- **Touches:**
  - Edited: `server/service/vm/hostname.go`, `kvmapp/system/init.d/S10uuid`,
    `web/src/pages/desktop/menu/settings/about/hostname.tsx`,
    `web/src/i18n/locales/en.ts` (two strings).
  - Added: `server/service/vm/hostname_test.go`.
- **Carrying it forward:**
  - In `S10uuid` the fork adds `read_hostname` and `update_hosts` and changes
    only the hostname part of `start`. Take upstream's changes to the MAC
    address code as they are.
  - `updateHosts()` in Go and `update_hosts()` in `S10uuid` follow the same
    rules. The tests run both on the same table.
  - Run the `S10uuid` tests as a normal user. They are skipped as root.
  - Upstream has its own version of this since `e8fb970`, with the same pattern in the server. The fork's stays: it changes only the device's
    own line of `/etc/hosts`, and keeps a stored name with dots or underscores. Only the suffix `0000`, for a device whose chip ID cannot be
    read, is taken over.
- **Verify:** `scripts/ci/go-test.sh ./service/vm/...` passes as a normal user.
  Setting the hostname to `a_b` in the settings page shows an error.

### F-013 — Bounded reads and no shell for file content in kvm_system

- **Issue:** #24
- **Status:** done. Not yet tried on a device.
- **Why:** the root daemon read whole files into 10 and 16 byte buffers without a
  length check, used `fopen` and `popen` results unchecked, and formatted the
  content of `/etc/kvm/gateway` into a command for `system()`. The USB state
  `not attached` alone overran its buffer, and so could the video quality set
  by a signed-in API client.
- **What:**
  - `system_io.{h,cpp}` holds the helpers: a bounded file read, a bounded read of
    a command's first line, an IP address check, and running a command from an
    argument list with a time limit. They do not depend on MaixCDK.
  - A missing or unreadable state file counts as empty.
  - The gateway must be an IPv4 or IPv6 address. Anything else counts as
    unreachable and is not passed to `ping`.
  - The route fields hold `INET6_ADDRSTRLEN` bytes, so that a cut-off address
    cannot pass for a valid IPv4 one.
  - `ip_changed()` compares strings. It compared all 16 bytes and missed changes
    whenever the bytes after the terminator were zero.
  - `kvm_system`'s own sources are built with `-fstack-protector-strong` if a
    CMake check can link it. `_FORTIFY_SOURCE` has no effect with musl.
  - The thread functions return a value. SIGINT now reaches the daemon while
    `ping` runs, so their ends are reached more often.
- **Touches:**
  - Added: `support/sg2002/kvm_system/main/lib/system_state/system_io.{h,cpp}`.
  - Edited, under `support/sg2002/kvm_system/main`: `CMakeLists.txt`,
    `include/config.h`, `src/main.cpp`, `lib/oled_ui/oled_ui.cpp`,
    `lib/system_ctrl/system_ctrl.cpp`, `lib/system_init/system_init.cpp`,
    `lib/system_state/system_state.cpp`.
- **Left as is:** `system()` and `popen()` with constant commands, and the
  unused `gen_*_conf` functions in `system_ctrl.cpp`.
- **Carrying it forward:**
  - When upstream adds a file read or a command to `kvm_system`, move it to the
    helpers. `read_command_line()` is for constant commands only.
  - `config.h` and `main.cpp` have CRLF line endings. Keep them.
- **Verify:** the build log says `HAVE_STACK_PROTECTOR_STRONG - Success`.
  `grep -rnE "fread|fgets|ftell" support/sg2002/kvm_system/main --include=*.cpp`
  finds only `system_io.cpp` and the logo in `oled_ctrl.cpp`. On a device, the
  OLED shows the address, USB state and stream values as before.

### F-014 — Atomic update installation with a boot check

- **Issue:** #23
- **Status:** done. Not yet tried on a device.
- **Why:** a power cut during an update could leave a half-filled `/kvmapp`, and
  nothing restored the backup. The device is often far from its owner.
- **What:**
  - The updater syncs the extracted package, renames `/kvmapp` to `/root/old`
    and the package to `/kvmapp`, and undoes the renames if one fails.
  - `S02kvmapp` renames the backup back at boot when `/kvmapp` is missing or
    incomplete. It uses a backup at most once.
  - The install migration replaces init scripts by rename, through
    `install-init-scripts.sh`, and syncs before it removes `kvm_new_app`.
  - The update lock is released when the service restart fails or is refused.
  - Installed files keep the package's modes; scripts and ELF programs are
    always executable.
- **Touches:**
  - Added: `kvmapp/system/init.d/S02kvmapp`,
    `kvmapp/system/install-init-scripts.sh`,
    `server/service/application/install_test.go`.
  - Edited: `server/service/application/install.go`, `update.go`;
    `server/utils/move_file.go` (`MoveFilesRecursively` removed);
    `support/sg2002/kvm_system/main/lib/system_init/system_init.cpp` (the
    `cp -f` lines and one `sync`); `scripts/package.sh` (comments).
  - Deleted: `server/utils/chmod.go`.
- **Left as is:** a new version that does not work is not rolled back. F-039
  covers a power cut while the migration writes `boot.sd`.
- **Carrying it forward:**
  - When upstream adds a `cp -f` of an init script to `new_app_init()`, add its
    name to the `install-init-scripts.sh` call.
  - `S02kvmapp` must stay in that call, and must sort before every script that
    uses `/kvmapp`.
  - `S02kvmapp` judges `/kvmapp` by `server/NanoKVM-Server`,
    `kvm_system/kvm_system` and `version`. If upstream moves or renames one of
    them, change the script in the same rebase, or it will undo good updates.
  - If upstream rewrites the installer, keep the order: sync the package, then
    rename, with no step that leaves both directories incomplete.
- **Verify:** `scripts/ci/go-test.sh ./service/application/` passes. On a device
  after an update, `/etc/init.d/S02kvmapp` exists; with `/kvmapp` renamed to
  `/root/old` by hand, a reboot brings it back.

### F-015 — Image download by URL limited to public addresses

- **Issue:** #20
- **Status:** done. Not yet tried on a device.
- **Why:** an account with `library.write` could make the device send requests to
  its own services and to the management network. A stalled download blocked
  offline updates until someone cancelled it.
- **What:**
  - Every connection of an image download is checked when it is dialed, after name
    resolution. Private ranges and the networks the device is connected to are
    refused unless `download.allowPrivateNetworks` is set in `server.yaml`.
    Loopback, link-local, reserved and the device's own addresses are always
    refused.
  - At most 10 redirects, none from HTTPS to HTTP, and no use of a proxy from the
    environment.
  - Limits on connecting, on the start of the response and on silence, but not on
    the whole transfer.
  - The name in the requested URL must end in `.iso` or `.img` before the download
    starts, and is the name that is stored.
  - The status endpoint returns the file name instead of the URL, and a `reason`
    that the storage page explains.
- **Touches:**
  - Added: `server/service/download/address.go`, `remote.go`, and their tests;
    `server/config/download_test.go`.
  - Edited: `server/service/download/service.go`, `server/config/types.go`,
    `server/proto/download.go`, `server/README.md`,
    `web/src/pages/storage/use-add-media.tsx`, `web/src/i18n/locales/en.ts`.
- **Left as is:** the Chinese and Japanese server READMEs and the other locale
  files.
- **Carrying it forward:**
  - The policy and the HTTP client are in files of the fork. In `service.go`,
    `downloadRemoteImage` has to get its response from `s.source.open`, and
    `DownloadImage` has to check the name before `beginDownload` and pass it the
    file name.
  - Four values in `service.go` are variables instead of constants or direct calls,
    so that the tests can run a whole download. If upstream adds another request to
    a URL that a user supplies, send it through `newRemoteSource` too.
- **Verify:** `go test ./service/download/` passes in `server/`;
  `grep -rn "http.DefaultClient" server/service/download` finds nothing.

### F-016 — MJPEG frames written only by the request handler

- **Issue:** #25
- **Status:** done. Not yet tried on a device.
- **Why:** one goroutine wrote every frame into every viewer's response. It could write into a response whose handler
  had returned, and a viewer that stopped reading stalled the stream for all.
- **What:**
  - Each viewer has a queue of one frame that keeps the newest. The streamer only offers frames to it and never waits.
  - The handler writes from its queue until the request ends.
  - A viewer that takes no data for 10 seconds is dropped. The deadline restarts every 64 KB and is off between frames,
    because HTTP/2 enforces it while the stream is idle.
- **Touches:**
  - Added: `server/service/stream/mjpeg/viewer.go`, `viewer_test.go`.
  - Edited: `server/service/stream/mjpeg/mjpeg.go` (the end of `Connect`), `streamer.go` (the client type, the send
    loop, a `run` field so that tests can replace the capture; `writeFrame` removed).
- **Carrying it forward:**
  - If upstream changes `writeFrame` or the multipart format, make the change in `viewer.go`.
  - Viewers use a frame after `VideoFrame.Release`. That is safe only while `KvmVision.acquireFrame` copies the data
    into Go memory (`C.GoBytes`). If upstream stops copying, copy the frame once in `streamFrames`.
  - A frozen HTTP/2 connection is closed by `WriteByteTimeout` on the HTTPS server (#22), not by this change.
- **Verify:** `scripts/ci/go-test.sh -race ./service/stream/mjpeg/` passes, and `grep -n gin
  server/service/stream/mjpeg/streamer.go` finds nothing.

### F-017 — Login limits, and password checks outside the account lock

- **Issue:** #15
- **Status:** done. Not yet tried on a device.
- **Why:** goal 2. Password guessing was not limited by default, and every login attempt held the lock that all session checks
  need, so anyone could stall the UI for logged-in users.
- **What:**
  - The lockout per address is on by default: 5 failures, 300 seconds. `0` in `server.yaml` means the default, because earlier
    releases wrote it into every file. A negative value turns the limits off.
  - An account has its own counter with a growing delay of at most 30 seconds.
  - A browser that has logged in before is counted separately, through a cookie signed with the stored password hash.
  - An attempt is counted before its password is checked. Both tables are bounded and drop the oldest record.
  - bcrypt runs one at a time and never with the account store locked. Every refused login runs exactly one.
- **Touches:**
  - Deleted: `server/service/auth/brute_force.go`.
  - Added: `server/service/auth/login_throttle.go`, `server/service/auth/known_client.go`, `server/authn/password.go`,
    `server/authn/first_read.go`, `server/config/security.go`, and their tests.
  - Edited: `server/authn/store.go` (`Authenticate` and `passwordMatches` moved to `password.go`; `loadLocked` became
    `readLocked` and no longer hashes), `server/service/auth/login.go` (`Login`, `loginFailed`),
    `server/service/auth/password.go` (one block), `server/proto/auth.go` (one type), `server/config/default.go`,
    `web/src/pages/auth/login/index.tsx`, `server/README.md`, `server/README_ZH.md`.
- **Carrying it forward:**
  - If upstream changes `brute_force.go`, keep it deleted and check whether `login_throttle.go` needs the same fix.
  - If upstream changes `Authenticate`, apply the change in `password.go`. New code must hash with `hashPassword`, before it
    takes the store lock.
  - If upstream changes how `loadLocked` reads the file, apply it in `readLocked`. A branch that needs a hash returns
    `hashingNeeded` instead of computing it.
- **Verify:** `scripts/ci/go-test.sh -race ./authn ./service/auth ./config` passes, and `grep -rn "bcrypt\.\(Generate\|Compare\)" server
  --include=*.go` finds, outside tests, only the two variables in `server/authn/password.go`.

### F-018 — Script runner and device settings hardened

- **Issue:** #30
- **Status:** done. Not yet tried on a device.
- **Why:** script names from requests went into a root shell, and several device settings took any value.
- **What:**
  - Scripts, init scripts and system tools are started with an argument vector, never through `sh -c`.
  - Script and autostart names are plain file names in their directory (`scriptFile`).
  - Foreground scripts: 10 minutes and 4 MiB of output, then the process group is killed. Uploads: 10 MiB, autostart
    scripts 1 MiB. Background scripts have no time limit.
  - Ranges: swap 0 to 2048 MB, GPIO press up to 60 s, memory limit 50 to 1024 MB, web title 256 characters, Wake-on-LAN
    name 64 characters, terminal sessions 0 to 64. A session limit of 0 allows 64.
  - The saved memory limit is applied at start-up.
  - `/etc/inittab` holds at most one swap entry and is replaced atomically.
  - The mouse jiggler's state is guarded by its mutex.
  - Closing a terminal also ends the program in its foreground.
  - Tailscale logins share one process.
- **Touches:**
  - Added: in `server/service/vm/`: `script_runner.go`, `inittab.go`, `terminal_process.go`, `script_test.go`,
    `inittab_test.go`, `terminal_process_test.go`, `jiggler/jiggler_test.go`; `server/service/extensions/tailscale/login.go`,
    `login_test.go`; `server/config/terminal_test.go`; `server/proto/vm_test.go`; `server/service/network/wol_test.go`;
    `server/utils/memory_test.go`.
  - Edited: in `server/service/vm/`: `script.go`, `autostart.go`, `swap.go`, `memory.go`, `mdns.go`, `ssh.go`, `tls.go`,
    `terminal_session.go`, `virtual-device.go`, `jiggler/jiggler.go`; `server/service/hid/status.go` (one command);
    `server/service/network/wol.go`; `server/service/extensions/tailscale/cli.go`; `server/config/config.go`, `default.go`;
    `server/proto/vm.go`, `network.go` (validation tags); `server/utils/memory.go`; `server/main.go` (one call);
    `web/src/pages/desktop/menu/settings/terminal/index.tsx`, `settings/appearance/web-title.tsx`, `wol/index.tsx` (one
    attribute each); `web/src/i18n/locales/en.ts` (one string).
- **Left as is:** the other locales still say that 0 means unlimited sessions. Editing 24 locale files costs more in rebase
  conflicts than the difference is worth.
- **Carrying it forward:**
  - If upstream changes `RunScript`, keep `runScriptInForeground` and `runScriptInBackground` and take over the rest.
  - If upstream adds a swap size, a longer press or another choice in the web UI, check it against the tags in
    `server/proto/vm.go`. `TestDeviceSettingRanges` lists what the UI offers today.
  - If upstream calls `InitGoMemLimit` itself, drop the call in `main.go`.
  - New `exec.Command("sh", "-c", ...)` calls from upstream should become argument vectors.
  - Upstream limits swap to 512 MB, the web title to 128 characters and the jiggler's modes since `e8fb970`. Keep the fork's limits. Upstream's
    check in `web_title.go`, `web_title_test.go` and `swap_test.go` come in without a conflict; drop them.
- **Verify:** `scripts/ci/go-test.sh ./service/vm/... ./service/extensions/... ./utils/... ./proto/...` passes;
  `grep -rnE '"sh", *"-c"' server --include=*.go` finds nothing (only `wifi.go` until #18 is merged);
  `grep -n InitGoMemLimit server/main.go` finds the call.

### F-019 — Forced password change for the default account

- **Issue:** #7
- **Status:** done. Not yet tried on a device.
- **Why:** a new or reset device has the account `admin`/`admin`. Upstream only
  showed a notification that could be dismissed, so anyone who reached the web
  port had full admin rights, including a root terminal.
- **What:**
  - `CheckToken` refuses a session whose account has `MustChangePassword` set,
    except on the routes in `passwordChangeRoutes`: account info, password
    state, password change and logout. The answer is 403 with code `-10` and
    message `password_change_required`.
  - The re-read of the account for long-lived connections and the periodic
    session recheck apply the same rule.
  - `GET /api/auth/account` reports `mustChangePassword`. The web UI's
    `ProtectedRoute` sends such an account to the password page, where "Cancel"
    becomes "Logout".
  - The dismissible notification and its "skip for three days" setting are gone.
  - The login page no longer prints the default web and SSH credentials.
- **Touches:**
  - Added: `server/middleware/password_change.go`, and
    `password_change_test.go` in `server/middleware`, `server/router` and
    `server/service/auth`.
  - Edited, in `server/`: `middleware/jwt.go`, `proto/auth.go`,
    `service/auth/login.go`, `README.md`, `README_ZH.md`, and the tests
    `middleware/jwt_test.go` and `service/auth/service_test.go`.
  - Edited, in `web/src/`: `api/auth.ts`, `components/auth.tsx`,
    `components/head.tsx`, `lib/localstorage.ts`, `pages/auth/login/tips.tsx`,
    `pages/auth/password/index.tsx`, `pages/desktop/index.tsx`,
    `pages/desktop/notification.tsx`.
- **Carrying it forward:**
  - A new route is covered as long as it uses `CheckToken`. The route table test
    fails for one that does not. Add it to `loginFreeRoutes` there only if it is
    meant to work without a login.
  - Tests that log in as `admin`/`admin` and call other routes must set a
    password first.
  - The strings `auth.tips.reset3` and `auth.tips.reset4` are unused. They stay
    in the locale files to avoid conflicts.
- **Verify:** `scripts/ci/go-test.sh ./middleware/ ./router/ ./service/auth/`
  passes. On a reset device, logging in with `admin`/`admin` leads to the
  password page, opening `/#/terminal` leads back to it, and `GET /api/vm/info`
  with that session answers 403.

### F-020 — Validated Wi-Fi credentials and a safe supplicant configuration

- **Issue:** #18
- **Status:** done. Not yet tried on a device.
- **Why:** an SSID with a line break could add lines to a configuration file read by a root daemon, also from the login-free setup page, and the passphrase was stored world-readable.
- **What:**
  - The server checks the SSID (1 to 32 bytes, no control characters) and the password (8 to 63 bytes without control characters, or 64 hex digits) before it writes anything.
  - `S30wifi` writes the SSID as hex and only the key derived by `wpa_passphrase`. It is the only place that generates the configuration, because it runs before the server and takes unchecked files from `/boot`.
  - Credential files, `/etc/wpa_supplicant.conf`, `/etc/hostapd.conf` and `/kvmapp/kvm/ap.pass` are mode 0600. `S30wifi` fixes existing files whenever it runs, and the install migration calls `S30wifi permissions`.
  - The two Wi-Fi forms show which values are allowed.
- **Touches:**
  - Added: `server/service/network/wifi_credentials.go`, `wifi_credentials_test.go`, `wifi_script_test.go`.
  - Edited: `kvmapp/system/init.d/S30wifi`; `server/service/network/wifi.go`; `support/sg2002/kvm_system/main/lib/system_init/system_init.cpp` (one call); `web/src/pages/wifi/index.tsx`; `web/src/pages/desktop/menu/settings/network/wifi.tsx`; `web/src/i18n/locales/en.ts` (one string).
- **Left as is:** open networks, which upstream does not support either.
- **Carrying it forward:**
  - If upstream changes how `S30wifi` starts wpa_supplicant, keep `gen_wpa_supplicant_conf` and `write_private`, and never copy the SSID or passphrase into the file.
  - The script must keep accepting every credential that worked before: a device that is only reachable over Wi-Fi has to reconnect after an update. Do not make it as strict as the server.
  - `S30wifi` needs `hexdump` from BusyBox, which `S10uuid` uses too.
- **Verify:** `scripts/ci/go-test.sh ./service/network/` passes. On a device, `ls -l /etc/kvm/wifi.* /etc/wpa_supplicant.conf` shows `-rw-------`, and the configuration has a hex SSID and no `#psk` line.

### F-021 — Stronger Wi-Fi setup key, setup only from the access point

- **Issue:** #13. The printed key is removed by #29.
- **Status:** done. Not yet tried on a device.
- **Why:** someone nearby or on the same LAN could guess the setup key while setup mode was on and move the device to a Wi-Fi network of their choosing.
- **What:**
  - The key is 12 characters from `/dev/urandom` out of 32 unambiguous symbols (60 bits), written with mode 0600 and never passed through a shell.
  - The setup endpoints answer only clients whose address is in the subnet of `wlan0` and that connect to its address. The address of the connection alone is not enough: Linux accepts packets for it on every interface.
  - 10 wrong keys lock the endpoints until there is a new key.
  - `kvm_system` ends setup mode after 10 minutes.
  - hostapd: WPA2-PSK, CCMP only, `auth_algs=1`.
- **Touches:**
  - Added: `server/service/network/wifi_setup.go`, `wifi_setup_test.go`.
  - Edited: `server/service/network/service.go`, `wifi.go`, `wifi_script_test.go`; `kvmapp/system/init.d/S30wifi`; in `support/sg2002/kvm_system/main/`: `include/config.h`, `src/main.cpp` (one call), `lib/system_ctrl/`, `lib/oled_ui/oled_ui.cpp` (two text pages); `web/src/pages/wifi/index.tsx`; `web/src/i18n/locales/en.ts` (two strings).
- **Carrying it forward:**
  - `config.h` and `main.cpp` have Windows line endings. Keep them.
  - The setup URL must fit a version 3-M QR code (42 bytes), which leaves at most 13 characters for the key. The small OLED font has no lower case.
  - A new login-free setup endpoint must call `s.setup.authorize` first.
- **Verify:** `scripts/ci/go-test.sh ./service/network/` passes. On a device in setup mode, the setup page works for a phone on the access point, and answers "not available" on the wired address. Setup mode ends by itself after 10 minutes.

### F-022 — Secrets on the device, login lifetime and input logging

- **Issue:** #29
- **Status:** done. Not yet tried on a device.
- **Why:** saving a setting stored the session secret, readable by every user; logins lasted 31 days without an idle limit; and debug logs recorded keystrokes.
- **What:**
  - `server.yaml` is edited value by value as a YAML tree and replaced atomically with mode 0600. The configuration in memory is never written to disk.
  - At start-up the server removes group and other access from every file of its own that holds credentials, and from its log file.
  - Logout always revokes. `revokeTokensOnLogout` is accepted and ignored.
  - A login lasts 7 days (was 31) and ends after `jwt.idleTimeout` seconds without use (24 hours). A request in progress counts as use, so open connections are not cut. The last use is kept in memory per token ID; tokens without an ID, from older releases, are refused.
  - `refreshTokenDuration: 2678400`, which older releases wrote into every file, means the new default.
  - Input reports, pasted characters, the Tailscale login URL and the Wi-Fi setup key are not logged.
- **Touches:**
  - Added, in `server/`: `secret_files.go`, `middleware/idle.go`, `utils/restrict.go`, tests for each, `config/jwt_test.go`, `service/auth/logout_test.go`, `service/hid/log_test.go`, `service/ws/log_test.go`.
  - Edited, in `server/`: `config/` (`file.go` rewritten, `config.go`, `default.go`, `jwt.go`, `types.go`, `file_test.go`); `main.go` (one line); `middleware/jwt.go`; `service/auth/login.go`; `service/vm/tls.go`; `service/ws/client.go`; `service/hid/` (`hid.go`, `keyboard.go`, `mouse.go`, `paste.go`, `leader_key.go`); `service/extensions/tailscale/service.go`; `logger/logger.go`; `utils/cert.go`; the three READMEs.
  - Edited: `support/sg2002/kvm_system/main/lib/oled_ui/oled_ui.cpp` (one `printf` removed).
- **Left as is:** a session secret that an older release stored in `server.yaml`. It cannot be told apart from one the owner set.
- **Carrying it forward:**
  - Upstream's `config.Read`, `Write` and `parse` are gone. If upstream stores another setting, add a function next to `EnableTLS` that calls `update`; do not bring back a function that writes a whole `Config`.
  - If upstream adds a file with credentials, create it with mode 0600 and add it to `secretFiles`.
  - Look through new `log.` calls in `service/hid` and `service/ws` for report contents.
- **Verify:** `scripts/ci/go-test.sh` passes. On a device, after changing the terminal session limit, `ls -l /etc/kvm/server.yaml` shows `-rw-------` and `secretKey` is still empty.

### F-023 — Same-origin check for state-changing requests

- **Issue:** #16
- **Status:** done. Not yet tried on a device.
- **Why:** protection against cross-site requests rested on the session cookie's `SameSite` attribute, which treats other ports and sibling hosts as the same site.
- **What:**
  - `middleware.RejectCrossOrigin()` runs before every API route and answers 403 to a state-changing request from another origin. Requests without `Origin` and `Sec-Fetch-Site` pass.
  - `X-Forwarded-Proto` is not read anywhere. The WebSocket check and the cookie's `Secure` attribute take the scheme from `Origin`, or from TLS on the device.
  - The vite development server forwards `/api` to `NANOKVM_URL` instead of calling the device across origins.
- **Touches:**
  - Added: `server/middleware/cross_origin.go`; `cross_origin_test.go` beside it; `server/router/router_test.go`; `server/service/auth/login_test.go`.
  - Edited: `server/router/router.go` (one line and an import), `server/middleware/session.go` (`CheckWebSocketOrigin`), `server/service/auth/login.go` (the two cookie functions), `server/README.md` (one section), `web/vite.config.ts`, `web/.env.development`, `web/README.md`, `README_ZH.md`, `README_JA.md`.
- **Carrying it forward:**
  - Keep `r.Use(middleware.RejectCrossOrigin())` in `server()` before the first route. gin applies it only to routes registered after it.
  - If upstream reads `X-Forwarded-Proto` or `X-Forwarded-Host` in a new place, use `Origin` instead or require a configured proxy.
  - A new `GET` route must not change state. The check does not cover it.
  - `web/src/lib/service.ts` still understands `VITE_SERVER_IP`. Nothing sets it any more.
- **Verify:** `scripts/ci/go-test.sh ./router/... ./middleware/...` passes; `grep -rn X-Forwarded server --include=*.go` finds only tests and one comment in `login.go`.

### F-024 — Safer "authentication: disable"

- **Issue:** #14
- **Status:** done. Not yet tried on a device.
- **Why:** in this mode every request was the administrator's, and a wildcard CORS policy let any web page read the API.
- **What:**
  - No CORS policy in any mode. The `rs/cors` dependency is removed.
  - `middleware.LoginRequired()` replaces the direct checks of `conf.Authentication`. In this mode it skips the login only for IP addresses, `localhost`, the device's own names and `security.allowedHosts`.
  - Under other names the normal login applies, and the default password is refused with code `-6`.
- **Touches:**
  - Added: `server/middleware/device_host.go` and its test, `server/config/allowed_hosts_test.go`.
  - Edited: `server/main.go` (CORS lines removed), `server/middleware/jwt.go` (`authenticate`), `server/service/auth/login.go`, `password.go`, `server/config/types.go`, `server/go.mod`, `go.sum`, `server/README.md`, `README_ZH.md`, `README_JA.md`, `web/src/pages/auth/login/index.tsx` (one line), `web/src/i18n/locales/en.ts` (one string), and the tests in `server/router/` and `server/service/auth/`.
- **Carrying it forward:**
  - If upstream adds another `Authentication == "disable"` check in a request handler, use `!middleware.LoginRequired(c.Request)`.
  - If upstream restores or changes the CORS policy in `main.go`, delete it again and run `go mod tidy`.
  - In `Login`, the default-password check must stay before the session cookie is set.
- **Verify:** `scripts/ci/go-test.sh ./middleware/... ./service/auth/... ./config/...` passes; `grep -rn rs/cors server` finds nothing; `grep -rn 'Authentication [!=]= "disable"' server --include=*.go` finds only `device_host.go`, `config.go`, and `login.go` (the default-password check).

### F-025 — Remote access limited to administrators, terminal sessions per account

- **Issue:** #17
- **Status:** done. Not yet tried on a device.
- **Why:** goal 2. The `network`, `device` and `tailscale` grants could turn HTTPS off, start SSH, or join the device to another
  tailnet, and any `terminal` holder could use the shells of other accounts.
- **What:**
  - Changing TLS, SSH or Tailscale needs the administrator role. The SSH state and the Tailscale status stay readable with `device`
    and `tailscale`.
  - A terminal session can be listed, attached to, renamed and closed only by its owner and by administrators.
  - The shells of an account end when its logins are revoked, when it loses `terminal`, and when it stops being an administrator.
  - The web UI disables or hides the controls for other accounts.
- **Touches:**
  - Added: `server/middleware/terminal_sessions.go`, `server/service/vm/terminal_access.go`, their tests,
    `server/router/permissions_test.go`, `server/service/auth/terminal_sessions_test.go`,
    `web/src/pages/desktop/menu/settings/tailscale/overview.tsx`.
  - Edited, server: `router/vm.go`, `router/extensions.go`, `middleware/session.go` (two calls), `service/auth/users.go` (one block),
    `service/vm/terminal.go`, `terminal_session.go`, `terminal_test.go`, `README.md`, `README_ZH.md`.
  - Edited, web: `settings/network/tls.tsx`, `settings/device/ssh.tsx`, `settings/tailscale/index.tsx` and `header.tsx`,
    `pages/terminal/index.tsx`, three strings in every locale file, one new string in `en.ts`.
- **Carrying it forward:**
  - A new upstream route that changes TLS, SSH, Tailscale or another remote-access service belongs in the administrator group.
  - Look up a session for a request with `terminalSessionFor`, never with `terminalSessions.get`.
  - `RevokeUserSessions` and `RefreshUserSessions` must drop the connections before they close the shells. Otherwise a shell that is
    just starting can survive.
  - `TestTerminalSendsSessionIDOnWebSocketConnect` is upstream's and expected any account to use any session. The fork runs it as an
    administrator.
  - In the locale files, take upstream's version and correct `effectDevice`, `effectNetwork` and `effectTailscale` again.
- **Verify:** `scripts/ci/go-test.sh ./router ./middleware ./service/auth ./service/vm` passes, and
  `grep -rn "terminalSessions.get(" server --include=*.go` finds, outside tests, only `terminal_access.go`.

### F-026 — Limits on console and stream sockets

- **Issue:** #26
- **Status:** done. Not yet tried on a device.
- **Why:** goal 2. An account with only `console.view` could use up the memory of the device or disturb the input of other users.
- **What:**
  - The console and WebRTC signaling sockets have a read limit. Signaling also limits the total size of offers and candidates of one connection.
  - `middleware.ConnectionLimiter` counts console sockets (16 per user, 32 in total) and H.264 sockets, WebRTC and direct together (8 and 16). It never refuses a connection; it closes the one that has been silent longest with code 1013.
  - The signaling socket is pinged, and closed when the peer is silent for 45 seconds or sends no valid offer within 15. The peer connection is created for the first offer.
  - Opening the HID devices for a new client leaves open handles alone. View-only clients open only the LED reader and have no input queues.
  - Status broadcasts go through a queue per client.
  - The frame-detect pause is limited to 60 seconds, does not hold the request, and restores the previous setting.
- **Touches:**
  - Added: `server/middleware/connection_limiter.go`, `server/service/stream/connections.go`, `server/service/stream/webrtc/guard.go`, `server/service/stream/mjpeg/frame_detect_pause.go`, `server/service/ws/status_queue.go`, and tests (`connection_limiter_test.go`, `direct/connect_test.go`, `webrtc/guard_test.go`, `mjpeg/frame_detect_pause_test.go`, `ws/limits_test.go`).
  - Edited: `server/service/ws/` (`client.go`, `service.go`, `types.go`, `manager.go`, `capture_status.go`, `h264_mode.go`, `storage.go`), `server/service/stream/webrtc/` (`h264.go`, `client.go`, `signaling.go`), `server/service/stream/direct/h264.go` (five lines), `server/service/stream/mjpeg/frame-detect.go`, `server/service/hid/` (`hid.go`, `leds.go`, their tests), `web/src/pages/desktop/screen/direct.worker.ts`.
- **Carrying it forward:**
  - A new long-lived socket needs a read limit, a deadline and a slot from a `ConnectionLimiter`.
  - A new broadcast to console clients has to use `enqueueStatus`, not `Write`.
  - If upstream makes messages larger, raise `maxClientMessageSize` or the limits in `webrtc/guard.go`.
  - `offerWait` in `guard.go` has to stay above the 13 seconds after which `h264-webrtc.tsx` gives up (its connection timeout plus its reconnect delay).
- **Verify:** `go test ./middleware ./service/ws ./service/hid ./service/stream/...` passes. In the browser, WebRTC and direct video connect, and both still run after a minute.

### F-027 — Request body limits and server timeouts

- **Issue:** #22
- **Status:** done
- **Why:** request bodies were read without a limit, also before login, and the
  server had no timeouts. The device has 256 MB of RAM, so one client could use
  up its memory or hold connections open for good.
- **What:** a middleware limits the body of every route to 64 KiB and answers
  413 above that. Routes that need more are listed by method and path in one
  table. Small bodies are read before the handler runs; listed routes read
  theirs after the login check, and `ErrRsp` answers 413 (or 408 for a stalled
  upload) when that read failed. All listeners set header, request and idle
  timeouts and a header size limit, and no write timeout. Uploads have no total
  time limit, only a limit on how long nothing may arrive.
- **Touches:** new `server/middleware/body_limit.go`,
  `server/middleware/http_server.go`, `server/proto/err_status.go` and
  `server/router/body_limits.go` with tests; small edits in `server/main.go`
  (gin's `Run` and `RunTLS` replaced), `server/middleware/https_redirect.go`,
  `server/proto/response.go` (`ErrRsp`), `server/router/router.go`,
  `server/router/mcp.go` and `web/src/lib/http.ts`.
- **Carrying it forward:** a new upstream route that takes a file or a large
  body needs an entry in `server/router/body_limits.go`, or it answers 413. A
  renamed route needs its entry renamed; the router test finds that. If upstream
  raises an upload limit in a handler, raise it in the table too. If upstream
  adds a listener, start it with `middleware.ListenAndServe` or
  `ListenAndServeTLS`. A new handler that reads a listed route's body has to
  report errors through `ErrRsp`, or use `middleware.BufferBody` as the MCP
  route does.
- **Verify:** `scripts/ci/go-test.sh ./middleware/ ./router/`. No
  `r.Run`, `r.RunTLS` or `http.ListenAndServe` in `server/` outside
  `server/middleware/http_server.go`.

### F-028 — Reset button without known passwords

- **Issue:** #28
- **Status:** done
- **Why:** holding the button set the root password to `root` and the web login to `admin`/`admin`, so brief access to the device
  became remote root access.
- **What:**
  - A reset turns SSH off, removes all web accounts, and gives `admin` and root one random password, shown on the OLED until a
    button press or for 10 minutes.
  - Without a working screen, or if the password cannot be stored or shown, the account file is removed, so the server creates
    its default account with a forced password change (F-019, #7). The root entry in `/etc/shadow` becomes `*`.
  - `kvm_system` writes both files itself, by rename. For the web account it uses the server's legacy single-account format.
  - The button press is timed with the monotonic clock, and a release without a press is ignored.
  - A reset ends login lockouts. The server sees it from the account file, which is missing or in the old format then. It checks
    no password before that file has the current format again, so this cannot be used to get around the limit.
- **Touches:**
  - Added: `support/sg2002/kvm_system/main/lib/system_ctrl/password_reset.cpp`, `password_reset.h`;
    `support/sg2002/kvm_system/main/lib/oled_ui/reset_ui.cpp`, `reset_ui.h`; `server/authn/device_reset_test.go`.
  - Edited: `support/sg2002/kvm_system/main/src/main.cpp` (OLED and key threads); `lib/system_ctrl/system_ctrl.cpp` (old
    `kvm_reset_password` removed; the new one is in `reset_ui.cpp`); `lib/oled_ctrl/oled_ctrl.cpp`, `oled_ctrl.h`
    (`oled_responds`); `server/authn/first_read.go`; `server/service/auth/login.go`, `login_throttle.go`, `login_limit_test.go`;
    `server/README.md`; `web/src/i18n/locales/en.ts` (one string); `web/src/pages/auth/login/tips.tsx` (one line).
- **Carrying it forward:**
  - If upstream changes `kvm_reset_password()` in `system_ctrl.cpp`, delete it there again.
  - In `main.cpp`, `kvm_reset_ui_disp()` has to run before the page switch and `kvm_reset_ui_dismiss()` before the handling of
    long and short presses.
  - The server has to keep reading the legacy account format. `TestResetButtonPasswordReplacesAllAccounts` fails if it stops.
  - `main.cpp` and `oled_ctrl.h` have CRLF line endings.
- **Verify:** `grep -rn "passwd root" support/sg2002/kvm_system` finds nothing; `scripts/ci/go-test.sh ./authn/...` passes; on a
  device with a screen, hold the button for 10 seconds and log in with the password it shows.

### F-029 — No outbound connections by default

- **Issue:** #38
- **Status:** done. Not yet tried on a device.
- **Why:** a KVM is often used on an isolated network, but by default it used a
  public STUN server, a public DNS list and an update check on every console
  open.
- **What:**
  - `stun` defaults to `disable`, and an empty or missing value means the same.
    A server named in the file is kept, including upstream's old default: every
    earlier version wrote it, so it cannot be told from an owner's choice.
  - The update check on opening the console runs only if Automatic Check is on.
    The setting is stored per browser, like the three-day pause after a notice
    was seen, and turning it on ends that pause. The update page still checks
    when opened.
  - `kvm_system` no longer writes public resolvers to `/boot/resolv.conf` on a
    new image. The base image uses that file in place of the DNS servers from
    DHCP; without it, DHCP works, and `S30eth` adds the gateway as DNS server
    for a static address.
  - `README.md` lists every outbound connection and how to turn it off.
- **Touches:**
  - Added: `server/config/default_test.go`,
    `server/service/stream/webrtc/ice_test.go`,
    `web/src/pages/desktop/menu/settings/update/auto-check.tsx`.
  - Edited: `server/config/default.go`; `server/README.md`, `README_ZH.md`,
    `README_JA.md`;
    `support/sg2002/kvm_system/main/lib/system_init/system_init.cpp`
    (`build_complete_resolv()` removed); `web/src/lib/localstorage.ts`;
    `index.tsx` in `web/src/pages/desktop/menu/settings/` and its `update/`;
    `web/src/i18n/locales/en.ts`; `scripts/verify-image.sh`; `README.md`.
- **Left as is:** `ntpd` from the base image, which contacts `pool.ntp.org`
  from boot. The STUN and DNS servers already stored on existing devices.
- **Carrying it forward:**
  - Keep `disable` written out as the default. Upstream reads an empty value as
    its public server, so an empty default would turn STUN on for a device that
    goes back to upstream firmware.
  - If upstream changes `build_complete_resolv()`, delete it again.
  - When `SDK_SHA` changes, check that the SDK's `udhcpc/default.script` and
    `S02config` still treat `/boot/resolv.conf` this way.
  - When upstream adds something that contacts an outside host, turn it off by
    default and add it to the list in `README.md`.
- **Verify:** `scripts/ci/go-test.sh` and `scripts/verify-image.sh` pass;
  `grep -rnE 'stun\.l\.google|8\.8\.8\.8' server support --include='*.go'
  --include='*.cpp'` finds only `default_test.go`. With the browser's network
  panel open, loading the console sends no request to
  `/api/application/version`.

### F-030 — SSH off by default, no known root password

- **Issue:** #8
- **Status:** done. Not yet tried on a device.
- **Why:** a device on a shared network offered root login over SSH with a publicly
  known password until the owner stepped in.
- **What:**
  - `S50sshd` starts SSH only if `/etc/kvm/ssh_enabled` exists and `ssh_stop` does
    not. Switching SSH on or off changes both files.
  - `migrate-access.sh` runs in the install migration before the init scripts are
    replaced. If the installed `S50sshd` does not mention `ssh_enabled`, the device
    follows the old rule, and its state is translated.
  - The server refuses to switch SSH on while root has a known password, which it
    finds by checking the hash in `/etc/shadow`. `GET /api/vm/ssh` reports
    `defaultPassword` for a device that has SSH on in that state, and the settings
    page warns.
  - The image build replaces the root password with `*`.
  - `/boot/start_ssh_once` starts SSH for one boot, and is used up at every start.
  - The iptables rules in `S95nanokvm` are removed.
  - With SSH off, the web terminal is the only remote shell, and the root password
    depends on changing the web password. So both have to work:
    - `S95nanokvm restart` survives the end of the terminal or script it was started
      from. Before, the server stopped and did not come back.
    - A password change removes an `/etc/shadow+` that a power cut left behind and
      tries again. BusyBox's `passwd` refuses to work as long as that file exists.
    - With `authentication: disable`, a password change is for the device owner
      account, also if that is not called `admin`.
- **Touches:**
  - Added: `kvmapp/system/migrate-access.sh`, `scripts/ci/lock-root-password.sh`,
    `server/service/vm/ssh_password.go`, `ssh_test.go`,
    `restart_test.go`; `server/utils/unix_crypt.go`, `unix_crypt_test.go`;
    `server/service/auth/root_password_test.go`.
  - Edited: `kvmapp/system/init.d/S50sshd`, `S95nanokvm`;
    `system_init.cpp` (two lines); `server/service/vm/ssh.go`; `server/proto/vm.go`;
    `server/service/auth/password.go`, `service_test.go`; `server/authn/store.go`
    (`DeviceOwner`); `web/src/pages/desktop/menu/settings/device/ssh.tsx`;
    `web/src/i18n/locales/en.ts`; `.github/workflows/build.yml`;
    `scripts/verify-image.sh`; `scripts/README.md`; `README.md`.
- **Carrying it forward:**
  - `migrate-access.sh` has to run before anything replaces `/etc/init.d/S50sshd`.
  - If upstream changes `S50sshd`, keep the word `ssh_enabled` in it: the migration
    recognises the new rule by it.
  - If upstream adds iptables rules to `S95nanokvm` again, check whether they do
    anything before keeping them.
  - If the base system gets another default password, add it to
    `knownRootPasswords`.
  - If upstream changes `restart` in `S95nanokvm`, keep the two `trap` lines and the
    redirection of the daemons. `restart_test.go` fails without them.
- **Verify:** `scripts/ci/go-test.sh ./service/vm/... ./utils/...` passes as a user
  other than root. A freshly flashed device does not listen on port 22, and
  `grep ^root: /etc/shadow` there starts with `root:*:`.

### F-031 — The controlled machine cannot reach the device over USB

- **Issue:** #27
- **Status:** done. Not yet tried on a device.
- **Why:** a KVM has to stay safe from the machine it controls. That machine got a
  network link to the web UI and SSH, and a writable disk that the device mounts.
- **What:**
  - `usb-firewall.sh` drops everything that comes in on `usb*` except DHCP, IPv6
    neighbour discovery and answers to the device's own connections, unless
    `/etc/kvm/usb_access` says `allow`. If it fails, the link goes down.
  - `S03usbdev` runs it first and offers no virtual network if it fails.
  - The setting is for administrators, next to the virtual network switch.
  - `migrate-access.sh` decides the setting once per device: `allow` if USB is the only
    network with a link during the update that brings this change, else `block`.
  - `S03usbdev` serves only the data partition or a file below `/data`.
  - `/data` is mounted with `nosuid,nodev,noexec` in `S01fs` and on every remount.
- **Touches:**
  - Added: `kvmapp/system/usb-firewall.sh`, `server/service/vm/usb_access.go`,
    `usb_access_test.go`, `server/service/storage/data_test.go`.
  - Edited: `kvmapp/system/init.d/S01fs`, `S03usbdev`; `kvmapp/system/migrate-access.sh`;
    `system_init.cpp` (two lines); `server/service/storage/data.go`;
    `server/service/vm/virtual-device.go`; `server/router/vm.go`; `server/proto/vm.go`;
    `web/src/api/virtual-device.ts`;
    `web/src/pages/desktop/menu/settings/device/virtual-devices.tsx`;
    `web/src/i18n/locales/en.ts`; `scripts/verify-image.sh`; `README.md`;
    `server/README.md`.
- **Left as is:** the kernel still parses file systems that the target wrote. F-040
  switches the virtual network and the writable virtual disk off in new images.
- **Carrying it forward:**
  - Any new way to bring up a USB network has to run `usb-firewall.sh` first and stop if
    it fails.
  - Keep the call to `usb-firewall.sh` in `S03usbdev`: the migration recognises the new
    script by that name.
  - If upstream mounts or remounts `/data` in another place, add the three options.
    `TestBootScriptMountsDataWithTheSameOptions` covers the two places known now.
- **Verify:** `scripts/ci/go-test.sh ./service/vm/... ./service/storage/...` passes as a
  user other than root. On a device, `iptables -S` and `ip6tables -S` show the chain
  `NANOKVM_USB`, the target gets an address but no answer from the web UI, and
  `grep /data /proc/mounts` shows the three options.

### F-032 — Pinned build inputs

- **Issue:** #35
- **Status:** done
- **Why:** the toolchain and SDK behind every shipped binary were downloaded at whatever version was current, partly without a checksum.
- **What:**
  - Package builds use the builder image named by digest in `scripts/builder-image.txt`, read from the commit being built.
  - `docker/Dockerfile` pins its base image, Ubuntu archive snapshot, cross toolchain, MaixCDK commit and Python packages, and checks Go modules against `go.sum`.
  - Exact Node and pnpm versions, and GitHub Actions pinned by commit.
  - A commit from before the pins takes them from the commit that the build workflow runs on.
  - The builder image carries the git tree hash of `docker/` as the label `nanokvm.docker-tree`. The build workflow warns when it differs from the commit being built.
- **Touches:**
  - Added: `scripts/builder-image.txt`, `docker/requirements.txt`, `docker/requirements-build.txt`, `web/.node-version`.
  - Edited: `docker/Dockerfile`, `.dockerignore`, `web/package.json` (one line), `scripts/README.md`, all workflows.
- **Left as is:** the software on GitHub's runners, the Ubuntu packages the image build installs, and the dev container, which follows upstream's image and the latest Node 22 on purpose.
- **Carrying it forward:**
  - When upstream changes `docker/Dockerfile`, keep the pins and give any new download a version and a hash.
  - After a rebase that changes `docker/`, pin the new image as described under "Changing the builder image" in `scripts/README.md`. The same goes for a new Go version.
  - When MaixCDK moves to a newer commit, regenerate `docker/requirements.txt` with the command at its top. The image build fails if a package is missing.
  - `HOST_TOOLS_SHA256` in `build.yml` and the hash in `docker/Dockerfile` are for the same file. The Dockerfile still calls the workflow `full-image.yml`. Correct that with the next change there, because any change under `docker/` needs a new builder image.
- **Verify:** `grep -rn "uses: actions/" .github/workflows | grep -vE "@[0-9a-f]{40} # v"` prints nothing, and `builder_image` in a package's `BUILD_INFO.txt` equals the line in `scripts/builder-image.txt`.

### F-033 — Dead files removed, no directory listing

- **Issue:** #33
- **Status:** done
- **Why:** unused files and code hide what the device really runs, and the hooks for the vendor's production line could keep it from starting. The web server listed the files of a directory to anyone.
- **What:**
  - Removed from the package: `jpg_stream`, the unused `S80dnsmasq` and `S50ssdpd`, `factory.sh`, and two empty `dl_lib` directories.
  - Removed the factory hooks: `migrate-only` and the start hold in `S95nanokvm`; in `kvm_system`, the wait for `/boot/factory.ini` and `Production_testing_patch()`.
  - Removed unused code: `build_recovery()`, three Wi-Fi config generators, and the `Tls()` middleware with `github.com/unrolled/secure`.
  - A Vite plugin deletes `mockServiceWorker.js` from every build.
  - The web root answers a directory without an `index.html` with 404.
- **Touches:**
  - Deleted: `kvmapp/jpg_stream/`, `kvmapp/system/factory.sh`, `kvmapp/system/init.d/S50ssdpd`, `kvmapp/system/init.d/S80dnsmasq`, `server/middleware/tls.go`.
  - Added: `server/router/web_root.go` with a test.
  - Edited: `kvmapp/system/init.d/S95nanokvm`; in `support/sg2002/kvm_system/main/`: `src/main.cpp`, `lib/system_init/`, `lib/system_ctrl/`; `scripts/package.sh`; `server/router/router.go` (one line); `server/go.mod`, `server/go.sum`; `web/vite.config.ts`; `README.md` (one line).
- **Carrying it forward:**
  - If upstream changes a deleted file, delete it again. First check that nothing new installs or calls it.
  - If upstream changes the factory flow, drop its part in `S95nanokvm` and `main.cpp`, and keep `maintenance-*`, `prepare_system` and `--migrate`. The
    EDID tool's `main.cpp` has a part of it too, since `9e2eb04`.
  - Keep `kvmapp/kvm_system/kvm_stream`. It is empty, but it keeps the directory that the build copies `kvm_system` into.
  - Keep the two lines in `new_app_init()` that delete `/etc/init.d/S50ssdpd`, which the base system may bring, and `/kvmapp/jpg_stream`.
  - `main.cpp` has CRLF line endings.
- **Verify:**
  - `scripts/ci/check-removed.sh` finds no hooks for the vendor's production line.
  - `scripts/ci/go-test.sh ./router/` passes.
  - After `pnpm build`, `web/dist` has no `mockServiceWorker.js`.

### F-034 — HTTPS by default with a device certificate

- **Issue:** #10
- **Status:** done. Not yet tried on a device.
- **Why:** the web UI used plain HTTP unless the owner turned HTTPS on, and the certificate named only `localhost`.
- **What:**
  - A missing `server.yaml` means a new device, which gets `proto: https`. Everything else that falls back to defaults keeps the old
    protocol (`server/config/proto.go`). `migrate-access.sh` writes a file with `proto: http` for a device from before that file existed.
  - `server/certificate` provides the certificate of the listener. It makes the device's own one for the first client, keeps it, and falls
    back to it when the configured one cannot be used.
  - Administrators can upload or renew a certificate (`POST /api/vm/tls/certificate`, `.../renew`; state at `GET /api/vm/tls`).
  - While HTTPS is on, the HTTP port redirects, except for the Wi-Fi setup page on the setup access point.
  - `middleware.SecurityHeaders` sets a CSP and related headers. HSTS is left out on purpose, see the comment there.
  - A login over HTTP also sets the cookies `nano-kvm-token-http` and `nano-kvm-known-client-http`. A browser that has the Secure ones from
    HTTPS lets no HTTP answer replace them.
- **Touches:**
  - Deleted: `server/utils/cert.go`.
  - Added, in `server/`: `certificate/`, `config/proto.go`, `middleware/security_headers.go`, `middleware/session_cookie.go`,
    `router/wifi_setup_http.go`, and tests, also `service/vm/tls_test.go`. In `web/src/`: `lib/https.ts`, `pages/desktop/https-prompt.tsx`,
    `pages/desktop/menu/settings/network/certificate.tsx`.
  - Edited, in `server/`: `main.go` (`run`), `config/` (`config.go`, `default.go`, `file.go`, `types.go`), `middleware/http_server.go`,
    `https_redirect.go`, `jwt.go` (one line), `proto/vm.go`, `router/router.go`, `router/vm.go`, `secret_files.go`, `service/auth/login.go` (the
    cookie functions), `service/auth/known_client.go`, `service/network/wifi_setup.go` (one function), `service/vm/tls.go`, the three READMEs, and existing tests.
  - Edited, elsewhere: `kvmapp/system/migrate-access.sh`, `scripts/verify-image.sh` (one check); in `web/src/`: `api/vm.ts`, `lib/http.ts`,
    `lib/localstorage.ts`, `pages/desktop/index.tsx`, `settings/network/index.tsx`, `tls.tsx`, `i18n/locales/en.ts`.
- **Carrying it forward:**
  - Keep `Proto: "http"` in `default.go`. Only `protoWithoutFile` may choose HTTPS.
  - If upstream changes `GenerateCert`, keep `cert.go` deleted and check whether `certificate/device.go` needs the same.
  - Do not move `validFrom` past 2019-07-01, and do not add HSTS.
  - If upstream loads a script, font, picture, worker or WebAssembly from another place, or needs `eval`, the CSP in
    `security_headers.go` has to allow it. The browser console names what it blocked.
  - A new login-free setup call has to be added to `isWifiSetupRequest`.
- **Verify:** `scripts/ci/go-test.sh ./certificate ./config ./middleware ./router ./service/vm ./service/auth` passes. On a freshly flashed device,
  `http://<address>/` redirects to HTTPS, and `openssl x509 -in /etc/kvm/server.crt -noout -text` names the hostname and the address. After an
  update, `grep ^proto /etc/kvm/server.yaml` shows what it did before.

### F-035 — No password encryption with a constant key

- **Issue:** #9
- **Status:** done. Not yet tried on a device.
- **Why:** passwords were encrypted in the browser with a key that is in the shipped JavaScript, and early releases stored them in that form.
- **What:**
  - Passwords travel as they are. HTTPS protects them (F-034, #10).
  - `ConvertLegacyPasswords` runs before the listeners start and replaces encrypted passwords in the account file by hashes. Only it knows
    the key. A login compares hashes only.
  - `checkNewPassword` and `fromOutdatedClient` refuse the encrypted form from outdated clients (code `-7`).
- **Touches:**
  - Deleted: `server/utils/encrypt.go`, `web/src/lib/encrypt.ts`.
  - Added: `server/authn/legacy_password.go`, `server/service/auth/request_password.go`, and tests for both.
  - Edited, in `server/`: `main.go` (one call), `authn/password.go`, `service/auth/login.go`, `password.go`, `users.go`, `go.mod`, `go.sum`,
    `README.md`, and tests in `authn/` and `service/auth/`.
  - Edited, in `web/`: `package.json`, `pnpm-lock.yaml`, `src/pages/auth/login/index.tsx`, `src/pages/auth/password/index.tsx`,
    `src/pages/desktop/menu/settings/account/users.tsx`.
- **Carrying it forward:**
  - If upstream uses `encrypt()` or `utils.DecodeDecrypt` in a new place, send and read the password itself there.
  - A new route that sets a password has to call `checkNewPassword`.
  - Keep the single-account format in `readLocked`. The reset button writes it while the server runs (F-028, #28).
  - `legacy_password.go` can go once no device is left that last ran a release from before bcrypt. The refusal of outdated clients does not
    depend on it.
- **Verify:** `git grep nanokvm-sipeed-2024 -- server web` finds only `server/authn/legacy_password.go`; `scripts/ci/go-test.sh ./authn ./service/auth`
  passes.

### F-036 — A prerelease for every push to main

- **Issue:** none (requested by the owner).
- **Status:** done
- **Why:** a release took three manual workflows, needed a version typed into each, and left out the SD card image.
- **What:**
  - NanoKVM Build makes the update package and the SD card image in one run with one version. It replaces NanoKVM Package and NanoKVM Full Image, which built the package twice on some pull requests. Pull requests that touch code now build the image too.
  - NanoKVM Release runs on every push to `main` and publishes that set as a prerelease. The version is `scripts/release-series.txt` plus the run number, so runs that overlap cannot get the same one and a prerelease already has its final version.
  - Its first job tags the commit, and the last one publishes onto that tag. GitHub does not let the workflow token tag a commit whose workflow files are no longer those of any branch. 2.6.5 was tagged only when it was published, failed this way because #84 had changed them during its build, and does not exist. A run that fails leaves its tag without a release; re-running its failed jobs can still publish it.
  - It then runs `scripts/ci/prune-prereleases.sh`, which keeps the 5 newest prereleases and all of the last 5 days.
  - NanoKVM Promote makes a prerelease the stable release without rebuilding it. Releases are no longer built from a tag typed in by hand, so the Create Tag workflow and the check of such tags are gone.
  - The image is called `nanokvm_<version>.img.xz`, like the package, instead of `<date>_NanoKVM_<version>.img.xz`. `sha256.txt` lists both files.
- **Touches:**
  - Added: `.github/workflows/build.yml`, `promote.yml`, `scripts/release-series.txt`, `scripts/ci/prune-prereleases.sh`.
  - Deleted: `.github/workflows/package.yml`, `full-image.yml`, `create-tag.yml`, `scripts/verify-release-tag.sh`.
  - Edited: `.github/workflows/release.yml`, `scripts/verify-release-assets.sh` (the `--with-image` option), `scripts/README.md`, one comment in `.devcontainer/Dockerfile`.
- **Carrying it forward:**
  - All of this is the fork's own, so a rebase should not conflict. Pushing the rebased `main` publishes one prerelease.
  - Do not rename `release.yml`: GitHub would count its runs from 1 again, and versions would go down unless the series is raised.
- **Verify:** after a push to `main`, the newest prerelease has four files and points at that commit, and `releases/latest` has not changed.

### F-037 — The reset button removes the MCP key

- **Issue:** #82
- **Status:** done
- **Why:** a reset replaced the web accounts and the root password (F-028, #28) but kept the MCP API key and left MCP on.
  Somebody who had copied the key could still use the keyboard and mouse and see the screen after the owner had reset the device.
- **What:**
  - A reset also deletes `/etc/kvm/mcp.json` (the key) and `/etc/kvm/ai-control.mode` (MCP on or off). The server looks at both
    on every MCP request, so the old key is refused at once, without a restart. Since F-042, a new key has to be created after that.
  - The files are deleted twice, a second apart, like the accounts, in case the server was just saving one of them.
  - An MCP operation that is already running is not stopped. It ends by itself, after about 30 seconds at most, and releases its keys.
  - The warning on the reset page now covers MCP as well and reads "Reset not complete!" ("RESET INCOMPLETE" on the small
    screen) instead of naming root and SSH.
- **Touches:**
  - Added: `server/service/mcp/device_reset_test.go`.
  - Edited: `password_reset.cpp`, `password_reset.h` in `support/sg2002/kvm_system/main/lib/system_ctrl`;
    `support/sg2002/kvm_system/main/lib/oled_ui/reset_ui.cpp`; `server/README.md`; `web/src/i18n/locales/en.ts` (one string).
- **Carrying it forward:**
  - If upstream moves one of the two files or changes the mode that a missing file means, change `password_reset.h` with it.
    `TestResetButtonKnowsTheMCPFiles` and `TestResetButtonEndsMCPAccess` fail otherwise.
  - A new credential that gives access to the device belongs in `apply_credentials()` too.
- **Verify:** `scripts/ci/go-test.sh ./service/mcp/...` passes; on a device, turn MCP on, hold the button for 10 seconds, and
  send a request with the old key: it gets 403, and 401 after MCP is turned on again.

### F-038 — Updating an installed Tailscale

- **Issue:** #78
- **Status:** done. Tried with the real 1.80.2 and 1.106.6 on a PC, not on a device.
- **Why:** images come with Tailscale 1.80.2, and the only way to a newer one was to uninstall it. That cuts off an owner who is connected
  over Tailscale. A program that runs as root and takes connections from the network stayed without security fixes.
- **What:**
  - The settings page shows the installed version, and offers administrators an update if the pinned release (F-009, #21) is newer. A newer or
    unknown version is never replaced.
  - `POST /api/extensions/tailscale/update` downloads and checks the release while the old one keeps running, starts both new programs once to
    read their version, exchanges them by rename and restarts the service. The login state is not touched. A service that is switched off
    stays off.
  - The new version has 2 minutes to answer and, if the device was logged in, to be so again. Otherwise the old programs come back.
  - During the exchange, `/root/.tailscale-previous` holds the old programs and whether the device was logged in. If the server finds it at its
    start, an update was cut short: it keeps the new programs if both are there and work, and brings the old ones back if not.
  - While the programs are exchanged, other requests that change Tailscale are refused with code -10.
  - The page warns before the update if it is open over Tailscale. It waits until the device answers again and then shows the result.
  - Stopping the service now waits up to 15 seconds for the old daemon to end. A new one cannot start while the old one has the socket.
- **Touches:**
  - Added: `server/service/extensions/tailscale/update.go`, `update_test.go`; `web/src/pages/desktop/menu/settings/tailscale/update.tsx`.
  - Edited, in `server/`: `install.go`, `service.go`, `cli.go` in `service/extensions/tailscale/`; `router/extensions.go`,
    `router/permissions_test.go`; `proto/tailscale.go`; `main.go` (one call).
  - Edited, elsewhere: `kvmapp/system/init.d/S98tailscaled` (`stop`); `web/src/api/extensions/tailscale.ts`; `index.tsx`, `overview.tsx`,
    `types.ts` next to `update.tsx`; `web/src/i18n/locales/en.ts` (`settings.tailscale.update`); `server/README.md` (one word).
- **Left as is:** the update waits for somebody to press the button, and the text is in English only.
- **Carrying it forward:**
  - A new route that acts on the service belongs below `api.Use(ts.RefuseDuringUpdate)` in `router/extensions.go`.
  - `/root` and `/usr` have to be on one file system, because the old programs are kept as hard links. If they are not, an update fails before it
    changes anything.
  - After moving the pin, try an update from the previous one.
- **Verify:** `scripts/ci/go-test.sh ./service/extensions/... ./router/` passes. On a device from a new image, update Tailscale on the settings
  page: it shows the new version and is still logged in.

### F-039 — Power cut while the boot image is written

- **Issue:** #79
- **Status:** done in code. Open: the trial on a real device that #79 asks for. So far it was tried in emulators: the SDK's U-Boot with the
  settings of the real one, and Linux writing to a virtual card. The power was cut after every kind of write.
- **Why:** U-Boot starts only `boot.sd` on the FAT partition. The update deleted it and wrote the new one, and a power cut in those seconds left a
  device that did not start without a card reader. A new SD card does the same at its first start.
- **What:** all of it in `kvmapp/system/update-lontium-firmware.sh`, and only if `boot.sd` has to change:
  - While `boot.sd` is written, `/boot/uEnv.txt` replaces U-Boot's `sdboot` command. If `boot.sd` is missing or damaged, U-Boot starts the
    new image from the update in `/kvmapp` on the root partition. The migration then runs again. The file is removed at the end.
    A repeated migration does not touch an intact `uEnv.txt`, because the device may need it once more.
  - U-Boot does not read the ext4 journal. The root partition is frozen for a moment before the write, which empties it. `sync` is not enough.
  - `boot.sd` is overwritten in place instead of deleted first. A power cut after the deletion could lose its 11 MB for good, and then a 16 MiB
    partition has no room for the new file.
  - The result is compared with the package after dropping the page cache. After an error, `/boot` is mounted again and the file written anew.
  - The update page asks to keep the device powered.
- **Touches:** edited `kvmapp/system/update-lontium-firmware.sh`, `web/src/pages/desktop/menu/settings/update/index.tsx`,
  `web/src/i18n/locales/en.ts` (`settings.update.keepPower`), `scripts/README.md`, `support/sg2002/README_ZH.md` (one sentence).
- **Left as is:**
  - A `uEnv.txt` with other content is not replaced. There is no fallback then.
  - A `boot.sd` that is written completely but does not work is not rolled back.
  - The screen shows nothing during the update, because the program that draws on it is not running.
- **Carrying it forward:**
  - The text in `fallback_env()` repeats U-Boot's default `sdboot`. If a new SDK changes `sdboot`, `uImage_addr` or the configuration name
    `config-sg2002_licheervnano_sd` in `u-boot-2021.10/include/configs/mars-asic.h`, change it here too. `strings` on the unpacked U-Boot of a
    new `fip.bin` shows them.
  - If upstream moves `system/firmware/boot.sd`, change the path in `fallback_env()`.
  - Keep the order: freeze, `uEnv.txt`, `boot.sd`, compare, remove `uEnv.txt`.
- **Verify:** on a device with a card reader at hand, change `boot.sd` with
  `dd if=/dev/zero of=/boot/boot.sd bs=1 count=1 seek=5000000 conv=notrunc`, create `/kvmapp/kvm_new_app`, run `/etc/init.d/S95nanokvm restart` and
  pull the power as soon as `/boot/uEnv.txt` exists. The device starts, and afterwards `cmp /kvmapp/system/firmware/boot.sd /boot/boot.sd` finds no difference
  and `/boot/uEnv.txt` is gone.

### F-040 — Only keyboard and mouse over USB on a new device

- **Issue:** #80
- **Status:** done. Tried on an emulated device with a virtual USB port, not on a real one.
- **Why:** new images switched on a network link to the controlled computer and a disk it can write, although most owners need neither.
- **What:**
  - `usb-devices-off.sh` deletes `usb.disk0` and `usb.rndis0` from the boot partition of a finished image. `verify-image.sh` checks it.
  - `S01fs` creates the data partition on a new card (`/kvmapp/kvm_new_img` exists) without the virtual disk. It formats it before it goes
    on, so that `/data` is there at once, and remembers it only afterwards, so that a power cut does not leave it without a file system.
  - An image can be mounted while the virtual disk is off. The gadget gets the drive with the image already in it, and loses it when the
    image is ejected. `/boot/usb.disk0` is not created. This needs the `device` permission in addition to `medium.attach`.
    As long as the setting is off, the data partition cannot be attached, also not in place of a mounted image.
  - The page no longer offers to switch on the virtual disk in order to mount an image.
  - Switching on the virtual network runs `S30rndis` of the base system, which sets the address and starts the DHCP server only at boot.
  - `S03usbdev` empties the drive before it sets the flags. Otherwise the kernel keeps the read-only flag of a mounted image.
- **Touches:**
  - Added: `scripts/ci/usb-devices-off.sh`, `server/service/storage/image_disk.go`, `image_disk_test.go`.
  - Edited: `kvmapp/system/init.d/S01fs`, `S03usbdev`; `.github/workflows/build.yml` (one step); `scripts/verify-image.sh`;
    `server/service/storage/media.go`, `image.go`; `server/service/vm/virtual-device.go`, `usb_access_test.go`;
    `web/src/pages/storage/index.tsx`; `web/src/pages/desktop/menu/storage/index.tsx`; `web/src/hooks/useMediaMount.ts`;
    `web/src/api/media.ts` (`setVirtualDevice` removed); `README.md`, `server/README.md`, `scripts/README.md`.
- **Left as is:**
  - An update changes neither switch and creates no data partition. The owner of a device without one can have files in `/data` on the root
    partition, which it would hide.
  - A card of 8 GB or less has no room for a data partition.
- **Carrying it forward:**
  - The build fails if the base system no longer has one of the two files. Then find out how it switches the device on now.
  - When upstream changes `attachMedium` or `detachMedium`, keep `checkDisk`, `connectDisk` and `disconnectDisk` around the gadget calls.
  - Keep `kvm_new_img` in the image until `S95nanokvm`, so that `S01fs` sees it.
- **Verify:** `scripts/ci/go-test.sh ./service/storage/ ./service/vm/` passes as a user other than root. On a device from a new image, the
  controlled computer sees a keyboard and a mouse and no drive or network card. Mount an uploaded image: one read-only drive appears, and
  it is gone after ejecting.

### F-041 — Only the libraries that the device loads

- **Issue:** #81
- **Status:** done. Tried with the device's own loader and server under emulation, not with video on a real device.
- **Why:** 25 of the 38 prebuilt libraries were in every package and image, and nothing used them. Nobody can review them.
- **What:**
  - The 25 are gone from `server/dl_lib/`. The package gets smaller by about 2 MB.
  - `scripts/ci/check-libraries.py` runs when a package is built. It fails if a library in it is not needed by a program in it, or if one is
    missing.
- **Touches:**
  - Deleted: `libaac*`, `libcli`, `libcvi_RES1`, `libcvi_VoiceEngine`, `libcvi_audio`, `libcvi_ispd2`, `libcvi_ive`, `libcvi_ssp`,
    `libcvi_vqe`, `libdnvqe`, `libjson-c`, `libmipi_tx`, `libmisc`, `libopencv_*`, `libosdc`, `libraw_dump`, `libtinyalsa` and `libvdec`,
    all in `server/dl_lib/`.
  - Added: `scripts/ci/check-libraries.py`.
  - Edited: `scripts/package.sh` (one call), `docs/prebuilt-binaries.md`, `scripts/README.md`.
- **Carrying it forward:** when upstream changes one of the 25, delete it again. If the check finds one that a program now needs, restore it
  together with its row in `docs/prebuilt-binaries.md`. The check does not see libraries that a program loads by name with `dlopen`.
- **Verify:** `make package` ends with "the programs need all 13 libraries". On a device, `grep dl_lib /proc/$(pidof NanoKVM-Server)/maps`
  names 13 files, and H.264 (WebRTC), H.264 (Direct) and MJPEG show a picture.

### F-042 — Named MCP API keys and a record of what they do

- **Issue:** #31
- **Status:** done. Tried on an emulated device with a virtual USB port, not on a real one.
- **Why:** one key for the whole device, readable in the settings page at any time and valid forever, could only be replaced for every client
  at once. Nothing showed who used it.
- **What:**
  - Each client gets its own key with a name and, if wanted, an end date. `/etc/kvm/mcp.json` holds only its SHA-256, and the page shows
    the key once. Up to 20 keys. A revoked key also stops the tool call that is running.
  - The key of an earlier version keeps working as "Key from an earlier version". Its clear text is removed from the file at the first start.
  - Tool calls and refused requests are in the server's log and, for the last 100, on the MCP page: time, address, key and tool, never what
    was typed. They are kept in memory only.
  - After 10 wrong keys within a minute, an address gets "429 Too Many Requests" and is no longer logged. A correct key always works: 256
    random bits cannot be guessed, and locking the address out would hit other clients behind it.
  - The page warns when it was opened over plain HTTP. It does not refuse, because the device cannot tell whether a VPN or an SSH tunnel
    protects the connection.
  - Turning MCP off no longer waits for a key or mouse button that is held in a console, and takes effect in any case.
  - An account that loses the `mcp` grant can only lose the keys that it created, and the one from an earlier version.
  - A key with an end date is refused while the clock is more than a day behind its creation. The device has no battery for its clock.
- **Touches:**
  - Added in `server/service/mcp/`: `keys.go`, `activity.go`, `activity_test.go`, `service_test.go`; in
    `web/src/pages/desktop/menu/settings/mcp/`: `keys.tsx`, `activity.tsx`, `copy-row.tsx`.
  - Edited in `server/`: `service/mcp/` (`config.go`, `auth.go`, `service.go`, `server.go` (one line), tests); `service/controlmode/manager.go`
    and its test; `service/auth/users.go` and its test; `service/ws/client_test.go`; `middleware/password_change_test.go`; `router/mcp.go`;
    `proto/mcp.go`, `proto/auth.go`; `README.md`.
  - Edited in `web/src/`: `pages/desktop/menu/settings/mcp/index.tsx`, `settings/account/users.tsx`, `pages/desktop/https-prompt.tsx`,
    `lib/https.ts`, `api/mcp.ts`, `api/auth.ts`, `i18n/locales/en.ts`.
- **Left as is:** the old texts about one shared key in the other languages are not used any more, and stay. New texts are English only.
- **Carrying it forward:**
  - `/api/mcp/key/regenerate`, `apiKey` in `/api/mcp/config`, `rotateMcpKey` and `mcpKeyRotated` are gone. Drop upstream changes to them.
  - A new tool has to be added to `toolName` in `activity.go`, or it is recorded as "unknown tool".
  - Never log the arguments of a tool: they can hold passwords.
- **Verify:** `scripts/ci/go-test.sh ./service/mcp/... ./service/controlmode/` passes. On a device, create two keys, use both, revoke one: its
  client gets 401 and the other one still works.

### F-043 — No links that lead to other firmware

- **Issue:** #34
- **Status:** done
- **Why:** the README and the web UI sent users to Sipeed's firmware, wiki, support and social media. Its firmware replaces this one, and its
  instructions and support are for its own version.
- **What:**
  - The About page shows two links, each with a label: this project and upstream, both on GitHub. The wiki, the FAQ, X and Discord are gone,
    and so is the wiki link in the help for a forgotten password.
  - The README says how to install this version and where to report problems. Gone are the links to Sipeed's firmware, wiki, download servers,
    shops and support, its pictures, which were loaded from its servers, and its offer of free devices to contributors.
  - If installing Tailscale fails, the page links to the version that this project has checked, no longer to the newest one. The start script
    refers to the page instead of a download.
  - The dev container starts from this repository's builder image.
  - The other READMEs refer to the main one.
  - `scripts/ci/check-removed.sh` fails when such a link is back.
- **Touches:**
  - Deleted: `web/src/pages/desktop/menu/settings/about/community.tsx`. Added: `projects.tsx` there, and
    `server/service/extensions/tailscale/status_test.go`.
  - Edited: `README.md`; `CHANGELOG.md` (a line above upstream's versions); `.devcontainer/Dockerfile` (one line); `scripts/ci/check-removed.sh`;
    `server/README.md`, `README_JA.md`, `README_ZH.md`; `web/README.md`, `README_JA.md`, `README_ZH.md`; in `web/src/`:
    `about/index.tsx`, `auth/login/tips.tsx`, `tailscale/install.tsx`, `index.tsx`, `types.ts`, `i18n/locales/en.ts`; `server/proto/tailscale.go`
    and `service/extensions/tailscale/service.go` (one line each); `kvmapp/system/init.d/S98tailscaled` (its hint).
- **Left as is:**
  - The upstream repository as the origin of the code, the licence, and the links in upstream's part of the changelog.
  - Sipeed's schematics, which are PDF files, and the sources that a build downloads: the SDK and MaixCDK.
  - Sipeed's logo, which `/boot/logo.ico` can replace, and the USB vendor name. A fork has no USB IDs of its own.
- **Carrying it forward:**
  - When upstream changes `community.tsx`, delete it again.
  - When upstream adds a link to its wiki, downloads or support, the check fails. Leave the link out.
- **Verify:** `scripts/ci/check-removed.sh` passes, and fails after `echo https://wiki.sipeed.com > x && git add x`. **Settings > About** shows
  two GitHub links.

### F-044 — A weekly report of upstream's commits

- **Issue:** #39
- **Status:** done
- **Why:** nobody noticed new upstream commits, among them security fixes. A trial merge of the three commits after `432e850` also brought back
  two of upstream's workflows and its factory hooks without a conflict, and set a second, lower limit for the web title.
- **What:**
  - `scripts/upstream-report.sh` lists the new commits, the conflicts, what comes in without one, and what to look at: binaries, workflows, start
    scripts, dependencies, routes, addresses and AI. It fetches upstream's `main` and changes no branch and no file.
  - The Upstream Report workflow runs it every Monday and keeps the result in one issue of this repository. It has no access to upstream, and the
    report is a code block, so that GitHub makes no mentions from it.
  - `scripts/ci/check-removed.sh` also fails for a workflow that the table above does not list, and for the factory hooks.
- **Touches:**
  - Added: `scripts/upstream-report.sh`, `scripts/ci/upstream-issue.sh`, `.github/workflows/upstream.yml`.
  - Edited: `scripts/ci/check-removed.sh`, `scripts/README.md` (two rows).
- **Carrying it forward:** nothing to expect, these files are the fork's own. GitHub turns off the weekly run after 60 days without a commit.
  Turn it on again under Actions.
- **Verify:** `scripts/upstream-report.sh` prints nothing right after a sync.

## Superseded changes

Fork changes that were dropped because upstream now delivers the same thing.

| Fork change | Replaced by | Dropped |
| --- | --- | --- |
| Cherry-pick of the auto-calibration fix (#41). Its commit now only edits `FORK.md`. | Upstream `30acbd7`, the commit it was picked from | 2026-12-25 |

## Undocumented changes

Differences from upstream found during a sync that had no entry in the change
register.

- 2026-12-25: none.

## Backlog

Planned work lives in
[GitHub issues](https://github.com/jmclaren7/NanoKVM/issues). When an issue is
completed, its change gets an entry in the change register above. The list below
is the backlog as first filed on 2026-12-18, from a read-through of the code at
the upstream base above; the issue tracker is authoritative after that.

Security findings came from reading the code. None was tested on a device.

### AI removal

- #6 Remove PicoClaw (tracking)
  - #2 Remove the PicoClaw UI from the web frontend
  - #3 Decouple MCP, console input and control mode from PicoClaw
  - #4 Delete the PicoClaw backend and settle the internal loopback token
  - #5 Remove PicoClaw files from the device package and clean up existing installs

### Security, high

- #7 Enforce a password change for the default admin account
- #8 Ship with SSH off and no known root password
- #9 Remove the hardcoded-key password "encryption"
- #10 Serve HTTPS by default with a usable device certificate
- #11 Stop the in-app updater from installing upstream firmware
- #12 Authenticate update packages with a signature
- #13 Strengthen the Wi-Fi setup (AP mode) key and its endpoints
- #14 Make "authentication: disable" safe against cross-origin requests

### Security, medium and low

- #15 Fix login throttling and remove the lock held during password checks
- #16 Add an explicit same-origin check for state-changing API requests
- #17 Tighten permissions that reach further than their label
- #18 Validate Wi-Fi credentials and generate the supplicant config safely
- #19 Validate the hostname before writing system files
- #20 Restrict where image download-by-URL may connect
- #21 Verify and safely extract the Tailscale download
- #22 Add request body limits and HTTP server timeouts
- #23 Make update installation atomic with a boot-time rollback
- #24 Fix unbounded reads and shell use in kvm_system
- #25 Rework the MJPEG streamer so only the request handler writes to its response
- #26 Add size, count and liveness limits to the console and signalling websockets
- #27 Protect the device from the machine it controls (USB network and shared storage)
- #28 Make the physical reset button restore a safe state instead of known passwords
- #29 Tighten file permissions and handling of secrets on the device
- #30 Harden the script runner and input validation in device services
- #31 Harden the MCP server now that it is the remaining agent interface

### Cleanup and upstream

- #32 Adapt the GitHub workflows to the fork
- #33 Remove dead and legacy files
- #34 Review vendor links, branding and documentation for the fork
- #35 Pin and verify build inputs
- #36 Document the prebuilt binaries shipped in the repository
- #37 Update outdated dependencies and add vulnerability scanning
- #38 Reduce the device's default outbound connections
- #39 Set up the upstream sync routine

### Open

#12, #31, #34 and #39. Everything else in this list is done and has an entry in
the change register.
