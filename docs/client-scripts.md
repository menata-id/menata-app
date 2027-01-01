# Client scripts

The script the runtime sends to a browser: when it is allowed, what each file does, and what it cannot do. An application author writes
none of it (see [writing-guide.md](writing-guide.md), "Script is the exception").

## When script is used

The runtime draws pages on the server. A page, a Component or an author's YAML **never carries script**: no Component takes an
event handler or an `hx-*` property (§12.3), and `page:` has no way to write one. The shell loads one library, htmx, which sends a
form without leaving the page; each screen that needs behaviour a server cannot give loads a short script of its own.

**htmx first.** Use what the browser already does (HTML, then CSS), then **htmx** for anything a request and a swapped-in answer can do,
and **plain JavaScript** only when none can, such as following a finger. Even then the script does the gesture and htmx sends the write, so
the server still decides it. There is no third library.

**A script is a file** in `static/js`, loaded by the screens that use it (`scriptFile`), sent without its comments and cached for good
under its content hash. Each is named in the table below, with why script is the only way and what keeps it small, and its size is
counted in `TestScriptsAreSmallAndListed`. **A new script is added to the table in the same change, or it is not allowed.** A few
one-line attributes on elements predate the files (print, PDF, copy a link, show a password, apply a filter); that count only shrinks.

## The browser first

Before writing a behaviour, look for the element or attribute that already does it. A hand-written copy behaves a little
differently on every screen, and each needs its own fix.

| Needed | Use | Do not write |
|---|---|---|
| A menu: closes on a tap outside, Escape and Back; one open at a time; one inside another | `popover` + `popovertarget` | a `<details>` with listeners for outside clicks and Escape |
| A form or a question over the page: the rest inert and dimmed, focus kept and returned | `<dialog>` + `command="show-modal"` / `command="close"` | a shade `<div>`, a focus trap, a close handler |
| A fold that opens in place | `<details>` | a toggle handler |
| Where a floating panel goes | CSS anchor positioning | measuring in script |
| Refusing an empty or malformed value | `required`, `type`, `pattern` | a submit handler |

`TestTheBrowsersOwnDismissalIsNotWrittenAgain` holds this: a script that closes something by hand, or a template that draws its
own full-screen shade, fails unless it is recorded there with the reason the browser has no facility for it.

## How a script is laid out

- One closed function per file, guarded when htmx can load it twice; **no global** (`TestEveryScriptKeepsItsNamesToItself`).
- One part per feature: named functions first, and the events listened for collected in one place.
- Listeners are delegated from `document`, since htmx replaces what is on the page.
- An element is found by a `data-` attribute or an id, never by a style class in new code.
- A gesture two screens share is one function they both use, not a copy in each.

## Constraints

- **Nothing is evaluated from a string.** The Content-Security-Policy refuses `eval`, so `hx-on`, an `hx-trigger` filter
  (`event[condition]`) and `js:` values never run. A script raises a named event instead (`htmx.trigger(el, "placement-saved")`).
- **A script runs again** when htmx swaps in a part that loads it, so what binds to the document is guarded and delegated.
- **No template literal and no block comment**: comments are stripped line by line (`web.stripScript`), which reads neither.

## The list

