(function () {
	if (window.parent === window) return;
	// A picture of the page, never a way to change it: no write leaves the preview, whichever gesture asks (a form, a drag, a key, an htmx request).
	document.addEventListener("htmx:beforeRequest", function (e) { e.preventDefault(); }, true);
	["dragstart", "drop", "keydown", "change"].forEach(function (type) {
		document.addEventListener(type, function (e) { e.stopImmediatePropagation(); if (type !== "keydown") e.preventDefault(); }, true);
	});
	HTMLFormElement.prototype.submit = function () {};
	document.addEventListener("click", function (e) {
		var hit = e.target.closest("[data-node-path]");
		e.preventDefault();
		if (hit && window.parent !== window) window.parent.postMessage({ menataNode: hit.getAttribute("data-node-path") }, location.origin);
	}, true);
	document.addEventListener("submit", function (e) { e.preventDefault(); }, true);
	// The part being read (`?pick=`) is outlined, so the builder's Settings and the picture say the same thing.
	var pick = new URLSearchParams(location.search).get("pick");
	if (pick) {
		document.querySelectorAll("[data-node-path]").forEach(function (el) {
			if (el.getAttribute("data-node-path") !== pick) return;
			(el.classList.contains("contents") ? Array.prototype.slice.call(el.children) : [el]).forEach(function (c) {
				c.style.outline = "2px solid var(--color-accent)";
				c.style.outlineOffset = "2px";
			});
		});
	}
})();
