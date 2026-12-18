# Fork notes

This repository is a fork of [sipeed/NanoKVM](https://github.com/sipeed/NanoKVM).
This file is the single source of truth for how the fork differs from upstream:
what was changed, why, and how to carry each change across an upstream sync.

If a change to the fork is not recorded here, it is not finished.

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
| 2026-12-18 | Upstream is tracked by **rebasing** the fork's changes onto `upstream/main`. |
| 2026-12-18 | Work is tracked in this repository's GitHub issues. Security issues are filed publicly, describing the weakness, its location and the fix, without step-by-step exploitation detail. |

## Relationship to upstream

| | |
| --- | --- |
| Upstream | `https://github.com/sipeed/NanoKVM` (`main`) |
| Fork | `https://github.com/jmclaren7/NanoKVM` (`main`) |
| Current upstream base | `4e247e4` — `fix(deps): bump vulnerable dependencies to patched releases` (2026-12-14) |

The fork's `main` is always *upstream `main` plus the fork's commits on top*.
Update the "Current upstream base" row every time the fork is rebased.

## How changes are made

- Every change starts as a GitHub issue. Labels: `security`, `ai-removal`,
  `cleanup`, `feature`, `upstream`.
- One issue, one pull request, one commit on `main` (squash merge). Small,
  self-contained commits are what make a rebase survivable.
- The same pull request adds or updates the change's entry in the
  [change register](#change-register) below.
- Prefer deleting or adding whole files over editing upstream files in place,
  and prefer small, local edits over reformatting. Every line the fork touches
  in an upstream file is a possible conflict later.
- Do not rewrite upstream files for style. Cleanup has to earn its conflict
  cost.

## Syncing with upstream

One-time setup:

```bash
git remote add upstream https://github.com/sipeed/NanoKVM.git
```

Each sync:

```bash
git fetch upstream
git switch main
git rebase upstream/main
```

Then, for each conflict:

1. Find the conflicting commit's entry in the change register.
2. Follow its "Carrying it forward" note. If upstream rewrote the area, drop the
   fork commit and **reimplement** the change against the new code using the
   entry's description, rather than forcing the old patch to apply.
3. Re-check that the entry's "Verify" step still passes.

After the rebase:

1. Walk the whole change register and confirm every entry still holds. Upstream
   can reintroduce something the fork removed without causing a conflict (for
   example, a new file that references PicoClaw).
2. Review what upstream added since the previous base
   (`git log <old-base>..upstream/main`) for new AI features, new network
   endpoints, new outbound connections, and new prebuilt binaries. File issues
   for anything that conflicts with the goals.
3. Update "Current upstream base" above.
4. Build and test, then publish the rebased branch:

```bash
git push --force-with-lease origin main
```

Rebasing rewrites `main`, so open pull requests have to be rebased afterwards.

## Change register

Every difference from upstream, in the order the commits sit on top of the
upstream base. Each entry records enough to re-apply the change by hand.

Entry template:

```markdown
### F-NNN — Short title

- **Issue:** #N
- **Status:** planned | in progress | done
- **Why:** the reason the fork carries this change.
- **What:** what was changed, in terms that survive upstream refactors.
- **Touches:** files and directories added, removed or edited.
- **Carrying it forward:** what to expect on rebase and how to reimplement.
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

### Suggested order

1. #11 first: until it is done, the in-app updater replaces a fork build with
   upstream firmware and undoes everything else.
2. #32, so pull requests get checks before larger changes land.
3. #6 (PicoClaw removal), in its step order.
4. The high-severity security issues, starting with #7, #8 and #10.
