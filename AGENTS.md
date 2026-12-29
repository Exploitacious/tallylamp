# Working in Tallylamp

> How we work in this repo. What it is: [README.md](README.md). How it is built: [ARCHITECTURE.md](ARCHITECTURE.md). How it looks and speaks:
> [docs/DESIGN.md](docs/DESIGN.md).

## Before you change something

- Read ARCHITECTURE.md "Rules that hold everywhere". They are the reasons most changes get sent back.
- `internal/model` and `internal/api/types.go` are contracts. Changing a field means changing both sides and running `make types`, which writes the types of the web app and of the TV app; `make quick` fails when that was
  forgotten. A TV app that is already installed meets the new server: what it reads is written down in `android/core/src/test/resources/golden` by `go test ./internal/app -run Golden -update`. Look at that difference before you commit it.
- This is a public repo. No real provider names, addresses, credentials, catalog dumps, channel logos or posters. Tests and demos use `cmd/fakepanel`.

## Run it

`cd web && npm run mock` runs the web app alone against a pretend house ([web/README.md](web/README.md)). `make dev` starts the synthetic panel (`:9900`), the server (`:9292`) and the web dev server (`:5173`). `make check` is the gate: format, vet, Go tests, web type check, web tests, size budgets. `make quick` is the same without the Go tests, and `scripts/test-part.sh` runs those in parts, as CI does. `make e2e` plays real video in Chrome.

## Style

- Go: standard library first, small packages, errors wrapped with what was being done, contexts everywhere, no global state, no panics across packages. `log/slog` with no URLs, names or addresses above debug.
- Web: Svelte 5 runes, TypeScript strict, one component per file, tokens only (no raw colors or pixel fonts in components), no UI kit. Data comes through `web/src/lib/api`.
- Words on screen follow docs/DESIGN.md "Words". US English.
- Conventional Commits, subject 72 characters at most. Every change adds a CHANGELOG line.

## Testing

What must not break:

| ID | Must hold | Check |
|---|---|---|
| T1 | Never two upstream media connections at once, whatever the interleaving | `internal/line` model test; the panel refuses and counts |
| T2 | A place is never lost: pause, close, crash, switch, another screen | store and e2e tests |
| T3 | No engine URL, credential or address in any response or log | redaction tests over every route |
| T4 | Kid profiles reach only what they are allowed, on every route | generated route matrix |
| T5 | Cleaning never hides a real row without a way back | golden tests over the catalog patterns |
| T6 | Live and film segments decode without gaps, across cuts and seeks | ffprobe over generated media |

Not on the list: exact pixels, copy wording outside LINE.md, animation.

Write a test for an entry above, a defect you fixed, or a parser, guard, time rule or upstream error path. Do not test what types already prove.
