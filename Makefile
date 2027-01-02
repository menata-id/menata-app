DB_URL ?= $(shell grep DATABASE_URL .env 2>/dev/null | cut -d= -f2- | tr -d "'\"")
GOOSE   = go run github.com/pressly/goose/v3/cmd/goose@v3.28.0
TEMPL   = go run github.com/a-h/templ/cmd/templ@v0.3.1020

# Tailwind's standalone CLI -- a single prebuilt binary that bundles its own runtime, so this
# stays a Node-free build (there is no `go run` equivalent for it, which is why this is the one
# tool fetched rather than compiled). Pinned and checksum-verified for the same reason CI pins
# goose: an unpinned build tool silently changes generated output. bin/ is gitignored, so the
# binary is a local artifact; app.css, the thing it produces, is what gets committed.
TAILWIND_VERSION = v4.3.3
TAILWIND_SHA256  = dc61b3ac6b8c9ca874c0cc4c57b2409791a64c5540404ca5f5367360babc313a
TAILWIND         = bin/tailwindcss

# The tests that need a database skip without one, and a skip reads as a pass: these targets take .env's when the
# environment (CI sets its own) has none. Exported rather than written on the command line, so make never prints it.
quick test test-fast test-race-core threshold: export DATABASE_URL := $(or $(DATABASE_URL),$(DB_URL))

.PHONY: quick clean-cache hook-times test-fast test-race-core generate css build run test conformance threshold aieval vet tidy migrate-up migrate-down migrate-status check-generated install-hooks tokens audit

generate: css
	$(TEMPL) generate

# Tailwind scans the .templ sources named by static/css/input.css's own @source directive, so
# this deliberately runs BEFORE templ generate is required -- the class names live in the .templ
# files, not in the generated Go.
css: $(TAILWIND)
	$(TAILWIND) -i static/css/input.css -o static/css/app.css --minify

$(TAILWIND):
	@mkdir -p bin
	curl -sSfL -o $(TAILWIND).tmp \
		https://github.com/tailwindlabs/tailwindcss/releases/download/$(TAILWIND_VERSION)/tailwindcss-linux-x64
	echo "$(TAILWIND_SHA256)  $(TAILWIND).tmp" | sha256sum -c -
	chmod +x $(TAILWIND).tmp
	mv $(TAILWIND).tmp $(TAILWIND)

build: generate
	go build -o bin/server ./cmd/server

run: build
	./bin/server

# -timeout: the default is 10 minutes per package, and internal/web alone takes about 13 under -race on this host's single CPU
# (measured 2026-10-27: 794 s, of which the slowest test is 56 s); it passed the pre-push gate only while it stayed under the default.
test:
	go test -race -timeout 30m ./...

# Frees Go's build cache (the hooks warn when the disk or the cache is large). Safe: it only makes the next build and test
# run slow. Not run by any hook or timer; the owner decides when.
clean-cache:
	go clean -cache

# Per-step durations of the commit and push hooks (.git/hook-times.log, written by .githooks/lib.sh): runs, mean, max and
# failures per hook and step, so a slow step is seen when it appears rather than felt later.
hook-times:
	@test -f .git/hook-times.log || { echo "no .git/hook-times.log yet: it is written by the next commit or push"; exit 0; }
	@awk '/^HOOK-TIME/ { h=""; st=""; s=0; rc=0; for (i=2;i<=NF;i++) { split($$i,kv,"="); if (kv[1]=="hook") h=kv[2]; else if (kv[1]=="step") st=kv[2]; else if (kv[1]=="s") s=kv[2]+0; else if (kv[1]=="rc") rc=kv[2]+0 } k=h" "st; n[k]++; sum[k]+=s; if (s>mx[k]) mx[k]=s; if (rc!=0) bad[k]++ } END { printf "%-12s %-16s %5s %7s %6s %6s\n","hook","step","runs","mean_s","max_s","failed"; for (k in n) { split(k,a," "); printf "%-12s %-16s %5d %7.1f %6d %6d\n",a[1],a[2],n[k],sum[k]/n[k],mx[k],bad[k] } }' .git/hook-times.log | sort

# What pre-push runs: every package once without the race detector (its 3.4x cost is measured, 2026-11-25). -race is
# CI's job. `make test` is the full thing (FULL_RACE=1 git push); test-race-core is by hand, for a change to code that
# starts goroutines or holds locks, when CI's answer after the push would be too late.
test-fast:
	go test -timeout 30m ./...

# The inner loop while developing: vet, then only the tests a change is likely to break. See scripts/quick.sh.
quick:
	./scripts/quick.sh

