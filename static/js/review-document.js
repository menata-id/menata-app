(function () {
	document.addEventListener("click", function (e) {
		var trigger = e.target.closest(".sig-approve-trigger");
		if (trigger) {
			var modal = document.getElementById(trigger.dataset.modal);
			if (modal) modal.showModal();
			return;
		}
		var cancel = e.target.closest(".sig-modal-cancel");
		if (cancel) {
			cancel.closest("dialog").close();
			return;
		}
		var clear = e.target.closest(".sig-modal-clear");
		if (clear) {
			var canvas = clear.closest("dialog").querySelector(".sig-modal-canvas");
			canvas.getContext("2d").clearRect(0, 0, canvas.width, canvas.height);
		}
	});

	document.addEventListener("submit", function (e) {
		var submitter = e.submitter;
		if (!submitter || !submitter.classList.contains("sig-modal-approve")) return;
		var dialog = submitter.closest("dialog");
		var canvas = dialog.querySelector(".sig-modal-canvas");
		dialog.querySelector(".sig-modal-image").value = canvas.toDataURL("image/png");
	}, true);

	var drawing = false, lastX = 0, lastY = 0;
	document.addEventListener("pointerdown", function (e) {
		var canvas = e.target.closest(".sig-modal-canvas");
		if (!canvas) return;
		drawing = true;
		var rect = canvas.getBoundingClientRect();
		// The bitmap has a fixed size and the element is width: 100%, so on a narrow screen one CSS pixel is
		// not one bitmap pixel; scale, or the ink lands away from the pointer (measured: 28% off at 360px).
		lastX = (e.clientX - rect.left) * canvas.width / rect.width;
		lastY = (e.clientY - rect.top) * canvas.height / rect.height;
		canvas.setPointerCapture(e.pointerId);
	});
	document.addEventListener("pointermove", function (e) {
		if (!drawing) return;
		var canvas = e.target.closest(".sig-modal-canvas");
		if (!canvas) return;
		var rect = canvas.getBoundingClientRect();
		var x = (e.clientX - rect.left) * canvas.width / rect.width;
		var y = (e.clientY - rect.top) * canvas.height / rect.height;
		var ctx = canvas.getContext("2d");
		ctx.strokeStyle = "#1a1a1a";
		ctx.lineWidth = 2;
		ctx.lineCap = "round";
		ctx.beginPath();
		ctx.moveTo(lastX, lastY);
		ctx.lineTo(x, y);
		ctx.stroke();
		lastX = x;
		lastY = y;
	});
	document.addEventListener("pointerup", function () { drawing = false; });
})();
