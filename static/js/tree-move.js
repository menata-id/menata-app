(function () {
	if (window.menataTreeMove) return;
	window.menataTreeMove = true;
	var dragged = null, shown = null;
	function nav(el) { return el.closest("nav[data-tree-into]"); }
	function place(el, e) {
		if (el.dataset.treeOnto.indexOf("group:") === 0) return "into";
		var r = el.getBoundingClientRect();
		if (e.clientX - r.left > 56) return "into";
		return (e.clientY - r.top) / (r.height || 1) < 0.5 ? "before" : "after";
	}
	function clear() {
		if (!shown) return;
		var n = nav(shown.el);
		if (n) ["into", "before", "after"].forEach(function (k) { shown.el.classList.remove.apply(shown.el.classList, n.dataset["tree" + k[0].toUpperCase() + k.slice(1)].split(" ")); });
		shown = null;
	}
	document.addEventListener("dragstart", function (e) {
		var row = e.target.closest && e.target.closest("[data-tree-move]");
		if (!row || !nav(row)) return;
		dragged = row;
		e.dataTransfer.effectAllowed = "move";
		e.dataTransfer.setData("text/plain", row.dataset.treeMove);
		setTimeout(function () { row.classList.add("opacity-40"); }, 0);
	});
	document.addEventListener("dragover", function (e) {
		if (!dragged) return;
		var over = e.target.closest && e.target.closest("[data-tree-onto]");
		if (!over || over === dragged || dragged.contains(over) || nav(over) !== nav(dragged)) return;
		e.preventDefault();
		e.dataTransfer.dropEffect = "move";
		var p = place(over, e);
		if (shown && shown.el === over && shown.place === p) return;
		clear();
		over.classList.add.apply(over.classList, nav(over).dataset["tree" + p[0].toUpperCase() + p.slice(1)].split(" "));
		shown = { el: over, place: p };
	});
	document.addEventListener("drop", function (e) {
		if (!dragged) return;
		var over = e.target.closest && e.target.closest("[data-tree-onto]");
		if (!over || over === dragged || dragged.contains(over) || nav(over) !== nav(dragged)) return;
		e.preventDefault();
		var row = dragged, p = place(over, e), onto = over.dataset.treeOnto;
		clear();
		htmx.ajax("POST", row.dataset.treeMove, { source: row, swap: "none", values: { onto: onto, place: p } });
	});
	document.addEventListener("dragend", function () {
		if (dragged) dragged.classList.remove("opacity-40");
		dragged = null;
		clear();
	});
})();
