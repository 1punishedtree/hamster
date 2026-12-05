<div align="center">

<p align="center">
  <img src="assets/hamster-icon.png" width="128" alt="Hamster">
</p>

# Hamster

### A desktop client for Synology DSM

A desktop app built with Go + Wails v3, managing Synology DSM with plain HTML, CSS, and JavaScript.

[![Wails](https://img.shields.io/badge/Wails-v3-111111)](https://wails.io/)<br>
[![macOS](https://img.shields.io/badge/macOS-supported-000000?logo=apple&logoColor=white)](https://www.apple.com/macos/)
[![License](https://img.shields.io/badge/license-MIT-111111)](LICENSE)

English · [简体中文](README.zh-CN.md)

<img src="assets/screenshot-overview.png" width="880" alt="Hamster overview">

</div>

## Who is Hamster for?

If you want to manage your Synology NAS from a desktop window instead of spinning up a separate frontend dev server, Hamster gives you a lightweight DSM client:

- **One desktop window**: Wails v3 wraps a native web frontend into a macOS desktop app.
- **Local-only credentials**: the login session id stays on this machine (macOS login keychain, or a private file on Windows); you can optionally keep your DSM username and password there too.
- **One set of admin tools**: overview, files, users, groups, shared permissions, and Docker all live in the sidebar.
- **Local-first**: connection settings are saved on your machine, and the release build embeds the frontend assets straight into the Go binary.

## Features

- DSM login, session restore, and logout
- System overview: NAS model, uptime, firmware, hostname, temperature, CPU, memory, and storage
- File browsing: shared folders, directory navigation, upload, download, rename, move, delete, and common image previews
- A "Photos" shortcut in the sidebar straight to `/home/Photos`
- User management: list, create, and delete users
- Group management: view members and save membership changes
- Shared permissions: RW / RO / NA permission management for users or groups
- Docker: container and image listing, start, stop, and remove
- Self-signed certificate trust toggle
- Remember the connection address
- Optionally remember login credentials (macOS keychain, or a private file on Windows)

## Getting Started

### Build

Requires Go 1.27 or newer, and a working WebKit environment on macOS.

```bash
git clone https://github.com/15b883/hamster.git
cd hamster

go test ./...
go build -tags production -o dist/Hamster .
```

### Run

```bash
./dist/Hamster
```

On first launch, enter your DSM Host, Port, username, and password. The default port is `5001`, with HTTPS enabled by default.

You can also use the Makefile:

```bash
make test
make build
make run
```

### Packages

`make package` builds three unsigned installers into `dist/`:

- `Hamster-<version>-macos-arm64.dmg` for Apple silicon
- `Hamster-<version>-macos-amd64.dmg` for Intel Macs
- `Hamster-<version>-windows-amd64-setup.exe` (needs `makensis`; on macOS, `brew install makensis`)

These builds are not signed with an Apple Developer ID and are not notarized. A downloaded Mac app can still be installed: drag it to Applications, then right-click it and choose Open. If macOS says the app is damaged, clear the quarantine flag and open it again:

```bash
xattr -dr com.apple.quarantine /Applications/Hamster.app
```

Windows SmartScreen shows a similar warning for the unsigned setup program. Choose "More info", then "Run anyway". Windows 10 and 11 also need the WebView2 runtime, which is already present on current Windows 11.

## Project Structure

```text
hamster/
├── main.go                         # Wails app entry point
├── internal/
│   ├── dsm/                        # DSM WebAPI, models, and file transfer
│   ├── services/                   # Wails-bound services and feature plugins
│   ├── store/                      # Connection settings and keychain session storage
│   └── gui/
│       └── assets/
│           ├── index.html          # Frontend entry point and sidebar
│           ├── app.css             # Global styles
│           ├── app.js              # Page routing and shared utilities
│           └── plugins/             # JS / CSS split by feature
├── assets/
│   └── hamster-icon.png            # Project icon
├── LICENSE
└── Makefile
```

The frontend does not use React, Vue, or Angular. `index.html` defines the page structure directly, and `app.js` dynamically loads modules under `plugins/<name>/` based on navigation. The release build embeds `internal/gui/assets` into the app via Go's `//go:embed`, so no separate frontend server is needed.

## DSM API

Hamster talks to the DSM WebAPI through Synology's single entry point:

```text
{scheme}://{host}:{port}/webapi/entry.cgi
```

Login uses `SYNO.API.Auth`. The username and password are only ever sent via a POST form; subsequent requests use `_sid`. Files, users, groups, shared permissions, Docker, storage, and system info are all handled through `internal/dsm`.

## Data Storage and Privacy

- Checking "Remember username and password" at login stores credentials only on this machine: the macOS login keychain, or `secrets.json` (mode 0600) under the user config directory on Windows. Unchecking it clears them on the next successful login, or you can clear them immediately from "Account".
- The login session id is stored separately under service `Hamster`, account `DSMSession`. Logging out clears the session id but keeps any credentials you chose to remember.
- Your username and password are still sent to DSM to complete login verification. "DSM" here is your own Synology NAS — the Host/Port you configured — not any third-party server; Hamster never sends your credentials anywhere else. Traffic over plain HTTP is not encrypted — enable HTTPS, and especially avoid logging in over untrusted networks.
- Connection settings are written to `~/Library/Application Support/Hamster/connection.json`, only when "Remember connection address" is enabled.
- Enabling "Trust self-signed certificates" means that connection will accept HTTPS certificates the system cannot verify — use it only for NAS devices you trust.

## License

Hamster is released under the MIT License — see [LICENSE](LICENSE).

Project icon: `assets/hamster-icon.png`.
