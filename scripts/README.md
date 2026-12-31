# Release packaging

These scripts assemble the application update package that NanoKVM devices pull
over the air: `nanokvm_<version>.tar.gz` plus its `latest.json` manifest.

| Script | Purpose |
|---|---|
| `build-in-container.sh` | Builds every riscv64 artifact (`kvm_system`, `libkvm.so`, `NanoKVM-Server`). Runs inside the `nanokvm-builder` image only. |
| `package.sh` | Stages the package tree, creates the tarball, and writes `latest.json`. |
| `compare-release.sh` | Diffs a freshly built package against the currently published one. Informational. |
| `verify-release-assets.sh` | Checks the update package, or with `--with-image` the whole release set, before it is published or promoted. |
| `verify-image.sh` | Checks the contents of a finished SD card image. |
| `upstream-report.sh` | Lists the upstream commits that this repository does not have, and what to look at in them. Changes nothing. |
| `ci/upstream-issue.sh` | Puts that report into an issue of this repository. |
| `ci/lock-root-password.sh` | Removes the publicly known root password from a finished SD card image. |
| `ci/usb-devices-off.sh` | Switches off the virtual disk and the USB network in a finished SD card image. |
| `ci/prune-prereleases.sh` | Deletes old prereleases together with their tags. |
| `ci/base-system.sh` | Builds the base system of the SD card image from Sipeed's SDK, optionally in an Ubuntu chroot. |
| `ci/base-store.sh` | Stores a built base system in the container registry and fetches it again. |

## What the updater expects

The format is not arbitrary — it is fixed by the on-device updater in
`server/service/application/`:

- **One safe root directory.** The updater scans before extracting and accepts
  only directories and regular files under `nanokvm_<version>/`; links,
  special files, duplicate paths, and path traversal are rejected.
- **`name` is the file name.** `version.go` builds the download URL as
  `<base>/<name>`, where `<base>` is
  `https://github.com/jmclaren7/NanoKVM/releases/latest/download` (the assets
  of the GitHub Release marked "latest"), or the owner's custom HTTPS server.
- **`sha512` is base64, not hex.** `update.go` compares against
  `base64(raw sha512 digest)`. A hex digest will fail verification on device.
- **`/kvmapp/version`** is what the device reports as its installed version, so
  it must match the `version` field.

New releases use manifest v2. `size` remains the exact compressed byte count
for older clients, while v2 clients use `size_bytes` and
`unpacked_size_bytes` for storage preflight checks. Historical v1 `size`
values have inconsistent units, so v2 clients only require v1 `size` to be
non-zero and verify the downloaded SHA-512 instead. Publish v2 metadata before
releasing clients that consume it; clients retain v1 compatibility for custom
update servers.

## Building a release

The frontend needs Node and pnpm on the host; everything riscv64 needs the
builder image (see `docker/Dockerfile`).

```bash
make release VERSION=2.4.4
```

That is equivalent to:

```bash
make release-build         # kvm_system + libkvm.so + NanoKVM-Server, in Docker
make web                   # web/dist
make package VERSION=2.4.4 # build/release/{nanokvm_2.4.4.tar.gz,latest.json}
```

In CI the **NanoKVM Build** workflow does this and builds the SD card image from
the same package. Pull requests and manual runs only create Actions artifacts.

## Releases

Every push to `main` becomes a prerelease through the **NanoKVM Release**
workflow. It holds the whole set, built together from that commit:

- `nanokvm_<version>.tar.gz`, the update package
- `nanokvm_<version>.img.xz`, the SD card image
- `latest.json`
- `sha256.txt`, the checksums of the package and the image

The version is the series in `release-series.txt`, such as `2.6`, followed by the
number of the workflow run. That number goes up with every push and does not
restart with a new series. A failed build leaves a gap.

Devices take online updates from the assets of the GitHub Release marked
"latest". So:

- A **prerelease** is not offered to devices. Install it with offline update, or
  flash the image, to test it.
- To make a tested prerelease the **stable release**, run **NanoKVM Promote** with
  its version. That checks the files again and marks the release latest, without
  building anything. From then on it is offered to every device running this fork.
- The device refuses an online update to a version lower than the one
  installed, so only ever raise the series.

After each publication, old prereleases are deleted together with their tags. The
5 newest stay, and so does every one from the last 5 days. Stable releases are
never deleted.

The Actions artifact also includes `BUILD_INFO.txt` with the source commit,
workflow run, immutable builder image digest, SDK commit, and both checksum
encodings; that provenance file is not attached to the GitHub release.
`sha256.txt` is only for users verifying a manual download and does not change
the on-device `latest.json` contract.

## Build inputs

Apart from the two things below the table, everything a package is built from is
fixed by the commit being built, so building that commit again uses the same
inputs.

| Input | Pinned in |
|---|---|
| Builder image | `scripts/builder-image.txt`, by digest |
| Its base image, Ubuntu packages, cross toolchain, Go and MaixCDK | `docker/Dockerfile` |
| Its Python packages | `docker/requirements.txt`, `docker/requirements-build.txt` |
| Go modules, npm packages | `server/go.sum`, `web/pnpm-lock.yaml` |
| Node, pnpm | `web/.node-version`, `packageManager` in `web/package.json` |
| GitHub Actions | the workflows, by commit; Dependabot proposes updates |
| SDK of the SD card image | `SDK_SHA` in `build.yml` |

