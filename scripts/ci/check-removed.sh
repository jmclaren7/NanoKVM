#!/bin/bash
#
# Fail if something is back that this fork removed. An upstream sync can bring it
# back without causing a conflict, for example in a new file.
#
#   - PicoClaw, the on-device AI agent, named in a file that is not listed below.
#   - A link that leads to the vendor's firmware, support or social media.
#   - A workflow that the table in FORK.md does not list.
#   - A hook for the vendor's production line.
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

# Upstream's workflows can write tags and releases.
# shellcheck disable=SC2016 # the backticks are Markdown
listed=$(sed -n '/^## Workflows$/,/^## Change register$/p' FORK.md | grep -oE '\(`[^`]+\.ya?ml`\)' | tr -d '()`' | LC_ALL=C sort)
present=$(git ls-files .github/workflows | sed 's|.*/||' | LC_ALL=C sort)
if [ "$listed" != "$present" ]; then
    echo "[ERROR] .github/workflows does not match the table under \"Workflows\" in FORK.md:" >&2
    diff <(echo "$listed") <(echo "$present") | sed -n 's/^</          missing: /p; s/^>/          not listed:/p' >&2
    cat >&2 <<'MESSAGE'

After an upstream sync: delete a workflow of upstream again. FORK.md, entry F-003,
says why. If the change is intended: correct the table in the same pull request.
MESSAGE
    exit 1
fi

echo "[OK] every workflow is listed in FORK.md"

FACTORY='migrate-only|factory[_.](hold|ini)|legacy_factory|nanokvm-factory|S49kvmtest'
hooks=$(git grep -a -n -E "$FACTORY" -- kvmapp server support tools || true)
if [ -n "$hooks" ]; then
    echo "[ERROR] these lines are for the vendor's production line:" >&2
    cut -c1-200 <<< "$hooks" | sed 's/^/          /' >&2
    cat >&2 <<'MESSAGE'

They can keep a device from starting. FORK.md, entry F-033, says what to remove
and what to keep.
MESSAGE
    exit 1
fi

echo "[OK] no hooks for the vendor's production line"
