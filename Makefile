.PHONY: test build app run open package package-macos-arm64 package-macos-amd64 package-windows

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

# macOS arm64 dmg, macOS Intel dmg, and a Windows setup.exe.
package:
	./scripts/package.sh

package-macos-arm64:
	./scripts/build-dmg.sh arm64

package-macos-amd64:
	./scripts/build-dmg.sh amd64

package-windows:
	./scripts/build-windows.sh
