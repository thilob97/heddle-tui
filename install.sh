#!/bin/sh
# Installer für heddle-tui unter macOS und Linux.
#
# Lädt das passende Release-Archiv von GitHub, prüft die SHA-256-Summe und
# legt die ausführbare Datei atomar nach ~/.local/bin/heddle-tui. Ein erneuter
# Lauf ist das Update. Die Daten von heddle bleiben unberührt.
#
#   sh install.sh [--version vX.Y.Z] [--dir DIR] [--from-dir DIR] [--uninstall]
set -eu

repo=thilob97/heddle-tui
releases=https://github.com/$repo/releases
version=""
dir="$HOME/.local/bin"
from_dir=""
uninstall=0

usage() {
	cat <<'EOF'
Installiert heddle-tui unter macOS und Linux.

Aufruf:
  sh install.sh [Optionen]

Optionen:
  --version vX.Y.Z  Release-Tag (Standard: neuestes Release)
  --dir DIR         Zielordner der Datei heddle-tui (Standard: ~/.local/bin)
  --from-dir DIR    Offline installieren: Archiv und checksums.txt aus DIR
  --uninstall       ~/.local/bin/heddle-tui löschen; heddle-Daten bleiben
  -h, --help        Diese Hilfe

Beispiele:
  sh install.sh
  sh install.sh --version v0.1.0
  sh install.sh --from-dir dist
  sh install.sh --uninstall
EOF
}

fail() {
	printf 'Fehler: %s\n' "$*" >&2
	exit 1
}

note() {
	printf '%s\n' "$*"
}

latest_tag() {
	url=$(curl -fsSL -o /dev/null -w '%{url_effective}' \
		"$releases/latest") || return 1
	case $url in
	*/releases/tag/*) printf '%s\n' "${url##*/}" ;;
	*) return 1 ;;
	esac
}

while [ $# -gt 0 ]; do
	case $1 in
	--version)
		[ $# -ge 2 ] || fail "--version erwartet einen Tag wie v0.1.0"
		version=$2
		shift 2
		;;
	--version=*) version=${1#*=}; shift ;;
	--dir)
		[ $# -ge 2 ] || fail "--dir erwartet einen Ordner"
		dir=$2
		shift 2
		;;
	--dir=*) dir=${1#*=}; shift ;;
	--from-dir)
		[ $# -ge 2 ] || fail "--from-dir erwartet einen Ordner"
		from_dir=$2
		shift 2
		;;
	--from-dir=*) from_dir=${1#*=}; shift ;;
	--uninstall) uninstall=1; shift ;;
	-h | --help) usage; exit 0 ;;
	*) fail "unbekannte Option: $1 (siehe --help)" ;;
	esac
done

if [ "$dir" != "${dir#\~/}" ]; then
	dir=$HOME/${dir#\~/}
fi

if [ "$uninstall" = 1 ]; then
	rm -f "$dir/heddle-tui"
	note "heddle-tui entfernt: $dir/heddle-tui"
	note "Die heddle-Daten bleiben erhalten."
	exit 0
fi

os=$(uname -s 2>/dev/null || true)
case $os in
Darwin) os=darwin ;;
Linux) os=linux ;;
*) fail "nicht unterstütztes System: ${os:-unbekannt} (nur macOS und Linux)" ;;
esac

arch=$(uname -m 2>/dev/null || true)
case $arch in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) fail "nicht unterstützte Architektur: ${arch:-unbekannt} (nur amd64 und arm64)" ;;
esac

tmp=$(mktemp -d "${TMPDIR:-/tmp}/heddle-tui-install.XXXXXX") ||
	fail "temporärer Ordner ließ sich nicht anlegen"
staged=""
cleanup() {
	rm -rf "$tmp"
	if [ -n "$staged" ]; then
		rm -f "$staged"
	fi
}
trap cleanup EXIT HUP INT TERM

