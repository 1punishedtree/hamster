#!/bin/sh
set -e

# Build the three release packages:
#   dist/Hamster-<version>-macos-arm64.dmg
#   dist/Hamster-<version>-macos-amd64.dmg
#   dist/Hamster-<version>-windows-amd64-setup.exe
#
# Usage: scripts/package.sh
#        VERSION=1.2.0 scripts/package.sh

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
"$ROOT/scripts/build-dmg.sh" arm64
"$ROOT/scripts/build-dmg.sh" amd64
"$ROOT/scripts/build-windows.sh"
