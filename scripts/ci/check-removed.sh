#!/bin/bash
#
# Fail if something is back that this fork removed. An upstream sync can bring it
# back without causing a conflict, for example in a new file.
#
#   - PicoClaw, the on-device AI agent, named in a file that is not listed below.
#   - A link that leads to the vendor's firmware, support or social media.
#
# Usage: scripts/ci/check-removed.sh

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

PATTERN='pico[-_ ]?claw'

# The files that still have to name it, and on how many lines. The number is
# exact in both directions: a higher one would hide a new use, a lower one means
# that a sync dropped part of the cleanup on devices.
declare -A ALLOWED=(
    [CHANGELOG.md]=any
    [FORK.md]=any
    [scripts/ci/check-removed.sh]=any
    [kvmapp/system/remove-picoclaw.sh]=17
    [scripts/verify-image.sh]=4
    [server/service/controlmode/manager.go]=3
    [server/service/controlmode/manager_test.go]=4
    [support/sg2002/kvm_system/main/lib/system_init/system_init.cpp]=1
)

declare -A FOUND=()

# File names count too, so that an empty or a compressed file is not missed.
while IFS= read -r -d '' path; do
    FOUND["$path"]=0
done < <(git ls-files -z | grep -ziE "$PATTERN" || true)

# -a: prebuilt binaries are searched like text.
while IFS= read -r -d '' path && IFS= read -r count; do
    FOUND["$path"]="$count"
done < <(git grep -a -c -z -i -E "$PATTERN" || true)

problems=()
for path in "${!FOUND[@]}"; do
    if [ -z "${ALLOWED["$path"]:-}" ]; then
        problems+=("$path: not on the list (lines: ${FOUND["$path"]})")
    fi
done
for path in "${!ALLOWED[@]}"; do
    expected="${ALLOWED["$path"]}"
    count="${FOUND["$path"]:-0}"
    if [ "$expected" != any ] && [ "$expected" != "$count" ]; then
        problems+=("$path: named on $count lines, expected $expected")
    fi
done

if [ "${#problems[@]}" -ne 0 ]; then
    echo "[ERROR] PicoClaw is named where it should not be, or no longer where it should:" >&2
    printf '%s\n' "${problems[@]}" | LC_ALL=C sort | sed 's/^/          /' >&2
    cat >&2 <<'MESSAGE'

This fork removed PicoClaw. FORK.md, entries F-005 to F-007, says what was
removed and, under "Carrying it forward", what to do when upstream changes it.

  - After an upstream sync: remove the new files or lines again, and restore a
    missing line of the cleanup. To see the lines:
        git grep -a -n -i -E 'pico[-_ ]?claw' -- <file>
  - If the change is intended: correct the list in scripts/ci/check-removed.sh
    and the "Verify" step of F-007 in the same pull request.
MESSAGE
    exit 1
fi

echo "[OK] PicoClaw is named only in the ${#ALLOWED[@]} files that have to"

# Upstream's history, this fork's notes about it and this script may name them. The
# schematics on the vendor's server are PDF files, and one line of code recognises
# the vendor's update server in an old configuration.
LINKS='(wiki|cdn|dl)\.sipeed\.com|sipeed\.com/nanokvm|github\.com/sipeed/nanokvm/releases|ghcr\.io/sipeed'
LINKS+='|support@sipeed|discord\.(gg|com)|twitter\.com|//x\.com|tailscale_latest'
links=$(git grep -a -n -i -E "$LINKS" -- ':!CHANGELOG.md' ':!FORK.md' ":!scripts/ci/check-removed.sh" ':!server/service/application/*' \
    | grep -viE 'https://cn\.dl\.sipeed\.com/[^)]*\.pdf\)$' || true)
if [ -n "$links" ]; then
    echo "[ERROR] these links lead away from this project:" >&2
    cut -c1-200 <<< "$links" | sed 's/^/          /' >&2
    cat >&2 <<'MESSAGE'

A user must not get the vendor's firmware or support by mistake. FORK.md, entry
F-043, says which links stay. Remove these, or point them at this repository.
MESSAGE
    exit 1
fi

echo "[OK] no link leads to the vendor's firmware, support or social media"