if [ -z "$version" ]; then
	if [ -n "$from_dir" ]; then
		set -- "$from_dir"/heddle-tui_*_"${os}_${arch}".tar.gz
		[ -f "$1" ] || fail "kein Archiv für $os/$arch in $from_dir"
		[ $# -eq 1 ] || fail "mehrere Archive in $from_dir; bitte --version angeben"
		asset=${1##*/}
		version=$(printf '%s\n' "$asset" |
			sed -e 's/^heddle-tui_//' -e "s/_${os}_${arch}\\.tar\\.gz\$//")
		[ -n "$version" ] || fail "Version ließ sich nicht aus $asset lesen"
	else
		version=$(latest_tag) ||
			fail "neuestes Release ließ sich nicht ermitteln"
		[ -n "$version" ] || fail "neuestes Release ließ sich nicht ermitteln"
	fi
fi

case $version in
"" | */* | .*)
	fail "--version erwartet einen Tag wie v0.1.0"
	;;
esac

asset=heddle-tui_${version}_${os}_${arch}.tar.gz
download=$tmp/download
mkdir "$download"

if [ -n "$from_dir" ]; then
	[ -f "$from_dir/$asset" ] || fail "Archiv fehlt: $from_dir/$asset"
	[ -f "$from_dir/checksums.txt" ] || fail "Prüfsummen fehlen: $from_dir/checksums.txt"
	cp "$from_dir/$asset" "$from_dir/checksums.txt" "$download/"
else
	curl -fsSL --retry 3 -o "$download/$asset" \
		"$releases/download/$version/$asset" ||
		fail "Archiv $asset ließ sich nicht laden (Release $version?)"
	curl -fsSL --retry 3 -o "$download/checksums.txt" \
		"$releases/download/$version/checksums.txt" ||
		fail "checksums.txt ließ sich nicht laden (Release $version?)"
fi

expected=$(awk -v want="$asset" '$2 == want { print $1; exit }' "$download/checksums.txt")
[ -n "$expected" ] || fail "checksums.txt enthält keinen Eintrag für $asset"
if command -v sha256sum >/dev/null 2>&1; then
	actual=$(sha256sum "$download/$asset" | awk '{ print $1 }')
elif command -v shasum >/dev/null 2>&1; then
	actual=$(shasum -a 256 "$download/$asset" | awk '{ print $1 }')
else
	fail "sha256sum oder shasum wird zum Prüfen der Summe benötigt"
fi
[ "$actual" = "$expected" ] || fail "SHA-256 stimmt nicht: $asset"

extract=$tmp/extract
mkdir "$extract"
tar -xzf "$download/$asset" -C "$extract" ||
	fail "Archiv $asset ließ sich nicht entpacken"
names=$(tar -tzf "$download/$asset") || fail "Archiv $asset ließ sich nicht lesen"
only=1
for name in $names; do
	case $name in
	heddle-tui | ./heddle-tui) ;;
	*) only=0 ;;
	esac
done
[ "$only" = 1 ] || fail "Archiv $asset enthält mehr als die Datei heddle-tui"
[ -f "$extract/heddle-tui" ] || fail "Archiv $asset enthält keine reguläre Datei heddle-tui"

if [ "$os" = darwin ] && command -v xattr >/dev/null 2>&1; then
	xattr -d com.apple.quarantine "$extract/heddle-tui" 2>/dev/null || true
fi

mkdir -p "$dir" || fail "Zielordner ließ sich nicht anlegen: $dir"
dir=$(CDPATH='' cd -- "$dir" && pwd)
target=$dir/heddle-tui
staged=$dir/.heddle-tui.$$.tmp
cp "$extract/heddle-tui" "$staged" || fail "heddle-tui ließ sich nicht nach $dir kopieren"
chmod 0755 "$staged"
mv -f "$staged" "$target" || fail "heddle-tui ließ sich nicht atomar nach $target verschieben"
staged=""

installed=$("$target" --version) || fail "$target --version schlug fehl"
note "Installiert: $target"
note "$installed"
case $installed in
*"$version"*) ;;
*) note "Hinweis: Die gemeldete Version enthält nicht »$version«; bitte »$target --version« prüfen." ;;
esac

case ":$PATH:" in
*":$dir:"*) ;;
*)
	note ""
	note "Hinweis: $dir liegt nicht im PATH. Ergänze in ~/.zshrc bzw. ~/.bashrc:"
	note "  export PATH=\"$dir:\$PATH\""
	note "und öffne ein neues Terminal."
	;;
esac

if ! command -v heddle >/dev/null 2>&1; then
	note ""
	note "heddle fehlt noch. Installieren:"
	note "  curl -fsSL https://raw.githubusercontent.com/thilob97/heddle/main/install.sh | sh"
fi
