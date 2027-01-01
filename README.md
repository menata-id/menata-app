# menata-app

[![CI](https://github.com/menata-id/menata-app/actions/workflows/ci.yml/badge.svg)](https://github.com/menata-id/menata-app/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Describe an application in YAML, get a working web application.** Menata App is a runtime: it reads
metadata (data models, rules, workflows, screens) and serves the application, with no per-model code.

[Try the hosted instance at menata.app](https://menata.app) · [Features](docs/features.md) · [Run it yourself](docs/getting-started.md) · [Writing guide](docs/writing-guide.md)

![The overview screen of the Production Contracts example](docs/images/contracts-overview.png)

## Example: Production Contracts

A proof of concept, and our worked example of how to build a good application with Menata: contracts with
cast, crew and vendors, the instalments each one owes, payment plans and a printable time card. It ships in
the template library, so a workspace admin can install it. The screenshots use made-up data.

Everything below is declared, not coded. An excerpt from [metadata/contract_term.yaml](metadata/contract_term.yaml):

```yaml
id: mch_contract_term
name: Instalment
fields:
  - { id: fld_contract, name: Contract, type: relation, machine: mch_contract, required: true, on_parent_delete: restrict }
  - { id: fld_gross, name: Gross, type: money, currency: IDR, required: true, locked_when: { field: fld_term_status, equals: Paid } }
  - { id: fld_vat, name: VAT, type: money, currency: IDR, compute: { round: [{ multiply: [fld_gross, 0.11, fld_has_vat] }, 2] } }

# The instalments of one contract may not add up past its value.
ensure:
  - id: ens_terms_within_value
    sum_of: fld_gross
    per: fld_contract
    at_most: { parent: fld_contract.fld_value }
    reason: The instalments of a contract may not add up past its value.
```

Screens are declared the same way, in [the application file](metadata/applications/production-contracts.yaml):

```yaml
- component: Metric
  label: Active contract value
  binding: { dataset: ds_contract_figures, measure: msr_active_value, rows: total }
```

| One contract: status steps, actions, computed figures | A printable document, also declared |
|---|---|
| ![A contract's page](docs/images/contract-detail.png) | ![The time card of a contract](docs/images/time-card.png) |

The library also holds Document Approval and Project Management.

## Quick start

You need Go 1.27 or later and PostgreSQL.

```sh
git clone https://github.com/menata-id/menata-app.git
cd menata-app
cp .env.example .env   # set the values marked CHANGE_ME
make migrate-up
make run
```

[getting-started.md](docs/getting-started.md) explains each step.

## Documentation

- [features.md](docs/features.md) — what you can build, and what you cannot yet.
- [getting-started.md](docs/getting-started.md) — run it locally, define your first Machine.
- [writing-guide.md](docs/writing-guide.md) — how to author Machines, Fields, Relations, Constraints,
  Events, Actions and Permissions in metadata.
- [capabilities.md](docs/capabilities.md) — what the runtime can actually do right now: field types,
  composition primitives, Layouts, and every Machine currently defined.
- [ROADMAP.md](ROADMAP.md) — what's shipped, in progress, and planned next.

## Concepts (read in order)

1. [001-design-principles.md](docs/concepts/001-design-principles.md)
2. [002-architecture.md](docs/concepts/002-architecture.md)
3. [003-runtime-language.md](docs/concepts/003-runtime-language.md)
4. [004-runtime-metadata.md](docs/concepts/004-runtime-metadata.md)
5. [005-runtime-lifecycle.md](docs/concepts/005-runtime-lifecycle.md)
6. [006-runtime-model.md](docs/concepts/006-runtime-model.md)
7. [007-composable-runtime-architecture.md](docs/concepts/007-composable-runtime-architecture.md)

## Tech stack

Go 1.27 + PostgreSQL + `templ` (server-rendered HTML) + `chi` + `pgx` + `goose` — a single
binary, matching 007-composable-runtime-architecture.md §4.10's "modest-server, server-rendered"
constraint. No client-side framework.

**Client-side interactivity is minimized deliberately, in this order of preference:**

1. **HTML and CSS** first — what the browser already does (`<details>`, form validation, `:has()`).
2. **HTMX** (2.0.4) — partial page swaps over real HTTP requests, no client state to manage.
3. **Vanilla JS** only as a named exception, when neither of the above can express the
   interaction (e.g. dragging a card with a finger) — a small file under `static/js`, loaded only
   where used, no bundler, no framework, and the exception listed in `docs/client-scripts.md`.

HTMX loads from `pageShell` (`internal/rendering/machine.templ`) already.

## Naming

`menata-app` is short for **Menata Runtime App** — the deployed application produced by running
Menata Runtime, hosted at [menata.app](https://menata.app). Throughout the concept docs above,
"Menata Runtime" names the engine/system itself (parsing, compiling, executing Runtime Metadata);
"Menata App" names this repository — the product that ships that runtime as a running application.

## Project documents

- [capability-lifecycle.md](docs/concepts/capability-lifecycle.md) — how a new capability is admitted and what "done" means.
- [composable-runtime-architecture-map.md](docs/concepts/composable-runtime-architecture-map.md) — which document wins when two overlap.

`capabilities.md` is the source of record for what is built. A `CAP-xx` reference is a precedent from earlier research, not a rule here.

## Security

See [SECURITY.md](SECURITY.md) to report a vulnerability.

## License

[MIT](LICENSE)
