(() => {
  const list = document.querySelector('#projects');
  const search = document.querySelector('.project-tools input');
  const rows = [...list.querySelectorAll('.project-permission')];
  const filter = () => {
    const text = search.value.trim().toLowerCase();
    for (const row of rows) {
      const values = [...row.querySelectorAll('.service-heading, dd')];
      row.hidden = !values.some(el => el.textContent.toLowerCase().includes(text));
    }
    list.querySelector('.no-project-results').hidden = !rows.length || rows.some(row => !row.hidden);
  };
  search.hidden = !rows.length;
  search.addEventListener('input', filter);
  list.addEventListener('reset', event => {
    const editor = event.target.closest('details');
    editor.open = false;
    editor.querySelector('summary').focus();
  });
  list.addEventListener('submit', async event => {
    event.preventDefault();
    const form = event.target;
    const row = form.closest('article');
    const toggle = form.matches('.permission-form');
    const message = row.querySelector('.project-feedback');
    const payload = new URLSearchParams(new FormData(form));
    const controls = form.querySelectorAll('button,input,textarea');
    controls.forEach(el => el.disabled = true);
    message.textContent = '';
    try {
      const res = await fetch(form.getAttribute('action'), { method: 'POST', body: payload, cache: 'no-store' });
      if (!res.ok || !res.redirected) throw new Error();
      const doc = new DOMParser().parseFromString(await res.text(), 'text/html');
      const updated = doc.getElementById(row.id);
      if (!updated || updated.querySelector('[name=key]')?.value !== row.querySelector('[name=key]')?.value) throw new Error();
      if (toggle) {
        const saved = updated.querySelector('.permission-form');
        if (saved.elements.allowed.value === payload.get('allowed')) throw new Error();
        const restore = form.contains(document.activeElement) || document.activeElement === document.body;
        form.replaceWith(saved);
        if (restore) saved.querySelector('button').focus({preventScroll:true});
        const count = list.querySelectorAll('[aria-checked=true]').length;
        document.querySelector('#allowed-count').textContent = count + ' 个允许新建会话';
      } else {
        row.querySelector('dl').replaceWith(updated.querySelector('dl'));
        row.querySelector('details').replaceWith(updated.querySelector('details'));
        row.querySelector('summary').focus({preventScroll:true});
        message.textContent = '已保存';
        setTimeout(() => { if (message.textContent === '已保存') message.textContent = ''; }, 2000);
        filter();
      }
    } catch {
      message.textContent = '未能确认保存结果，请刷新项目后核对。';
    } finally {
      controls.forEach(el => el.disabled = false);
    }
  });
})();
