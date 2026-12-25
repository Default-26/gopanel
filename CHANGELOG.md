# Changelog

All notable changes to GoPanel are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and versions follow [Semantic Versioning](https://semver.org/).

## [1.0.0] - 2026-12-25

First public open-source release.

### Added

- Multi-domain hosting on one IP: HTTP routing by `Host` header on port 80,
  HTTPS SNI passthrough on port 443 (wildcard domains supported).
- Per-site panel pages: start/stop/restart, logs, domains, environment
  variables, notes.
- Zip deploys with automatic build when no executable is included, version
  history and one-click rollback; site data kept outside releases.
- One-click data backups, optional daily automatic backups (03:00, last 7
  kept) and restore.
- Automatic restart with backoff for crashed sites, plus a health check that
  restarts sites that stop answering.
- Per-site RAM limit (`GOMEMLIMIT`), IP block list and maintenance mode.
- 24-hour CPU, RAM and requests-per-minute charts, live connection count and
  an activity log.
- English and Persian documentation.
