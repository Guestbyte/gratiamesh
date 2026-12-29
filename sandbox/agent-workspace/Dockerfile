# syntax=docker/dockerfile:1
# =============================================================================
# GratiaMesh Agent Workspace Sandbox — Single Minimal Image (Phase 2)
# Includes: Bash, Python 3.12 + pip, Git, curl, iproute2, and basic CLI utilities.
# No Node.js and no heavy preinstalled data libraries (installed via pip into
# /workspace/.local when internet access is enabled by the admin).
# =============================================================================

FROM python:3.12-slim-bookworm AS default

RUN apt-get update && \
    apt-get install -y --no-install-recommends \
        bash \
        ca-certificates \
        coreutils \
        curl \
        file \
        findutils \
        git \
        grep \
        iproute2 \
        jq \
        procps \
        ripgrep \
        sed \
        tar \
        unzip \
        util-linux \
        zip && \
    rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*

RUN groupadd -g 10001 gratia && \
    useradd -u 10001 -g 10001 -d /tmp -s /bin/bash gratia && \
    mkdir -p /workspace /data /tmp && \
    chown 10001:10001 /workspace /data && \
    chmod 1777 /tmp

COPY sandbox/agent-workspace/exec-wrapper.sh /usr/local/bin/gratia-exec-wrapper
RUN chmod 0755 /usr/local/bin/gratia-exec-wrapper

ENV HOME=/tmp \
    TMPDIR=/tmp \
    LANG=C.UTF-8 \
    LC_ALL=C.UTF-8 \
    PYTHONUNBUFFERED=1 \
    PYTHONUSERBASE=/workspace/.local \
    PIP_USER=1 \
    PIP_CACHE_DIR=/workspace/.cache/pip \
    PIP_DISABLE_PIP_VERSION_CHECK=1 \
    GIT_CONFIG_NOSYSTEM=1 \
    PATH=/workspace/.local/bin:/usr/local/bin:/usr/bin:/bin

WORKDIR /workspace
USER 10001:10001
CMD ["sleep", "3600"]
