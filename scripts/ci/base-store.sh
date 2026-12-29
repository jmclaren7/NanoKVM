#!/bin/bash
#
# Keep built base systems of the SD card image in the container registry. GitHub's
# cache drops what has not been used for 7 days, and a build takes 1.5 to 2 hours.
# Each is stored as an image that holds the one file base.img.
#
# Usage:
#   scripts/ci/base-store.sh ref                  print the image for the current inputs
#   scripts/ci/base-store.sh has <image>          succeed if it is stored
#   scripts/ci/base-store.sh get <image> <file>   write the stored base system to <file>
#   scripts/ci/base-store.sh put <image> <file>   store <file>
#
# "ref" needs SDK_SHA, HOST_TOOLS_SHA256 and GITHUB_REPOSITORY_OWNER. The others
# need Docker, and GHCR_USER and GHCR_TOKEN unless the image is public.

set -euo pipefail

SELF=$(realpath "$0")

usage() {
    sed -n '8,11p' "$SELF" | cut -c3- >&2
    exit 1
}

retry() {
    local attempt
    for attempt in 1 2 3; do
        if "$@"; then
            return
        fi
        echo "attempt $attempt failed" >&2
        [ "$attempt" -eq 3 ] || sleep "${RETRY_DELAY:-15}"
    done
    return 1
}

login() {
    docker login "${1%%/*}" -u "$GHCR_USER" --password-stdin <<< "$GHCR_TOKEN"
}

# Everything that shapes the base system is part of the name, so a change to any
# of it leads to a new build instead of an old base system.
print_ref() {
    local inputs
    inputs=$({
        echo "$SDK_SHA"
        echo "$HOST_TOOLS_SHA256"
        sha256sum < "$(dirname "$SELF")/base-system.sh"
    } | sha256sum)
    # GHCR only accepts lowercase repository paths.
    echo "ghcr.io/${GITHUB_REPOSITORY_OWNER,,}/nanokvm-base:${SDK_SHA:0:12}-${inputs:0:12}"
}

# Any other failure than "not found" is tried again: taking a registry that does
# not answer for one without the image would cost a build.
has() {
    local result
    look_up() {
        result=$(docker buildx imagetools inspect "$1" 2>&1) && return
        [[ "$result" == *": not found"* ]] && return
        echo "$result" >&2
        return 1
    }
    if retry look_up "$1" && [[ "$result" != *": not found"* ]]; then
        echo "$1 is stored"
    else
        echo "$1 is not stored"
        return 1
    fi
}

get() {
    local container
    retry docker pull --quiet "$1"
    # The image has no command, and Docker insists on one. It is never run.
    container=$(docker create "$1" none)
    mkdir -p "$(dirname "$2")"
    docker cp --quiet "$container:/base.img" "$2"
    docker rm "$container" > /dev/null
    docker image rm "$1" > /dev/null
}

put() {
    # The label ties the package to this repository.
    printf 'FROM scratch\nCOPY %s /base.img\n' "$(basename "$2")" \
        | docker build --quiet --provenance=false --tag "$1" --file - \
            --label "org.opencontainers.image.source=https://github.com/${GITHUB_REPOSITORY:?}" \
            "$(dirname "$2")"
    retry docker push --quiet "$1"
}

COMMAND="${1:-}"
IMAGE="${2:-}"
FILE="${3:-}"

case "$COMMAND" in
    ref) print_ref; exit ;;
    has) [ -n "$IMAGE" ] || usage ;;
    get) [ -n "$IMAGE" ] && [ -n "$FILE" ] || usage ;;
    put) [ -n "$IMAGE" ] && [ -f "$FILE" ] || usage ;;
    *) usage ;;
esac

# A pull request from another repository may have no usable token. It can still
# read a public image.
if [ -n "${GHCR_TOKEN:-}" ]; then
    retry login "$IMAGE" || echo "::warning::could not log in to ${IMAGE%%/*}"
fi
"$COMMAND" "$IMAGE" "$FILE"
