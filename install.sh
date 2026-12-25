#!/bin/sh
# Foundry installer.
#
#   curl -fsSL https://raw.githubusercontent.com/allentv/foundry/main/install.sh | sh
#
# Resolves ONE ref (FOUNDRY_REF, else the latest published release, else main
# when no release exists yet), clones the data (workflows, prompts, policy)
# at that ref, and installs the matching binary into <checkout>/bin/foundry:
# the prebuilt release asset for tags, or a source build for branches when a
# Go toolchain is present. Links allentv-foundry, bootstraps dagu, runs doctor.
#
# Environment:
#   FOUNDRY_REF    git ref to install        (default: latest release tag, else main)
#   FOUNDRY_HOME   checkout location         (default: ~/.local/share/foundry)
#   FOUNDRY_BIN    where to link the CLI     (default: ~/.local/bin)
#   DAGU_VERSION   dagu release to fetch     (default: 2.31.1)
set -eu

say() { printf 'foundry: %s\n' "$1"; }
err() { printf 'foundry: ERROR: %s\n' "$1" >&2; exit 1; }

DEST="${FOUNDRY_HOME:-$HOME/.local/share/foundry}"
BIN="${FOUNDRY_BIN:-$HOME/.local/bin}"
URL="https://github.com/allentv/foundry.git"
DAGU_VERSION="${DAGU_VERSION:-2.31.1}"

command -v git >/dev/null 2>&1 || err "git not found — install git first"
command -v curl >/dev/null 2>&1 || err "curl not found — install curl first"

# --- 1. resolve ONE ref: explicit FOUNDRY_REF, else latest release, else main
REF="${FOUNDRY_REF:-}"
if [ -z "$REF" ]; then
  REF=$(curl -fsSL https://api.github.com/repos/allentv/foundry/releases/latest 2>/dev/null \
    | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -1 || true)
  if [ -z "$REF" ]; then
    say "no published release found — falling back to main (source build)"
    REF=main
  fi
fi
say "ref: $REF"

# --- 2. fetch or refresh the checkout at the ref
if [ -d "$DEST/.git" ]; then
  say "refreshing $DEST"
  git -C "$DEST" fetch --quiet --depth 1 origin "$REF" || err "fetch of $REF failed"
  git -C "$DEST" checkout --quiet --force "$REF" 2>/dev/null || true
  git -C "$DEST" merge --ff-only --quiet FETCH_HEAD 2>/dev/null ||
    git -C "$DEST" reset --hard --quiet FETCH_HEAD
else
  say "cloning $URL ($REF) -> $DEST"
  mkdir -p "$(dirname "$DEST")"
  git clone --quiet --depth 1 --branch "$REF" "$URL" "$DEST" ||
    err "clone failed (check the ref and your network)"
fi

# --- 3. binary: prebuilt asset for version tags, source build for branches
mkdir -p "$DEST/bin"
case "$REF" in
  v[0-9]*)
    ver="${REF#v}"
    os=$(uname -s | tr '[:upper:]' '[:lower:]')
    case $(uname -m) in
      x86_64 | amd64) arch=amd64 ;;
      aarch64 | arm64) arch=arm64 ;;
      *) arch="" ;;
    esac
    if [ -z "$arch" ] || { [ "$os" != linux ] && [ "$os" != darwin ]; }; then
      err "no prebuilt binary for $os/$arch — build from source: cd $DEST && go build -o bin/foundry ./cmd/foundry"
    fi
    asset="foundry_${ver}_${os}_${arch}.tar.gz"
    say "downloading $asset"
    tmp=$(mktemp -d)
    if ! curl -fsSL -o "$tmp/$asset" \
      "https://github.com/allentv/foundry/releases/download/$REF/$asset"; then
      rm -rf "$tmp"
      err "could not download $asset — check the release, or build from source: cd $DEST && go build -o bin/foundry ./cmd/foundry"
    fi
    tar -xzf "$tmp/$asset" -C "$tmp" || { rm -rf "$tmp"; err "could not extract $asset"; }
    install -m 0755 "$tmp/foundry" "$DEST/bin/foundry" || { rm -rf "$tmp"; err "could not install binary"; }
    rm -rf "$tmp"
    say "installed binary -> $DEST/bin/foundry"
    ;;
  *)
    if command -v go >/dev/null 2>&1; then
      say "building from source (ref $REF) — needs a Go toolchain"
      (cd "$DEST" && go build -o bin/foundry ./cmd/foundry) || err "go build failed"
      say "built -> $DEST/bin/foundry"
    else
      err "ref $REF ships no release asset and no Go toolchain is installed — install a tagged release (unset FOUNDRY_REF) or install Go"
    fi
    ;;
esac

# --- 4. link the CLI
mkdir -p "$BIN"
ln -sf "$DEST/bin/foundry" "$BIN/allentv-foundry"
say "linked $BIN/allentv-foundry"

# --- 5. dagu: fetch the release binary if missing (never npm — incompatible v1)
if ! command -v dagu >/dev/null 2>&1; then
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case $(uname -m) in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) arch="" ;;
  esac
  if [ -n "$arch" ] && { [ "$os" = linux ] || [ "$os" = darwin ]; }; then
    say "installing dagu v$DAGU_VERSION ($os/$arch)"
    tmp=$(mktemp -d)
    asset="dagu_${DAGU_VERSION}_${os}_${arch}.tar.gz"
    if curl -fsSL -o "$tmp/dagu.tar.gz" \
      "https://github.com/dagucloud/dagu/releases/download/v$DAGU_VERSION/$asset" &&
      tar -xzf "$tmp/dagu.tar.gz" -C "$tmp" 2>/dev/null; then
      binfile=$(find "$tmp" -maxdepth 2 -type f -name dagu | head -1)
      if [ -n "$binfile" ]; then
        install -m 0755 "$binfile" "$BIN/dagu"
        say "installed dagu -> $BIN/dagu"
      fi
    else
      say "WARN: could not fetch $asset — install dagu manually:"
      say "      https://docs.dagu.sh/getting-started/installation  (do NOT use npm)"
    fi
    rm -rf "$tmp"
  else
    say "WARN: auto-install unsupported on $os/$arch — install dagu manually:"
    say "      https://docs.dagu.sh/getting-started/installation  (do NOT use npm)"
  fi
fi

# --- 6. PATH hint
case ":$PATH:" in
  *":$BIN:"*) ;;
  *) say "NOTE: add $BIN to your PATH:  export PATH=\"$BIN:\$PATH\"" ;;
esac

# --- 7. self-check (reports missing omp/gh with fix lines; never fatal here)
say "running doctor..."
if "$BIN/allentv-foundry" doctor; then
  say "ready:  allentv-foundry implement <repo> <issue>"
else
  say "installed, but doctor reported missing prerequisites — fix the lines above."
fi
exit 0
