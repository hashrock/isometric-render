#!/bin/sh
# One pass of self-checks: vet, tests (with the race detector on the
# async pipeline), a demo scene, renders and a headless editor screenshot.
set -e
cd "$(dirname "$0")/.."
go vet ./...
go test ./...
go test -race -run TestAsyncPipeline ./editor/
mkdir -p out/samples
go run ./cmd/isocli new -o out/demo.json
go run ./cmd/isocli render out/demo.json -o out/render.png
go run ./cmd/isocli sheet out/demo.json -o out/sheet.png -zoom 10
go run ./cmd/isocli ui out/demo.json -o out/ui.png
for n in room town city village; do
	go run ./cmd/isocli new -preset $n -o out/samples/$n.json
	go run ./cmd/isocli render out/samples/$n.json -o out/samples/$n.png -w 1000 -h 700
done
go run ./cmd/isocli parts -o out/parts.png
go run ./cmd/isocli render out/samples/town.json -o out/samples/town-rain.gif -w 480 -h 336 -zoom 18 -weather rain -env overcast -frames 12
SHOTS=1 go test ./editor/ ./gpu/ >/dev/null
echo "ok: out/render.png out/sheet.png out/ui.png out/samples/*.png out/samples/town-rain.gif out/parts.png out/test/*.png out/gpu/*.png"