Two things are not pinned. GitHub updates the software on its runners, which
includes the `tar` and `gzip` that pack the release. The image build installs its
tools from Ubuntu's live archive.

A commit from before these pins can still be built with the `ref` of the NanoKVM
Build workflow. Its builder image, Node and pnpm are then the ones of the
branch that the workflow is started on.

To raise pnpm, run `corepack use pnpm@<version>` in `web/`. It writes the version
together with its hash.

### Changing the builder image

A change under `docker/` has no effect on packages until the new image is pinned:

1. Merge the change. **Builder Image** then runs by itself and publishes a new
   image. Package builds keep using the pinned one, with a warning that `docker/`
   has changed.
2. Copy the image line from the summary of that run into
   `scripts/builder-image.txt` and open a pull request. Its package build is the
   test of the new image. Merge it when it is green.

To do both in one pull request, run **Builder Image** by hand on the branch, then
add the line to the same branch. Merging builds the image once more; ignore that
one.

Do not delete a pinned version of the `nanokvm-builder` package on GitHub: the
commits that name it can then no longer be built.

## Building a flashable image

The package updates a device that already runs NanoKVM. The image is for a blank SD
card. The **NanoKVM Build** workflow makes it by merging the package into a base
system built from Sipeed's SDK.

Building the base system takes 1.5 to 2 hours, so it is done once. The next release
run stores the result as `ghcr.io/jmclaren7/nanokvm-base`, and later runs fetch it
from there. The tag stands for `SDK_SHA`, the vendor's toolchain and
`ci/base-system.sh`, so changing any of them, even a comment in that script, leads to
a new build: one in the pull request and one on `main`. Pull requests can only read
the stored ones.

To build it on a self-hosted runner instead, run **NanoKVM Build** by hand on `main`
and choose `self-hosted` as the runner. The next release run finds the result in
GitHub's cache and stores it, unless one is stored already.

Versions of the `nanokvm-base` package that `main` no longer uses can be deleted. If
one is still needed, it is built again.

## Where each file in the package comes from

| Package path | Source |
|---|---|
| `version` | the requested version |
| `server/NanoKVM-Server` | `server/build.sh` (BoringCrypto, RPATH `$ORIGIN/dl_lib`) |
| `server/dl_lib/` | whatever the `kvm_vision` build emits, with any library it does not emit backfilled from the tracked `server/dl_lib/`. `ci/check-libraries.py` makes sure that a program needs each of them |
| `server/web/` | `web/dist/` |
| `kvm_system/kvm_system` | `support/sg2002` `build kvm_system` |
| `system/tool/` | matching EDID maintenance binary built from `tools/nanokvm_update_edid/` |
| `system/firmware/` | complete SG2002 SD boot image and matching MIPI and Lontium modules |
| `kvm/` | default runtime state (input dimensions, fps, quality) |
| everything else | tracked `kvmapp/` |

Note that `kvm/` ships default runtime state, and `install.go` replaces
`/kvmapp` wholesale, so an update resets those values on the device. That is
long-standing behaviour, not something these scripts introduce.

The SG2002 OTA includes a complete `boot.sd` and its matched
`soph_mipi_rx.ko` and `lontium_hdmi.ko`. The supported upgrade baseline is
image `2026-06-10-1_4_3.img` with application `2.4.3`. That updater starts
both daemons through its installed S95. During migration `kvm_system` installs
the firmware and init scripts, and the server waits for the next service start.
After reboot S16 loads the manager and S95 starts both daemons.

The installer compares each firmware file and stages the modules that changed.
If `boot.sd` differs, it overwrites the file on the FAT boot partition in place
and compares the result with the package. A write error stops the migration,
which runs again at the next start.

A power cut in the middle leaves a `boot.sd` that cannot start. For that time the
installer puts a `uEnv.txt` on the boot partition, which U-Boot reads at every
start. It makes U-Boot start `/kvmapp/system/firmware/boot.sd` from the root
partition if `boot.sd` is missing or damaged. The migration then runs again and
completes `boot.sd`. The installer removes `uEnv.txt` at the end. If there is
already a `uEnv.txt` with other content, it is left alone and there is no
fallback.

If a device does not start after an update, put the SD card in a card reader and
copy `system/firmware/boot.sd` from the update package to the boot partition.
Delete `uEnv.txt` there if it begins with `# NanoKVM boot image update`.

## Video library linking

`make release-build` builds `libkvm.so` and its dependency `libkvm_mmf.so`,
stages both in `kvmapp/server/dl_lib/`, then runs `server/build.sh -a -tags=kvm_staged`.
The tag selects the staged directory for cgo. The rebuild ensures the linker
sees changes to the shared libraries even with a warm Go build cache.
The release script checks the KVM symbols the server imports, and
`make package` copies the same staged libraries into the archive.

For server-only builds, `make app` and `server/build.sh` use the prebuilt pair
in `server/dl_lib/`. Refresh both prebuilts together when changing their
interfaces. To test local video changes, run `make vision` and then
`./build.sh -a -tags=kvm_staged` from `server/` in the builder.

EDID 维护工具与 S95/S16 使用同一服务锁和维护协议。构建会从源码编译该工具；
需要配套的内核 proc 接口和启动脚本，不能只替换单个工具后直接擦写。使用方式及
恢复流程见 [EDID 工具说明](../tools/nanokvm_update_edid/README.md)。
