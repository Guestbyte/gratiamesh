# syntax=docker/dockerfile:1
# =============================================================================
# GratiaMesh Agent Workspace Sandbox images (Phase 1 MVP)
# Targets:
#   --target general     : Debian slim + CLI utilities (~120-180 MB)
#   --target python-data : Python 3.12 slim + data/reporting stack
# =============================================================================

FROM debian:bookworm-slim AS general

RUN apt-get update &&     apt-get install -y --no-install-recommends         bash         ca-certificates         coreutils         file         findutils         grep         jq         poppler-utils         procps         ripgrep         sed         tar         unzip         util-linux         zip &&     rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*

RUN groupadd -g 10001 gratia &&     useradd -u 10001 -g 10001 -d /tmp -s /bin/bash gratia &&     mkdir -p /workspace /data /tmp &&     chown 10001:10001 /workspace /data &&     chmod 1777 /tmp

COPY sandbox/agent-workspace/exec-wrapper.sh /usr/local/bin/gratia-exec-wrapper
RUN chmod 0755 /usr/local/bin/gratia-exec-wrapper

ENV HOME=/tmp     TMPDIR=/tmp     LANG=C.UTF-8     LC_ALL=C.UTF-8

WORKDIR /workspace
USER 10001:10001
CMD ["sleep", "3600"]

# -----------------------------------------------------------------------------
# Python/Data variant: shares the same tooling + lean scientific/reporting stack
# -----------------------------------------------------------------------------
FROM python:3.12-slim-bookworm AS python-data

RUN apt-get update &&     apt-get install -y --no-install-recommends         bash         ca-certificates         coreutils         file         findutils         grep         jq         poppler-utils         procps         ripgrep         sed         tar         unzip         util-linux         zip &&     rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*

RUN pip install --no-cache-dir         duckdb==1.2.1         pandas==2.2.3         numpy==2.2.3         openpyxl==3.1.5         XlsxWriter==3.2.2         matplotlib==3.10.1         pypdf==5.3.1         reportlab==4.3.1 &&     find /usr/local/lib/python3.12/site-packages -name '__pycache__' -type d -exec rm -rf {} + &&     rm -rf /root/.cache /tmp/* /var/tmp/*

RUN groupadd -g 10001 gratia &&     useradd -u 10001 -g 10001 -d /tmp -s /bin/bash gratia &&     mkdir -p /workspace /data /tmp &&     chown 10001:10001 /workspace /data &&     chmod 1777 /tmp

COPY sandbox/agent-workspace/exec-wrapper.sh /usr/local/bin/gratia-exec-wrapper
RUN chmod 0755 /usr/local/bin/gratia-exec-wrapper

ENV HOME=/tmp     TMPDIR=/tmp     LANG=C.UTF-8     LC_ALL=C.UTF-8     MPLCONFIGDIR=/tmp/matplotlib     PYTHONUNBUFFERED=1

WORKDIR /workspace
USER 10001:10001
CMD ["sleep", "3600"]
