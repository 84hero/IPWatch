# IPWatch

**A tiny tray app that answers three questions: what is my public IPv4, how long have I been using it, and have I used it before?**

If you reboot your fiber modem (ONT) to get a new IP, you want to know whether the new address is genuinely new or one you already had days ago. IPWatch keeps a local history of every public IPv4 you have been assigned and tells you at a glance: *first seen, current duration, brand new / seen again, how many times, how long last time*.

- Windows: a single **6 MB** exe, no installer, no runtime, no third-party dependencies
- macOS: a real `IPWatch.app` (native AppKit window + menu bar item)
- Tracks **IPv4 only**, polling interval is configurable (3–3600 s, remembered)
- UI in **English / 中文 / 日本語 / 한국어**, following the system language by default
- Theme: follow system / dark / light
- Optional tray mode, close-button confirmation, live timer

![main window](assets/screenshot.png)

English UI with the light theme:

![English + light](assets/screenshot-en-light.png)

## Install

Grab the archive for your platform from [Releases](https://github.com/84hero/IPWatch/releases):

| Platform | Archive | How |
|---|---|---|
| Windows 10/11 x64 | `IPWatch-windows-amd64.zip` | Unzip, run `IPWatch.exe` (SmartScreen warning is expected — unsigned) |
| macOS 11+ universal | `IPWatch-macos-universal.zip` | Unzip, drag `IPWatch.app` to Applications. First launch is blocked by Gatekeeper (not notarized): right-click → Open, or `xattr -dr com.apple.quarantine /Applications/IPWatch.app` |
| Linux x64 | `IPWatch-linux-amd64.zip` | CLI only: `./ipwatch --cli` |

## Data

A fixed directory, independent of where the binary lives, so upgrades never lose history:

- Windows: `%USERPROFILE%\.ipwatch\`
- macOS / Linux: `~/.ipwatch/`

| File | Contents |
|---|---|
| `history.json` | every session (`ip`, start, end, checks) — this is the one to back up |
| `config.json` | polling interval, remembered close action, language, theme |
| `geo.json` | geolocation cache (per IP and language), safe to delete |

## Language and theme

Right-click the tray icon (macOS: the menu bar icon) → **Language** / **Theme**. Both apply instantly and are remembered in `config.json`.
The first launch follows the system language (English if unrecognised); "follow system" theme follows the Windows / macOS appearance.

Override the directory with the `IPWATCH_HOME` environment variable. Old single-file `ipwatch.json` installs are migrated automatically on first run (the old file is kept as `ipwatch.json.v1.bak`).

## CLI

```
IPWatch                  open the window (macOS: double-click the app)
IPWatch --cli            print one report and exit
IPWatch --watch          console mode, prints whenever the IP changes
IPWatch --list           summary of every IP ever seen
IPWatch --interval N     set the polling interval (seconds) and exit
IPWatch --lang en        UI language: zh / en / ja / ko
IPWatch --theme dark     theme: auto / dark / light
```

## How the IP is determined

Five independent public-IP endpoints are queried each round
(`ip.3322.net`, `ipinfo.io/ip`, `ipv4.icanhazip.com`, `members.3322.org/dyndns/getip`, `ddns.oray.com/checkip`);
**at least two must agree** before an address is accepted, so a single flaky endpoint cannot fake an IP change.
Geolocation/ISP comes from `ip-api.com` in the UI language and is cached locally per IP and language.

## Build

Go 1.24+. Windows needs no CGO; the macOS UI is AppKit via cgo (Xcode Command Line Tools).

```powershell
.\build.ps1          # Windows → IPWatch.exe
```

```bash
# macOS → IPWatch.app
CGO_ENABLED=1 GOOS=darwin go build -trimpath -ldflags "-s -w" -o ipwatch .
./packaging/macos/build-app.sh ./ipwatch 1.0.0 dist
```

Release builds (Windows exe, macOS universal `.app`, Linux) are produced by GitHub Actions when a Release is published.

## License

[MIT](LICENSE)
