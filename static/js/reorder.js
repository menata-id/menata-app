(function () {
	if (window.menataReorder) return;
	window.menataReorder = true;
	var dragged = null;
	function rows(row) { return Array.prototype.slice.call(row.parentNode.children); }
	// The look of the row a drop would land on is the list's own (`data-reorder-over`, drawn through the Theme's readers).
	function look(row) { return row.parentNode.dataset.reorderOver.split(" "); }
	function clear() {
		document.querySelectorAll("[data-reorder-url]").forEach(function (r) { r.classList.remove.apply(r.classList, look(r)); });
	}
	document.addEventListener("pointerdown", function (e) {
		var grip = e.target.closest && e.target.closest("[data-reorder-grip]");
		if (grip) grip.closest("[data-reorder-url]").draggable = true;
	});
	document.addEventListener("dragstart", function (e) {
		var row = e.target.closest && e.target.closest("[data-reorder-url]");
		if (!row || !row.draggable) return;
		dragged = row;
		e.dataTransfer.effectAllowed = "move";
		e.dataTransfer.setData("text/plain", row.dataset.reorderUrl);
		setTimeout(function () { row.classList.add("opacity-40"); }, 0);
	});
	document.addEventListener("dragover", function (e) {
		if (!dragged) return;
		var over = e.target.closest("[data-reorder-url]");
		if (!over || over === dragged || over.parentNode !== dragged.parentNode) return;
		e.preventDefault();
		e.dataTransfer.dropEffect = "move";
		clear();
		over.classList.add.apply(over.classList, look(over));
	});
	document.addEventListener("drop", function (e) {
		if (!dragged) return;
		var over = e.target.closest("[data-reorder-url]");
		if (!over || over === dragged || over.parentNode !== dragged.parentNode) return;
		e.preventDefault();
		var row = dragged;
		clear();
		htmx.ajax("POST", row.dataset.reorderUrl + "/move?to=" + (rows(over).indexOf(over) + 1), { source: row, swap: "none" });
	});
	document.addEventListener("dragend", function () {
		if (dragged) { dragged.classList.remove("opacity-40"); dragged.draggable = false; }
		dragged = null;
		clear();
	});
	document.addEventListener("keydown", function (e) {
		var grip = e.target.closest && e.target.closest("[data-reorder-grip]");
		if (!grip || (e.key !== "ArrowUp" && e.key !== "ArrowDown")) return;
		e.preventDefault();
		var row = grip.closest("[data-reorder-url]");
		htmx.ajax("POST", row.dataset.reorderUrl + "/move?direction=" + (e.key === "ArrowUp" ? "up" : "down"), { source: row, swap: "none" });
	});
})();
