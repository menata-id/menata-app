#!/usr/bin/env bash
# The check to run while developing (`make quick`): what a change is most likely to break, in about a minute. It is not
# the gate -- pre-push runs every test of every package once.
#
#   - generate, when a .templ changed
#   - gofmt on the changed Go files, then `go vet ./...` (compiles every package and every test)
#   - the tests of the packages holding a changed file, and the conformance gates
#   - of internal/web, the slowest package: the case corpus and the tests declared in changed _test.go files
#
# T='TestName|Other' make quick adds tests of internal/web by name.
# What it does not see: a change in one package that breaks the tests of another that imports it.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

changed=$( { git diff --name-only HEAD; git ls-files --others --exclude-standard; } | sort -u)
if [ -z "$changed" ]; then
	echo "quick: nothing changed since HEAD"
	exit 0
fi
if [ -z "${DATABASE_URL:-}" ]; then
	echo "quick: DATABASE_URL is not set and .env gives none -- the database tests would be SKIPPED, not passed" >&2
	exit 1
fi

if grep -q '\.templ$' <<<"$changed"; then make generate; fi

go_files=()
while read -r f; do
	if [[ $f == *.go && -f $f ]]; then go_files+=("$f"); fi
done <<<"$changed"
if [ "${#go_files[@]}" -gt 0 ]; then
	unformatted=$(gofmt -l "${go_files[@]}")
	if [ -n "$unformatted" ]; then
		echo "gofmt needs to run on:"
		echo "$unformatted"
		exit 1
	fi
fi
go vet ./...

# The package of a changed file is the nearest directory up from it that holds Go source; testdata belongs to the
# package it sits in.
declare -A packages=([./internal/conformance]=1)
names=()
while read -r f; do
	d=${f%%/testdata/*}
	if [ "$d" = "$f" ]; then d=$(dirname "$f"); fi
	while [ "$d" != "." ] && ! compgen -G "$d/*.go" >/dev/null; do d=$(dirname "$d"); done
	if [ "$d" != "." ]; then packages[./$d]=1; fi
	case $f in
	metadata/* | migrations/* | static/*) packages[./internal/web]=1 ;;
	internal/web/*_test.go)
		if [ -f "$f" ]; then
			while read -r n; do names+=("$n"); done < <(sed -nE 's/^func (Test[A-Za-z0-9_]+)\(.*/\1/p' "$f")
		fi
		;;
	esac
done <<<"$changed"

web=${packages[./internal/web]:-}
unset 'packages[./internal/web]'
go test "${!packages[@]}"

if [ -n "$web" ]; then
	run=TestCaseCorpusOnlyAdvances
	for n in "${names[@]}"; do run+="|$n"; done
	go test ./internal/web -run "^($run${T:+|$T})\$"
fi
echo "quick: passed (a partial check; pre-push runs everything)"
