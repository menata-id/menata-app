(function () {
	if (window.menataPlacement) return;
	window.menataPlacement = true;
	// A saved placement re-draws the panel and the boxes. Only a write counts: the re-draw's own GET must not ask for another.
	document.addEventListener("htmx:afterRequest", function (e) {
		var body = e.target.closest && e.target.closest("#sig-body");
		if (body && e.detail.successful && e.detail.requestConfig.verb !== "get") htmx.trigger(body, "placement-saved");
	});
	var dragging = null, mode = "", offX = 0, offY = 0, sigAspect = 1;
	document.addEventListener("pointerdown", function (e) {
		var marker = e.target.closest(".sig-marker");
		if (!marker || !marker.closest("form")) return;
		var box = marker.getBoundingClientRect();
		mode = e.target.closest(".sig-resize") ? "resize" : "move";
		offX = e.clientX - (box.left + box.width / 2);
		offY = e.clientY - (box.top + box.height / 2);
		sigAspect = box.width / box.height;
		dragging = marker;
		marker.setPointerCapture(e.pointerId);
		e.preventDefault();
	});
	document.addEventListener("pointermove", function (e) {
		if (!dragging) return;
		var canvas = dragging.closest(".sig-canvas");
		var form = dragging.closest("form");
		if (!canvas || !form) return;
		var rect = canvas.getBoundingClientRect();
		if (mode === "resize") {
			var box = dragging.getBoundingClientRect();
			var halfW = Math.abs(e.clientX - (box.left + box.width / 2));
			var halfH = Math.abs(e.clientY - (box.top + box.height / 2));
			var px = 2 * Math.max(halfW, halfH * sigAspect);
			var w = Math.round(Math.min(100, Math.max(5, (px / rect.width) * 100)));
			dragging.style.width = w + "%";
			form.querySelector(".sig-w-input").value = w;
			return;
		}
		var x = Math.min(100, Math.max(0, ((e.clientX - offX - rect.left) / rect.width) * 100));
		var y = Math.min(100, Math.max(0, ((e.clientY - offY - rect.top) / rect.height) * 100));
		dragging.style.left = x + "%";
		dragging.style.top = y + "%";
		form.querySelector(".sig-x-input").value = x.toFixed(1);
		form.querySelector(".sig-y-input").value = y.toFixed(1);
	});
	document.addEventListener("pointerup", function () {
		if (!dragging) return;
		var form = dragging.closest("form");
		if (form) form.requestSubmit();
		dragging = null;
	});
})();
