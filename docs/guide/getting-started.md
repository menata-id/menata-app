# Getting Started

Two ways to start: use the hosted instance (no install), or run it yourself.

## Easiest: use the hosted instance

[menata.app](https://menata.app) runs this runtime; there is nothing to install. Register, which creates your own
Workspace. It starts empty: describe an application to the AI assistant, or install a ready-made template. You can then
change its menus and screens in the browser. Writing the YAML yourself needs your own instance.

## Run it yourself

For defining your own Machines today, or contributing to the runtime itself.

### Prerequisites

- Go 1.27 or later
- PostgreSQL (any recent version)

## 1. Clone and configure

```sh
git clone https://github.com/menata-id/menata-app.git
cd menata-app
cp .env.example .env
```

Open `.env` and set the values `.env.example` marks `CHANGE_ME`:

| Variable | What it's for |
|---|---|
| `DATABASE_URL` | Postgres connection string. Use a dedicated role that owns only this database, not a superuser. |
| `ADMIN_USERNAME` / `ADMIN_PASSWORD` | A bootstrap credential the process refuses to start without (see below — you likely won't use it day to day). |
| `SESSION_SECRET` | Signs session cookies and the invite, password-reset and email-verification links. A random string of at least 32 characters (`openssl rand -hex 32`); the process refuses to start with it unset, shorter, or left as `CHANGE_ME`. |
| `SESSION_SECRET_PREVIOUS` | Optional, comma-separated. Keys that no longer sign but still verify: to rotate, move the old `SESSION_SECRET` here, set a new one, restart; remove the old key after 30 days (a session cookie's lifetime). |

Everything else in `.env.example` has a working default for local development (`PORT=4000`,
`SECURE_COOKIES=true` — set to `false` only for plain `http://localhost`, since a `Secure` cookie
is silently dropped over non-HTTPS). SMTP is optional: if `SMTP_HOST` is left empty, outbound
email (verification links, password resets) is written to the server's own log instead of sent —
fine for local development, not for production.

## 2. Run migrations

```sh
make migrate-up
```

## 3. Build and run

```sh
make run
```

This runs `templ generate` then builds and starts `cmd/server`. The server listens on `PORT`
(default `4000`), on `LISTEN_HOST` (default `127.0.0.1`: reachable from this machine only, put a reverse proxy in front).

## 4. Confirm it's running

```sh
curl http://localhost:4000/health   # alive
curl http://localhost:4000/ready    # alive and its database answers (503 while stopping)
```

Then open `http://localhost:4000/login` in a browser.

## 5. Create your workspace

Go to `/register` and create a workspace with your email and password. Without `SMTP_HOST`, the verification link is
written to the server's log instead of sent: search it for `[mail]`.

The new workspace is empty. Install a template or describe an application to get your first screens.

(`ADMIN_USERNAME`/`ADMIN_PASSWORD` from `.env` is a fallback sign-in; you do not need it.)

## Next

Applications are declared in YAML: the templates are in `metadata/`, and each workspace keeps its own copy in
`metadata/workspaces/`. To write your own, see [writing-guide.md](../writing-guide.md).
