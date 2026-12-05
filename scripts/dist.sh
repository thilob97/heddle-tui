#!/bin/sh
# Baut die Release-Artefakte nach dist/: darwin, linux und windows (je
# amd64/arm64) als heddle-tui_<tag>_<os>_<arch>.tar.gz bzw. .zip mit der
# Datei heddle-tui im Archivwurzelverzeichnis, dazu checksums.txt im Format
# von sha256sum.
#
# Die Archive sind reproduzierbar: feste mtime aus git, feste Reihenfolge,
# GNU tar mit --sort/--mtime, gzip -n und zip -X.
#
# Verlangt einen exakt getaggten und sauberen Stand. FORCE=1 lockert beides;
# DIST_VERSION=<tag> setzt die Version ausdrücklich (nur mit FORCE=1).
set -eu
LC_ALL=C
export LC_ALL

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

force=${FORCE:-0}
pkg=main
targets="darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64"

if [ -n "${DIST_VERSION:-}" ]; then
	if [ "$force" != "1" ]; then
		echo "make dist: DIST_VERSION setzt die Version nur mit FORCE=1." >&2
		exit 1
	fi
	version=$DIST_VERSION
else
	version=$(git describe --tags --exact-match 2>/dev/null || true)
	if [ -z "$version" ]; then
		if [ "$force" != "1" ]; then
			echo "make dist: kein exakt getaggter Stand (git describe --tags --exact-match)." >&2
			echo "make dist: FORCE=1 baut trotzdem, dann aus git describe --tags --always." >&2
			exit 1
		fi
		version=$(git describe --tags --always --dirty 2>/dev/null || echo unbekannt)
	fi
fi

case $version in
*/* | .* | "") echo "make dist: unbrauchbare Version: $version" >&2; exit 1 ;;
esac

if [ "$force" != "1" ] && [ -n "$(git status --porcelain 2>/dev/null || true)" ]; then
	echo "make dist: Arbeitsbaum ist nicht sauber; committe den Stand oder nutze FORCE=1." >&2
	exit 1
fi

date=$(git log -1 --format=%cs 2>/dev/null || echo unbekannt)
commit=$(git rev-parse --short HEAD 2>/dev/null || echo ohne-Git)
epoch=$(git log -1 --format=%ct 2>/dev/null || echo 0)
stamp=$(TZ=UTC git log -1 --format=%cd --date=format-local:%Y%m%d%H%M.%S 2>/dev/null || echo 197001010000.00)

ldflags="-X $pkg.buildVersion=$version -X $pkg.buildDate=$date -X $pkg.buildCommit=$commit"

if ! command -v zip >/dev/null 2>&1; then
	echo "make dist: zip wird für die Windows-Archive benötigt." >&2
	exit 1
fi

rm -rf dist
mkdir -p dist

for target in $targets; do
	os=${target%/*}
	arch=${target#*/}
	stage=$(mktemp -d "${TMPDIR:-/tmp}/heddle-tui-dist.XXXXXX")

	if [ "$os" = windows ]; then
		asset=heddle-tui_${version}_windows_${arch}.zip
		CGO_ENABLED=0 GOOS=$os GOARCH=$arch \
			go build -trimpath -buildvcs=false -ldflags "$ldflags" \
			-o "$stage/heddle-tui.exe" ./cmd/heddle-tui
		touch -t "$stamp" "$stage/heddle-tui.exe"
		(cd "$stage" && zip -X -9 -q "$root/dist/$asset" heddle-tui.exe)
		rm -rf "$stage"
		echo "dist/$asset"
		continue
	fi

	asset=heddle-tui_${version}_${os}_${arch}.tar.gz
	binary=$stage/heddle-tui

	CGO_ENABLED=0 GOOS=$os GOARCH=$arch \
		go build -trimpath -buildvcs=false -ldflags "$ldflags" -o "$binary" ./cmd/heddle-tui
	chmod 0755 "$binary"
	touch -t "$stamp" "$binary"

	if tar --version 2>/dev/null | grep -q 'GNU tar'; then
		tar --format=ustar --sort=name --mtime="@$epoch" \
			--owner=0 --group=0 --numeric-owner \
			-cf "$stage/archive.tar" -C "$stage" heddle-tui
	else
		COPYFILE_DISABLE=1 tar --format=ustar --uid 0 --gid 0 \
			-cf "$stage/archive.tar" -C "$stage" heddle-tui
	fi
	gzip -n -c "$stage/archive.tar" >"dist/$asset"
	rm -rf "$stage"
	echo "dist/$asset"
done

(
	cd dist
	for asset in heddle-tui_*.tar.gz heddle-tui_*.zip; do
		[ -f "$asset" ] || continue
		if command -v sha256sum >/dev/null 2>&1; then
			sha256sum "$asset"
		else
			shasum -a 256 "$asset"
		fi
	done >checksums.txt
)
echo "dist/checksums.txt"
