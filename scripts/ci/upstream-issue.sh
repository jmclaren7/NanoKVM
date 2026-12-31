#!/bin/bash
#
# Put the report of scripts/upstream-report.sh into an issue of this repository.
#
# There is one open issue at a time, and it is updated when upstream moves on. An
# issue that was closed stays closed until upstream has something newer.
#
# The report is shown as a code block, in which GitHub makes no links. Nothing
# shows up in the upstream repository.
#
# Usage: GH_TOKEN=... scripts/ci/upstream-issue.sh <owner/repository>

set -euo pipefail

REPOSITORY="$1"
TITLE='New commits in the upstream repository'

cd "$(dirname "${BASH_SOURCE[0]}")/../.."

report=$(scripts/upstream-report.sh)
if [ -z "$report" ]; then
    echo "[OK] upstream has nothing new"
    exit 0
fi
marker="<!-- upstream-report: $(git rev-parse FETCH_HEAD) -->"

issues=$(gh api "repos/$REPOSITORY/issues?labels=upstream&state=all&per_page=100" \
    | jq --arg title "$TITLE" '[.[] | select(.title == $title and .user.login == "github-actions[bot]" and (has("pull_request") | not))]')
if jq -e --arg marker "$marker" 'any(.[]; .body // "" | contains($marker))' <<< "$issues" > /dev/null; then
    echo "[OK] already reported"
    exit 0
fi

# shellcheck disable=SC2016 # the backticks are Markdown
body=$(printf '%s\n\n%s\n\n```text\n%s\n```\n\n%s' \
    'The section "Syncing with upstream" in `FORK.md` says how to review these commits and take them over.' \
    'If none of them is needed now, close this issue. The next one opens when upstream has something newer.' \
    "$report" "$marker")
request=$(jq -n --arg title "$TITLE" --arg body "$body" '{title: $title, body: $body, labels: ["upstream"]}')

number=$(jq -r '[.[] | select(.state == "open")][0].number // empty' <<< "$issues")
if [ -n "$number" ]; then
    gh api -X PATCH "repos/$REPOSITORY/issues/$number" --input - -q '"[OK] updated \(.html_url)"' <<< "$request"
else
    gh api -X POST "repos/$REPOSITORY/issues" --input - -q '"[OK] opened \(.html_url)"' <<< "$request"
fi
