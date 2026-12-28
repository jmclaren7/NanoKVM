#!/bin/bash
#
# Fail if PicoClaw, the on-device AI agent this fork removed, is named in a file
# that is not listed below. An upstream sync can bring it back without causing a
# conflict, for example in a new file.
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
