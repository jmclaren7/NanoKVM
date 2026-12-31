#!/bin/bash
#
# List the commits that upstream has and this repository does not, and what in
# them to look at before taking them over. Prints nothing if there are none.
#
# It only reads: it fetches upstream's main branch and changes no branch and no
# file. Nothing from upstream is run. FORK.md, "Syncing with upstream", says how
# to go on from here.
#
# Usage: scripts/upstream-report.sh

set -euo pipefail

UPSTREAM_URL=https://github.com/sipeed/NanoKVM.git

cd "$(dirname "${BASH_SOURCE[0]}")/.."

git fetch --quiet --no-tags "$UPSTREAM_URL" main
THEIRS=$(git rev-parse FETCH_HEAD)
BASE=$(git merge-base HEAD "$THEIRS")

# Without the commits that were picked: they are here already, under another hash.
new_commits() {
    git log --right-only --cherry-pick --format="$1" "${@:2}" "HEAD...$THEIRS"
}

# Four spaces keep every line inside a code block in an issue, whatever it says.
section() {
    local title="$1" lines
    lines=$(LC_ALL=C tr -d '\000-\010\013-\037\177' | cut -c1-200)
    [ -n "$lines" ] || return 0
    printf '\n%s\n' "$title"
    head -n 60 <<< "$lines" | sed 's/^/    /'
    [ "$(wc -l <<< "$lines")" -le 60 ] || echo "    ... and more"
}

changed() {
    git diff --no-renames --name-status "$BASE" "$THEIRS" -- "$@"
}

# The lines that upstream added, without lock files, whose addresses are those of
# the package registries.
added_lines() {
    git diff --no-ext-diff --no-color --no-renames -U0 "$BASE" "$THEIRS" -- "$@" \
        ':(exclude)*go.sum' ':(exclude)*pnpm-lock.yaml' | grep -a '^+' | grep -av '^+++ ' || true
}

if [ -z "$(new_commits %h)" ]; then
    exit 0
fi

# What a merge would do. It exits with 1 if there are conflicts, and names their
# files after the merged tree.
status=0
merge=$(git merge-tree --write-tree --name-only --no-messages HEAD "$THEIRS") || status=$?
[ "$status" -le 1 ] || exit "$status"
tree=$(head -n 1 <<< "$merge")
conflicts=$(tail -n +2 <<< "$merge")

# A merge commit can hold a change of its own. Once all other commits are here, it
# matters only if it would still change something.
if [ -z "$(new_commits %h --no-merges)" ] && [ "$tree" = "$(git rev-parse 'HEAD^{tree}')" ]; then
    exit 0
fi

echo "Upstream is at $(git rev-parse --short=7 "$THEIRS"), this repository contains it up to $(git rev-parse --short=7 "$BASE")."

new_commits '%h %cs %s' | section "New commits, newest first"

section "Conflicts" <<< "$conflicts"
git diff --no-renames --name-status HEAD "$tree" \
    | awk -F '\t' 'NR == FNR { conflict[$0]; next } !($2 in conflict)' <(echo "$conflicts") - \
    | section "Comes in without a conflict, also where this fork removed or replaced something"

git diff --no-renames --numstat "$BASE" "$THEIRS" | awk -F '\t' '$1 == "-" { print $3 }' | section "Binaries"
changed .github | section "Workflows"
changed kvmapp/system | section "Runs as root on the device"
changed server/go.mod web/package.json web/pnpm-workspace.yaml docker .devcontainer | section "Dependencies and build image"
added_lines server/router | { grep -aoE '\.(GET|POST|PUT|PATCH|DELETE|Any|Handle|Static[A-Za-z]*)\("[^"]*"' || true; } | section "New or changed routes"
added_lines . | { grep -aoiE '((https?|wss?)://|(stun|turn)s?:)[a-z0-9.-]+\.[a-z]{2,}' || true; } | sort | uniq -c | section "Addresses in added lines"
git diff --no-renames --name-only -i -G 'pico[-_ ]?claw|openai|anthropic|gemini|\bllm\b|\bai\b|\bagent\b' "$BASE" "$THEIRS" \
    -- ':(exclude)*pnpm-lock.yaml' | section "Files with changed lines that may be about AI"
new_commits '%h %s%n%b' | { grep -aiE '\b(close[sd]?|fix(e[sd])?|resolve[sd]?):? +#[0-9]+' || true; } \
    | section "Would close the issue with this number in this repository"
