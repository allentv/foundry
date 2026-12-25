#!/bin/sh
# Foundry installer.
#
#   curl -fsSL https://raw.githubusercontent.com/allentv/foundry/main/install.sh | sh
#
# Clones foundry to ~/.local/share/foundry, links the `allentv-foundry` CLI
# into ~/.local/bin, and installs the dagu binary if it is missing (from the
# GitHub release — the npm package ships an incompatible v1).
#
# Environment:
#   FOUNDRY_REF    git ref to install        (default: main)
#   FOUNDRY_HOME   checkout location         (default: ~/.local/share/foundry)
#   FOUNDRY_BIN    where to link the CLI     (default: ~/.local/bin)
#   DAGU_VERSION   dagu release to fetch     (default: 2.31.1)
set -eu

say() { printf 'foundry: %s\n' "$1"; }

REF="${FOUNDRY_REF:-main}"
DEST="${FOUNDRY_HOME:-$HOME/.local/share/foundry}"
BIN="${FOUNDRY_BIN:-$HOME/.local/bin}"
URL="https://github.com/allentv/foundry.git"
DAGU_VERSION="${DAGU_VERSION:-2.31.1}"

command -v git >/dev/null 2>&1 || { echo "foundry: ERROR: git not found — install git first" >&2; exit 1; }

# --- 1. fetch or refresh the checkout at the requested ref
if [ -d "$DEST/.git" ]; then
  say "refreshing $DEST (ref: $REF)"
  git -C "$DEST" fetch --quiet --depth 1 origin "$REF" ||
    { echo "foundry: ERROR: fetch of $REF failed" >&2; exit 1; }
  git -C "$DEST" checkout --quiet --force "$REF" 2>/dev/null || true
  git -C "$DEST" merge --ff-only --quiet FETCH_HEAD 2>/dev/null ||
    git -C "$DEST" reset --hard --quiet FETCH_HEAD
else
  say "cloning $URL ($REF) -> $DEST"
  mkdir -p "$(dirname "$DEST")"
  git clone --quiet --depth 1 --branch "$REF" "$URL" "$DEST" ||
    { echo "foundry: ERROR: clone failed (check the ref and your network)" >&2; exit 1; }
fi

# --- 2. link the CLI
mkdir -p "$BIN"
ln -sf "$DEST/bin/allentv-foundry" "$BIN/allentv-foundry"
say "linked $BIN/allentv-foundry"

# --- 3. dagu: fetch the release binary if missing (never npm — incompatible v1)
if ! command -v dagu >/dev/null 2>&1; then
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case $(uname -m) in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) arch="" ;;
  esac
  if [ -n "$arch" ] && { [ "$os" = linux ] || [ "$os" = darwin ]; } && command -v curl >/dev/null 2>&1; then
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
    say "WARN: auto-install unsupported on $os/$arch or curl missing — install dagu manually:"
    say "      https://docs.dagu.sh/getting-started/installation  (do NOT use npm)"
  fi
fi

# --- 4. PATH hint
case ":$PATH:" in
  *":$BIN:"*) ;;
  *) say "NOTE: add $BIN to your PATH:  export PATH=\"$BIN:\$PATH\"" ;;
esac

# --- 5. self-check (reports missing omp/gh with fix lines; never fatal here)
say "running doctor..."
if "$BIN/allentv-foundry" doctor; then
  say "ready:  allentv-foundry implement <repo> <issue>"
else
  say "installed, but doctor reported missing prerequisites — fix the lines above."
fi
exit 0
