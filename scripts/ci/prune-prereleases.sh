#!/bin/bash
#
# Delete old prereleases of this repository, together with their tags.
#
# A prerelease is deleted only if it is neither among the <count> newest nor from
# the last <days> days. Stable releases, drafts and prereleases whose tag is not
# a plain version number are never touched and do not count.
#
# Usage: scripts/ci/prune-prereleases.sh <count> <days> [--dry-run]
#
# Needs gh and jq, GH_TOKEN with write access to contents, and GITHUB_REPOSITORY.

set -euo pipefail

COUNT="${1:-}"
DAYS="${2:-}"
OPTION="${3:-}"

if ! [[ "$COUNT" =~ ^[1-9][0-9]*$ && "$DAYS" =~ ^[1-9][0-9]*$ ]] \
    || { [ -n "$OPTION" ] && [ "$OPTION" != "--dry-run" ]; }; then
    echo "Usage: $0 <count> <days> [--dry-run]" >&2
    exit 1
fi

# In variables first, so that a failed request ends the script instead of looking
# like an empty list.
RELEASES=$(gh api --paginate "repos/${GITHUB_REPOSITORY:?}/releases?per_page=100")
OLD_TAGS=$(jq -rs --argjson count "$COUNT" --argjson days "$DAYS" '
    add // []
    | map(select(.prerelease and (.draft | not)
                 and (.tag_name | test("^[0-9]+\\.[0-9]+\\.[0-9]+$"))))
    | sort_by(.published_at, (.tag_name | split(".") | map(tonumber))) | reverse
    | .[$count:][]
    | select((.published_at | fromdateiso8601) < now - $days * 86400)
    | .tag_name' <<< "$RELEASES")

if [ -z "$OLD_TAGS" ]; then
    echo "[OK] no prerelease to delete"
    exit 0
fi

FAILED=0
while IFS= read -r tag; do
    if [ "$OPTION" = "--dry-run" ]; then
        echo "[DRY RUN] would delete prerelease $tag"
    elif gh release delete "$tag" --repo "$GITHUB_REPOSITORY" --cleanup-tag --yes < /dev/null; then
        echo "[OK] deleted prerelease $tag"
    else
        echo "[ERROR] could not delete prerelease $tag" >&2
        FAILED=1
    fi
done <<< "$OLD_TAGS"
exit "$FAILED"
