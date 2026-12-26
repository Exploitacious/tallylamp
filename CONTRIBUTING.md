# Contributing

Bug reports and ideas are welcome as issues. For a change to the code, open an issue first if it is more than a small fix.

**This is a public repository about a private thing. Never put a real provider's name, address or login, your own
network addresses, a dump of a real catalog, or real channel logos or posters into code, tests, issues, logs or
screenshots.** Tests, demos and pictures use the invented provider in `cmd/fakepanel`.

## Working on it

How the code is laid out, how to run it, the style and what must not break are in [AGENTS.md](AGENTS.md). Read the
"Rules that hold everywhere" in [ARCHITECTURE.md](ARCHITECTURE.md) before changing how something plays.

```sh
make dev           # demo provider, server, and the web app with live reload
make check         # format, vet, tests, types, size budgets
make quick         # the same without the Go tests, which take minutes
make e2e           # real video in Google Chrome
make screenshots   # the pictures in the README
make notices       # THIRD_PARTY_NOTICES.md, after changing dependencies
make ear IMAGE_TAG=tallylamp:ear  # the recognizers of a built image, on speech made offline
```

You need Go (the version in `go.mod`), Node 24, ffmpeg, and for the browser tests Google Chrome.

A pull request passes `make check`, adds a line to [CHANGELOG.md](CHANGELOG.md), and uses
[Conventional Commits](https://www.conventionalcommits.org).
