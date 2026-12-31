(function () {
	if (window.menataFrameListener) return;
	window.menataFrameListener = true;
	window.addEventListener("message", function (e) {
		var frame = document.querySelector("iframe[data-frame-query]");
		if (e.origin !== location.origin || !frame || e.source !== frame.contentWindow || !e.data || typeof e.data.menataNode !== "string") return;
		var next = new URL(location.href);
		next.searchParams.set(frame.getAttribute("data-frame-query"), e.data.menataNode);
		location.href = next.toString();
	});
})();
