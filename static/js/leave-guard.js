(function () {
	var dialog = document.getElementById("menata-leave-guard");
	if (!dialog || typeof dialog.showModal !== "function") return;
	var edited = new Set();
	function writeForm(el) {
		var form = el.form || el.closest("form");
		if (!form || form.closest("#menata-leave-guard") || el.type === "hidden") return null;
		if ((form.getAttribute("method") || "").toLowerCase() === "post") return form;
		for (var i = 0; i < form.attributes.length; i++) {
			if (/^(hx|data-hx)-(post|put|patch|delete)$/.test(form.attributes[i].name)) return form;
		}
		return null;
	}
	function touched(e) {
		if (!e.isTrusted) return;
		var form = writeForm(e.target);
		if (form) edited.add(form);
	}
	document.addEventListener("input", touched);
	document.addEventListener("change", touched);
	document.addEventListener("submit", function (e) { edited.delete(e.target); }, true);
	function unsaved() {
		var found = false;
		edited.forEach(function (form) {
			if (form.isConnected) found = true; else edited.delete(form);
		});
		return found;
	}
	document.addEventListener("click", function (e) {
		if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
		var link = e.target.closest("a[data-leave-guard]");
		if (!link || !unsaved()) return;
		e.preventDefault();
		document.querySelectorAll("[popover]").forEach(function (p) {
			try { if (p.matches(":popover-open")) p.hidePopover(); } catch (err) {}
		});
		dialog.showModal();
	});
})();