| Where | What it does | Why script is the only way | What bounds it |
|---|---|---|---|
| The shell (`shell.js`): the refused-write notice | Shows the server's refusal (a 422, a 403) in one place for every htmx request | htmx swaps nothing in for a 4xx/5xx | Reads only the response text; changes no value |
| The shell (`shell.js`): the held-back form notice | Says "N required fields are still empty" and scrolls to the first one when the browser holds a form back | A held-back form sends no request, so no response can say why | Reads `:invalid`; changes no value |
| The shell: a dialog's first field | Puts the cursor in the first field of a dialog that has just opened, so a phone shows the keyboard at once; and gives a browser without `command` the same open and close | The browser focuses the first control, which is the close mark | Acts only on `button[commandfor]`; changes no value |
| **The shell: one row editor at a time** (2026-10-25) | **When a table row's inline editor is drawn, every other open row editor is put back as the row it was (its own Cancel is pressed)** | Each editor is a separate htmx swap that knows nothing of the others; a person on a phone ended with two rows in edit mode | Reads `tr[data-row-editor]` and clicks its `[data-row-cancel]`; changes no value (an unsaved edit in the other row is dropped, as with a popover) |
| **The shell: the money control and conditional fields** (2026-10-18; conditional fields 2026-10-28) | **Groups the thousands of a money control as it is typed, stops at two decimals, pads to two decimals when the control is left, and sends the plain decimal** | A `number` control cannot show marks at all, and a `text` control cannot group digits as they are typed without script. The server only ever sees the plain decimal, so it cannot do this for the person typing | **Forms only, and only a `data-money` control** (a money Field of a Form). It reads the Workspace's marks from the control's `data-thousands`/`data-decimal` (the server wrote them from `number_format:`); it names no mark itself. It changes nothing but that control's text, and replaces the value in the request with the plain decimal. Without script the control is a text control holding the plain decimal, and the server accepts it as it always did. Display is never done by script: every table, total, metric and page is written by the server **Conditional fields (`show_when:`, Fase 8d): on load and as the watched control changes, a wrapper carrying `data-show-when-name`/`data-show-when` is shown, and its controls enabled so they are sent and judged, only while the named control of the same form holds the value; the server draws the first state (hidden unless the form starts with the value) and judges the record itself, so the script only follows the person's changes** |
| `leave-guard.js`, `signature-placement.js`, `review-document.js`, `board.js` (board drag, **keyboard move**, quick edit) | Their own screens' interaction (a "leave this page?" guard, placing a signature on a PDF, dragging a card with a mouse or a finger held on it -- or lifting it with Space, moving it with the arrows, dropping it with Space and cancelling with Esc, reporting in the board's status line) | Pointer and focus behaviour; a gesture has no declarative form | Each in its own file, none reads a Workspace's data; the move ends in the same PATCH a drop sends |
| **`calendar-move.js` (a calendar card moved to another day, 2026-10-19)** | **A grouped list that declares `moves: true` draws each card the viewer may edit as draggable, and each day as a drop target: dropping a card on another day -- or Space on its title, the arrows to choose the day (left and right a day, up and down a week), Space to drop, Esc to cancel -- sends one PATCH of the record's own date Field through the generic patch route, whose answer to a declared page is a refresh** | A drag has no declarative form (§12.3's `actions` carries a click, not a gesture); the keyboard path is the same gesture another way | One delegated listener, on a page that has such a card and no other (`treeMovesCards`); writes only the date Field the binding names, only to a day of the window (a day added to fill a week is no drop target), and only for a record the viewer may edit; moves nothing in the DOM; its status line is a live region on the page before anything is lifted |
| **`reorder.js` (a list row moved to another place, 2026-10-27)** | **A Collection that declares `reorder: true` (ordered and divided, over a Dataset with no `where:` or `sort:`) draws a grip on each row the viewer may edit: dragging it onto another row -- or Up and Down while the grip has focus -- sends one POST of the record's generic move route (`?to=<place>`, or `?direction=`), whose answer to a declared page is a refresh** | A drag has no declarative form (§12.3's `actions` carries a click, not a gesture); the keyboard path is the same gesture another way | One delegated listener, on a page that has such a list and no other; writes only the record's place in its Machine's own order, only for a row the viewer may edit; moves nothing in the DOM, so the page that comes back is the proof it saved |
| **`frame.js` and `builder-preview.js`: the builder preview (2026-10-27)** | **In builder mode (an admin's `?builder=1`) a click on a part that names itself (`data-node-path`) is reported to the frame around the page and does nothing else (no link followed, no form sent); the Frame listens and requests the builder again with its `query` set to that part** | A click that reports where it landed carries a payload, and 007 §12.3's `actions` carries a click and no payload | The preview script is drawn only in builder mode, for an admin; the listener believes only a message from this origin and from the Frame's own window, and reads one string; neither writes anything |
| **`tree-move.js` (a Tree's row moved, 2026-12-10)** | **A Tree with a row that carries a `move` role (and rows that carry an `onto` role) draws the rows draggable and the drop targets; dropping posts `onto` and `place` (before, after or into) to the picked-up row's route, and the page that comes back is the proof it saved** | A drag and a drop are events of the browser; the server can only be told afterwards | Written once per page (`menataTreeMove`), only while the Tree has a movable row; takes the looks from the tree's `data-tree-into|before|after` (Theme readers) and writes none; decides nothing: the route's runner accepts or refuses the move, and a refusal changes nothing in the page |
| `approvers.js` (the submit form's approver steps) | Moves a step up or down, or removes it, before anything is sent | The steps are not stored yet, so a server has nothing to move | One delegated listener; which picker a step shows is CSS (`:has`), not script |
| `new-application.js` (the assistant's form) | Locks the form once sent, says it is working, and sends a field that arrives already filled | A plain form post gives no sign of work for up to a minute | One form (`data-send-once`); the server's answer is a whole page |
| `pwa.js` | Registers the service worker | A browser registers one only from a script | One call |

## Limitations

**Limitations of the drags.** A gesture written in script has edges an author and a user should know:

| Limitation | What it means | The way round |
|---|---|---|
| Only the board is dragged with a finger | A calendar card, a reorderable list row, a Tree row and a stacked item use the browser's own drag, which is meant for a mouse; on a phone they may not move | A calendar card's date and a board card's column are also changed from their own forms |
| A finger drag has to be held first | The card lifts after about a third of a second; a finger that moves sooner scrolls the board | The pencil's *Move to* |
| A finger drag has no status line, and a screen reader does not follow it | The line would move the lists from under the finger | *Move to*, or Space on a card and the arrows with a keyboard |
| Without script nothing is dragged | A drag only exists in the browser; the server learns of a move when the card is dropped | None on the board: its *Move to* panel is sent by htmx, which is script too |
| Tested by reading the script, not by gesture | The test suite pins the script's text; it does not move a card in a browser | Try a change to the script by hand, with a mouse and on a phone |

The server still decides every move: the script only says early which lists refuse a card, and a move it let through that the rules
forbid is refused by the same checks as any other write.
