// Package applog is how new log lines are written: structured at the call site (a message and key/value attributes, a
// level, the request id from ctx), and printed in the one shape every reader of app.log already depends on.
//
// WHY A HANDLER OF OUR OWN. The log is a contract (audits/2026-12-04-peta-pembaca-log-sebelum-slog.md): scripts and tests
// read lines by their date prefix, their field order and which values are quoted. slog's TextHandler writes
// `time=… level=INFO msg="…" k=v` instead, which leaves every reader running and finding nothing. Handler prints
//
//	2006/01/02 15:04:05 <msg> k=v k=v [lvl=WARN] [rid=<id>]
//
// by writing through the std `log` package, so the date prefix, log.SetOutput (every test that captures a line) and
// DedupePanics all still apply.
//
// WHAT IT DELIBERATELY IS NOT. It is never installed with slog.SetDefault: that makes `log.Printf` itself write through
// the default handler, and a handler that writes to `log` would call itself without end. The std logger keeps writing
// the lines that exist; code that wants the structured form calls L. Its output equals what the equivalent
// log.Printf would have written (TestHandlerWritesWhatLogPrintfWrote), which is the whole of what a migration of an existing
// line has to prove.
//
// FIELD RULES (so a call site reads like the format string it replaces):
//   - a string is written as %s (verbatim, empty stays empty); wrap it in Q to write it as %q, which is what a field that
//     can hold spaces or quotes needs (note=, ideal=, sql=, issue=);
//   - ints, bools and durations are written as %v; an error as its Error().
//   - INFO prints no level; WARN and ERROR add ` lvl=WARN` / ` lvl=ERROR` after the attributes, and ` rid=<id>` always
//     closes the line, as it does on the request line (readers that anchor on the end of the line keep working).
package applog
