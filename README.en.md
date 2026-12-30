# IPWatch

**English** · [中文](README.md)

**A tiny tray app that answers three questions: what is my public IPv4 right now, how long have I been using it, and have I used it before?**

Anyone who reboots the fiber modem to get a new IP knows the uncertainty: is the new address genuinely clean, or one you already had a few days ago — possibly already remembered by some site?
IPWatch sits in the tray (menu bar on macOS), records every change the moment it happens, and when you land on an old address it tells you straight away: *last time from when to when, how long it lasted, how many times you have been here*.

- Windows: a single **6 MB** exe, double-click and go — no installer, no runtime
- macOS: a real `IPWatch.app`, plus a menu bar item
- Zero third-party dependencies, tracks **IPv4 only**
- UI in **English / 中文 / 日本語 / 한국어**, follows the system language or switch manually
- Theme: follow system / dark / light
- Live duration ticking every second — no need to open a browser
- **Proxy check**: type (auto / HTTP / SOCKS5) + IP + port + optional username/password, and see the handshake time, the exit IP and whether that exit matches your direct address. A differing exit is recorded in the recent list as type "Proxy".

---

## Screenshots (Windows)

**Landing on an old IP** — the red badge tells you when you last had it and for how long:

![Seen before · #2](assets/screenshot-used.png)

**A brand new IP** — green badge, safe to use:

![brand new IP](assets/screenshot.png)

**The first time you hit ✕** it asks whether to hide to tray or quit (your choice is remembered):

![close dialog](assets/screenshot-dialog.png)

**English UI with the light theme** (both language and theme live in the tray menu):

![English + light](assets/screenshot-en-light.png)

**Proxy settings**: type (auto / HTTP / SOCKS5), IP, port, username and password — "Detect & fill" probes the usual local ports and fills the address in for you:

![proxy settings](assets/screenshot-proxy.png)

---

## Download and install

Grab the archive for your platform from [Releases](https://github.com/84hero/IPWatch/releases):

| Platform | What's inside | How to run |
|---|---|---|
| Windows 10/11 x64 | `IPWatch-windows-amd64.zip` → `IPWatch.exe` | Unzip and double-click. SmartScreen may block it once (the binary is not code-signed): "More info → Run anyway" |
| macOS 11+ (Intel / Apple Silicon universal) | `IPWatch-macos-universal.zip` → `IPWatch.app` | Unzip, drag `IPWatch.app` into Applications, double-click |
| Linux x64 | `IPWatch-linux-amd64.zip` → `ipwatch` | CLI only: `./ipwatch --cli` |

**macOS blocking the first launch is expected** (no Apple Developer certificate, so the app cannot be notarized). Unblock it either way:

- Right-click `IPWatch.app` → Open → Open again;
- or run once:

```bash
xattr -dr com.apple.quarantine /Applications/IPWatch.app
```

**Start at login**: on Windows drop a shortcut to the exe into `shell:startup`; on macOS add `IPWatch` under System Settings → General → Login Items.

---

## Using the window

- Top row: the current IP and a badge — **brand new** (green, never seen before) or **seen before · #N** (red, with the previous session's start/end and duration underneath).
- Three cards: current session duration, first check time, location / ISP.
- **Recent sessions**: the last 7 sessions, each with **type** (direct / proxy), count, duration and start/end. An exit IP seen through a proxy shows up here too, marked "Proxy", so it never mixes with your direct records.
- Four buttons bottom right: **Check now**, **Copy IP**, **Open data folder**, **Proxy**; right next to them sits a two-line **proxy status** — the top line describes the proxy itself (`Proxy address protocol · on`), the bottom line is the exit IP with its location (`198.51.100.9 · 日本 东京都 千代田区 · NTT Communications`). Clicking it opens the proxy panel too.
- Top right `− 15 +` changes the polling interval (3–3600 s); it applies immediately and is remembered across restarts.
- Closing the window: the first time it asks "hide to tray / quit" and remembers the answer; afterwards ✕ just does that. "Ask again on close" in the tray menu resets it.
- Tray icon (menu bar on macOS): left-click brings the window back; right-click for show, copy IP, open data folder, **Language**, **Theme**, ask again on close, quit.
- Language: 中文 / English / 日本語 / 한국어, applied instantly and remembered. First launch **follows the system language**; unknown languages fall back to English.
- Theme: **follow system** / **dark** / **light**. "Follow system" tracks the Windows light/dark mode and the macOS appearance.

The window has a fixed size and cannot be maximized — deliberate: layout coordinates are hard-coded, so text never blurs or shifts.

---

## Where the data lives

A fixed directory, independent of where the binary sits or which version you run, so **upgrades never lose history**:

| OS | Directory |
|---|---|
| Windows | `%USERPROFILE%\.ipwatch\` |
| macOS / Linux | `~/.ipwatch/` |

Three files, one job each:

| File | Contents | Can I delete it? |
|---|---|---|
| `history.json` | every session per IP (`ip` / start / end / checks / kind); proxy exits live separately in `proxySessions` | **Don't** — that's your history |
| `config.json` | polling interval, close action, UI language, theme, proxy settings (type / IP / port / username / password / whether to show it in the window) | Deleting resets to defaults (15 s, ask again, follow system, no proxy) |
| `geo.json` | location cache (per IP + language) | Safe to delete, it just re-queries |

Writes go to a `.tmp` file first and are then renamed, so a power cut loses at most the very last check. To back up, copy `history.json`.

Upgrading from an old single-file install (`ipwatch.json`) migrates automatically on first run and keeps the old file as `ipwatch.json.v1.bak`.

To relocate the directory (e.g. onto a USB drive), point the `IPWATCH_HOME` environment variable at it.

---

## Command line

The Windows exe is a GUI program but ships a full CLI mode (same on macOS / Linux):

```
IPWatch                 open the window (double-clicking the app on macOS does this)
IPWatch --cli           print one report and exit
IPWatch --watch         console mode, prints a line whenever the IP changes
IPWatch --list          summary of every IP ever seen
IPWatch --interval 30   set the polling interval to 30 seconds
IPWatch --lang en       UI language: zh / en / ja / ko
IPWatch --theme dark    theme: auto / dark / light
IPWatch --proxy 127.0.0.1:7890   check this proxy and save it to config (use user:pass@127.0.0.1:7890 for auth)
IPWatch --proxy-scan             scan common local proxy ports (7890 / 1080 / 10808 …)
```

`--cli` / `--watch` can be redirected to a file or piped:

```powershell
.\IPWatch.exe --cli > ip.txt
```

Once a proxy is configured, `--cli` appends a comparison block showing the direct address and the proxy exit side by side.

---

## How the IP is determined

Each round queries five public endpoints at once (`ip.3322.net`, `ipinfo.io/ip`, `ipv4.icanhazip.com`, `members.3322.org/dyndns/getip`, `ddns.oray.com/checkip`). **At least two must agree** before an address is accepted, so one flaky endpoint can never fake an "IP change".

Location and ISP come from `ip-api.com` in the UI language (a Chinese UI gets Chinese city names), cached per IP and per language — the same IP in the same language is queried once.

## Proxy check

Rebooting the modem changes your **direct** address, but if your browser runs through a proxy, sites see the proxy's exit IP — often a completely different address. That makes "did my new IP actually change anything?" hard to answer. The proxy check puts the two numbers side by side:

1. Click **Proxy** at the bottom right of the window (or the **proxy status** next to the buttons, or "Proxy settings…" in the tray menu);
2. Fill in **type** (auto / HTTP / SOCKS5), **IP**, **port**, and the proxy's **username / password** if it needs one — or hit **Detect & fill**, which probes 7890 / 7891 / 7897 / 1080 / 10808 / 10809 / 8889 / 8080 and a few more, then fills the address in;
3. The panel shows the protocol (resolved on the spot when type is auto), TCP handshake time, whether it works, the **exit IP** with its location, and the `direct → exit` pair. **Save & check** keeps the panel open and refreshes the result in place;
4. The **Show on main window** checkbox on the type row: untick it and the bottom-right status disappears and the proxy is no longer probed (the settings stay); tick it again later to bring it back.

Only two outcomes matter:

- **Differs from direct** — the proxy is in effect, that exit IP is what the proxied requests expose, and it is recorded in the recent list as type "Proxy";
- **Same as direct** — the proxy isn't taking over (rule mode went direct, or it's a transparent proxy), so you still see your broadband IP; nothing is recorded in that case.

Deliberate choices:

- **Probe only, never re-route**: this check does not push the whole app through the proxy — the direct IP and the direct history keep working exactly as before;
- **Proxy probes use overseas echo services only**: Clash / v2rayN / sing-box ship with rule mode on, so anything inside mainland China goes direct. Ask a domestic service (`ip.3322.net`, `ddns.oray.com`, …) for "my IP" through such a proxy and it answers with your **direct** IP; those sources outnumbered the tunneled ones, so the vote turned "proxy in effect" into "same as direct". The proxy path therefore only uses `api.ipify.org`, `ipv4.icanhazip.com`, `ipinfo.io/ip`, `ifconfig.me/ip` and `checkip.amazonaws.com`, so the request really goes through the tunnel;
- **Proxy records kept apart**: the exit IP goes into `proxySessions` only, **never counted in "seen before"**, so your direct records are never polluted;
- The settings live in the `proxy` field of `config.json` (`host` defaults to `127.0.0.1`) and come back on the next launch; "Show on main window" is stored as `proxyHide` in the same file.
- **SOCKS5 (including username/password auth)** and **HTTP CONNECT (including Basic auth)** are both supported, handshake implemented in-tree, no third-party library;
- The exit IP's location is looked up at `ip-api.com` directly first and retried through the proxy when the direct lookup fails.

## Privacy

- The only outbound traffic is "what is my IP" against those endpoints: no telemetry, no reporting, no update checks.
- The location lookup sends your **current public IP** to `ip-api.com`; if you'd rather not, stay offline or raise the interval.
- All history stays in that single `history.json` on your own machine.
- The proxy check only runs when you open its panel (plus a refresh on startup for an already configured proxy): those "what is my IP" requests are sent through the proxy you typed, and the exit IP's location is looked up at `ip-api.com` too.
- The proxy **username / password are written to your local `config.json` only** — never into history, never reported, never sent anywhere else.

## Known limitations

- IPv4 only; IPv6 is neither recorded nor compared (rebooting the modem changes IPv4 — IPv6 prefixes say nothing about "have I been here before").
- No code signing: Windows shows a SmartScreen warning, macOS needs a manual unblock once.
- All five IP sources are free public services and occasionally misbehave; with no network at all the UI shows "check failed".
- The window has a fixed size — not resizable, not maximizable.
- "Follow system" theme is live on Windows; on macOS it needs a window reopen after the system switches appearance.
- The proxy settings panel is Windows-UI only for now; on macOS / Linux the same check is available through `--proxy`, `--proxy-scan` and `--cli`.
- Proxies are limited to reachable SOCKS5 and HTTP CONNECT; SOCKS5 auth means username/password only (no GSSAPI and friends).

---

## Build from source

Go 1.24+. No CGO needed on Windows; the macOS UI is AppKit via cgo (Xcode Command Line Tools).

```powershell
# Windows
.\build.ps1                    # produces IPWatch.exe
```

```bash
# macOS: build the binary, then wrap it into .app
CGO_ENABLED=1 GOOS=darwin go build -trimpath -ldflags "-s -w" -o ipwatch .
./packaging/macos/build-app.sh ./ipwatch 1.0.0 dist
```

Building macOS with `CGO_ENABLED=0` also compiles, but degrades to the CLI-only version.

## License

[MIT](LICENSE). Use cases, PRs and issues are all welcome.
