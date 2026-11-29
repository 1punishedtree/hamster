.PHONY: test build app run open

test:
	go test ./...

# Build a bare binary (Dock icon comes from Options.Icon).
build:
	mkdir -p dist
	go build -tags production -o dist/Hamster .

# Build a distributable macOS .app with the Finder/Dock icon.
app:
	./scripts/build-app.sh

run:
	go run .

open: app
	open dist/Hamster.app
