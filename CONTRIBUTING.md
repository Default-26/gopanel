# Contributing to GoPanel

Thanks for your interest! GoPanel is a small, focused tool, and contributions
that keep it that way are very welcome.

## Ground rules

- **Standard library only.** No third-party dependencies — that's a core
  design decision, not an oversight.
- **Go 1.20 compatibility.** The panel must keep building and running with
  Go 1.20.x so it works on Windows Server 2012. Please don't use newer
  language or stdlib features.
- **Keep it small.** Prefer a clear 20-line change over a new abstraction.

## Development

```bat
:: Build
build.bat

:: Or directly:
go build -o gopanel.exe .
go vet ./...
```

The panel UI lives in `web/` and is embedded into the binary with `go:embed`,
so rebuild after changing it. On non-Windows systems the panel builds and
runs too (metrics are stubbed), which is handy for UI work — just don't
expect real CPU/RAM numbers.

## Pull requests

1. Fork the repo and create a branch from `main`.
2. Make your change; run `gofmt -l .` and `go vet ./...` before pushing.
3. Describe **what** changed and **why** in the PR. Screenshots help a lot
   for UI changes.

## Issues

Bug reports and feature ideas are welcome in
[Issues](https://github.com/Default-26/gopanel/issues). For bugs, include your
Windows Server version, Go version, and the relevant lines from `panel.log`
(with passwords and tokens removed).

Please report security issues privately — see [SECURITY.md](SECURITY.md).
