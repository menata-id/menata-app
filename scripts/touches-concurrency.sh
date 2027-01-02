#!/usr/bin/env bash
# Reads file paths on stdin and succeeds when one of them is Go source, not a test, that starts goroutines or holds
# locks: the change whose bugs only the race detector sees.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
while read -r f; do
	case $f in
	*_test.go | *_templ.go) continue ;;
	*.go) ;;
	*) continue ;;
	esac
	[ -f "$f" ] || continue
	if grep -qE '(^|[[:space:]])go (func|[A-Za-z_][A-Za-z0-9_.]*\()|sync\.|atomic\.|(^|[^A-Za-z])chan ' "$f"; then
		echo "$f"
		exit 0
	fi
done
exit 1
