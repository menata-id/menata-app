# Writing Guide: building your own application


This runtime turns a declarative YAML description into a working application: CRUD screens,
validation, relations, board/table views, and a small set of business rules, with no Go code
written per data model. This guide is grounded directly in the runtime's own source
(`internal/domain`, `internal/metadata`) and the real metadata files under `metadata/` — every
example below either is, or is a minimal variant of, something this codebase actually runs today.

For the architecture and reasoning behind these choices, see the numbered concept docs
(`001-design-principles.md` through `007-composable-runtime-architecture.md`). For what exists
today in one reference table, see `capabilities.md`. This guide is the practical "how."

The worked example below is a small **Bug Tracker** — a Component (e.g. a subsystem) that owns
Bugs. It isn't part of the shipped application; it's chosen to be small and easy to follow.

**Read [section 8](reference/rules.md) before you assume a business rule can be expressed in metadata alone.** The
single biggest mistake a first-time (or an AI-driven) metadata author makes with this runtime is
assuming that because CRUD is fully generic, *behavior* is too. It mostly isn't yet — section 8
draws the line precisely, with the source lines that prove it.

## Where each section is

| Sections | File | What is in it |
|---|---|---|
| 1 | this page | The smallest Machine |
| 2–5, 11 | [Records and fields](reference/data.md) | The manifest, field types, calculated values, relations, defaults |
| 6–7 | [Views and cards](reference/views.md) | Tables, boards, badges, card fields |
| 8–10 | [Actions, permissions and rules](reference/rules.md) | Who may do what, status moves, constraints, events |
| 12.1a | [Screens: layout, data and lists](reference/pages.md) | `page:`, layouts, binding, links, components, tables |
| 12.1a | [Screens: record pages, forms and buttons](reference/page-actions.md) | One record's page, printing, forms, buttons, filters |
| 12 | [The manifest and the complete grammar](reference/grammar.md) | Every key, by section (12.1–12.9) |
| — | [Script, built-in and not yet possible](reference/limits.md) | What you cannot express, said plainly |

## 1. A Machine is a YAML file

Every Machine is one file, referenced from a Workspace manifest's own `machines:` list --
`metadata/*.yaml` holds the reusable templates, and a Workspace's own copies live under
`metadata/workspaces/<slug>/`. The minimal shape:

```yaml
id: mch_component
name: Component
fields:
  - id: fld_name
    name: Name
    type: text
    required: true
```

That's enough for a working table view with create/edit/delete, a JSON API, and a detail page —
no other code changes.

**Identity rules, enforced at load time (`internal/metadata/validate.go`), not a convention you
can bend:**

| Kind | Pattern | Example |
|---|---|---|
| Machine id | `^mch_[a-z][a-z0-9_]*$` | `mch_component` |
| Field id | `^fld_[a-z][a-z0-9_]*$` | `fld_name` |
| Constraint id | `^cst_[a-z][a-z0-9_]*$` | `cst_component_archived_no_open_bugs` |
| Permission id | `^prm_[a-z][a-z0-9_]*$` | `prm_decide_own_step` |
| Transition id | `^trn_[a-z][a-z0-9_]*$` | `trn_step_approve` |
| Navigation item id | `^nav_[a-z][a-z0-9_]*$` | `nav_dashboard` |

A bad id, a duplicate id within its own kind, or any other structural problem below fails
**metadata loading at startup** with every problem listed at once (`ValidationError`) — the
process refuses to serve traffic on invalid metadata rather than failing on first use. There's no
separate "lint" command today; a syntax/validation error surfaces the first time you `make run` or
restart. Read the error text carefully — it names the exact field/id/value that's wrong.
