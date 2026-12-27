// Public chat feed on the entry page, adapted from the original talklog
// module by Sergey_KNG / kenigs.info.
(function () {
  'use strict';

  const list = document.getElementById('talklog-list');
  if (!list || typeof window.fetch !== 'function') return;

  const TALKLOG_URL = '/api/public/talklog';
  const REFRESH_MS = 5000;
  const HTML_KINDS = new Set(['public', 'action', 'big']);
  let lastSignature = '';

  function atBottom() {
    return list.scrollHeight - list.scrollTop - list.clientHeight < 24;
  }

  function renderRows(messages) {
    const stick = atBottom();
    const fragment = document.createDocumentFragment();
    if (!messages.length) {
      const empty = document.createElement('div');
      empty.className = 'talklog-empty';
      empty.textContent = 'Сообщений пока нет.';
      fragment.append(empty);
    } else {
      messages.forEach((message) => {
        if (!message || typeof message !== 'object') return;
        const kind = HTML_KINDS.has(message.kind) ? message.kind : 'public';
        const row = document.createElement('div');
        row.className = 'talklog-row talklog-' + kind;
        if (kind === 'big') row.classList.add('talklog-big');

        const time = document.createElement('span');
        time.className = 'talklog-time';
        time.textContent = typeof message.time === 'string' ? message.time : '';
        if (typeof message.time_full === 'string' && message.time_full) {
          time.title = message.time_full;
        }
        row.append(time, ' ');

        if (typeof message.room === 'string' && message.room) {
          const room = document.createElement('span');
          room.className = 'talklog-room';
          room.textContent = '[' + message.room + ']';
          row.append(room, ' ');
        }

        const nick = document.createElement('span');
        nick.className = 'talklog-nick';
        nick.textContent = kind === 'action'
          ? '* ' + String(message.nick || '')
          : '[' + String(message.nick || '') + ']';
        row.append(nick, ' ');

        const body = document.createElement('span');
        body.className = 'talklog-text';
        body.innerHTML = typeof message.html === 'string' ? message.html : '';
        row.append(body);
        fragment.append(row);
      });
    }
    list.replaceChildren(fragment);
    if (stick) list.scrollTop = list.scrollHeight;
  }

  async function refresh() {
    try {
      const response = await fetch(TALKLOG_URL, {
        credentials: 'same-origin',
        cache: 'no-store',
        headers: { Accept: 'application/json' },
      });
      if (!response.ok) return;
      const data = await response.json();
      if (!data || !Array.isArray(data.messages)) return;
      const signature = JSON.stringify(data.messages);
      if (signature === lastSignature) return;
      lastSignature = signature;
      renderRows(data.messages);
    } catch (err) {
      // Keep the last rendered feed if the network is temporarily unavailable.
    }
  }

  list.scrollTop = list.scrollHeight;
  window.setInterval(refresh, REFRESH_MS);
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden) refresh();
  });
})();
