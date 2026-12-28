# Every download below is pinned, so that building this image again gives the
# same toolchain. A change here reaches release builds only after
# scripts/builder-image.txt is updated; see "Build inputs" in scripts/README.md.

FROM ubuntu:24.04@sha256:541f4bc68ba6724c7bbf055e3f8e9fd1be134f690a5521a22e7904249ed82f09 AS base_apt

# RUN echo 'Acquire::http::Proxy "http://cache.lan:3142";' > /etc/apt/apt.conf.d/00cacher
RUN userdel -r ubuntu
# Packages come from Ubuntu's archive as it was at this time (UTC). The base
# image has no CA certificates yet, so TLS cannot be verified here. As with
# Ubuntu's plain HTTP mirrors, APT checks the archive's signature instead.
ARG APT_SNAPSHOT=20261225T150000Z
RUN set -- --snapshot "$APT_SNAPSHOT" -o Acquire::Retries=3 \
        -o Acquire::https::snapshot.ubuntu.com::Verify-Peer=false \
    && apt "$@" update \
    && apt "$@" install wget git cmake build-essential python3 python3-venv python3-pip autoconf automake libtool gosu patchelf -y

ARG DOCKER_USER=build
ARG DOCKER_UID=1000
ARG DOCKER_GID=1000
# Reuse existing accounts for numeric IDs that are already present in the
# base image. All later ownership and user switches use numeric IDs, so a
# dedicated build user/group is only needed when the ID does not exist.
RUN set -eux; \
    if ! getent group "$DOCKER_GID" >/dev/null; then \
        groupadd --gid "$DOCKER_GID" "$DOCKER_USER"; \
    fi; \
    if ! getent passwd "$DOCKER_UID" >/dev/null; then \
        useradd --uid "$DOCKER_UID" --gid "$DOCKER_GID" --no-create-home \
            --home-dir "/home/$DOCKER_USER" --shell /bin/bash "$DOCKER_USER"; \
    fi; \
    install -d -o "$DOCKER_UID" -g "$DOCKER_GID" "/home/$DOCKER_USER"
USER $DOCKER_UID:$DOCKER_GID

FROM base_apt AS host_tools

USER root
# .github/workflows/full-image.yml uses the same file and hash.
RUN wget -O /tmp/host-tools.tar.gz https://sophon-file.sophon.cn/sophon-prod-s3/drive/23/03/07/16/host-tools.tar.gz \
    && echo "ff9a58e8e192b20ea42e1d729c42d2219523209706cb3f0cf134582f6c70f805  /tmp/host-tools.tar.gz" | sha256sum -c - \
    && tar -C /usr/local -zxvf /tmp/host-tools.tar.gz  \
    && rm -f /tmp/host-tools.tar.gz \
    && export PATH=$PATH:/usr/local/host-tools/gcc/riscv64-linux-musl-x86_64/bin \
    && echo "Installed host-tools gcc" && riscv64-unknown-linux-musl-gcc -v

FROM base_apt AS golang

USER root
# Keep GO_VERSION in step with the go line in server/go.mod. The hashes are the
# ones published on https://go.dev/dl/.
RUN set -eu; GO_VERSION=1.27.5; arch="$(dpkg --print-architecture)"; \
    case "$arch" in \
        amd64) sha256=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91 ;; \
        arm64) sha256=6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb ;; \
        *) echo "unsupported architecture: $arch" >&2; exit 1 ;; \
    esac; \
    wget -O /tmp/go.tar.gz "https://go.dev/dl/go$GO_VERSION.linux-$arch.tar.gz" \
    && echo "$sha256  /tmp/go.tar.gz" | sha256sum -c - \
    && tar -C /usr/local -zxvf /tmp/go.tar.gz \
    && export PATH=$PATH:/usr/local/go/bin \
    && echo "Installed golang" &&  go version

COPY server /tmp/go_cache

ENV PATH="$PATH:/usr/local/go/bin"

RUN cd /tmp/go_cache \
    && echo "Caching go dep" \
    && go mod download \
    && cd / \
    && rm -rf /tmp/go_cache

FROM base_apt AS sdk

ENV HOME="/home/$DOCKER_USER"

COPY docker/requirements.txt docker/requirements-build.txt /tmp/

# The main branch of MaixCDK on 2026-12-25. MaixCDK checks its own toolchain
# download against a SHA-256 in platforms/maixcam.yaml. The last pip command
# downloads nothing: it fails if requirements.txt lacks something MaixCDK needs.
ARG MAIXCDK_COMMIT=2bfcbdb27c5ab87e35111b2f28bdd72f641bdc2e
RUN git init ~/MaixCDK \
    && cd ~/MaixCDK \
    && git fetch --depth 1 https://github.com/Sipeed/MaixCDK "$MAIXCDK_COMMIT" \
    && git checkout --detach "$MAIXCDK_COMMIT" \
    && python3 -m venv . \
    && . ./bin/activate \
    && pip install --require-hashes -r /tmp/requirements-build.txt \
    && pip install --require-hashes --no-build-isolation -r /tmp/requirements.txt \
    && pip install --no-index -r requirements.txt

COPY --chown=$DOCKER_UID:$DOCKER_GID . /home/$DOCKER_USER/NanoKVM

RUN cd ~/MaixCDK \
    && . ./bin/activate \
    && cd ~/NanoKVM/support/sg2002 \
    && ./build kvm_system

FROM base_apt

# Install golang
COPY --from=golang /usr/local/go /usr/local/go
COPY --chown=$DOCKER_UID:$DOCKER_GID --from=golang /root/go /home/$DOCKER_USER/go
ENV PATH="$PATH:/usr/local/go/bin"

# Install host tools
COPY --from=host_tools /usr/local/host-tools /usr/local/host-tools
ENV PATH="$PATH:/usr/local/host-tools/gcc/riscv64-linux-musl-x86_64/bin"

# Install SDK
COPY --chown=$DOCKER_UID:$DOCKER_GID --from=sdk /home/$DOCKER_USER/MaixCDK /home/$DOCKER_USER/MaixCDK
COPY --chmod=+x docker/entrypoint /entrypoint

RUN echo "Verify build tools" \
    && echo "Installed host-tools gcc" && riscv64-unknown-linux-musl-gcc -v \
    && echo "Installed golang" && go version

USER root
RUN chmod 0755 /entrypoint \
 && sed "s/\$DOCKER_USER/$DOCKER_USER/g" -i /entrypoint

ENTRYPOINT ["/entrypoint"]
