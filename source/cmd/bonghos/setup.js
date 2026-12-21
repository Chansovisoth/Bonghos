const form = document.querySelector("form");
const feedback = document.getElementById("feedback");
const password = form.elements.password;
const repeat = form.elements.repeat;
if (repeat) {
  const validate = () => repeat.setCustomValidity(repeat.value === password.value ? "" : "Passwords do not match.");
  repeat.addEventListener("input", validate);
  password.addEventListener("input", validate);
}

const code = form.elements.code;
if (code) {
  const cells = form.querySelector(".otp-wrap");
  cells.hidden = false;
  code.classList.add("otp-input");
  code.addEventListener("input", () => {
    code.value = code.value.replace(/\D/g, "").slice(0, 6);
    cells.classList.remove("error");
    Array.from(cells.children).forEach((cell, i) => { cell.textContent = code.value[i] || ""; });
  });
  code.focus();
}

for (const button of form.querySelectorAll("[data-copy]")) {
  button.addEventListener("click", async () => {
    const target = document.getElementById(button.dataset.copy);
    try {
      await navigator.clipboard.writeText(target.textContent.trim());
      feedback.textContent = button.dataset.copy === "codes" ? "Recovery codes copied." : "Authenticator secret copied.";
    } catch {
      const range = document.createRange();
      range.selectNodeContents(target);
      const selection = window.getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
      feedback.textContent = "Text selected. Use your device’s copy command.";
    }
  });
}

// The listener shuts down on completion. Keep the already loaded theme and
// remove all recovery material before the panel opens in the browser.
if (document.getElementById("codes")) {
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const button = form.querySelector("[value=done]");
    button.disabled = true;
    try {
      const response = await fetch(location.pathname, { method: "POST", body: new URLSearchParams({ step: "done" }) });
      if (!response.ok) throw new Error();
      const title = document.createElement("h1");
      title.className = "activation-title";
      title.textContent = "Setup complete";
      const message = document.createElement("p");
      message.className = "muted activation-intro";
      message.textContent = "Opening Bonghos… You can close this tab.";
      form.replaceChildren(form.querySelector(".brand"), title, message);
    } catch {
      button.disabled = false;
      feedback.textContent = "Could not reach setup. Open Bonghos again if the panel hasn’t started.";
    }
  });
}
