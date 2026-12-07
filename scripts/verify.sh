#!/bin/sh
# One pass of self-checks: vet, tests (with the race detector on the
# async pipeline), a demo scene, renders and a headless editor screenshot.
set -e
cd "$(dirname "$0")/.."
go vet ./...
go test ./...
go test -race -run TestAsyncPipeline ./editor/
mkdir -p out
go run ./cmd/isocli new -o out/demo.json
go run ./cmd/isocli render out/demo.json -o out/render.png
go run ./cmd/isocli sheet out/demo.json -o out/sheet.png -zoom 10
go run ./cmd/isocli ui out/demo.json -o out/ui.png
SHOTS=1 go test ./editor/ >/dev/null
echo "ok: out/render.png out/sheet.png out/ui.png out/test/*.png"
