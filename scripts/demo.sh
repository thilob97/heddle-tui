#!/usr/bin/env bash
# Baut heddle, heddle-tui und den Demo-Seed für Linux und rendert die
# Screenshots und Videos aus docs/tapes/ mit VHS im Container. Die Demo-Ablage
# liegt in einem eigenen Volume; echte Daten bleiben unberührt.
#
#   ./scripts/demo.sh              alles neu aufnehmen
#   ./scripts/demo.sh screenshots  nur docs/screenshots/
#   ./scripts/demo.sh videos       nur docs/videos/
#   ./scripts/demo.sh seed         nur die Demo-Ablage anlegen
#
# HEDDLE_SRC zeigt auf einen heddle-Checkout (Standard: .demo/heddle; fehlt
# er, wird thilob97/heddle flach geklont).
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
DEMO="$ROOT/.demo"
HEDDLE_SRC=${HEDDLE_SRC:-$DEMO/heddle}
IMAGE=${VHS_IMAGE:-heddle-tui-vhs:latest}
BASE_IMAGE=${VHS_BASE_IMAGE:-ghcr.io/charmbracelet/vhs:latest}
VOLUME=${HEDDLE_DEMO_VOLUME:-heddle-tui-demo-data}

need() {
  command -v "$1" >/dev/null 2>&1 || { echo "demo: $1 fehlt im PATH" >&2; exit 1; }
}
need docker
need go

arch=$(docker info --format '{{.Architecture}}')
case "$arch" in
  x86_64 | amd64) goarch=amd64 ;;
  aarch64 | arm64) goarch=arm64 ;;
  *) echo "demo: unbekannte Docker-Architektur $arch" >&2; exit 1 ;;
esac

if [ ! -d "$HEDDLE_SRC" ]; then
  echo "demo: klone thilob97/heddle nach $HEDDLE_SRC"
  mkdir -p "$(dirname "$HEDDLE_SRC")"
  git clone --depth=1 -q https://github.com/thilob97/heddle.git "$HEDDLE_SRC"
fi

mkdir -p "$DEMO/bin" "$ROOT/docs/screenshots" "$ROOT/docs/videos"
if ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
  docker image inspect "$BASE_IMAGE" >/dev/null 2>&1 || docker pull "$BASE_IMAGE"
  echo "demo: baue $IMAGE (VHS + git)"
  docker build -t "$IMAGE" -f "$ROOT/scripts/demo/Dockerfile" "$ROOT/scripts/demo" >/dev/null
fi
docker volume inspect "$VOLUME" >/dev/null 2>&1 || docker volume create "$VOLUME" >/dev/null
docker run --rm --user 0 -v "$VOLUME:/demo" --entrypoint sh "$IMAGE" \
  -c "chown $(id -u):$(id -g) /demo" >/dev/null

build() {
  echo "demo: baue heddle, heddle-tui und seed für linux/$goarch"
  # Der Demo-Bau trägt die Mindestfassung, damit die Versionsprüfung von
  # heddle-tui einen Quellbau aus main akzeptiert.
  (cd "$HEDDLE_SRC" && GOOS=linux GOARCH="$goarch" CGO_ENABLED=0 \
    go build -trimpath \
      -ldflags "-X github.com/thilob97/heddle/internal/cli.buildVersion=v0.8.0 -X github.com/thilob97/heddle/internal/cli.buildDate=2026-12-05 -X github.com/thilob97/heddle/internal/cli.buildCommit=demo" \
      -o "$DEMO/bin/heddle" ./cmd/heddle)
  (cd "$HEDDLE_SRC" && GOOS=linux GOARCH="$goarch" CGO_ENABLED=0 \
    go build -trimpath -o "$DEMO/bin/seed" ./scripts/demo/seed)
  (cd "$ROOT" && GOOS=linux GOARCH="$goarch" CGO_ENABLED=0 \
    go build -trimpath -o "$DEMO/bin/heddle-tui" ./cmd/heddle-tui)
}

run_linux() {
  docker run --rm --user "$(id -u):$(id -g)" \
    -e HOME=/tmp/vhs-home -e XDG_CACHE_HOME=/tmp/vhs-cache \
    -v "$ROOT:/work" -v "$VOLUME:/demo" -v "$DEMO/bin:/demo/bin" -w /work \
    --entrypoint bash "$IMAGE" "$@"
}

seed() {
  echo "demo: lege Ablage an (/demo/home)"
  run_linux /work/scripts/demo/seed.sh >/dev/null
}

render() {
  local tape=$1
  echo "demo: nehme $(basename "$tape") auf"
  docker run --rm --user "$(id -u):$(id -g)" \
    -e HOME=/tmp/vhs-home -e XDG_CACHE_HOME=/tmp/vhs-cache \
    -v "$ROOT:/work" -v "$VOLUME:/demo" -v "$DEMO/bin:/demo/bin" -w /work \
    "$IMAGE" "/work/docs/tapes/$(basename "$tape")" >/dev/null
}

check_size() {
  local file=$1 limit=$2
  [ -f "$file" ] || { echo "demo: $file fehlt" >&2; exit 1; }
  local bytes
  bytes=$(wc -c <"$file" | tr -d ' ')
  if [ "$bytes" -gt "$limit" ]; then
    echo "demo: $file ist $bytes Bytes, Grenze $limit" >&2
    exit 1
  fi
  printf '  %-42s %7s\n' "${file#"$ROOT/"}" "$(du -h "$file" | cut -f1)"
}

mode=${1:-all}
case "$mode" in
  all | screenshots | videos | seed) ;;
  *) echo "Aufruf: $0 [all|screenshots|videos|seed]" >&2; exit 2 ;;
esac
build
if [ "$mode" = seed ]; then
  seed
  exit 0
fi
if [ "$mode" = all ] || [ "$mode" = screenshots ]; then
  seed
  render tui.tape
  seed
  render tui-narrow.tape
fi
if [ "$mode" = all ] || [ "$mode" = videos ]; then
  seed
  render tui-tour.tape
fi

echo "demo: Grenzen prüfen"
shopt -s nullglob
for shot in "$ROOT"/docs/screenshots/tui-*.png; do
  check_size "$shot" $((4 * 1024 * 1024))
done
for gif in "$ROOT"/docs/videos/tui*.gif; do
  check_size "$gif" $((3 * 1024 * 1024))
done
for mp4 in "$ROOT"/docs/videos/tui*.mp4; do
  check_size "$mp4" $((8 * 1024 * 1024))
done
