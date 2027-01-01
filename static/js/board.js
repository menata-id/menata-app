(function () {
	if (window.menataBoardDrag) return;
	window.menataBoardDrag = true;
	var dragged = null, slot = null, gap = null, counted = null;
	function clear() {
		document.querySelectorAll("[data-board-column].ring-2").forEach(function (c) {
			c.classList.remove("ring-2", "ring-emerald-600");
		});
		if (slot) { slot.remove(); slot = null; }
		// A list's count that was saying "1 \u2192 2" says what it holds again.
		if (counted) { counted.node.textContent = counted.was; counted = null; }
	}
	// A card whose Machine declares its moves names them; one that does not may go to every list.
	function allowed(card, col) {
		if (col === card.closest("[data-board-column]")) return true;
		if (!col.dataset.value) return false;
		return !card.dataset.moves || JSON.parse(card.dataset.moves).indexOf(col.dataset.value) >= 0;
	}
	// While a card is in hand, every list it cannot go to is greyed, dashed and says so; the note itself stays in full ink.
	function refuse(card) {
		document.querySelectorAll("[data-board-column]").forEach(function (col) {
			var no = !!card && !allowed(card, col);
			col.classList.toggle("border-dashed", no || !col.dataset.value);
			col.classList.toggle("cursor-not-allowed", no);
			Array.prototype.forEach.call(col.children, function (part) {
				if (part.hasAttribute("data-refused-note")) part.classList.toggle("hidden", !no);
				else { part.classList.toggle("opacity-40", no); part.classList.toggle("grayscale", no); }
			});
		});
	}
	function countOf(col) { return col.querySelector("[data-board-count]"); }
	// What a mouse drag adds to the ring and the slot: the list the card is over says its count going up.
	function countGoing(col) {
		var node = countOf(col);
		if (!node || (counted && counted.node === node)) return;
		if (counted) counted.node.textContent = counted.was;
		var from = dragged && dragged.closest("[data-board-column]");
		if (from === col) { counted = null; return; }
		var n = parseInt(node.textContent, 10);
		if (isNaN(n)) return;
		counted = { node: node, was: node.textContent };
		node.textContent = n + " \u2192 " + (n + 1);
	}
	// The ring on the list a card is going to and the bar where it will land: one drawing for the mouse and the keyboard.
	function markSlot(col, cards, idx) {
		clear();
		col.classList.add("ring-2", "ring-emerald-600");
		slot = document.createElement("div");
		slot.className = "h-1 rounded-full bg-emerald-600";
		col.querySelector("[data-cards]").insertBefore(slot, cards[idx] || null);
	}
	function placeIn(col, y) {
		var cards = Array.prototype.filter.call(col.querySelectorAll("[data-card]"), function (c) { return c !== dragged; });
		var idx = cards.length;
		for (var i = 0; i < cards.length; i++) {
			var r = cards[i].getBoundingClientRect();
			if (y < r.top + r.height / 2) { idx = i; break; }
		}
		return { cards: cards, idx: idx };
	}
	// The picture of a card in the hand: a copy that tilts and casts a shadow.
	function ghostOf(card) {
		var ghost = card.cloneNode(true);
		ghost.classList.add("rotate-2", "shadow-lg");
		ghost.style.width = card.getBoundingClientRect().width + "px";
		return ghost;
	}
	// The place the card came from collapses to a gap that says so, and the lists it may not go to are greyed.
	function leaveGap(card) {
		refuse(card);
		card.classList.add("hidden");
		gap = document.createElement("div");
		gap.setAttribute("aria-hidden", "true");
		gap.className = "rounded-md border border-dashed px-2 py-6 text-center text-xs";
		gap.textContent = "moving\u2026";
		card.parentNode.insertBefore(gap, card);
	}
	// The card in hand is over a list. The lane for records with no list is not a place a card can be put, nor is a list this card may
	// not go to: no ring, no slot, no count going up, and the sentence of the list it was last over is not left saying where it is going.
	function over(col, y) {
		if (!col.dataset.value || !allowed(dragged, col)) { clear(); status(""); return false; }
		var p = placeIn(col, y);
		markSlot(col, p.cards, p.idx);
		countGoing(col);
		status("Moving \u201c" + titleOf(dragged) + "\u201d from " + dragged.closest("[data-board-column]").getAttribute("aria-label") + " to " + col.getAttribute("aria-label") + ", " + (p.idx === 0 ? "as the first card" : "place " + (p.idx + 1) + " of " + (p.cards.length + 1)) + ". Release to drop, Esc cancels.");
		return true;
	}
	function dropOn(col, y) {
		if (!col || !col.dataset.value || !allowed(dragged, col)) return false;
		var card = dragged, values = { position: placeIn(col, y).idx + 1 };
		values[col.dataset.field] = col.dataset.value;
		clear();
		htmx.ajax("PATCH", card.dataset.url, { source: card, target: "#machine-body", swap: "innerHTML", values: values });
		return true;
	}
	function putBack() {
		if (dragged) dragged.classList.remove("hidden");
		if (gap) { gap.remove(); gap = null; }
		dragged = null;
		clear();
		refuse(null);
		status("");
	}
	// A text field inside a draggable card cannot have its text selected with the mouse (the card
	// takes the gesture), so the card stops being draggable while the pointer is in its edit panel.
	// A finger never uses the browser's own drag: it scrolls, and lifts a card with the hold below.
	document.addEventListener("pointerdown", function (e) {
		var c = e.target.closest && e.target.closest("[data-card]");
		if (c && c.getAttribute("draggable") !== null) c.draggable = e.pointerType !== "touch" && !e.target.closest("details");
	});
	document.addEventListener("dragstart", function (e) {
		var c = e.target.closest && e.target.closest("[data-card]");
		if (!c) return;
		// Some phone browsers start a drag of the card's link on a long press; the hold below is the one that moves cards there.
		if (held) { e.preventDefault(); return; }
		dragged = c;
		e.dataTransfer.effectAllowed = "move";
		e.dataTransfer.setData("text/plain", c.dataset.url);
		// The browser draws a picture of the element, so the picture is of the tilted copy.
		var ghost = ghostOf(c);
		ghost.style.position = "absolute";
		ghost.style.top = "-1000px";
		document.body.appendChild(ghost);
		e.dataTransfer.setDragImage(ghost, 16, 16);
		setTimeout(function () { ghost.remove(); }, 0);
		// Deferred: changing the page inside dragstart itself ends the drag in some browsers.
		setTimeout(function () { leaveGap(c); }, 0);
	});
	document.addEventListener("dragover", function (e) {
		if (!dragged) return;
		var col = e.target.closest("[data-board-column]");
		// Without preventDefault the browser shows the drop as refused.
		if (!col || !over(col, e.clientY)) return;
		e.preventDefault();
		e.dataTransfer.dropEffect = "move";
	});
	document.addEventListener("drop", function (e) {
		if (dragged && dropOn(e.target.closest("[data-board-column]"), e.clientY)) e.preventDefault();
	});
	document.addEventListener("dragend", putBack);
	// The same move with a finger: hold a card still for a moment to lift it, drag, let go. A finger that moves before that is scrolling.
	// Near the left or right edge the board scrolls under the card, and near the top or bottom the page does.
	var held = null;
	function release() {
		if (!held) return;
		clearTimeout(held.timer);
		cancelAnimationFrame(held.frame);
		if (held.ghost) { held.ghost.remove(); putBack(); }
		held.card.style.userSelect = held.card.style.webkitUserSelect = held.card.style.webkitTouchCallout = "";
		held = null;
	}
	function columnAt(x, y) {
		var at = document.elementFromPoint(x, y);
		return at && at.closest("[data-board-column]");
	}
	function follow() {
		held.ghost.style.left = (held.x - held.dx) + "px";
		held.ghost.style.top = (held.y - held.dy) + "px";
		var col = columnAt(held.x, held.y);
		if (col) over(col, held.y);
		else { clear(); status(""); }
	}
	function edgeScroll() {
		var edge = 48, step = 12, scroller = held.scroller;
		var right = held.x > window.innerWidth - edge ? step : held.x < edge ? -step : 0;
		var down = held.y > window.innerHeight - edge ? step : held.y < edge ? -step : 0;
		var x = scroller ? scroller.scrollLeft : 0, y = window.scrollY;
		if (scroller && right) scroller.scrollLeft += right;
		if (down) window.scrollBy(0, down);
		if ((scroller && scroller.scrollLeft !== x) || window.scrollY !== y) follow();
		held.frame = requestAnimationFrame(edgeScroll);
	}
	function lift() {
		var card = held.card, box = card.getBoundingClientRect();
		if (!card.isConnected) { release(); return; }
		dragged = card;
		held.dx = held.x - box.left;
		held.dy = held.y - box.top;
		held.scroller = card.closest("[data-board-column]").parentElement;
		held.ghost = ghostOf(card);
		held.ghost.style.position = "fixed";
		held.ghost.style.pointerEvents = "none";
		held.ghost.style.zIndex = "50";
		document.body.appendChild(held.ghost);
		leaveGap(card);
		follow();
		edgeScroll();
	}
	document.addEventListener("touchstart", function (e) {
		release();
		var card = e.target.closest && e.target.closest("[data-card]");
		if (!card || card.getAttribute("draggable") === null || e.touches.length !== 1 || e.target.closest("details, button, input, select, label")) return;
		var t = e.touches[0];
		card.style.userSelect = card.style.webkitUserSelect = card.style.webkitTouchCallout = "none";
		held = { card: card, x: t.clientX, y: t.clientY, startX: t.clientX, startY: t.clientY, timer: setTimeout(lift, 350) };
	}, { passive: true });
	document.addEventListener("touchmove", function (e) {
		if (!held) return;
		var t = e.touches[0];
		held.x = t.clientX;
		held.y = t.clientY;
		var far = Math.abs(t.clientX - held.startX) > 8 || Math.abs(t.clientY - held.startY) > 8;
		if (!held.ghost) {
			if (far) release();
			return;
		}
		held.moved = held.moved || far;
		e.preventDefault();
		follow();
	}, { passive: false });
	document.addEventListener("touchend", function (e) {
		if (held && held.ghost) {
			// No click follows: a card that was lifted is not also opened.
			e.preventDefault();
			// A card lifted and let go where it was is not a move.
			if (held.moved) dropOn(columnAt(held.x, held.y), held.y);
		}
		release();
	}, { passive: false });
	document.addEventListener("touchcancel", release);
	document.addEventListener("contextmenu", function (e) {
		if (held) e.preventDefault();
	});
	// The same move from the keyboard: Space on a focused card lifts it, the arrows choose the list and the place, Space
	// drops it and Esc puts it back. It ends in the very PATCH a drop sends, and tells the viewer where it is going in the board's status line.
	var lifted = null;
	function status(text) {
		// Never with a finger: a line appearing or growing above the board moves the lists from under it.
		if (held) return;
		var s = document.querySelector("[data-board-status]");
		if (!s) return;
		s.querySelector("p").textContent = text || " ";
		s.classList.toggle("hidden", text === "");
		var live = document.querySelector("[data-board-live]");
		if (live) live.textContent = text || "";
	}
	function titleOf(card) {
		var a = card.querySelector("a[href]");
		return a ? a.textContent.trim() : "";
	}
	function columns() {
		return Array.prototype.filter.call(document.querySelectorAll("[data-board-column]"), function (c) { return c.dataset.value && (!lifted || allowed(lifted.card, c)); });
	}
	function show() {
		var col = lifted.col, cards = Array.prototype.filter.call(col.querySelectorAll("[data-card]"), function (c) { return c !== lifted.card; });
		markSlot(col, cards, lifted.idx);
		status("Moving \u201c" + titleOf(lifted.card) + "\u201d from " + lifted.from + " to " + col.getAttribute("aria-label") + ", place " + (lifted.idx + 1) + " of " + (cards.length + 1) + ". Arrow keys move it, Space drops it, Esc cancels.");
	}
	function drop() {
		// A card still in the leftover lane has no list to be dropped on: dropping it there is putting it back.
		if (!lifted.col.dataset.value) { cancel(true); return; }
		var card = lifted.card, values = { position: lifted.idx + 1 };
		values[lifted.col.dataset.field] = lifted.col.dataset.value;
		cancel(false);
		// The swap replaces the board, and the card that had focus with it: put focus back on the moved card once the new one is there.
		document.body.addEventListener("htmx:afterSettle", function refocus() {
			document.body.removeEventListener("htmx:afterSettle", refocus);
			var again = document.querySelector('[data-card][data-url="' + card.dataset.url + '"] a[href]');
			if (again) again.focus();
		});
		htmx.ajax("PATCH", card.dataset.url, { source: card, target: "#machine-body", swap: "innerHTML", values: values });
	}
	function cancel(refocus) {
		var card = lifted && lifted.card;
		lifted = null;
		clear();
		refuse(null);
		status("");
		if (refocus && card && card.isConnected) { var a = card.querySelector("a[href]"); if (a) a.focus(); }
	}
	// The close mark of a card's edit panel: a <details> has no button of its own that closes it.
	document.addEventListener("click", function (e) {
		var close = e.target.closest && e.target.closest("[data-card-close]");
		if (close) close.closest("details").open = false;
	});
	// The title in a card's edit panel saves on change, so Escape puts back what was last saved before it closes the panel.
	document.addEventListener("focusin", function (e) {
		if (e.target.matches && e.target.matches("[data-card] details input[type=text]")) e.target.dataset.was = e.target.value;
	});
	document.addEventListener("change", function (e) {
		if (e.target.matches && e.target.matches("[data-card] details input[type=text]")) e.target.dataset.was = e.target.value;
	}, true);
	document.addEventListener("keydown", function (e) {
		var panel = e.key === "Escape" && e.target.closest && e.target.closest("[data-card] details[open]");
		if (panel) {
			if (e.target.dataset.was !== undefined) e.target.value = e.target.dataset.was;
			panel.open = false;
			return;
		}
		var card = e.target.closest && e.target.closest("[data-card]");
		if (!lifted) {
			if (e.key !== " " || !card || card.getAttribute("draggable") === null || e.target.closest("details") || !e.target.matches("a[href]")) return;
			var col = card.closest("[data-board-column]");
			if (!col) return;
			e.preventDefault();
			var cards = Array.prototype.filter.call(col.querySelectorAll("[data-card]"), function (c) { return c !== card; });
			var before = Array.prototype.indexOf.call(col.querySelectorAll("[data-card]"), card);
			lifted = { card: card, col: col, idx: Math.min(before, cards.length), from: col.getAttribute("aria-label") };
			refuse(card);
			show();
			return;
		}
		if (e.key === "Escape") { e.preventDefault(); cancel(true); return; }
		if (e.key === " " || e.key === "Enter") { e.preventDefault(); drop(); return; }
		var cols = columns(), at = cols.indexOf(lifted.col);
		var inCol = Array.prototype.filter.call(lifted.col.querySelectorAll("[data-card]"), function (c) { return c !== lifted.card; }).length;
		if (e.key === "ArrowUp") lifted.idx = Math.max(0, lifted.idx - 1);
		else if (e.key === "ArrowDown") lifted.idx = Math.min(inCol, lifted.idx + 1);
		else if (e.key === "ArrowLeft" && at === -1 && cols.length) { lifted.col = cols[cols.length - 1]; lifted.idx = Math.min(lifted.idx, lifted.col.querySelectorAll("[data-card]").length); }
		else if (e.key === "ArrowRight" && at === -1) { return; }
		else if (e.key === "ArrowLeft" && at > 0) { lifted.col = cols[at - 1]; lifted.idx = Math.min(lifted.idx, lifted.col.querySelectorAll("[data-card]").length); }
		else if (e.key === "ArrowRight" && at < cols.length - 1) { lifted.col = cols[at + 1]; lifted.idx = Math.min(lifted.idx, lifted.col.querySelectorAll("[data-card]").length); }
		else return;
		e.preventDefault();
		show();
	});
	document.addEventListener("focusout", function (e) {
		if (lifted && e.target === lifted.card.querySelector("a[href]") && !(e.relatedTarget && lifted.card.contains(e.relatedTarget))) cancel(false);
	});
})();
