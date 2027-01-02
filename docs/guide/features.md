# Features

What you can build with Menata App today, and what you cannot yet.

You describe an application in YAML files, and the runtime turns them into a working web application. In those files a
**Machine** is one kind of record with its rules, such as a task, a contract or a document.

For how to write each feature, follow the link under its heading. For technical detail, see
[capabilities.md](../contributing/capabilities.md).

## Data

[How to write it](../reference/data.md#3-field-types)

| Feature | What you get |
|---|---|
| Field types | Short and long text, number, money, date, status, yes/no, person, group, file, link to another record |
| Relations | Parent and child records, and many-to-many through a linking Machine |
| Calculated values | Figures and dates worked out from other fields, including totals of child records |
| Automatic numbers | Document numbers from a pattern you choose, never reused |
| History | An activity log of what changed on a record |

## Rules and workflow

[How to write it](../reference/rules.md#81-transitions-which-moves-of-a-status-field-exist-and-who-performs-them)

| Feature | What you get |
|---|---|
| Status flow | Which status may move to which, and who may move it |
| Validation | Required fields, conditions between records, and limits on a total |
| Protected records | Lock fields or block deletion once a record reaches a certain state |
| Automation | On create, on change or when overdue: notify people, write the log, update the parent's status, start a new record with a checklist from a template |
| Approvals | Multi-step document approval, in sequence or in parallel, with signatures placed on the PDF |
| Schedules | Create a set of records, such as instalments, when a status changes |

## Users and access

[How to write it](../reference/rules.md#8-actions-and-permissions--read-this-before-you-assume-something-works)

| Feature | What you get |
|---|---|
| Workspaces | Separate spaces, each with its own applications and data |
| Accounts | Registration, invitations, email verification, password reset |
| Roles and groups | Decide who may open an application, and who may create, edit, delete or approve |
| Field protection | Limit which roles may change a field |
| Record visibility | Show a record only to its team, its owner or a role; its files, history and notifications follow it |
| Record teams | A record, such as a project, can have its own team; its manager invites people by email |

## Screens

[How to write it](../reference/pages.md#121a-page--declaring-a-screens-body)

| Feature | What you get |
|---|---|
| Lists | Tables with search, filters, grouping, totals and row actions |
| Boards and calendars | Drag cards between columns; view records by week or month |
| Pages | Compose your own screens from forms, figures, steppers, tabs, trees and more |
| Record page | One record with its status, actions, related records and history |
| Appearance | A theme per Workspace, dark mode, desktop and phone layouts |

## Output and integration

| Feature | What you get |
|---|---|
| Printing | Printable A4 documents, and PDF download (needs Chromium on the server) |
| Notifications | In the app, and by email when a mail server is configured |
| Files | Uploads stored on the server's disk |
| JSON API | List Machines, list records, create a record |

## Building and changing applications

| Feature | What you get |
|---|---|
| Templates | Install Document Approval, Project Management or Production Contracts |
| AI assistant | Describe an application or a change in plain words, then review it before publishing: the review lists what you asked for and what was and was not built. It is tried first: one that cannot save a record or open a screen is not published |
| Builder | Change an installed application's menus and screens in the browser |
| Snapshots | Restore an earlier version of a Workspace's application files |
| Document reading | Fill a form from an uploaded document, then check it before saving |

The AI assistant and document reading need a Gemini API key. The assistant does not yet design custom pages, record
visibility rules or approval workflows.

## Not available yet

- Importing or exporting records as CSV or spreadsheets
- Webhooks, single sign-on and two-factor authentication
- Charts
- Rich text
- Hiding a single field from a role
- Separate rules for who may see a record and who may change it
- Automatic data migration when you remove or rename a field

**Size:** the runtime loads all records of a Machine to build a page. This works well past 10,000 records per Machine
and becomes noticeably slower somewhere between 10,000 and 50,000.

Plans are in the [roadmap](../../ROADMAP.md).
