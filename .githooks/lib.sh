# Shared by pre-commit and pre-push (source it). `timed <hook> <step> <command...>` runs the command and appends one line
# to .git/hook-times.log (untracked, per clone):
#
#   HOOK-TIME hook=pre-push step=vet s=11 rc=0 at=2026-11-28T04:00:00Z
#
# Fields are read by NAME (like the server log, the log-review guide), never by position. s is whole seconds from bash's
# SECONDS; a step under a second reads 0. `make hook-times` summarises the log. A step's exit status is the command's, so
# `set -e` in the caller still stops on failure -- the line is written first, with its rc.
hook_log="$(git rev-parse --git-dir)/hook-times.log"

timed() {
	local hook=$1 step=$2 started=$SECONDS rc=0
	shift 2
	"$@" || rc=$?
	printf 'HOOK-TIME hook=%s step=%s s=%d rc=%d at=%s\n' "$hook" "$step" $((SECONDS - started)) "$rc" "$(date -u +%FT%TZ)" >>"$hook_log" 2>/dev/null || true
	return "$rc"
}

# budget_note <hook> <seconds-since-start> <budget>: says out loud when a hook ran over its budget. Never blocks.
budget_note() {
	if [ "$2" -gt "$3" ]; then
		echo "==> $1: took $2 s, over its ${3} s budget (HOOK_BUDGET_S overrides) -- see \`make hook-times\`"
	fi
}

# disk_note: warns (never blocks, never deletes) when the disk holding Go's build cache is nearly full or the cache itself is
# large. A 19 GB cache once filled this host (2026-10-12) and took the dev server's database with it. The cure is
# `make clean-cache` (`go clean -cache`: safe, the next build is just slow); it is the owner's call when, so nothing here
# runs it. DISK_WARN_PCT / CACHE_WARN_GB override the thresholds (85 and 10).
disk_note() {
	local cache pct gb
	cache=$(go env GOCACHE 2>/dev/null) || return 0
	[ -d "$cache" ] || return 0
	pct=$(df --output=pcent "$cache" 2>/dev/null | tail -1 | tr -dc '0-9')
	gb=$(du -s --block-size=1G "$cache" 2>/dev/null | cut -f1)
	if [ "${pct:-0}" -ge "${DISK_WARN_PCT:-85}" ] || [ "${gb:-0}" -ge "${CACHE_WARN_GB:-10}" ]; then
		echo "==> WARNING: disk ${pct:-?}% full, Go build cache ${gb:-?} GB. \`make clean-cache\` frees it (next build is slower)."
	fi
}

# One host's own settings and extra checks, git-ignored.
if [ -f "$(dirname "${BASH_SOURCE[0]}")/local.sh" ]; then . "$(dirname "${BASH_SOURCE[0]}")/local.sh"; fi
