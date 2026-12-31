// The assistant takes up to a minute to answer: lock the form that was sent, so it is not sent twice, and say it is working. A field that
// arrives already filled (an idea carried from another screen) is sent at once. readonly, not disabled: a disabled field is not sent.
(function () {
	var form = document.querySelector("form[data-send-once]");
	if (!form) return;
	var field = form.querySelector("input[name=message]"), send = form.querySelector("button[type=submit]");
	form.addEventListener("submit", function () {
		send.disabled = true;
		field.readOnly = true;
		send.textContent = send.dataset.sending;
		var note = document.querySelector("[data-thinking]");
		if (note) note.classList.remove("hidden");
	});
	if (field.value !== "") form.requestSubmit();
})();
