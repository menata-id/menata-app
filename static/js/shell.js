// The shell's script, on every page. One part per feature: its functions first, then the events it listens for, all collected
// in listen() at the end. Nothing is a global, every listener is delegated from document (htmx replaces content), and a
// part finds its elements by data attributes or ids, never by a style class.
(function () {
	if (window.menataShell) return;
	window.menataShell = true;

	// ---- Notice: one line at the foot of the page, for an answer the page would otherwise swallow. ----
	function noticeBox() {
		var box = document.getElementById("htmx-error");
		if (box) return box;
		box = document.getElementById("htmx-error-template").content.firstElementChild.cloneNode(true);
		box.id = "htmx-error";
		box.addEventListener("click", function () { box.hidden = true; });
		return box;
	}
	function notify(message) {
		var box = noticeBox();
		// An open dialog leaves the rest of the page inert and under its shade, so the notice is drawn inside it.
		var host = document.querySelector("dialog:modal") || document.body;
		if (box.parentNode !== host) host.appendChild(box);
		box.textContent = message;
		box.hidden = false;
		clearTimeout(box._timer);
		box._timer = setTimeout(function () { box.hidden = true; }, 8000);
	}
	function onRefused(e) {
		var xhr = e.detail.xhr;
		notify(xhr.status >= 500
			? "Something went wrong on our side. Please try again."
			: (xhr.responseText || "").trim().slice(0, 300) || "That request was refused.");
	}
	// A form the browser holds back for a required control left empty sends nothing, so no response says why: the
	// bubble shows on one control, perhaps off screen. Say it once, and bring that control into view.
	function onHalted(e) {
		var bad = e.target.querySelectorAll(":invalid");
		notify(bad.length > 1
			? bad.length + " required fields are still empty. Fill them in, then save."
			: "A required field is still empty. Fill it in, then save.");
		if (bad[0]) bad[0].scrollIntoView({ block: "center" });
	}

	// ---- Money: typed with the Workspace's marks, sent as a plain decimal ("1234567.50"). ----
	// Thousands are grouped as the digits are typed, the decimals stop at two, and a control left with digits is padded to
	// two decimals. The value the server draws is already the plain decimal, read once and written in the marks.
	function moneyParts(el, fromServer) {
		var v = el.value, mark = fromServer ? "." : el.dataset.decimal;
		var i = v.indexOf(mark);
		return {
			neg: v.trim().charAt(0) === "-",
			whole: (i < 0 ? v : v.slice(0, i)).replace(/\D/g, "").replace(/^0+(?=\d)/, ""),
			frac: i < 0 ? null : v.slice(i + mark.length).replace(/\D/g, "").slice(0, 2)
		};
	}
	function moneyText(el, parts, pad) {
		var frac = parts.frac;
		if (pad && (parts.whole || frac)) frac = ((frac || "") + "00").slice(0, 2);
		var whole = (parts.whole || (frac !== null ? "0" : "")).replace(/\B(?=(\d{3})+(?!\d))/g, el.dataset.thousands);
		return (parts.neg && (whole || frac) ? "-" : "") + whole + (frac !== null ? el.dataset.decimal + frac : "");
	}
	function moneyPlain(el) {
		var p = moneyParts(el, false);
		if (!p.whole && !p.frac) return "";
		return (p.neg ? "-" : "") + (p.whole || "0") + (p.frac ? "." + p.frac : "");
	}
	function moneyReady(root) {
		root.querySelectorAll("input[data-money]:not([data-ready])").forEach(function (el) {
			el.dataset.ready = "1";
			if (el.value !== "") el.value = moneyText(el, moneyParts(el, true), true);
		});
	}
	function isMoney(el) { return !!el.matches && el.matches("input[data-money]"); }
	// The caret stays after the same digit it was after, wherever the marks moved to.
	function onMoneyInput(e) {
		var el = e.target;
		if (!isMoney(el)) return;
		var left = (el.value.slice(0, el.selectionStart || 0).match(/\d/g) || []).length;
		var atEnd = el.selectionStart === el.value.length;
		el.value = moneyText(el, moneyParts(el, false), false);
		var at = el.value.length, seen = 0;
		if (!atEnd) {
			at = 0;
			while (at < el.value.length && seen < left) { if (/\d/.test(el.value.charAt(at))) seen++; at++; }
		}
		el.setSelectionRange(at, at);
	}
	function onMoneyLeave(e) {
		var el = e.target;
		if (isMoney(el) && el.value !== "") el.value = moneyText(el, moneyParts(el, false), true);
	}
	function onMoneySend(e) {
		var form = e.detail.elt;
		if (!form || !form.querySelectorAll) return;
		form.querySelectorAll("input[data-money][name]").forEach(function (el) { e.detail.parameters[el.name] = moneyPlain(el); });
	}

	// ---- show_when: a Field asked only while another holds a value. ----
	// Its wrapper carries data-show-when-name / data-show-when; it is shown, and its controls enabled so they are sent and
	// judged, only while the named control of the same form holds the value.
	function showWhenApply(wrapper) {
		var form = wrapper.closest("form"), control = form ? form.elements[wrapper.dataset.showWhenName] : null;
		var on = !!control && control.value === wrapper.dataset.showWhen;
		wrapper.hidden = !on;
		wrapper.querySelectorAll("input, select, textarea").forEach(function (x) { x.disabled = !on; });
	}
	function showWhenReady(root) { root.querySelectorAll("[data-show-when-name]").forEach(showWhenApply); }
	function onShowWhenChange(e) {
		var el = e.target, form = el.form;
		if (!form || !el.name) return;
		form.querySelectorAll("[data-show-when-name]").forEach(function (w) { if (w.dataset.showWhenName === el.name) showWhenApply(w); });
	}

	// ---- Dialogs: the browser opens and closes them (`command`); here, the focus and older browsers. ----
	function focusFirstField(dialog) {
		var first = dialog.querySelector("input:not([type=hidden]), select, textarea");
		if (first) first.focus();
	}
	function onCommand(e) {
		var button = e.target.closest ? e.target.closest("button[commandfor]") : null;
		var dialog = button && document.getElementById(button.getAttribute("commandfor"));
		if (!dialog) return;
		var command = button.getAttribute("command");
		// A browser without `command` (before Safari 26.2) is given the same two gestures.
		if (!("commandForElement" in button)) {
			if (command === "show-modal" && !dialog.open) dialog.showModal();
			if (command === "close") dialog.close();
		}
		// After the click, so the dialog is open: typing starts at once.
		if (command === "show-modal") setTimeout(function () { focusFirstField(dialog); }, 0);
	}

	// ---- Rows: one table row is edited at a time. ----
	// When a row's editor has been drawn, every other open row editor is put back with its own Cancel. An editor's tr carries
	// data-row-editor and its Cancel data-row-cancel; the swap's target keeps its id, which finds the new row.
	function onRowSwapped(e) {
		var id = e.detail && e.detail.target && e.detail.target.id;
		var row = id ? document.getElementById(id) : null;
		if (!row || !row.matches("tr[data-row-editor]")) return;
		document.querySelectorAll("tr[data-row-editor]").forEach(function (other) {
			var cancel = other !== row ? other.querySelector("[data-row-cancel]") : null;
			if (cancel) cancel.click();
		});
	}

	function ready(root) {
		showWhenReady(root);
		moneyReady(root);
	}
	function listen() {
		document.addEventListener("DOMContentLoaded", function () { ready(document); });
		document.addEventListener("htmx:load", function (e) { ready(e.target); });
		document.addEventListener("htmx:responseError", onRefused);
		document.addEventListener("htmx:validation:halted", onHalted);
		document.addEventListener("htmx:configRequest", onMoneySend);
		document.addEventListener("htmx:afterSwap", onRowSwapped);
		document.addEventListener("input", onMoneyInput);
		document.addEventListener("focusout", onMoneyLeave);
		document.addEventListener("change", onShowWhenChange);
		document.addEventListener("click", onCommand);
	}
	listen();
})();