# internal/rendering (assetFingerprints is an atomic.Pointer because tests render pages while a router is built) is
# cheap under -race; internal/web is not, so only the tests that touch its locks run here (write lock, rate limiter).
RACE_CORE = ./internal/pdf/... ./internal/execution/... ./internal/data/... ./internal/builder/... ./internal/rendering/... ./cmd/...
RACE_WEB  = WriteLock|RateLimit|Limiter
test-race-core:
	go test -race -timeout 30m $(RACE_CORE)
	go test -race -timeout 30m -run '$(RACE_WEB)' ./internal/web

# internal/conformance's own executable checks for architectural obligations 001-007 and
# CLAUDE.md state in prose (plane boundaries, handler size, and -- since this session -- that
# Workspace Home stays metadata-driven rather than hand-typing an Application route). No database,
# no race flag: fast enough for the pre-commit hook, not just pre-push.
conformance:
	go test ./internal/conformance/...

# Fails if a .templ file was edited without re-running `templ generate` before committing, or if
# a class was added to a .templ without rebuilding static/css/app.css. Both are generated-and-
# committed artifacts, so the same staleness check covers them: committing app.css is what keeps
# `go build ./cmd/server` working with neither Node nor the Tailwind binary present.
check-generated: generate
	git diff --exit-code -- '*_templ.go' static/css/app.css

# Vulnerability and security scan. govulncheck reads the Go toolchain's own standard library too, so a stale toolchain
# shows up as findings; both tools must be BUILT with the module's Go (the system `go` outside the project is older, and
# a scanner built with it refuses this module: "requires newer Go version"):
#   GOTOOLCHAIN=$(go env GOVERSION) go install golang.org/x/vuln/cmd/govulncheck@latest
#   GOTOOLCHAIN=$(go env GOVERSION) go install github.com/securego/gosec/v2/cmd/gosec@latest
# gosec: -exclude-dir=.claude keeps agent worktrees (copies of this tree) out of the count.
audit:
	govulncheck ./...
	gosec -quiet -exclude-generated -exclude-dir=.claude -severity medium -confidence medium ./... || true

# Exports the default Theme as W3C DTCG 2025.10 design tokens into internal/rendering/testdata/designsystem/dtcg/default (rencana 3.4),
# read from the committed app.css. internal/rendering's TestCommittedDesignTokensAreFresh fails until this is rerun
# after a change that moves a token. One Workspace's theme: go run ./cmd/tokens -workspace <slug> -out <dir>.
tokens:
	go run ./cmd/tokens -out internal/rendering/testdata/designsystem/dtcg/default

# One-time setup: makes git use the tracked hooks in .githooks/ (pre-push gate) instead of
# the untracked, per-clone .git/hooks/.
install-hooks:
	git config core.hooksPath .githooks

# Deliberately constructs the forcing conditions this app cannot wait for, because it has no real
# users (ROADMAP.md Phase 18 Step 4). Needs a real database and seeds tens of thousands of
# mch_bench_* rows, which it deletes afterwards -- it never touches application records. Kept out
# of `make test` so the default suite stays fast and needs no database.
#
# It also REINDEXes `records` on the way out (cleanupBench). Deleting the seeded rows does not
# give back the index pages they cost: autovacuum marks a bloated btree reusable, never smaller.
# Without that step each run left the indexes permanently larger -- measured at 21 MB of indexes
# over a 72 kB table before it was added.
threshold:
	go test -tags=threshold -run Threshold -v -timeout 10m ./internal/composition/

# aieval is the baseline measurement of the AI assistant against the real model (plan 2026-10-25, C1). It calls a
# paid API and is not deterministic, so it is never part of `make test` or the pre-push hook. Results land in
# AIEVAL_OUT (default: a temp dir, printed at the end). AIEVAL_RUNS and AIEVAL_ONLY narrow it.
aieval:
	@GEMINI_API_KEY="$(shell grep GEMINI_API_KEY .env 2>/dev/null | cut -d= -f2- | tr -d "'\"")" go test -tags=aieval -run AIEvalBaseline -v -timeout 90m ./internal/aiassist/

vet:
	go vet ./...

tidy:
	go mod tidy

migrate-up:
	$(GOOSE) -dir migrations postgres "$(DB_URL)" up

migrate-down:
	$(GOOSE) -dir migrations postgres "$(DB_URL)" down

migrate-status:
	$(GOOSE) -dir migrations postgres "$(DB_URL)" status

# Targets that belong to one host (deploying, restarting a service) live in the git-ignored Makefile.local.
-include Makefile.local
