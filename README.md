# Menata App

[![CI](https://github.com/menata-id/menata-app/actions/workflows/ci.yml/badge.svg)](https://github.com/menata-id/menata-app/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Describe your application. Menata runs it.**

Menata App is a runtime for business applications. You describe your records, rules, workflows and screens, and it
serves a working web application. No code is written or generated for your application.

[Try it at menata.app](https://menata.app) · [Features](docs/guide/features.md) · [Run it yourself](docs/guide/getting-started.md)

## What you can build

Applications where people record things, follow rules and move work forward, such as:

- approvals of documents and requests
- projects and tasks
- contracts and payments
- helpdesk and service requests

## How it works

1. **Describe** it to the AI assistant, install a ready-made template, or write it yourself in YAML.
2. **Review** what will be built, then publish.
3. **Use** it right away, on desktop and phone.
4. **Change** it as your process changes.

The AI assistant covers less than YAML does: see [what it cannot design yet](docs/guide/features.md#building-and-changing-applications).

## What comes built in

- **Data:** relations, calculated values, automatic numbering, history
- **Rules and workflow:** status flows, approvals with signatures, automation, notifications
- **Access:** workspaces, roles, groups, record visibility
- **Screens:** lists, boards, calendars, your own pages, themes
- **Output:** printable documents, PDF, JSON API

See the [full feature list](docs/guide/features.md), including what is not available yet.

## Get started

**Without installing:** register at [menata.app](https://menata.app) to get your own workspace.

**On your own machine**, with Go 1.27 or later and PostgreSQL:

```sh
git clone https://github.com/menata-id/menata-app.git
cd menata-app
cp .env.example .env   # set the values marked CHANGE_ME
make migrate-up
make run
```

[getting-started.md](docs/guide/getting-started.md) explains each step.

## Documentation

- [features.md](docs/guide/features.md): what you can build, and what you cannot yet
- [writing-guide.md](docs/writing-guide.md): how to write an application in YAML. The Production Contracts
  [example](metadata/applications/production-contracts.yaml) shows a complete one.
- [All documentation](docs/README.md), including the concepts behind the runtime
- [Contributing](CONTRIBUTING.md): working on the runtime itself
- [Roadmap](ROADMAP.md)

## Tech stack

Go, PostgreSQL and server-rendered HTML with HTMX, in a single binary. No client-side framework: the browser runs
script only [where nothing else can do the job](docs/contributing/client-scripts.md).

## Security

See [SECURITY.md](SECURITY.md) to report a vulnerability.

## License

[MIT](LICENSE)
