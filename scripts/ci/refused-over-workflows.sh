#!/bin/bash
#
# Tell whether GitHub refused to create or change a release because of the
# workflow files of its commit.
#
# The token of a workflow run may not do either for a commit whose files in
# .github/workflows differ from those on main. That happens to every commit that
# is older than the last change of a workflow. No permission in a workflow file
# lifts this: https://docs.github.com/en/rest/releases/releases#create-a-release
#
# Usage: scripts/ci/refused-over-workflows.sh <commit or tag> <error output of gh>
#
# Succeeds only if that was the reason. Needs gh, GH_TOKEN and GITHUB_REPOSITORY.

set -euo pipefail

if [ "$#" -ne 2 ]; then
    echo "Usage: $0 <commit or tag> <error output of gh>" >&2
    exit 2
fi

# GitHub answers 403 or 404.
grep -qE 'HTTP 40[34]\b' "$2" || exit 1

workflows_of() {
    gh api "repos/${GITHUB_REPOSITORY:?}/contents/.github?ref=$1" \
        --jq '.[] | select(.name == "workflows") | .sha'
}

# In variables first, so that a failed request ends the script.
COMMIT=$(workflows_of "$1")
MAIN=$(workflows_of main)
[ -n "$COMMIT" ] && [ -n "$MAIN" ] && [ "$COMMIT" != "$MAIN" ]
