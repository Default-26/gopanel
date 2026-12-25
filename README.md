<div align="center">

<img src="docs/banner.svg" alt="GoPanel — a tiny hosting panel for Go web apps" width="100%">

# GoPanel

**A tiny, self-hosted hosting panel for Go web apps on Windows Server.**

One executable. No database. No third-party dependencies. Just Go's standard library.

[![CI](https://github.com/Default-26/gopanel/actions/workflows/ci.yml/badge.svg)](https://github.com/Default-26/gopanel/actions/workflows/ci.yml)
[![Go 1.20](https://img.shields.io/badge/Go-1.20-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![Platform](https://img.shields.io/badge/platform-Windows%20Server-0078D6?logo=windows&logoColor=white)](#requirements)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Dependencies](https://img.shields.io/badge/dependencies-none-brightgreen)](#why-gopanel)

[English](README.md) · [فارسی](README.fa.md)

</div>

![GoPanel dashboard](docs/dashboard.png)

<p align="center"><em>The dashboard, with sample data.</em></p>

## Why GoPanel?

Running several small Go sites on one Windows server usually means juggling
services, ports, reverse-proxy rules and restart scripts by hand. GoPanel puts
all of that behind one small web panel and one executable:

- **Many domains, one IP** — HTTP requests are routed by `Host` header on
  port 80; HTTPS connections are passed through untouched by SNI on port 443,
  so each site keeps handling its own TLS.
- **A panel per site** — every site gets its own page (`/site-name`) with
  start/stop/restart, logs, domains, environment variables and settings.
- **Releases with rollback** — upload a `.zip` of a new version; GoPanel
  unpacks it, builds it if the executable is missing, and keeps old versions
  around so rolling back is one click. Site data lives outside the release
  folder and survives every deploy.
- **Backups** — one-click backups of a site's data folder, optional automatic
  daily backups (03:00, last 7 kept), and restore from the panel.
- **It watches your sites** — crashed apps are restarted automatically with
  backoff, and a health check restarts sites that stop answering.
- **Per-site limits and controls** — RAM limit per site (`GOMEMLIMIT`),
  IP block list, and a maintenance-mode switch.
- **24-hour charts** — CPU, RAM and requests-per-minute history, plus live
  connection counts and an activity log.

## Requirements

| | |
|---|---|
| OS | Windows Server 2012 or newer (developed and tested on Server 2012) |
| Go | **1.20.x** to build — the last Go release that runs on Windows Server 2012. Newer Go versions work on newer Windows releases. |
| Ports | 80 and 443 free for your sites; the panel itself listens on `127.0.0.1:8787` |
| Dependencies | None. Standard library only, no database. |

## Quick start

```bat
:: 1. Install Go 1.20.x, then build:
build.bat

:: 2. Run the panel (keep it running, e.g. as a scheduled task at logon):
gopanel.exe

:: 3. Open the panel on the server itself:
::    http://127.0.0.1:8787
```

On first run GoPanel creates `panel.json` next to the executable with a
generated admin password — that's the password the panel asks for. You can
change it later from the dashboard.

Then click **Add site**, give it a name and its domains, and upload a `.zip`
containing your app (source code or a ready `.exe`). Point the domains' DNS
at the server and you're live.

> `open-panel.bat` opens the panel in a clean Chrome app window.

## How it works

<div align="center">
<img src="docs/architecture.svg" alt="GoPanel architecture: visitors hit ports 80/443, GoPanel routes by Host/SNI to each site's private localhost port" width="100%">
</div>

Each site runs as its own process on a private localhost port (assigned
automatically from 9081 up for HTTP and 9441 up for HTTPS). GoPanel owns the
public ports and forwards traffic to the right site:

- **Port 80** — reverse-proxied by `Host` header (wildcards like
  `*.example.com` are supported).
- **Port 443** — the TLS `ClientHello` is peeked for its SNI name and the raw
  connection is passed through, so your app terminates TLS itself with its
  own certificate.

### What your app receives

GoPanel starts each site with these environment variables:

| Variable | Meaning |
|---|---|
| `PORT` | The site's private HTTP port on `127.0.0.1` — listen on this |
| `HOST` | `127.0.0.1` |
| `DATA_DIR` | Persistent data folder for this site (survives deploys) |
| `GOMEMLIMIT` | Set when you configure a per-site RAM limit |
| `ZV_PORT`, `ZV_HTTP_PORT`, `ZV_BIND`, `ZV_DOMAIN` | For apps that handle their own TLS (e.g. [ZEROvoice](https://zerovoice.ir)): the HTTPS port, HTTP port, bind address and the site's domains |

Your own environment variables, set per site in the panel, are applied last
and win over the defaults.

### Project layout

```
.
├── main.go              # process supervision, routing, deploys, entry point
├── api.go               # panel HTTP API, site preparation, backups
├── extra.go             # health checks, daily backups, activity log
├── history.go           # 24-hour CPU / RAM / request history
├── metrics_windows.go   # CPU & RAM metrics on Windows
├── metrics_other.go     # stubs so it also builds elsewhere
├── web/                 # the panel UI (embedded into the binary)
│   ├── index.html
│   ├── app.js
│   └── style.css
├── docs/                # screenshots and diagrams
├── build.bat            # builds gopanel.exe
└── open-panel.bat       # opens the panel in a Chrome app window
```

Runtime state (`panel.json`, `sites/`, logs, history) is created next to the
executable and is git-ignored.

## Security notes

Please read these before putting GoPanel on a server:

- **Keep the panel on localhost.** It has no HTTPS of its own, and anyone who
  can upload a site effectively controls the server. The default bind is
  `127.0.0.1:8787` — don't change it to a public address. Use RDP or an SSH
  tunnel to reach it.
- **Treat `panel.json` as a secret.** It contains the admin password and your
  sites' environment variables.
- On HTTPS sites your app sees `127.0.0.1` as the remote address, because
  connections are passed through locally. Keep that in mind for IP-based
  logic; the block list is enforced by GoPanel itself.
- Windows Server 2012 and Go 1.20 no longer receive security updates. GoPanel
  exists for servers that are stuck there; if you can upgrade the OS, do.

Found a security issue? See [SECURITY.md](SECURITY.md).

## Roadmap

- [ ] Run as a proper Windows service
- [ ] Let's Encrypt helper for sites that don't manage their own TLS
- [ ] Per-site request charts (today: server-wide)
- [ ] English/Persian UI toggle

Ideas and pull requests are welcome — see [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[MIT](LICENSE) © Emran Livdani

---

<div align="center">

Built by **[Emran Livdani](https://github.com/Default-26)** ·
[LinkedIn](https://www.linkedin.com/in/emran-livdani/) ·
[ZEROvoice](https://zerovoice.ir) · [بازی‌زن](https://bazizen.ir)

</div>
