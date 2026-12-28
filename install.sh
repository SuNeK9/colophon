#!/bin/sh
# Install colophon from GitHub releases.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/aliefe04/colophon/main/install.sh | sh
#   VERSION=v0.1.0 sh install.sh
#   INSTALL_DIR="$HOME/bin" sh install.sh
set -eu

REPO="aliefe04/colophon"
BIN="colophon"

die() {
	printf 'error: %s\n' "$*" >&2
	exit 1
}

need() {
	command -v "$1" >/dev/null 2>&1 || die "$1 is required"
}

need curl
need tar
need uname
need awk

os_name=$(uname -s)
case "$os_name" in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	*) die "unsupported operating system: $os_name (supported: Linux, Darwin)" ;;
esac

arch_name=$(uname -m)
case "$arch_name" in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) die "unsupported architecture: $arch_name (supported: x86_64, arm64)" ;;
esac

version=${VERSION:-}
if [ -z "$version" ]; then
	api_url="https://api.github.com/repos/${REPO}/releases/latest"
	if ! release=$(curl -fsSL "$api_url"); then
		die "could not fetch the latest release; set VERSION=v0.1.0 and retry"
	fi
	version=$(printf '%s\n' "$release" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
	[ -n "$version" ] || die "could not read the latest version; set VERSION=v0.1.0 and retry"
fi
version=${version#v}

archive="${BIN}_${version}_${os}_${arch}.tar.gz"
base_url="https://github.com/${REPO}/releases/download/v${version}"

tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/colophon.XXXXXX")
tmp_bin=""
cleanup() {
	if [ -n "$tmp_bin" ]; then
		rm -f "$tmp_bin"
	fi
	rm -rf "$tmpdir"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

archive_path="$tmpdir/$archive"
checksums_path="$tmpdir/checksums.txt"

if ! curl -fsSL "${base_url}/${archive}" -o "$archive_path"; then
	die "could not download ${base_url}/${archive}"
fi
if ! curl -fsSL "${base_url}/checksums.txt" -o "$checksums_path"; then
	die "could not download ${base_url}/checksums.txt"
fi

expected=$(awk -v name="$archive" '{ file = $2; sub(/^\*/, "", file); if (file == name) { print $1; exit } }' "$checksums_path")
[ -n "$expected" ] || die "checksum for ${archive} not found in checksums.txt"

if command -v sha256sum >/dev/null 2>&1; then
	sum=$(sha256sum "$archive_path")
elif command -v shasum >/dev/null 2>&1; then
	sum=$(shasum -a 256 "$archive_path")
else
	die "sha256sum or shasum is required to verify the download"
fi
actual=${sum%% *}
[ "$actual" = "$expected" ] || die "checksum mismatch for ${archive}"

if ! tar -xzf "$archive_path" -C "$tmpdir" "$BIN"; then
	die "could not extract ${BIN} from ${archive}"
fi
[ -f "$tmpdir/$BIN" ] || die "${archive} does not contain ${BIN}"

if [ -z "${HOME:-}" ] && [ -z "${INSTALL_DIR:-}" ]; then
	die "HOME is not set; set INSTALL_DIR and retry"
fi

install_dir=${INSTALL_DIR:-$HOME/.local/bin}
mkdir -p "$install_dir"
tmp_bin="$install_dir/.${BIN}.$$"
cp "$tmpdir/$BIN" "$tmp_bin"
chmod 755 "$tmp_bin"
mv -f "$tmp_bin" "$install_dir/$BIN"
tmp_bin=""

installed="$install_dir/$BIN"
printf 'Installed colophon %s to %s\n' "$version" "$installed"

case ":${PATH:-}:" in
	*":$install_dir:"*) ;;
	*)
		printf '\n%s is not in your PATH. Add it with:\n' "$install_dir" >&2
		printf '  export PATH="%s:$PATH"\n' "$install_dir" >&2
		;;
esac
