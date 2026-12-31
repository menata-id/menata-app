(function () {
	if (window.menataBucketMove) return;
	window.menataBucketMove = true;
	var dragged = null, lifted = null;
	function days() { return Array.prototype.slice.call(document.querySelectorAll("[data-drop-value]")); }
	function clear() {
		document.querySelectorAll("[data-drop-value].ring-2").forEach(function (d) { d.classList.remove("ring-2", "ring-emerald-600"); });
	}
	function say(text) {
		var live = document.querySelector("[data-move-live]");
		if (live) live.textContent = text || "";
	}
	// A move answers with a refresh of the page, which would drop a keyboard user's place: the card they moved is remembered for the
	// next load, which gives it focus again (the key is read once and cleared, so a refused move leaves no stale claim).
	var KEY = "menata-refocus-card";
	function write(card, day, keyboard) {
		var from = card.closest("[data-drop-value]");
		if (!day || (from && from.dataset.dropValue === day.dataset.dropValue)) return;
		if (keyboard) { try { sessionStorage.setItem(KEY, card.dataset.moveUrl); } catch (err) {} }
		var values = {};
		values[day.dataset.dropField] = day.dataset.dropValue;
		htmx.ajax("PATCH", card.dataset.moveUrl, { source: card, swap: "none", values: values });
	}
	function titleOf(card) {
		var a = card.querySelector("a[href]");
		return a ? a.textContent.trim() : "";
	}
	function dayName(day) {
		// The day's whole name, from the runtime ("Sun 18 Oct"); the heading may show only a part of it.
		return day.dataset.dropLabel || day.dataset.dropValue;
	}
	document.addEventListener("dragstart", function (e) {
		var c = e.target.closest && e.target.closest("[data-move-url]");
		if (!c) return;
		dragged = c;
		e.dataTransfer.effectAllowed = "move";
		e.dataTransfer.setData("text/plain", c.dataset.moveUrl);
		setTimeout(function () { c.classList.add("opacity-40"); }, 0);
	});
	document.addEventListener("dragover", function (e) {
		if (!dragged) return;
		var day = e.target.closest("[data-drop-value]");
		if (!day) return;
		e.preventDefault();
		e.dataTransfer.dropEffect = "move";
		clear();
		day.classList.add("ring-2", "ring-emerald-600");
	});
	document.addEventListener("drop", function (e) {
		if (!dragged) return;
		var day = e.target.closest("[data-drop-value]");
		if (!day) return;
		e.preventDefault();
		var card = dragged;
		clear();
		write(card, day);
	});
	document.addEventListener("dragend", function () {
		if (dragged) dragged.classList.remove("opacity-40");
		dragged = null;
		clear();
	});
	// The same move from the keyboard: Space on a focused card's title lifts it, Left and Right choose the day before or after, Up and Down
	// a week earlier or later, Space drops it, Esc puts it back. A day added only to fill a week is not a place a card can go.
	function show() {
		clear();
		lifted.day.classList.add("ring-2", "ring-emerald-600");
		say("Moving \u201c" + titleOf(lifted.card) + "\u201d to " + dayName(lifted.day) + ". Arrow keys choose the day, Space drops it, Esc cancels.");
	}
	function cancel() { lifted = null; clear(); say(""); }
	document.addEventListener("keydown", function (e) {
		var card = e.target.closest && e.target.closest("[data-move-url]");
		if (!lifted) {
			if (e.key !== " " || !card || !e.target.matches("a[href]")) return;
			var day = card.closest("[data-drop-value]");
			if (!day) return;
			e.preventDefault();
			lifted = { card: card, day: day };
			show();
			return;
		}
		if (e.key === "Escape") { e.preventDefault(); cancel(); return; }
		if (e.key === " " || e.key === "Enter") {
			e.preventDefault();
			var card2 = lifted.card, day2 = lifted.day;
			cancel();
			write(card2, day2, true);
			return;
		}
		var by = 0;
		if (e.key === "ArrowLeft") by = -1; else if (e.key === "ArrowRight") by = 1;
		else if (e.key === "ArrowUp") by = -7; else if (e.key === "ArrowDown") by = 7; else return;
		e.preventDefault();
		// The day `by` days from this one, by the calendar and not by position, so a day added to fill a week (which takes no card) is skipped over.
		var when = new Date(lifted.day.dataset.dropValue + "T00:00:00Z");
		when.setUTCDate(when.getUTCDate() + by);
		var key = when.toISOString().slice(0, 10), target = days().filter(function (d) { return d.dataset.dropValue === key; })[0];
		if (target) { lifted.day = target; show(); }
	});
	try {
		var moved = sessionStorage.getItem(KEY);
		sessionStorage.removeItem(KEY);
		if (moved) {
			var again = Array.prototype.slice.call(document.querySelectorAll("[data-move-url]")).filter(function (c) { return c.dataset.moveUrl === moved; })[0];
			var link = again && again.querySelector("a[href]");
			if (link) link.focus();
		}
	} catch (err) {}
	document.addEventListener("focusout", function (e) {
		if (lifted && lifted.card.contains(e.target) && !(e.relatedTarget && lifted.card.contains(e.relatedTarget))) cancel();
	});
})();
