(() => {
  const section = document.getElementById('desktop-services');
  if (!section) return;
  let timer;
  async function refresh(force) {
    clearTimeout(timer);
    const button = section.querySelector('#desktop-refresh');
    button.disabled = true;
    try {
      const response = await fetch('/connections?desktop=' + (force ? 'refresh' : 'status'), {
        cache: 'no-store', signal: AbortSignal.timeout(10000)
      });
      if (!response.ok) throw new Error();
      const view = new DOMParser().parseFromString(await response.text(), 'text/html');
      const next = view.getElementById('desktop-services');
      if (!next) throw new Error();
      section.replaceChildren(...next.childNodes);
      const checking = section.querySelector('#desktop-refresh').disabled;
      timer = setTimeout(() => refresh(false), checking ? 500 : 30000);
    } catch {
      section.querySelector('#desktop-checked').textContent = '更新失败，请重试';
      button.disabled = false;
    }
  }
  section.addEventListener('click', event => {
    if (event.target.closest('#desktop-refresh')) refresh(true);
  });
  if (section.querySelector('#desktop-refresh').disabled) refresh(false);
  else timer = setTimeout(() => refresh(false), 30000);
})();
