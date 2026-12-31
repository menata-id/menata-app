// The approver steps of the submit form: move a step up or down, or remove it, before anything is sent. One delegated listener, since the
// rows are added and replaced by htmx. Which picker a row shows is CSS, not script.
(function () {
	if (window.menataApprovers) return;
	window.menataApprovers = true;
	document.addEventListener("click", function (e) {
		var button = e.target.closest && e.target.closest("[data-step]");
		var row = button && button.closest(".approver-row");
		if (!row) return;
		var before = row.previousElementSibling, after = row.nextElementSibling;
		if (button.dataset.step === "remove") row.remove();
		else if (button.dataset.step === "up" && before && before.matches(".approver-row")) before.before(row);
		else if (button.dataset.step === "down" && after && after.matches(".approver-row")) after.after(row);
	});
})();
