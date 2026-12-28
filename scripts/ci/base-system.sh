#!/bin/bash
#
# Build the base system of the SD card image from Sipeed's SDK.
#
# Usage:
#   scripts/ci/base-system.sh deps              install the build dependencies
#   scripts/ci/base-system.sh build <sdk-dir>   build in an SDK checkout
#   scripts/ci/base-system.sh chroot <sdk-dir>  do both in an Ubuntu chroot
#
# "deps" and "build" expect Ubuntu 24.04, "deps" as root. "chroot" is for other
# machines, such as a self-hosted runner: it needs sudo, debootstrap and
# ubuntu-keyring, and leaves everything else on the machine as it is. The chroot
# is kept in $NANOKVM_CHROOT for the next build, together with the compiler
# cache, and is made again when this script changes.
#
# The SDK directory must already contain the vendor's toolchain. The log of the
# build goes to build_all.log next to the SDK directory.

set -euo pipefail

SELF=$(realpath "$0")
SUITE=noble
MIRROR=http://archive.ubuntu.com/ubuntu
SECURITY_MIRROR=http://security.ubuntu.com/ubuntu
KEYRING=/usr/share/keyrings/ubuntu-archive-keyring.gpg

# Upstream's list, kept as it is so the two are easy to compare.
install_deps() {
    export DEBIAN_FRONTEND=noninteractive
    apt-get update
    apt-get install -y \
        android-libext4-utils android-sdk-libsparse-utils asciinema \
        autoconf automake autotools-dev bc debootstrap bison \
        build-essential bzr ccache ca-certificates chrpath ckermit cmake \
        cpio cpp-riscv64-linux-gnu crossbuild-essential-riscv64 cscope \
        curl cvs debianutils device-tree-compiler diffstat dosfstools \
        erofs-utils fakechroot fakeroot fatcat file flex gettext \
        g++-riscv64-linux-gnu gawk gcc-riscv64-linux-gnu \
        gcc-riscv64-unknown-elf genext2fs git help2man iputils-ping jq \
        libacl1 libasan8-riscv64-cross libatomic1-riscv64-cross \
        libc6-dbg-riscv64-cross libc6-dev-riscv64-cross libconfuse-dev \
        libfuse2t64 liblz4-tool libncurses-dev libncurses5-dev \
        libsdl1.2-dev libssl-dev libtool-bin locales make mercurial \
        mesa-common-dev mmdebstrap mtools neovim ninja-build \
        openssh-server openssl parallel parted \
        picolibc-riscv64-unknown-elf pkg-config proot python3 python3-dev \
        python3-flake8 python3-git python3-jinja2 python3-magic \
        python3-nose2 python3-pexpect python3-pip python3-pytest \
        python3-subunit rsync scons shellcheck socat squashfs-tools ssh \
        ssh-client subversion tclsh texinfo tree unzip wget xz-utils zstd
}

build() {
    local base_log
    cd "$1"
    base_log="$PWD/../build_all.log"

    # Some packages take an inherited VERSION for their own, and the cached
    # result must not depend on the version being built.
    unset VERSION
    export CMAKE_POLICY_VERSION_MINIMUM=3.5

    # The SDK's scripts read the caller's arguments and unset variables, and
    # expect some of their pipelines to fail.
    set --
    set +u +o pipefail
    # shellcheck disable=SC1091 # part of the SDK
    source build/cvisetup.sh
    defconfig sg2002_licheervnano_sd
    set -o pipefail
    # Source downloads fail now and then. A second build_all continues where the
    # first one stopped.
    build_all 2>&1 | tee "$base_log" || {
        echo "::warning::build_all failed once, retrying"
        build_all 2>&1 | tee -a "$base_log"
    }
}

# Run a command in the chroot. The mounts live in a private namespace, so none
# are left behind when it ends, however it ends.
in_chroot() {
    local root="$1" user="$2" shared="$3"
    shift 3
    # shellcheck disable=SC2016 # expanded by the inner shell
    sudo unshare --mount --pid --fork --kill-child --mount-proc="$root/proc" \
        bash --norc -euc '
            root=$1 user=$2 shared=$3
            shift 3
            mount --rbind /dev "$root/dev"
            mkdir -p "$root$shared"
            mount --bind "$shared" "$root$shared"
            exec chroot --userspec="$user" "$root" /usr/bin/env -i \
                HOME=/home/builder USER=builder LOGNAME=builder \
                PATH=/usr/sbin:/usr/bin:/sbin:/bin LANG=C.UTF-8 TERM=dumb \
                "$@"
        ' bash "$root" "$user" "$shared" "$@"
}

make_chroot() {
    local root="$1" uid gid
    uid=$(id -u)
    gid=$(id -g)

    sudo rm -rf --one-file-system "$root"
    sudo mkdir -p "$root"
    sudo debootstrap --variant=minbase --components=main,universe \
        --keyring="$KEYRING" "$SUITE" "$root" "$MIRROR"
    sudo tee "$root/etc/apt/sources.list" >/dev/null <<EOF
deb $MIRROR $SUITE main universe
deb $MIRROR $SUITE-updates main universe
deb $SECURITY_MIRROR $SUITE-security main universe
EOF
    echo '127.0.0.1 localhost' | sudo tee "$root/etc/hosts" >/dev/null
    # Keep installed packages, such as openssh-server, from starting services.
    printf '#!/bin/sh\nexit 101\n' | sudo tee "$root/usr/sbin/policy-rc.d" >/dev/null
    sudo chmod 755 "$root/usr/sbin/policy-rc.d"
    # The build runs with the caller's IDs, so that the caller owns the result.
    sudo chroot "$root" groupadd --non-unique --gid "$gid" builder
    sudo chroot "$root" useradd --non-unique --uid "$uid" --gid "$gid" \
        --create-home --shell /bin/bash builder
}

build_in_chroot() {
    local sdk root shared stamp
    sdk=$(realpath "$1")
    shared=$(dirname "$sdk")
    root="${NANOKVM_CHROOT:-$HOME/nanokvm-base-chroot}"
    stamp=$(sha256sum "$SELF" | cut -d' ' -f1)

    case "$SELF" in
        "$shared"/*) ;;
        *)
            echo "[ERROR] $SELF is not below $shared, so the chroot cannot see it" >&2
            exit 1
            ;;
    esac

    if [ "$(cat "$root/.nanokvm-stamp" 2>/dev/null)" != "$stamp" ]; then
        echo "::group::Create the Ubuntu chroot"
        make_chroot "$root"
        in_chroot "$root" 0:0 "$shared" bash "$SELF" deps
        echo "$stamp" | sudo tee "$root/.nanokvm-stamp" >/dev/null
        echo "::endgroup::"
    fi
    sudo cp --dereference /etc/resolv.conf "$root/etc/resolv.conf"

    in_chroot "$root" "$(id -u):$(id -g)" "$shared" bash "$SELF" build "$sdk"
}

usage() {
    sed -n '5,8p' "$SELF" | cut -c3- >&2
    exit 1
}

case "${1:-}" in
    deps) install_deps ;;
    build) [ -d "${2:-}" ] || usage; build "$2" ;;
    chroot) [ -d "${2:-}" ] || usage; build_in_chroot "$2" ;;
    *) usage ;;
esac
