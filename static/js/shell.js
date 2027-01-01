function notify(msg) {
	var box = document.getElementById("htmx-error");
	if (!box) {
		box = document.getElementById("htmx-error-template").content.firstElementChild.cloneNode(true);
		box.id = "htmx-error";
		box.addEventListener("click", function () { box.hidden = true; });
		document.body.appendChild(box);
	}
	box.textContent = msg;
	box.hidden = false;
	clearTimeout(box._t);
	box._t = setTimeout(function () { box.hidden = true; }, 8000);
}
document.addEventListener("htmx:responseError", function (e) {
	var xhr = e.detail.xhr;
	notify(xhr.status >= 500
		? "Something went wrong on our side. Please try again."
		: (xhr.responseText || "").trim().slice(0, 300) || "That request was refused.");
});
// Money is typed with the Workspace's marks: thousands are grouped as the digits are typed, the decimals stop at two, a
// control left with digits is padded to two decimals, and the request carries the plain decimal ("1234567.50") whatever
// the marks are. The value the server draws is already that plain decimal, which this reads once and writes in the marks.
function moneyParts(el, fromServer) {
	var v = el.value, d = el.dataset.decimal, mark = fromServer ? "." : d;
	var neg = v.trim().charAt(0) === "-", i = v.indexOf(mark);
	return {
		neg: neg,
		whole: (i < 0 ? v : v.slice(0, i)).replace(/\D/g, "").replace(/^0+(?=\d)/, ""),
		frac: i < 0 ? null : v.slice(i + mark.length).replace(/\D/g, "").slice(0, 2)
	};
}
function moneyText(el, p, pad) {
	var frac = p.frac;
	if (pad && (p.whole || frac)) { frac = ((frac || "") + "00").slice(0, 2); }
	var whole = (p.whole || (frac !== null ? "0" : "")).replace(/\B(?=(\d{3})+(?!\d))/g, el.dataset.thousands);
	return (p.neg && (whole || frac) ? "-" : "") + whole + (frac !== null ? el.dataset.decimal + frac : "");
}
function moneyPlain(el) {
	var p = moneyParts(el, false);
	if (!p.whole && !p.frac) { return ""; }
	return (p.neg ? "-" : "") + (p.whole || "0") + (p.frac ? "." + p.frac : "");
}
function moneyReady(root) {
	(root || document).querySelectorAll("input[data-money]:not([data-ready])").forEach(function (el) {
		el.dataset.ready = "1";
		if (el.value !== "") { el.value = moneyText(el, moneyParts(el, true), true); }
	});
}
// A Field asked only while another holds a value (`show_when:`): its wrapper carries data-show-when-name / data-show-when; it is shown, and its
// controls enabled so they are sent and judged, only while the named control of the same form holds the value.
function showWhenApply(w) {
	var form = w.closest("form"), c = form ? form.elements[w.dataset.showWhenName] : null;
	var on = !!c && c.value === w.dataset.showWhen;
	w.hidden = !on;
	w.querySelectorAll("input, select, textarea").forEach(function (x) { x.disabled = !on; });
}
function showWhenReady(root) { (root || document).querySelectorAll("[data-show-when-name]").forEach(showWhenApply); }
document.addEventListener("DOMContentLoaded", function () { showWhenReady(); });
document.addEventListener("htmx:load", function (e) { showWhenReady(e.target); });
document.addEventListener("change", function (e) {
	var el = e.target, form = el.form;
	if (form && el.name) { form.querySelectorAll("[data-show-when-name]").forEach(function (w) { if (w.dataset.showWhenName === el.name) { showWhenApply(w); } }); }
});
document.addEventListener("DOMContentLoaded", function () { moneyReady(); });
document.addEventListener("htmx:load", function (e) { moneyReady(e.target); });
document.addEventListener("input", function (e) {
	var el = e.target;
	if (!el.matches || !el.matches("input[data-money]")) { return; }
	var before = el.value.slice(0, el.selectionStart || 0);
	var left = (before.match(/\d/g) || []).length, atEnd = el.selectionStart === el.value.length;
	el.value = moneyText(el, moneyParts(el, false), false);
	var at = el.value.length, seen = 0;
	if (!atEnd) {
		at = 0;
		while (at < el.value.length && seen < left) { if (/\d/.test(el.value.charAt(at))) { seen++; } at++; }
	}
	el.setSelectionRange(at, at);
});
document.addEventListener("focusout", function (e) {
	var el = e.target;
	if (el.matches && el.matches("input[data-money]") && el.value !== "") { el.value = moneyText(el, moneyParts(el, false), true); }
});
document.addEventListener("htmx:configRequest", function (e) {
	var form = e.detail.elt && e.detail.elt.querySelectorAll ? e.detail.elt : null;
	if (!form) { return; }
	form.querySelectorAll("input[data-money][name]").forEach(function (el) { e.detail.parameters[el.name] = moneyPlain(el); });
});
// A dialog (a Popover that holds a form) is closed on purpose: its Cancel and its close mark carry data-popover-close, and Escape
// closes whatever is open. A tap outside never does, since that would throw away what was typed in a half-filled form.
document.addEventListener("click", function (e) {
	var b = e.target.closest ? e.target.closest("[data-popover-close]") : null;
	var d = b ? b.closest("details") : null;
	if (d) { d.open = false; }
});
// A menu holds nothing typed, so a tap anywhere outside closes it (a dialog stays: see above). Read in the capture phase, before
// another handler can replace what was tapped and make it look as if it had been outside.
document.addEventListener("click", function (e) {
	document.querySelectorAll("details[data-popover-menu][open]").forEach(function (d) {
		if (!d.contains(e.target)) { d.open = false; }
	});
}, true);
// Escape closes the innermost open one: a dialog opened from inside a menu is dismissed and the menu stays under it, so a person who
// pressed it to leave the form is not also thrown out of the menu.
document.addEventListener("keydown", function (e) {
	if (e.key !== "Escape") { return; }
	document.querySelectorAll("details[data-popover][open]").forEach(function (d) {
		if (!d.querySelector("details[data-popover][open]")) { d.open = false; }
	});
});
// One table row is edited at a time: when a row's editor has been drawn, every other open row editor is put back with its own
// Cancel (the row it was). An editor's tr carries data-row-editor and its Cancel data-row-cancel; the swap's target keeps its id,
// which finds the new row after an outerHTML swap.
document.addEventListener("htmx:afterSwap", function (e) {
	var id = e.detail && e.detail.target && e.detail.target.id;
	var row = id ? document.getElementById(id) : null;
	if (!row || !row.matches("tr[data-row-editor]")) { return; }
	document.querySelectorAll("tr[data-row-editor]").forEach(function (o) {
		var cancel = o !== row ? o.querySelector("[data-row-cancel]") : null;
		if (cancel) { cancel.click(); }
	});
});
// A dialog that has opened takes the focus into its first control, so typing starts at once and a keyboard user is not left on
// the trigger behind it. (`toggle` does not bubble, hence the capture.)
document.addEventListener("toggle", function (e) {
	var d = e.target;
	// One popover open at a time: opening one closes every other, except the menu it was opened from and anything opened from it.
	if (d.matches && d.matches("details[data-popover][open]")) {
		document.querySelectorAll("details[data-popover][open]").forEach(function (o) {
			if (o !== d && !o.contains(d) && !d.contains(o)) { o.open = false; }
		});
	}
	if (!d.matches || !d.matches("details[data-popover][open]") || !d.querySelector("[role=dialog]")) { return; }
	var first = d.querySelector("[role=dialog] input:not([type=hidden]), [role=dialog] select, [role=dialog] textarea");
	if (first) { first.focus(); }
}, true);
// A form the browser holds back for a required control left empty sends nothing, so no response says why: the
// bubble shows on one control, perhaps off screen. Say it once, and bring that control into view.
document.addEventListener("htmx:validation:halted", function (e) {
	var form = e.target;
	var bad = form.querySelectorAll(":invalid");
	var left = bad.length, el = bad[0];
	notify(left > 1 ? left + " required fields are still empty. Fill them in, then save." : "A required field is still empty. Fill it in, then save.");
	if (el && el.scrollIntoView) { el.scrollIntoView({ block: "center" }); }
});
