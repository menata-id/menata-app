# Contributing

How to work on the runtime itself. To write an application instead, see [the writing guide](docs/writing-guide.md).

## Set up

Follow [getting started](docs/guide/getting-started.md), then install the commit and push hooks:

```sh
make install-hooks
```

## Everyday commands

| Command | What it does |
|---|---|
| `make quick` | The check while you work: vet, then the tests your change is likely to break |
| `make test-fast` | Every test of every package; the push hook runs this |
| `make test` | The same with the race detector; CI runs this |
| `make generate` | Rebuild `*_templ.go` and `static/css/app.css` after editing a `.templ` file |
| `make build` | Generate and build the server |
| `make hook-times` | How long each hook step has been taking |
| `make clean-cache` | Free Go's build cache; the next build is slower |

**Tests that need a database are skipped without one, and a skip looks like a pass.** The `make` targets above read
`DATABASE_URL` from `.env`; a plain `go test` does not. The tests clean up after themselves.

## Before you change something

- **Can a YAML file express it?** This is a runtime: behaviour that belongs to one application goes in its metadata, not
  in Go. The [design principles](docs/concepts/001-design-principles.md) explain why.
- **A new capability** has to earn its place: see [capability lifecycle](docs/contributing/capability-lifecycle.md).
- **Write the failing test first**, then the code.
- **Update the documents** the change makes untrue, in the same change. A new metadata key must appear in the writing guide,
  and its examples must load; tests check both. Also reread what [limits](docs/reference/limits.md) and
  [capabilities](docs/contributing/capabilities.md) say is not possible.
- [ROADMAP.md](ROADMAP.md) is written for users: one plain line for a finished feature, nothing about how it was built.

Much of the architecture is held by tests in `internal/conformance`. When one fails, read its comment: it says what it
protects and why.

## Reporting a vulnerability

Privately, as [SECURITY.md](SECURITY.md) describes.
