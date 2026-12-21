(function () {
  const root = document.querySelector("[data-pair-expires]");
  if (!root) return;
  const expires = Number(root.getAttribute("data-pair-expires"));
  const pending = root.getAttribute("data-pair-pending") || "";
  const clock = document.getElementById("pair-remaining");

  function remaining() {
    return Math.max(0, expires - Math.floor(Date.now() / 1000));
  }

  function tick() {
    const left = remaining();
    if (clock) {
      clock.textContent = left > 0 ? " 剩余 " + left + " 秒。" : " 配对已过期。";
    }
    if (left <= 0) location.reload();
  }

  tick();
  setInterval(tick, 1000);
  setInterval(async function () {
    try {
      const response = await fetch("/pair-status", { cache: "no-store" });
      if (!response.ok) return;
      const data = await response.json();
      if ((data.pending || "") !== pending || data.expired) location.reload();
    } catch (_) {}
  }, 2000);

  const copy = document.getElementById("copy-invite");
  const input = document.getElementById("pair-link");
  if (copy && input) {
    copy.addEventListener("click", async function () {
      try {
        await navigator.clipboard.writeText(input.textContent || "");
        copy.textContent = "已复制";
      } catch (_) {
        const range = document.createRange();
        range.selectNodeContents(input);
        const selection = window.getSelection();
        selection.removeAllRanges();
        selection.addRange(range);
      }
    });
  }

  const code = document.getElementById("pair-code");
  if (code && pending) code.focus();
})();
