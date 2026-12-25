# syntax=docker/dockerfile:1
# foundry e2e sandbox image — the reference environment for the offline
# suite (`mise run sandbox`) and the opt-in `--live` pipeline.
#
# Every tool pin below mirrors `.mise.toml` [tools]; `mise run check-pins`
# reads these ARG declarations and fails on any drift:
#   GO_VERSION, NODE_VERSION, PNPM_VERSION, RIPGREP_VERSION,
#   GOLANGCI_LINT_VERSION, DAGU_VERSION
# GH_VERSION is pinned too (no .mise pair — gh is not a mise tool here).

ARG GO_VERSION=1.26
ARG NODE_VERSION=22

# --- gobase: the Go toolchain the suite copies into the runtime (go build,
# gofmt/vet/test, and golangci-lint all need it; go.mod is stdlib-only so
# the in-container build never touches the network, GOTOOLCHAIN=local
# guarantees it never tries).
FROM golang:${GO_VERSION}-bookworm AS gobase

# --- webbase: bake the pnpm store so the suite can `pnpm install --offline`
# with --network=none. node_modules itself is created at suite time (the
# repo is bind-mounted over /foundry, and files must match the runtime uid).
FROM node:${NODE_VERSION}-bookworm AS webbase
ARG PNPM_VERSION=12
WORKDIR /build/webui
COPY webui/package.json webui/pnpm-lock.yaml ./
# Both the store AND the registry-metadata cache live outside $HOME: the
# supply-chain policy check needs the metadata mirror offline, and HOME is
# a fresh /tmp at runtime.
RUN npm install -g pnpm@${PNPM_VERSION} \
 && pnpm install --frozen-lockfile --store-dir /pnpm-store --cache-dir /pnpm-cache \
 && rm -rf node_modules

# --- sandbox: runtime with every pinned tool. One container, no compose.
FROM debian:bookworm-slim AS sandbox

ARG TARGETARCH
ARG RIPGREP_VERSION=16.0.0
ARG GOLANGCI_LINT_VERSION=2.16.0
ARG DAGU_VERSION=2.31.1
ARG GH_VERSION=2.93.0

RUN apt-get update && apt-get install -y --no-install-recommends \
      bash ca-certificates curl git gzip tar xz-utils \
    && rm -rf /var/lib/apt/lists/*

# Tool binaries at their pins; arch names differ per project, so map once.
RUN set -eu; \
    case "${TARGETARCH}" in \
      amd64) rg_arch=x86_64 ;; \
      arm64) rg_arch=aarch64 ;; \
      *) echo "sandbox: unsupported arch ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    curl -fsSL -o /tmp/rg.tar.gz \
      "https://github.com/BurntSushi/ripgrep/releases/download/${RIPGREP_VERSION}/ripgrep-${RIPGREP_VERSION}-${rg_arch}-unknown-linux-musl.tar.gz"; \
    tar -xzf /tmp/rg.tar.gz -C /tmp; \
    install -m 0755 "/tmp/ripgrep-${RIPGREP_VERSION}-${rg_arch}-unknown-linux-musl/rg" /usr/local/bin/rg; \
    rm -rf /tmp/rg.tar.gz "/tmp/ripgrep-${RIPGREP_VERSION}-${rg_arch}-unknown-linux-musl"; \
    curl -fsSL -o /tmp/gh.tar.gz \
      "https://github.com/cli/cli/releases/download/v${GH_VERSION}/gh_${GH_VERSION}_linux_${TARGETARCH}.tar.gz"; \
    tar -xzf /tmp/gh.tar.gz -C /tmp; \
    install -m 0755 "/tmp/gh_${GH_VERSION}_linux_${TARGETARCH}/bin/gh" /usr/local/bin/gh; \
    rm -rf /tmp/gh.tar.gz "/tmp/gh_${GH_VERSION}_linux_${TARGETARCH}"; \
    curl -fsSL -o /tmp/dagu.tar.gz \
      "https://github.com/dagucloud/dagu/releases/download/v${DAGU_VERSION}/dagu_${DAGU_VERSION}_linux_${TARGETARCH}.tar.gz"; \
    tar -xzf /tmp/dagu.tar.gz -C /tmp; \
    dagu_bin="$(find /tmp -maxdepth 3 -type f -name dagu | head -n1)"; \
    test -n "$dagu_bin"; \
    install -m 0755 "$dagu_bin" /usr/local/bin/dagu; \
    rm -rf /tmp/dagu.tar.gz; \
    curl -fsSL \
      "https://github.com/golangci/golangci-lint/releases/download/v${GOLANGCI_LINT_VERSION}/golangci-lint-${GOLANGCI_LINT_VERSION}-linux-${TARGETARCH}.tar.gz" \
      | tar -xz -C /tmp; \
    install -m 0755 "/tmp/golangci-lint-${GOLANGCI_LINT_VERSION}-linux-${TARGETARCH}/golangci-lint" /usr/local/bin/golangci-lint; \
    rm -rf "/tmp/golangci-lint-${GOLANGCI_LINT_VERSION}-linux-${TARGETARCH}"; \
    rg --version >/dev/null; gh --version >/dev/null; dagu version >/dev/null 2>&1 || dagu --version >/dev/null; \
    golangci-lint version >/dev/null

# omp (the worker harness) — real install, moved into /usr/local/bin so any
# runtime uid can execute it (no /root traversal). Credentials are never
# baked: live runs pass OPENROUTER_API_KEY (or mount ~/.omp) at run time.
RUN set -eu; \
    curl -fsSL https://omp.sh/install | sh; \
    omp_src="$(command -v omp || true)"; \
    if [ -z "$omp_src" ] && [ -x /root/.local/bin/omp ]; then omp_src=/root/.local/bin/omp; fi; \
    test -n "$omp_src"; \
    mv "$omp_src" /usr/local/bin/omp; \
    ldd /usr/local/bin/omp | grep -q 'not found' && { echo "sandbox: omp has missing shared libraries" >&2; exit 1; } || true; \
    omp --help >/dev/null 2>&1 || true

# Node + pnpm (from webbase), Go toolchain (from gobase), pnpm store.
# COPY merges: webbase's /usr/local/bin lands beside the tools installed
# above; /usr/local/go comes from gobase and is not shadowed.
COPY --from=webbase /usr/local /usr/local
COPY --from=webbase /pnpm-store /pnpm-store
COPY --from=webbase /pnpm-cache /pnpm-cache
COPY --from=gobase /usr/local/go /usr/local/go
RUN chmod -R a+rwX /pnpm-store /pnpm-cache

ENV PATH=/usr/local/go/bin:/usr/local/bin:$PATH \
    GOTOOLCHAIN=local

WORKDIR /foundry
CMD ["./sandbox/run.sh"]
