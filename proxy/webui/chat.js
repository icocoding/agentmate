(() => {
  const root = document.querySelector('.chat-console');
  if (!root) return;
  const statusURL = root.dataset.chatStatus;
  const list = document.getElementById('chat-session-list');
  const messagesEl = document.getElementById('chat-messages');
  const head = document.querySelector('.chat-main-head');
  const form = document.getElementById('chat-composer');
  const prompt = document.getElementById('chat-prompt');
  const button = form ? form.querySelector('.chat-send') : null;
  const feedback = document.getElementById('chat-feedback');
  const fieldError = document.getElementById('chat-field-error');
  const search = document.getElementById('chat-search');
  const autoToggle = document.getElementById('chat-auto-refresh');
  const approvalBanner = document.getElementById('chat-approval-banner');
  const strip = document.getElementById('chat-status-strip');
  const sync = document.getElementById('chat-sync');
  const optsNote = document.getElementById('chat-opts-note');
  const liveEl = document.getElementById('chat-live');
  const jumpEl = document.getElementById('chat-jump');

  const labels = {
    running: '运行中', approval: '等待审批', input: '等待输入', idle: '空闲',
    desktop: '桌面使用中', not_loaded: '未加载', error: '出错', unavailable: '暂不可用'
  };
  const hostLabels = { dsh: 'DeepSeek Harness', codex: 'Codex' };
  const statusClass = s => s === 'running' || s === 'desktop' ? 'success' : (s === 'error' ? 'danger' : (s === 'approval' || s === 'input' ? 'warning' : ''));
  const text = (tag, value, cls) => {
    const el = document.createElement(tag);
    if (cls) el.className = cls;
    el.textContent = value || '';
    return el;
  };
  const keyOf = (p, t) => (p || '') + '::' + (t || '');
  const selected = () => ({ project: root.dataset.project || '', thread: root.dataset.thread || '' });
  const isCurrent = (project, thread) => project === (root.dataset.project || '') && thread === (root.dataset.thread || '');
  const store = (() => { try { return window.sessionStorage; } catch (e) { return null; } })();
  const draftKey = () => 'agma-draft:' + keyOf(root.dataset.project, root.dataset.thread);
  const highRisk = mode => ['full', 'custom', 'full-access', 'danger-full-access', 'unrestricted'].includes(mode);
  const announce = value => { if (liveEl) liveEl.textContent = value || ''; };
  const atBottom = () => messagesEl && messagesEl.scrollHeight - messagesEl.scrollTop - messagesEl.clientHeight < 120;

  function renderMarkdown(el) {
    const parser = (typeof window !== 'undefined' && window.marked) || (typeof marked !== 'undefined' && marked);
    if (!parser) return;
    const raw = el.getAttribute('data-raw') !== null ? el.getAttribute('data-raw') : (el.textContent || '');
    el.innerHTML = parser.parse(raw);
  }
  function setFeedback(kind, value) {
    if (!feedback) return;
    if (!kind) { feedback.hidden = true; feedback.removeAttribute('data-kind'); feedback.textContent = ''; return; }
    feedback.hidden = false;
    feedback.setAttribute('data-kind', kind);
    feedback.textContent = value;
  }
  function showFieldError(message) {
    if (!fieldError) return;
    if (!message) { fieldError.hidden = true; fieldError.textContent = ''; return; }
    fieldError.hidden = false;
    fieldError.textContent = message;
  }
  function setSubmitting(on) {
    if (button) {
      button.disabled = !!on;
      if (on) button.setAttribute('data-submitting', '1');
      else button.removeAttribute('data-submitting');
      const label = button.querySelector('span');
      if (label) label.textContent = on ? '提交中…' : '发送';
    }
    if (prompt) prompt.setAttribute('aria-busy', on ? 'true' : 'false');
  }
  function scrollToLatest() {
    if (!messagesEl) return;
    messagesEl.scrollTop = messagesEl.scrollHeight;
    if (jumpEl) jumpEl.hidden = true;
  }

  let snapshot = { tasks: [], selected: null, messages: [], settings: {} };
  let lastStamp = '';
  let messageStamp = '';
  let settingsStamp = '';
  let refreshing = false;
  let filter = 'all';

  const groups = [
    { id: 'attention', title: '需处理', match: s => s === 'approval' || s === 'input' || s === 'error' },
    { id: 'live', title: '运行中', match: s => s === 'running' || s === 'desktop' },
    { id: 'idle', title: '空闲', match: s => s === 'idle' },
    { id: 'all', title: '全部' }
  ];

  function renderStatusStrip(tasks) {
    if (!strip) return;
    const counts = { all: tasks.length };
    groups.forEach(g => { if (g.id !== 'all') counts[g.id] = tasks.filter(t => g.match(t.status)).length; });
    strip.replaceChildren();
    for (const g of groups) {
      const chip = document.createElement('button');
      chip.type = 'button';
      chip.className = 'chat-status-chip' + (filter === g.id ? ' is-active' : '');
      chip.dataset.filter = g.id;
      chip.setAttribute('aria-pressed', String(filter === g.id));
      chip.append(document.createTextNode(g.title));
      const b = document.createElement('b');
      b.textContent = String(counts[g.id]);
      chip.append(b);
      strip.append(chip);
    }
  }

  function renderList(tasks) {
    if (!list) return;
    list.replaceChildren();
    const query = (search && search.value || '').trim().toLowerCase();
    const current = selected();
    const active = groups.find(g => g.id === filter);
    const shown = tasks.filter(t => {
      if (active && active.match && !active.match(t.status)) return false;
      if (!query) return true;
      return [t.title, t.project, t.project_id, hostLabels[t.host] || t.host, labels[t.status] || t.status]
        .filter(Boolean).join(' ').toLowerCase().includes(query);
    });
    if (!shown.length) {
      list.append(text('p', tasks.length ? '没有符合当前筛选的会话。' : '暂无可观察的会话。', 'chat-empty-list'));
      return;
    }
    for (const task of shown) {
      const link = document.createElement('a');
      link.className = 'chat-session' + (task.project_id === current.project && task.thread_id === current.thread ? ' is-active' : '');
      link.href = '/chat?project=' + encodeURIComponent(task.project_id) + '&thread=' + encodeURIComponent(task.thread_id);
      link.dataset.project = task.project_id;
      link.dataset.thread = task.thread_id;
      link.dataset.search = [task.title, task.project, hostLabels[task.host] || task.host, labels[task.status] || task.status].join(' ');
      const top = document.createElement('div');
      top.className = 'chat-session-top';
      top.append(text('span', task.title || '新会话', 'chat-session-title'),
        text('span', labels[task.status] || task.status, 'status ' + statusClass(task.status)));
      link.append(top, text('div', (task.project || task.project_id) + ' · ' + (hostLabels[task.host] || task.host || 'Codex'), 'chat-session-meta'));
      list.append(link);
    }
  }

  function renderHead(task) {
    if (!head) return;
    const title = document.getElementById('chat-main-title');
    const meta = document.getElementById('chat-main-meta');
    const observe = document.getElementById('chat-observe-link');
    const refresh = document.getElementById('chat-refresh-link');
    if (title) title.textContent = task ? (task.title || '新会话') : '选择一个会话';
    if (meta) {
      meta.replaceChildren();
      if (task) {
        meta.append(text('span', labels[task.status] || task.status, 'status ' + statusClass(task.status)));
        [task.project, hostLabels[task.host] || task.host, task.model].filter(Boolean).forEach(v => meta.append(text('span', v)));
      }
    }
    const href = task ? '/tasks?project=' + encodeURIComponent(task.project_id) + '&thread=' + encodeURIComponent(task.thread_id) : '#';
    if (observe) observe.href = href;
    if (approvalBanner) {
      approvalBanner.href = href;
      approvalBanner.hidden = !task || task.status !== 'approval';
    }
    if (refresh && task) refresh.href = '/chat?project=' + encodeURIComponent(task.project_id) + '&thread=' + encodeURIComponent(task.thread_id) + '&refresh=1';
    if (form && task) {
      form.elements.project.value = task.project_id;
      form.elements.thread.value = task.thread_id;
    }
  }

  function messageSignature(messages) {
    return (messages || []).map(m => (m.role || '') + ':' + (m.text || '')).join('\u0001');
  }

  function renderMessages(messages, signature) {
    if (!messagesEl) return;
    const wasBottom = atBottom();
    const prevScroll = messagesEl.scrollTop;
    messagesEl.setAttribute('aria-busy', 'true');
    messagesEl.replaceChildren();
    if (liveEl) messagesEl.append(liveEl);
    if (jumpEl) messagesEl.append(jumpEl);
    if (!messages.length) {
      const empty = document.createElement('div');
      empty.className = 'chat-empty-messages';
      empty.append(text('p', '该会话暂无可显示的文字消息。'));
      const action = document.createElement('a');
      action.href = '#';
      action.textContent = '重新读取';
      action.addEventListener('click', e => { e.preventDefault(); messageStamp = ''; refresh(true).catch(() => {}); });
      empty.append(action);
      messagesEl.append(empty);
      if (jumpEl) jumpEl.hidden = true;
    } else {
      let prevRole = '';
      for (const m of messages) {
        const isUser = m.role === 'user';
        const role = isUser ? 'user' : 'agent';
        const row = document.createElement('article');
        row.className = 'chat-row ' + (isUser ? 'is-user' : 'is-agent') + (role === prevRole ? ' is-grouped' : '');
        const bubble = document.createElement('div');
        bubble.className = 'chat-bubble';
        bubble.setAttribute('data-markdown', '1');
        bubble.setAttribute('data-raw', m.text || '');
        bubble.textContent = m.text || '';
        renderMarkdown(bubble);
        const body = document.createElement('div');
        body.className = 'chat-body';
        body.append(text('div', isUser ? '用户' : 'Agent', 'chat-meta'), bubble);
        row.append(text('div', isUser ? 'U' : 'A', 'chat-avatar'), body);
        messagesEl.append(row);
        prevRole = role;
      }
      if (wasBottom || prevScroll === 0) scrollToLatest();
      else {
        messagesEl.scrollTop = prevScroll;
        if (jumpEl) jumpEl.hidden = false;
      }
    }
    messageStamp = signature;
    messagesEl.setAttribute('aria-busy', 'false');
  }

  const checkIcon = () => {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', '0 0 20 20');
    svg.setAttribute('aria-hidden', 'true');
    const path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    path.setAttribute('d', 'M4 10l4 4 8-8');
    svg.append(path);
    return svg;
  };
  const closeMenus = except => {
    document.querySelectorAll('.chat-select').forEach(sel => {
      if (sel === except) return;
      const menu = sel.querySelector('.chat-select-menu');
      const trigger = sel.querySelector('.chat-select-trigger');
      if (menu) menu.hidden = true;
      if (trigger) trigger.setAttribute('aria-expanded', 'false');
      menu && menu.querySelectorAll('.is-focused').forEach(li => li.classList.remove('is-focused'));
    });
  };
  const setSelectValue = (sel, value) => {
    const hidden = sel.querySelector('input[type=hidden]');
    const trigger = sel.querySelector('.chat-select-trigger');
    const menu = sel.querySelector('.chat-select-menu');
    const options = [...(menu ? menu.querySelectorAll('li') : [])];
    const hit = options.find(li => li.dataset.value === value) || options.find(li => li.getAttribute('aria-selected') === 'true') || options[0];
    if (!hit) return;
    options.forEach(li => {
      const on = li === hit;
      li.setAttribute('aria-selected', String(on));
      const mark = li.querySelector('svg');
      if (mark) mark.style.display = on ? '' : 'none';
    });
    if (trigger) trigger.querySelector('.chat-select-value').textContent = hit.textContent.trim();
    if (hidden && hidden.value !== hit.dataset.value) {
      hidden.value = hit.dataset.value;
      hidden.dispatchEvent(new Event('change', { bubbles: true }));
    }
  };

  function fillSelect(name, options) {
    const sel = form && form.querySelector('.chat-select[data-name="' + name + '"]');
    if (!sel || !Array.isArray(options)) return;
    const control = sel.closest('.chat-opt');
    const menu = sel.querySelector('.chat-select-menu');
    const hidden = sel.querySelector('input[type=hidden]');
    const trigger = sel.querySelector('.chat-select-trigger');
    if (!options.length) {
      if (control) control.hidden = true;
      if (hidden) hidden.value = '';
      if (trigger) trigger.querySelector('.chat-select-value').textContent = '';
      return;
    }
    if (control) control.hidden = false;
    const previous = hidden ? hidden.value : '';
    menu.replaceChildren();
    for (const o of options) {
      const li = document.createElement('li');
      li.setAttribute('role', 'option');
      li.dataset.value = o.id;
      li.append(document.createTextNode(o.name));
      const mark = checkIcon();
      mark.style.display = 'none';
      li.append(mark);
      menu.append(li);
    }
    const target = options.some(o => o.id === previous) ? previous : (options.find(o => o.selected) || options[0]).id;
    setSelectValue(sel, target);
  }

  function renderSettings(settings) {
    if (!settings) return;
    const sig = JSON.stringify(settings);
    if (sig !== settingsStamp) {
      fillSelect('model', settings.models);
      fillSelect('reasoning_effort', settings.reasonings);
      fillSelect('permission_mode', settings.permissions);
      settingsStamp = sig;
    }
    const unavailable = [];
    [['model', '模型'], ['reasoning_effort', '推理强度'], ['permission_mode', '安全权限']].forEach(([name, label]) => {
      const control = form && form.querySelector('.chat-opt[data-control="' + name + '"]');
      if (control && control.hidden) unavailable.push(label);
    });
    if (optsNote) {
      optsNote.hidden = !unavailable.length;
      optsNote.textContent = unavailable.length ? '当前会话未提供' + unavailable.join('、') + '选项' : '';
    }
    const perm = form && form.elements.permission_mode;
    const confirm = document.getElementById('chat-confirm');
    if (confirm && perm) confirm.hidden = !perm.value || !highRisk(perm.value);
  }

  function paint() {
    renderStatusStrip(snapshot.tasks || []);
    renderList(snapshot.tasks || []);
    renderHead(snapshot.selected);
    renderSettings(snapshot.settings);
    const sig = (snapshot.selected ? snapshot.selected.thread_id : '') + ':' + messageSignature(snapshot.messages);
    if (!messagesEl?.querySelector('[data-streaming="1"]') && sig !== messageStamp) {
      renderMessages(snapshot.messages || [], sig);
    }
  }

  function apply(data) {
    if (!data) return;
    const stamp = (data.generated_at || '') + ':' + (data.selected ? data.selected.thread_id : '') + ':' + (data.messages || []).length;
    if (sync && data.generated_at) {
      const d = new Date(data.generated_at);
      if (!Number.isNaN(d.getTime())) sync.textContent = '已同步 ' + d.toLocaleTimeString('zh-CN', { hour12: false });
    }
    if (stamp === lastStamp && !data.notice) return;
    lastStamp = stamp;
    const sig = (data.selected ? data.selected.thread_id : '') + ':' + messageSignature(data.messages);
    const hadMessages = messageStamp !== '';
    const newMessages = sig !== messageStamp && hadMessages;
    snapshot = data;
    paint();
    if (newMessages && !atBottom()) announce('有新消息');
  }

  const refresh = async (force) => {
    if (refreshing && !force) return;
    refreshing = true;
    try {
      const cur = selected();
      const url = new URL(statusURL, location.origin);
      if (cur.project) url.searchParams.set('project', cur.project);
      if (cur.thread) url.searchParams.set('thread', cur.thread);
      const res = await fetch(url, { cache: 'no-store' });
      if (!res.ok) throw new Error();
      const data = await res.json();
      if (isCurrent(cur.project, cur.thread)) apply(data);
    } catch (e) { /* keep last snapshot */ }
    finally { refreshing = false; }
  };

  const selectTask = (project, thread, push) => {
    settingsStamp = '';
    lastStamp = '';
    messageStamp = '';
    root.dataset.project = project || '';
    root.dataset.thread = thread || '';
    if (prompt) prompt.value = store ? (store.getItem(draftKey()) || '') : '';
    if (push) {
      const url = new URL('/chat', location.origin);
      if (project) url.searchParams.set('project', project);
      if (thread) url.searchParams.set('thread', thread);
      history.pushState({ project, thread }, '', url.pathname + url.search);
    }
    showFieldError('');
    setFeedback('', '');
    const task = (snapshot.tasks || []).find(t => t.project_id === project && t.thread_id === thread);
    announce('正在打开会话 ' + (task ? (task.title || '新会话') : ''));
    refresh(true).catch(() => {});
  };

  if (strip) strip.addEventListener('click', event => {
    const chip = event.target.closest('.chat-status-chip');
    if (!chip) return;
    filter = chip.dataset.filter;
    renderStatusStrip(snapshot.tasks || []);
    renderList(snapshot.tasks || []);
  });
  if (search) search.addEventListener('input', () => renderList(snapshot.tasks || []));
  if (list) list.addEventListener('click', event => {
    const link = event.target.closest('a.chat-session');
    if (!link || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button) return;
    // The initial empty view has no composer or message pane. Follow the
    // link so the server renders them for the first selected conversation.
    if (!form || !messagesEl) return;
    event.preventDefault();
    selectTask(link.dataset.project, link.dataset.thread, true);
  });
  if (jumpEl) jumpEl.addEventListener('click', scrollToLatest);
  if (messagesEl) messagesEl.addEventListener('scroll', () => {
    if (jumpEl && atBottom()) jumpEl.hidden = true;
  });
  const refreshLink = document.getElementById('chat-refresh-link');
  if (refreshLink) refreshLink.addEventListener('click', event => {
    event.preventDefault();
    settingsStamp = '';
    messageStamp = '';
    const cur = selected();
    location.href = '/chat?project=' + encodeURIComponent(cur.project) + '&thread=' + encodeURIComponent(cur.thread) + '&refresh=1';
  });
  window.addEventListener('popstate', () => {
    const url = new URL(location.href);
    selectTask(url.searchParams.get('project') || '', url.searchParams.get('thread') || '', false);
  });

  const permSelect = form && form.elements.permission_mode;
  if (permSelect) permSelect.addEventListener('change', () => {
    const confirm = document.getElementById('chat-confirm');
    if (confirm) confirm.hidden = !permSelect.value || !highRisk(permSelect.value);
  });

  const opts = document.getElementById('chat-opts');
  if (opts) {
    opts.addEventListener('click', event => {
      const trigger = event.target.closest('.chat-select-trigger');
      if (trigger) {
        const sel = trigger.closest('.chat-select');
        const menu = sel.querySelector('.chat-select-menu');
        const open = menu.hidden;
        closeMenus(sel);
        menu.hidden = !open;
        trigger.setAttribute('aria-expanded', String(open));
        if (open) {
          const current = menu.querySelector('li[aria-selected=true]');
          (current || menu.firstElementChild)?.classList.add('is-focused');
        }
        return;
      }
      const option = event.target.closest('.chat-select-menu li');
      if (option) {
        const sel = option.closest('.chat-select');
        setSelectValue(sel, option.dataset.value);
        closeMenus();
        sel.querySelector('.chat-select-trigger').focus();
      }
    });
    opts.addEventListener('keydown', event => {
      const trigger = event.target.closest('.chat-select-trigger');
      if (trigger && (event.key === 'ArrowDown' || event.key === 'ArrowUp' || event.key === 'Enter' || event.key === ' ')) {
        event.preventDefault();
        trigger.click();
        const menu = trigger.closest('.chat-select').querySelector('.chat-select-menu');
        const items = [...menu.querySelectorAll('li')];
        const current = items.findIndex(li => li.getAttribute('aria-selected') === 'true');
        items[Math.max(0, current)]?.classList.add('is-focused');
        return;
      }
      const menu = event.target.closest('.chat-select-menu');
      if (!menu) return;
      const items = [...menu.querySelectorAll('li')];
      const focused = items.findIndex(li => li.classList.contains('is-focused'));
      if (event.key === 'Escape' || event.key === 'Tab') {
        event.preventDefault();
        closeMenus();
        menu.closest('.chat-select').querySelector('.chat-select-trigger').focus();
        return;
      }
      if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
        event.preventDefault();
        items.forEach(li => li.classList.remove('is-focused'));
        const next = (focused + (event.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length;
        items[next].classList.add('is-focused');
        items[next].scrollIntoView({ block: 'nearest' });
        return;
      }
      if (event.key === 'Enter' || event.key === ' ') {
        event.preventDefault();
        const hit = items[focused] || items[0];
        if (hit) hit.click();
      }
    });
  }
  document.addEventListener('click', event => {
    if (!event.target.closest('.chat-select')) closeMenus();
  });

  if (prompt && store) {
    const saved = store.getItem(draftKey());
    if (saved) prompt.value = saved;
    prompt.addEventListener('input', () => {
      store.setItem(draftKey(), prompt.value);
      if (prompt.value.trim()) showFieldError('');
    });
  }

  function typingDots() {
    const el = document.createElement('span');
    el.className = 'chat-typing';
    el.setAttribute('aria-hidden', 'true');
    el.append(document.createElement('i'), document.createElement('i'), document.createElement('i'));
    return el;
  }

  function submitWithStream(project, thread, message) {
    setSubmitting(true);
    setFeedback('', '');
    announce('正在提交消息');
    const row = document.createElement('article');
    row.className = 'chat-row is-user';
    const body = document.createElement('div');
    body.className = 'chat-body';
    body.append(text('div', '用户', 'chat-meta'));
    const bubble = document.createElement('div');
    bubble.className = 'chat-bubble';
    bubble.setAttribute('data-markdown', '1');
    bubble.setAttribute('data-raw', message);
    bubble.textContent = message;
    renderMarkdown(bubble);
    body.append(bubble);
    row.append(text('div', 'U', 'chat-avatar'), body);
    messagesEl.append(row);
    scrollToLatest();
    const agentBubble = () => {
      const el = messagesEl.querySelector('[data-streaming="1"] .chat-bubble');
      if (el) return el;
      const aRow = document.createElement('article');
      aRow.className = 'chat-row is-agent';
      aRow.setAttribute('data-streaming', '1');
      const aBody = document.createElement('div');
      aBody.className = 'chat-body';
      aBody.append(text('div', 'Agent', 'chat-meta'));
      const el2 = document.createElement('div');
      el2.className = 'chat-bubble';
      el2.setAttribute('data-markdown', '1');
      el2.append(typingDots());
      aBody.append(el2);
      aRow.append(text('div', 'A', 'chat-avatar'), aBody);
      messagesEl.append(aRow);
      return el2;
    };
    agentBubble();
    let received = '';
    fetch(form.getAttribute('data-stream'), {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        prompt: message, project_id: project, thread_id: thread,
        model: form.elements.model ? form.elements.model.value : '',
        reasoning_effort: form.elements.reasoning_effort ? form.elements.reasoning_effort.value : '',
        permission_mode: permSelect ? permSelect.value : '',
        permission_confirmed: !!(form.elements.permission_confirmed && form.elements.permission_confirmed.checked)
      })
    }).then(res => {
      if (!res.ok || !res.body) throw new Error('HTTP ' + res.status);
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buffer = '';
      const read = () => reader.read().then(next => {
        if (next.done) return;
        buffer += decoder.decode(next.value, { stream: true });
        const chunks = buffer.split('\n\n');
        buffer = chunks.pop() || '';
        for (const chunk of chunks) {
          const line = chunk.split('\n').find(l => l.indexOf('data: ') === 0);
          if (!line) continue;
          try {
            const item = JSON.parse(line.slice(6));
            if (item.data) {
              received += item.data;
              const el = agentBubble();
              el.setAttribute('data-raw', received);
              el.textContent = received;
              renderMarkdown(el);
              scrollToLatest();
            }
          } catch (e) { /* ignore */ }
        }
        return read();
      });
      return read();
    }).then(() => {
      const el = messagesEl.querySelector('[data-streaming="1"]');
      if (el) {
        const bubble = el.querySelector('.chat-bubble');
        if (bubble && !received) bubble.textContent = '已提交给 Agent。';
        el.removeAttribute('data-streaming');
      }
      if (!isCurrent(project, thread)) return;
      if (prompt.value.trim() === message) {
        prompt.value = '';
        if (store) store.removeItem(draftKey());
      }
      setFeedback('success', '已提交给 Agent。');
      announce('消息已提交');
      lastStamp = '';
      messageStamp = '';
      const url = new URL('/chat/messages', location.origin);
      url.searchParams.set('project', project);
      url.searchParams.set('thread', thread);
      fetch(url, { cache: 'no-store' }).then(res => res.json()).then(data => {
        if (!isCurrent(project, thread) || messagesEl.querySelector('[data-streaming="1"]')) return;
        if (data.messages?.length) {
          snapshot.messages = data.messages;
          renderMessages(data.messages, thread + ':' + messageSignature(data.messages));
        }
      }).catch(() => {}).finally(() => refresh(true));
    }).catch(err => {
      row.remove();
      const el = messagesEl.querySelector('[data-streaming="1"]');
      if (el) el.remove();
      setFeedback('error', '发送失败：' + (err && err.message ? err.message : '请检查本机 Agent 服务'));
      announce('发送失败');
    }).finally(() => {
      setSubmitting(false);
      if (prompt) prompt.focus();
    });
  }

  if (form && prompt) {
    form.addEventListener('submit', event => {
      const value = prompt.value.trim();
      if (!value) { event.preventDefault(); showFieldError('请输入消息内容'); prompt.focus(); return; }
      if (highRisk(permSelect ? permSelect.value : '') &&
          form.elements.permission_confirmed && !form.elements.permission_confirmed.checked) {
        event.preventDefault();
        showFieldError('请先确认放宽权限范围');
        form.elements.permission_confirmed.focus();
        return;
      }
      showFieldError('');
      setSubmitting(true);
      if (store) store.setItem(draftKey(), prompt.value);
      if (typeof fetch === 'function') {
        event.preventDefault();
        submitWithStream(form.elements.project.value, form.elements.thread.value, value);
      }
    });
    prompt.addEventListener('keydown', event => {
      if (event.key !== 'Enter' || event.shiftKey || event.ctrlKey || event.metaKey || event.altKey) return;
      event.preventDefault();
      if (event.isComposing || event.keyCode === 229 || event.repeat) return;
      form.requestSubmit();
    });
  }

  if (typeof fetch === 'function') {
    refresh().catch(() => {});
    setInterval(() => {
      if (autoToggle && !autoToggle.checked) return;
      if (document.hidden) return;
      if (prompt && document.activeElement === prompt && prompt.value.trim()) return;
      refresh().catch(() => {});
    }, 2500);
  } else {
    setInterval(() => {
      if (autoToggle && !autoToggle.checked) return;
      if (document.hidden) return;
      if (prompt && document.activeElement === prompt && prompt.value.trim()) return;
      location.reload();
    }, 12000);
  }
})();
