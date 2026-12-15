#!/bin/sh
# Offline, user-local installer. No sudo, network, or automatic execution of the binary.
set -eu
umask 077
fail() { printf 'mdlgo installer: %s\n' "$*" >&2; exit 1; }
case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) fail "unsupported OS: $(uname -s)" ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) fail "unsupported architecture: $(uname -m)" ;;
esac
# On macOS under Rosetta, prefer the native ARM64 build if available.
if [ "$os" = darwin ] && [ "$arch" = amd64 ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null || true)" = 1 ]; then
  arch=arm64
fi
name="mdlgo-$os-$arch"
if [ "${1:-}" = --print-target ] && [ "$#" -eq 1 ]; then
  printf '%s\n' "$name"
  exit 0
fi
# All destructive operations require the expected SHA-256 of the installed
# executable. Never infer authorization from the file name alone.
action=install
old_hash=
case "$#" in
  0) ;;
  2)
    case "$1" in
      --upgrade|--rollback|--uninstall) action=${1#--}; old_hash=$2 ;;
      *) fail 'unknown operation' ;;
    esac
    ;;
  *) fail 'usage: sh install.sh [--print-target | --upgrade OLD_SHA256 | --rollback OLD_SHA256 | --uninstall OLD_SHA256]' ;;
esac
[ "$(id -u)" -ne 0 ] || fail 'run as an ordinary user, not root'
[ -n "${HOME:-}" ] || fail 'HOME is not set'
case "$HOME" in /*) ;; *) fail 'HOME must be an absolute path' ;; esac
hash() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    fail 'sha256sum or shasum is required'
  fi
}
valid_hash() { printf '%s\n' "$1" | grep -Eq '^[0-9a-fA-F]{64}$'; }
dest="$HOME/.local/bin"
# Check every existing ancestor before creating or changing files. Refuse
# symlinked and group/world-writable directories, including HOME itself.
safe_dir() {
  [ -d "$1" ] && [ ! -L "$1" ] || fail "unsafe directory: $1"
  [ "$(cd -- "$1" && pwd -P)" = "$1" ] || fail "symlinked ancestor: $1"
  if [ "$os" = linux ]; then
    info=$(stat -c '%u %a' -- "$1")
  else
    info=$(stat -f '%u %Lp' -- "$1")
  fi
  owner=${info% *}; mode=${info#* }
  [ "$owner" = "$(id -u)" ] || [ "$owner" = 0 ] || fail "unsafe owner: $1"
  [ "$((0$mode & 0022))" -eq 0 ] || fail "writable directory: $1"
}
safe_dir "$HOME"
# The home path is canonical; inspect ancestors for ownership and write access.
# Sticky shared temporary directories are allowed only as ancestors, not destinations.
ancestor=$(dirname -- "$HOME")
while [ "$ancestor" != / ]; do
  if [ "$os" = linux ]; then
    info=$(stat -c '%u %a' -- "$ancestor")
  else
    info=$(stat -f '%u %Lp' -- "$ancestor")
  fi
  owner=${info% *}; mode=${info#* }
  [ "$owner" = "$(id -u)" ] || [ "$owner" = 0 ] || fail "unsafe ancestor owner: $ancestor"
  if [ "$((0$mode & 0022))" -ne 0 ]; then
    [ "$owner" = 0 ] && [ "$((0$mode & 01000))" -ne 0 ] || fail "unsafe writable ancestor: $ancestor"
  fi
  ancestor=$(dirname -- "$ancestor")
done
if [ "$action" = install ]; then
  if [ ! -e "$HOME/.local" ]; then mkdir -- "$HOME/.local"; fi
  safe_dir "$HOME/.local"
  if [ ! -e "$dest" ]; then mkdir -- "$dest"; fi
fi
safe_dir "$HOME/.local"
safe_dir "$dest"
target="$dest/mdlgo"
backup="$dest/.mdlgo-previous"
lock="$dest/.mdlgo-install-lock"
mkdir -- "$lock" || fail 'another installation operation is active'
tmp=
cleanup() {
  if [ -n "$tmp" ]; then rm -f -- "$tmp"; fi
  rmdir -- "$lock"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
safe_file() {
  [ -f "$1" ] && [ ! -L "$1" ] || fail "unsafe or missing file: $1"
  if [ "$os" = linux ]; then
    info=$(stat -c '%u %a %h' -- "$1")
  else
    info=$(stat -f '%u %Lp %l' -- "$1")
  fi
  owner=${info%% *}; rest=${info#* }; mode=${rest% *}; links=${rest#* }
  [ "$owner" = "$(id -u)" ] || fail "file is not owned by current user: $1"
  [ "$((0$mode & 0022))" -eq 0 ] && [ "$links" = 1 ] || fail "unsafe file permissions or links: $1"
}
[ ! -L "$target" ] && [ ! -L "$backup" ] || fail 'refusing symlinked target or backup'
if [ "$action" != install ]; then
  valid_hash "$old_hash" || fail 'invalid current executable SHA-256'
  old_hash=$(printf '%s' "$old_hash" | tr 'A-F' 'a-f')
  safe_file "$target"
  [ "$(hash "$target")" = "$old_hash" ] || fail 'current executable SHA-256 mismatch'
fi
if [ "$action" = uninstall ]; then
  # Preserve configuration, Vault, and the archived binary.
  rm -- "$target"
  printf 'Uninstalled: %s\nConfiguration and Vault preserved.\n' "$target"
  exit 0
fi
if [ "$action" = rollback ]; then
  safe_file "$backup"
  # The archived binary is not trusted merely because it exists.
  # Require a checksum from the independently verified previous release.
  source=$backup
else
  base=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
  source="$base/$name"
fi
base=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
manifest="$base/SHA256SUMS"
[ -f "$source" ] && [ ! -L "$source" ] || fail "missing or unsafe binary: $name"
[ -f "$manifest" ] && [ ! -L "$manifest" ] || fail 'missing or unsafe SHA256SUMS'
expected=$(awk -v name="$name" '$2 == name { print $1; count++ } END { if(count != 1) exit 1 }' "$manifest") || fail 'missing or duplicate checksum entry'
valid_hash "$expected" || fail 'invalid SHA-256 entry'
expected=$(printf '%s' "$expected" | tr 'A-F' 'a-f')
if [ "$action" = install ]; then
  [ ! -e "$target" ] || fail 'target already exists; use explicit upgrade with its verified SHA-256'
  if command -v mdlgo >/dev/null 2>&1; then
    fail "mdlgo already resolves in PATH: $(command -v mdlgo); refusing to shadow it"
  fi
fi
tmp=$(mktemp "$dest/.mdlgo-install.XXXXXXXX") || fail 'cannot create temporary file'
cp -- "$source" "$tmp"
[ "$(hash "$tmp")" = "$expected" ] || fail 'SHA-256 mismatch; installation aborted'
chmod 0755 "$tmp"
if [ "$action" = install ]; then
  ln -- "$tmp" "$target" || fail 'cannot publish binary; destination may already exist'
else
  safe_file "$target"
  [ "$(hash "$target")" = "$old_hash" ] || fail 'current executable changed'
  if [ -e "$backup" ]; then safe_file "$backup"; fi
  previous=$(mktemp "$dest/.mdlgo-backup.XXXXXXXX") || fail 'cannot create backup'
  if ! cp -- "$target" "$previous" || [ "$(hash "$previous")" != "$old_hash" ] || ! chmod 0700 "$previous"; then
    rm -f -- "$previous"
    fail 'cannot verify backup'
  fi
  if ! mv -f -- "$previous" "$backup"; then
    rm -f -- "$previous"
    fail 'cannot publish backup'
  fi
  mv -f -- "$tmp" "$target" || fail 'cannot publish replacement'
fi
printf 'Detected: %s/%s\nSHA-256: verified\nInstalled: %s\n' "$os" "$arch" "$target"
printf 'If needed, add ~/.local/bin to PATH. Run mdlgo version.\n'
