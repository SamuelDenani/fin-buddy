#!/bin/sh
# Install the latest `fin` (Finance Buddy) release on Linux.
#
#   curl -fsSL https://raw.githubusercontent.com/SamuelDenani/fin-buddy/main/install.sh | sh
#
# Env overrides:
#   FIN_VERSION       pin a tag (e.g. v0.2.0) instead of newest release
#   FIN_INSTALL_DIR   install dir (default /usr/local/bin)
#   GITHUB_TOKEN      sent as bearer to dodge API rate limits

set -eu

REPO="SamuelDenani/fin-buddy"
ASSET="fin-linux-amd64"
INSTALL_DIR="${FIN_INSTALL_DIR:-/usr/local/bin}"

err() { echo "fin install: $*" >&2; exit 1; }

# --- 1. guard: platform + tools ---------------------------------------------
os="$(uname -s)"
[ "$os" = "Linux" ] || err "only Linux is supported (got $os). See the Releases page for other builds."

arch="$(uname -m)"
case "$arch" in
  x86_64 | amd64) : ;;
  *) err "no prebuilt binary for $arch; only linux/amd64 is published. Build from source: go install github.com/$REPO/cmd/fin@latest" ;;
esac

if command -v curl >/dev/null 2>&1; then
  dl() { curl -fsSL "$@"; }
  dlh() { curl -fsSL -H "$1" "$2"; }
elif command -v wget >/dev/null 2>&1; then
  dl() { wget -qO- "$@"; }
  dlh() { wget -qO- --header="$1" "$2"; }
else
  err "need curl or wget on PATH"
fi

auth=""
[ -n "${GITHUB_TOKEN:-}" ] && auth="Authorization: Bearer $GITHUB_TOKEN"

api_get() {
  if [ -n "$auth" ]; then dlh "$auth" "$1"; else dl "$1"; fi
}

# --- 2. resolve version ------------------------------------------------------
if [ -n "${FIN_VERSION:-}" ]; then
  tag="$FIN_VERSION"
else
  # /releases/latest excludes prereleases; the full list is newest-first, so the
  # first tag_name is the most recent release regardless of prerelease flag.
  # Buffer the response before parsing so curl isn't SIGPIPE'd by grep -m1.
  resp="$(api_get "https://api.github.com/repos/$REPO/releases")" || err "release lookup failed (rate limited? set GITHUB_TOKEN, or pin FIN_VERSION)"
  tag="$(printf '%s' "$resp" \
    | grep -m1 '"tag_name"' \
    | sed -E 's/.*"tag_name"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/')"
fi
[ -n "$tag" ] || err "could not determine release tag (rate limited? set GITHUB_TOKEN, or pin FIN_VERSION)"

# --- 3. download -------------------------------------------------------------
url="https://github.com/$REPO/releases/download/$tag/$ASSET"
tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT

echo "fin install: downloading $tag ($ASSET)..."
dl "$url" > "$tmp" || err "download failed: $url"
[ -s "$tmp" ] || err "downloaded an empty file from $url"
chmod +x "$tmp"

# --- 4. install --------------------------------------------------------------
dest="$INSTALL_DIR/fin"
if [ -d "$INSTALL_DIR" ] && [ -w "$INSTALL_DIR" ]; then
  mv "$tmp" "$dest"
elif command -v sudo >/dev/null 2>&1; then
  echo "fin install: $INSTALL_DIR needs root; using sudo..."
  sudo mkdir -p "$INSTALL_DIR"
  sudo mv "$tmp" "$dest"
else
  err "$INSTALL_DIR is not writable and sudo is unavailable; set FIN_INSTALL_DIR to a writable dir (e.g. FIN_INSTALL_DIR=\$HOME/.local/bin)"
fi
trap - EXIT

# --- 5. report ---------------------------------------------------------------
echo "fin install: installed $tag -> $dest"
case ":$PATH:" in
  *":$INSTALL_DIR:"*) echo "fin install: run 'fin --help' to get started." ;;
  *) echo "fin install: WARNING: $INSTALL_DIR is not on your PATH; add it, then run 'fin --help'." ;;
esac
