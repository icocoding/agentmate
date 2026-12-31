(() => {
  const root = document.querySelector('.tasks-console');
  if (!root) return;
  const statusURL = root.dataset.tasksStatus;
  const list = document.querySelector('#task-list');
  const detail = document.querySelector('#task-detail');
  const receipts = document.querySelector('#receipt-list');
  const note = document.querySelector('#tasks-note');
  const updated = document.querySelector('#tasks-updated');
  const attention = document.querySelector('#tasks-attention');
  const search = document.querySelector('#task-search');
  const labels = {
    running: '运行中', approval: '等待审批', input: '等待输入', idle: '空闲',
    desktop: '桌面使用中', not_loaded: '未加载', error: '出错', unavailable: '暂不可用'
  };
  const hostLabels = { dsh: 'DeepSeek Harness', codex: 'Codex' };
  const receiptLabels = {
    queued: '排队中', submitted: '已提交', uncertain: '待核实', steered: '已引导',
    withdrawn: '已撤回', completed: '已完成', failed: '失败', interrupted: '已中断', has_reply: '已有回复'
  };
  const methodLabels = { 'messages.send': '发送消息', 'threads.create': '新建会话', 'messages.steer': '引导轮次' };
  const groups = [
    { title: '需处理', match: status => status === 'approval' || status === 'input' || status === 'error' },
    { title: '正在执行', match: status => status === 'running' || status === 'desktop' },
    { title: '空闲', match: status => status === 'idle' },
    { title: '未加载', match: status => status === 'not_loaded' },
    { title: '其他', match: status => !['approval', 'input', 'error', 'running', 'desktop', 'idle', 'not_loaded'].includes(status) }
  ];
  const statusClass = status => status === 'running' || status === 'desktop' ? 'success' : (status === 'error' ? 'danger' : (status === 'approval' || status === 'input' ? 'warning' : ''));
  const text = (tag, value, className) => {
    const el = document.createElement(tag);
    if (className) el.className = className;
    el.textContent = value;
    return el;
  };
  const selected = () => ({ project: root.dataset.project || '', thread: root.dataset.thread || '' });
  const localTime = value => {
    if (!value) return '';
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    return date.toLocaleString('zh-CN', { hour12: false, timeZone: 'Asia/Shanghai' });
  };
  let filter = 'all';
  let snapshot = { tasks: [], receipts: [], selected: null, events: [], counts: {}, note: '' };
  const visible = task => {
    if (filter === 'attention' && !(task.status === 'approval' || task.status === 'input' || task.status === 'error')) return false;
    if (filter === 'live' && !(task.status === 'running' || task.status === 'desktop')) return false;
    if (filter === 'idle' && task.status !== 'idle') return false;
    const query = (search && search.value || '').trim().toLowerCase();
    if (!query) return true;
    return [task.title, task.project, task.project_id, hostLabels[task.host] || task.host, labels[task.status] || task.status, task.now]
      .filter(Boolean).join(' ').toLowerCase().includes(query);
  };
  const renderList = tasks => {
    list.replaceChildren();
    const shown = tasks.filter(visible);
    document.querySelector('#task-list-count').textContent = shown.length + ' 个';
    if (!tasks.length) {
      list.append(text('p', '当前没有可观察的会话。'));
      return;
    }
    if (!shown.length) {
      list.append(text('p', '没有符合当前筛选的会话。'));
      return;
    }
    const current = selected();
    for (const group of groups) {
      const rows = shown.filter(task => group.match(task.status));
      if (!rows.length) continue;
      const section = document.createElement('section');
      section.className = 'task-group';
      const heading = text('h3', group.title, 'task-group-title');
      heading.append(text('span', String(rows.length)));
      section.append(heading);
      for (const task of rows) {
        const link = document.createElement('a');
        link.className = 'task-row' + (task.project_id === current.project && task.thread_id === current.thread ? ' is-selected' : '');
        link.href = '/tasks?project=' + encodeURIComponent(task.project_id) + '&thread=' + encodeURIComponent(task.thread_id);
        link.dataset.project = task.project_id;
        link.dataset.thread = task.thread_id;
        const body = document.createElement('div');
        body.append(text('h3', task.title || '新会话'));
        const meta = [(task.project || task.project_id), (hostLabels[task.host] || task.host || 'Codex')];
        if (task.updated_at) meta.push(localTime(task.updated_at));
        body.append(text('small', meta.join(' · ')));
        if (task.now) body.append(text('p', task.now, 'task-now'));
        link.append(body, text('span', labels[task.status] || task.status, 'status ' + statusClass(task.status)));
        section.append(link);
      }
      list.append(section);
    }
  };
  const eventLabel = event => {
    if (event.kind === 'command' || event.kind === 'read') return event.status === 'inProgress' ? '正在执行命令' : '命令';
    if (event.kind === 'web_search') return '网页搜索';
    if (event.kind === 'file_change') return '文件变更';
    if (event.kind) return '工具进度';
    if (event.role === 'user') return '用户';
    if (event.role === 'assistant') return '助手';
    if (event.role === 'status') return '状态';
    return event.role || '进度';
  };
  const nowText = events => {
    let tool = '', speech = '';
    for (let i = (events || []).length - 1; i >= 0; i--) {
      const event = events[i];
      if (!tool && event.preview) tool = event.preview;
      if (!speech && event.text && (event.role === 'assistant' || event.role === 'user' || !event.role)) speech = event.text;
      if (tool && speech) break;
    }
    if (tool && speech) return tool + ' · ' + speech;
    return tool || speech;
  };
  const renderDetail = data => {
    detail.replaceChildren();
    const status = document.querySelector('#task-detail-status');
    if (!data.selected) {
      if (status) status.hidden = true;
      detail.append(text('p', '当前没有可打开的会话。'));
      return;
    }
    if (status) {
      status.hidden = false;
      status.className = 'status ' + statusClass(data.selected.status);
      status.textContent = labels[data.selected.status] || data.selected.status;
    }
    detail.append(text('p', data.selected.title || '新会话', 'task-detail-title'));
    const meta = document.createElement('dl');
    meta.className = 'task-meta';
    const addMeta = (label, value) => {
      if (!value) return;
      const item = document.createElement('div');
      item.append(text('dt', label), text('dd', value));
      meta.append(item);
    };
    addMeta('项目', data.selected.project || data.selected.project_id);
    addMeta('宿主', hostLabels[data.selected.host] || data.selected.host || 'Codex');
    addMeta('模型', data.selected.model);
    addMeta('推理', data.selected.reasoning_effort);
    detail.append(meta);
    const now = nowText(data.events);
    if (now) {
      const box = document.createElement('div');
      box.className = 'task-now-box';
      box.append(text('small', '此刻'), text('p', now));
      detail.append(box);
    }
    if (!data.events || !data.events.length) {
      detail.append(text('p', '这个会话还没有可显示的进度。'));
      return;
    }
    const events = document.createElement('ol');
    events.className = 'task-events';
    for (let i = data.events.length - 1; i >= 0; i--) {
      const event = data.events[i];
      const item = document.createElement('li');
      item.append(text('span', eventLabel(event), 'status'));
      if (event.preview) item.append(text('code', event.preview));
      else item.append(text('p', event.text || '这条进度没有可显示的文字。'));
      events.append(item);
    }
    detail.append(events);
  };
  const projectName = (id, tasks) => {
    const hit = (tasks || []).find(task => task.project_id === id);
    return hit && hit.project || id || '';
  };
  const threadName = (id, tasks) => {
    const hit = (tasks || []).find(task => task.thread_id === id);
    return hit && hit.title || id || '';
  };
  const renderReceipts = (rows, tasks) => {
    receipts.replaceChildren();
    if (!rows.length) {
      receipts.append(text('p', '还没有本机提交回执。'));
      return;
    }
    for (const row of rows) {
      const article = document.createElement('article');
      article.className = 'receipt-row' + (row.state === 'queued' || row.state === 'uncertain' || row.state === 'failed' ? ' is-alert' : '');
      const body = document.createElement('div');
      body.append(text('h3', receiptLabels[row.state] || row.state || '回执'));
      const bits = [methodLabels[row.method] || row.method, projectName(row.project_id, tasks), threadName(row.thread_id, tasks)].filter(Boolean);
      body.append(text('small', bits.join(' · ')));
      article.append(body, text('code', (row.request_id || '').slice(0, 8)));
      receipts.append(article);
    }
  };
  const attentionCopy = (counts, empty) => {
    const waiting = (counts.approval || 0) + (counts.input || 0);
    const errors = (snapshot.tasks || []).filter(task => task.status === 'error').length;
    if (empty) return '当前没有可巡检的会话。';
    if (waiting + errors > 0) return '有会话需要处理：审批、等待输入或出错。先打开这些会话。';
    if (counts.active) return '当前没有待处理事项。正在执行的会话已按状态排在前面。';
    return '当前没有待处理事项，也没有正在执行的会话。';
  };
  const paint = () => {
    const counts = snapshot.counts || {};
    const tasks = snapshot.tasks || [];
    document.querySelector('#count-total').textContent = counts.total || 0;
    const waiting = (counts.approval || 0) + (counts.input || 0) + tasks.filter(task => task.status === 'error').length;
    document.querySelector('#count-wait').textContent = waiting;
    document.querySelector('#count-active').textContent = counts.active || 0;
    document.querySelector('#count-idle').textContent = counts.idle || 0;
    if (attention) {
      attention.textContent = attentionCopy(counts, !tasks.length);
      attention.classList.toggle('is-clear', waiting === 0);
    }
    if (note) {
      note.hidden = !snapshot.note;
      note.textContent = snapshot.note || '';
    }
    renderList(tasks);
    renderDetail(snapshot);
    renderReceipts(snapshot.receipts || [], tasks);
  };
  let last = '';
  let refreshing = false;
  let timer;
  const apply = data => {
    const stamp = JSON.stringify({ tasks: data.tasks, selected: data.selected, events: data.events, receipts: data.receipts, counts: data.counts, note: data.note });
    if (updated) updated.textContent = data.generated_at ? '更新于 ' + localTime(data.generated_at) : '正在读取本机会话';
    if (!data.generated_at && data.refreshing) return;
    if (data.selected) {
      root.dataset.project = data.selected.project_id || '';
      root.dataset.thread = data.selected.thread_id || '';
    }
    if (stamp === last) return;
    last = stamp;
    snapshot = data;
    paint();
  };
  const selectTask = (project, thread, push) => {
    root.dataset.project = project || '';
    root.dataset.thread = thread || '';
    const preview = (snapshot.tasks || []).find(task => task.project_id === project && task.thread_id === thread);
    if (preview) {
      snapshot = Object.assign({}, snapshot, { selected: preview, events: [] });
      paint();
    }
    if (push) {
      const url = new URL('/tasks', location.origin);
      if (project) url.searchParams.set('project', project);
      if (thread) url.searchParams.set('thread', thread);
      history.pushState({ project, thread }, '', url.pathname + url.search);
    }
    refresh().catch(() => {});
  };
  document.querySelectorAll('.tasks-filter').forEach(button => {
    button.addEventListener('click', () => {
      filter = button.dataset.filter;
      document.querySelectorAll('.tasks-filter').forEach(item => item.classList.toggle('is-active', item === button));
      paint();
    });
  });
  if (search) search.addEventListener('input', paint);
  list.addEventListener('click', event => {
    const link = event.target.closest('a.task-row');
    if (!link || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button) return;
    event.preventDefault();
    const url = new URL(link.href, location.origin);
    selectTask(link.dataset.project || url.searchParams.get('project'), link.dataset.thread || url.searchParams.get('thread'), true);
  });
  window.addEventListener('popstate', () => {
    const url = new URL(location.href);
    selectTask(url.searchParams.get('project') || '', url.searchParams.get('thread') || '', false);
  });
  const refresh = async () => {
    if (refreshing) return;
    clearTimeout(timer);
    refreshing = true;
    let delay = 2500;
    try {
      const current = selected();
      const url = new URL(statusURL, location.origin);
      if (current.project) url.searchParams.set('project', current.project);
      if (current.thread) url.searchParams.set('thread', current.thread);
      const res = await fetch(url, { cache: 'no-store' });
      if (!res.ok) throw new Error();
      const data = await res.json();
      const latest = selected();
      if (latest.project !== current.project || latest.thread !== current.thread) {
        delay = 0;
        return;
      }
      apply(data);
      if (data.refreshing) delay = 400;
    } finally {
      refreshing = false;
      timer = setTimeout(() => refresh().catch(() => {}), delay);
    }
  };
  refresh().catch(() => {});
})();
