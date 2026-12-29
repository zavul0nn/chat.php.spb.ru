/*
 * chat.php.spb browser client.
 * Plain ES2020, no dependencies. Works with the WebSocket protocol described in
 * internal/chat/types.go, ws.go and messages.go.
 */
(function () {
  'use strict';

  // -------------------------------------------------------------------------
  // Constants
  // -------------------------------------------------------------------------

  const CONTENT_KINDS = new Set(['public', 'action', 'private', 'big']);
  const HTML_KINDS = new Set(['public', 'action', 'private', 'big', 'notice', 'mode']);
  const JOIN_PART_KINDS = new Set(['join', 'part']);
  const EVENT_LABELS = {
    mention_first: 'Первое упоминание',
    mention_repeat: 'Повторное упоминание',
    private_first: 'Первое личное сообщение',
    private_repeat: 'Повторное личное сообщение',
    join: 'Вход в чат',
    notice: 'Служебное сообщение',
  };

  const INPUT_HISTORY_KEY = 'chat.php.spb.input-history.v1';
  const SOUND_PREF_KEY = 'chat.php.spb.sound.v1';
  const SMILE_USAGE_KEY = 'chat.php.spb.smiles.v1';
  const SMILE_PANEL_KEY = 'chat.php.spb.smiles-panel.v1';
  const SIDEBAR_MORE_KEY = 'chat.php.spb.sidebar-more-height.v1';
  const MAX_INPUT_HISTORY = 100;
  const SMILE_QUICK_RECENT_LIMIT = 8;
  const SMILE_QUICK_FREQUENT_LIMIT = 8;
  const RECONNECT_BASE_MS = 1000;
  const RECONNECT_MAX_MS = 30000;
  const BOOT_LOADING_MIN_MS = 5000;
  const BOOT_LOADING_FAST_MS = 400;
  const BOOT_LOADING_MAX_MS = 15000;
  const CHAT_BOOT_COOKIE = 'chat_booted';
  const CHAT_BOOT_COOKIE_MAX_AGE = 2 * 60 * 60;
  const MUSIC_REFRESH_MS = 5000;
  // Legacy KNG panel formatting: Latin <-> Cyrillic layout conversion.
  const FORMAT_TRANSLIT_FROM = `qwertyuiop[]asdfghjklzxcvbnm,.QWERTYUIOP{}ASDFGHJKL:ZXCVBNM<>~йцукенгшщзхъфывапролдячсмитьбюЙЦУКЕНГШЩЗХЪФЫВАПРОЛДЖЯЧСМИТЬБЮЁ'";эЭж`;
  const FORMAT_TRANSLIT_TO = `йцукенгшщзхъфывапролдячсмитьбюЙЦУКЕНГШЩЗХЪФЫВАПРОЛДЖЯЧСМИТЬБЮЁqwertyuiop[]asdfghjklzxcvbnm,.QWERTYUIOP{}ASDFGHJKL:ZXCVBNM<>~эЭж'";`;

  const CONNECTION_LABELS = {
    connecting: 'Подключение…',
    syncing: 'Синхронизация…',
    online: 'В сети',
    reconnecting: 'Переподключение…',
    offline: 'Отключено',
  };

  const FONT_FAMILIES = {
    'arial': 'Arial, Helvetica, sans-serif',
    'times new roman': '"Times New Roman", Times, serif',
    'ms sans serif': '"Microsoft Sans Serif", Arial, sans-serif',
    'ms serif': '"MS Serif", "Times New Roman", serif',
    'tahoma': 'Tahoma, Verdana, sans-serif',
    'verdana': 'Verdana, Tahoma, sans-serif',
    'system': 'system-ui, Tahoma, sans-serif',
    'fixedsys': 'Fixedsys, "Courier New", monospace',
    'courier new': '"Courier New", Courier, monospace',
  };

  const COLOR_RE = /^#[0-9a-fA-F]{3,8}$/;
  const MENTION_BOUNDARY_RE = /[\s.,!?;:()[\]{}"'«»„“”‘’<>—–]/;
  const LOCAL_PING_RE = /^\/ping(?:\s|$)/i;
  const MOBILE_QUERY = window.matchMedia('(max-width: 860px)');

  // -------------------------------------------------------------------------
  // Small helpers
  // -------------------------------------------------------------------------

  function byId(id) {
    return document.getElementById(id);
  }

  function makeEl(tag, className, text) {
    const el = document.createElement(tag);
    if (className) el.className = className;
    if (text !== undefined && text !== null) el.textContent = String(text);
    return el;
  }

  function csrfToken() {
    const meta = document.querySelector('meta[name="csrf"]');
    return meta ? (meta.getAttribute('content') || '') : '';
  }

  function countChars(text) {
    return Array.from(String(text || '')).length;
  }

  function truncateText(text, max) {
    const chars = Array.from(String(text || ''));
    if (chars.length <= max) return chars.join('');
    return chars.slice(0, Math.max(0, max - 1)).join('') + '…';
  }

  function sameName(a, b) {
    return String(a || '').toLowerCase() === String(b || '').toLowerCase();
  }

  function safeGetStorage(key) {
    try {
      return window.localStorage.getItem(key);
    } catch (err) {
      return null;
    }
  }

  function safeSetStorage(key, value) {
    try {
      window.localStorage.setItem(key, value);
    } catch (err) {
      // localStorage may be disabled — the chat still works without it.
    }
  }

  function hasChatBootCookie() {
    try {
      return document.cookie.split(';').some((part) => part.trim().startsWith(CHAT_BOOT_COOKIE + '='));
    } catch (err) {
      return false;
    }
  }

  function issueChatBootCookie() {
    try {
      const secure = window.location.protocol === 'https:' ? '; Secure' : '';
      document.cookie = CHAT_BOOT_COOKIE + '=1; Max-Age=' + CHAT_BOOT_COOKIE_MAX_AGE +
        '; Path=/; SameSite=Lax' + secure;
    } catch (err) {
      // Cookies may be disabled — in that case the boot animation stays long.
    }
  }

  function loadInputHistory() {
    try {
      const raw = safeGetStorage(INPUT_HISTORY_KEY);
      if (!raw) return [];
      const parsed = JSON.parse(raw);
      if (!Array.isArray(parsed)) return [];
      return parsed
        .filter((item) => typeof item === 'string' && item.length > 0)
        .slice(-MAX_INPUT_HISTORY);
    } catch (err) {
      return [];
    }
  }

  function loadSoundPreference() {
    return safeGetStorage(SOUND_PREF_KEY) !== '0';
  }

  const SMILE_GALLERIES = [];
  const SMILE_BY_CODE = new Map();

  (function initSmileData() {
    const raw = Array.isArray(window.CHAT_SMILE_GALLERIES) ? window.CHAT_SMILE_GALLERIES : [];
    raw.forEach((gallery) => {
      if (!gallery || typeof gallery !== 'object') return;
      const id = String(gallery.id || '').trim();
      if (!/^[a-z0-9_-]{1,32}$/.test(id)) return;
      const label = String(gallery.label || id);
      const items = [];
      (Array.isArray(gallery.items) ? gallery.items : []).forEach((item) => {
        if (!item || typeof item !== 'object') return;
        const file = String(item.file || '').trim();
        if (!/^[a-z0-9_-]{1,64}$/.test(file)) return;
        const code = ':' + id + '/' + file + ':';
        if (SMILE_BY_CODE.has(code)) return;
        const entry = {
          code,
          file,
          galleryId: id,
          title: String(item.title || ('Смайл ' + file)),
          src: '/static/smiles/' + id + '/' + file + '.gif',
        };
        items.push(entry);
        SMILE_BY_CODE.set(code, entry);
      });
      SMILE_GALLERIES.push({ id, label, items });
    });
  })();

  function loadSmileUsage() {
    const usage = Object.create(null);
    try {
      const raw = safeGetStorage(SMILE_USAGE_KEY);
      if (!raw) return usage;
      const parsed = JSON.parse(raw);
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return usage;
      Object.keys(parsed).forEach((code) => {
        if (!SMILE_BY_CODE.has(code)) return;
        const record = parsed[code];
        if (!record || typeof record !== 'object') return;
        const count = Number(record.count);
        if (!Number.isFinite(count) || count <= 0) return;
        const last = Number(record.last);
        usage[code] = {
          count: Math.min(100000, Math.floor(count)),
          last: Number.isFinite(last) && last > 0 ? Math.floor(last) : 0,
        };
      });
    } catch (err) {
      // ignore broken local smile history
    }
    return usage;
  }

  function saveSmileUsage(usage) {
    try {
      safeSetStorage(SMILE_USAGE_KEY, JSON.stringify(usage));
    } catch (err) {
      // localStorage may be disabled
    }
  }

  function loadSmilePanelVisible() {
    return safeGetStorage(SMILE_PANEL_KEY) !== '0';
  }

  function loadSidebarMoreHeight() {
    const raw = safeGetStorage(SIDEBAR_MORE_KEY);
    if (!raw) return 0;
    const value = Number(raw);
    return Number.isFinite(value) && value > 0 ? Math.round(value) : 0;
  }

  function pad2(value) {
    return String(value).padStart(2, '0');
  }

  // -------------------------------------------------------------------------
  // DOM
  // -------------------------------------------------------------------------

  const els = {
    chatTitle: byId('chat-title'),
    smileDialogTitle: byId('smile-dialog-title'),
    selfNick: byId('self-nick'),
    roomSelect: byId('room-select'),
    connIndicator: byId('conn-indicator'),
    connText: byId('conn-text'),
    latency: byId('latency'),
    onlineToggle: byId('online-toggle'),
    onlineToggleCount: byId('online-toggle-count'),
    topicBanner: byId('topic-banner'),
    topicBody: byId('topic-body'),
    topicMeta: byId('topic-meta'),
    messages: byId('messages'),
    chatWindow: byId('chat-window'),
    chatLoading: byId('chat-loading'),
    chatLoadingText: byId('chat-loading-text'),
    chatLoadingPercent: byId('chat-loading-percent'),
    chatLoadingFill: byId('chat-loading-fill'),
    chatLoadingBar: byId('chat-loading-bar'),
    chatLoadingNote: byId('chat-loading-note'),
    newMessages: byId('new-messages'),
    onlinePanel: byId('online-panel'),
    userlistWrap: byId('userlist-wrap'),
    sidebarSplitter: byId('sidebar-splitter'),
    morePanel: byId('more-panel'),
    onlineCount: byId('online-count'),
    onlineClose: byId('online-close'),
    onlineList: byId('online-list'),
    openHelp: byId('open-help'),
    openEvents: byId('open-events'),
    openServices: byId('open-services'),
    soundToggle: byId('sound-toggle'),
    notifyToggle: byId('notify-toggle'),
    statusSelect: byId('status-select'),
    drawerBackdrop: byId('drawer-backdrop'),
    smileBar: byId('smile-bar'),
    smileQuick: byId('smile-quick'),
    smileDialog: byId('smile-dialog'),
    musicPanel: byId('smile-panel-music'),
    musicError: byId('music-error'),
    musicStatus: byId('music-status'),
    musicSummary: byId('music-summary'),
    musicLibrary: byId('music-library'),
    musicRequests: byId('music-requests'),
    musicSuggestions: byId('music-suggestions'),
    musicSections: byId('music-sections'),
    musicUploadForm: byId('music-upload-form'),
    musicUploadSection: byId('music-upload-section'),
    musicEditForm: byId('music-edit-form'),
    musicEditId: byId('music-edit-id'),
    musicEditTitle: byId('music-edit-title'),
    musicEditArtist: byId('music-edit-artist'),
    musicEditSection: byId('music-edit-section'),
    musicSuggestForm: byId('music-suggest-form'),
    musicSectionAddForm: byId('music-section-add-form'),
    musicSuggestNote: byId('music-suggest-note'),
    privateChip: byId('private-chip'),
    privateNick: byId('private-nick'),
    privateCancel: byId('private-cancel'),
    composerForm: byId('composer-form'),
    input: byId('message-input'),
    formatBar: byId('format-bar'),
    sendButton: byId('send-button'),
    clearButton: byId('clear-button'),
    helpDialog: byId('help-dialog'),
    eventsDialog: byId('events-dialog'),
    servicesDialog: byId('services-dialog'),
    eventHistory: byId('event-history'),
    eventsClear: byId('events-clear'),
    errorDialog: byId('error-dialog'),
    errorMessage: byId('error-dialog-message'),
    errorHint: byId('error-dialog-hint'),
    errorReload: byId('error-dialog-reload'),
    kickedDialog: byId('kicked-dialog'),
    kickedMessage: byId('kicked-dialog-message'),
    kickedCountdown: byId('kicked-dialog-countdown'),
    kickedContinue: byId('kicked-continue'),
    nickMenu: byId('nick-menu'),
    toasts: byId('toasts'),
    notificationRegion: byId('notification-region'),
  };

  const initialTitle = (els.chatTitle && els.chatTitle.textContent)
    ? els.chatTitle.textContent.trim() || 'Чат'
    : 'Чат';

  const initialInputHistory = loadInputHistory();

  const state = {
    ws: null,
    stopped: false,
    ready: false,
    everReady: false,
    reconnectAttempt: 0,
    reconnectTimer: null,
    reconnectCountdown: null,
    reconnectAt: 0,
    pendingRoom: '',
    room: String(document.body.dataset.room || '').trim(),
    self: null,
    selfNick: String(document.body.dataset.nick || '').trim(),
    access: Number(document.body.dataset.access) || 0,
    ignore: new Set(),
    users: [],
    rooms: [],
    roomInfo: null,
    config: null,
    maxText: 1000,
    title: initialTitle,
    unread: 0,
    eventHistory: [],
    eventSeen: { mention: new Set(), private: new Set() },
    eventLastEffect: new Map(),
    privateTo: '',
    atBottom: true,
    unseen: 0,
    pings: new Map(),
    pingTimer: null,
    pingIntervalMs: 15000,
    lastPongAt: 0,
    inputHistory: initialInputHistory,
    historyIndex: initialInputHistory.length,
    inputDraft: '',
    soundEnabled: loadSoundPreference(),
    smileUsage: loadSmileUsage(),
    smilePanelVisible: loadSmilePanelVisible(),
    audioCtx: null,
    lastBeepAt: 0,
    kickedTarget: '/',
    kickedTimer: 0,
    kickedCountdownTimer: 0,
    bootStartedAt: 0,
    bootNeedsCookie: false,
    bootMinMs: BOOT_LOADING_MIN_MS,
    bootInitSeen: false,
    bootHidden: false,
    bootInterval: null,
    bootMaxTimer: null,
    musicData: null,
    musicLoading: false,
    musicReloadQueued: false,
    musicPollTimer: null,
    musicSubtab: 'library',
    musicErrorTimer: null,
    musicStatusTimer: null,
    musicAudio: null,
    musicPlayButton: null,
    sidebarMoreHeight: loadSidebarMoreHeight(),
    sidebarDrag: null,
  };

  // -------------------------------------------------------------------------
  // Self / settings helpers
  // -------------------------------------------------------------------------

  function selfSettings() {
    return (state.self && state.self.settings) || {};
  }

  function selfSet(name) {
    return selfSettings()[name] === true;
  }

  function isSelfNick(nick) {
    return !!nick && !!state.selfNick && String(nick).toLowerCase() === state.selfNick.toLowerCase();
  }

  function applySelf(self) {
    state.self = self && typeof self === 'object' ? self : null;
    state.selfNick = state.self && state.self.nick
      ? String(state.self.nick)
      : String(document.body.dataset.nick || '').trim();
    state.access = state.self ? (Number(state.self.access) || 0) : 0;
    const list = state.self && Array.isArray(state.self.ignore) ? state.self.ignore : [];
    state.ignore = new Set(list.map((n) => String(n).toLowerCase()));
    const personalSmiles = state.self && state.self.settings && Array.isArray(state.self.settings.personal_smiles)
      ? state.self.settings.personal_smiles
      : [];
    applyPersonalSmiles(personalSmiles);
    if (state.self && state.self.settings && typeof state.self.settings.theme === 'string') {
      const theme = String(state.self.settings.theme);
      if (/^[a-z0-9_-]{1,32}$/.test(theme)) document.documentElement.dataset.theme = theme;
    }
  }

  function updateSelfUi() {
    if (els.selfNick) els.selfNick.textContent = state.selfNick || 'гость';
  }

  function hasRight(name) {
    if (!state.config || !state.config.rights) return false;
    const needed = Number(state.config.rights[name]);
    if (!Number.isFinite(needed)) return false;
    return (Number(state.self && state.self.access) || 0) >= needed;
  }

  // -------------------------------------------------------------------------
  // Time formatting (legacy timeshow + timetype)
  // -------------------------------------------------------------------------

  function resolveShowTime() {
    const userValue = selfSettings().time_show;
    if (typeof userValue === 'number' && userValue >= 0) return userValue === 1 || userValue === 2 ? userValue : 0;
    const globalValue = state.config && typeof state.config.show_time === 'number' ? state.config.show_time : 1;
    return globalValue === 1 || globalValue === 2 ? globalValue : 0;
  }

  function clockParts(ts) {
    const config = state.config || {};
    const type = Number(config.time_type);
    const useLocal = type === 2;
    const offsetSeconds = Number(config.timezone_offset_seconds) || 0;
    const date = new Date((Number(ts) + (useLocal ? 0 : offsetSeconds)) * 1000);
    const get = (name) => (useLocal ? date['get' + name]() : date['getUTC' + name]());
    return {
      hour: get('Hours'),
      minute: get('Minutes'),
      second: get('Seconds'),
      day: get('Date'),
      month: get('Month') + 1,
      year: get('FullYear'),
    };
  }

  function formatClock(ts, withSeconds) {
    const parts = clockParts(ts);
    return pad2(parts.hour) + ':' + pad2(parts.minute) + (withSeconds ? ':' + pad2(parts.second) : '');
  }

  function formatDateTime(ts) {
    const parts = clockParts(ts);
    return pad2(parts.day) + '.' + pad2(parts.month) + '.' + parts.year + ', ' +
      pad2(parts.hour) + ':' + pad2(parts.minute) + ':' + pad2(parts.second);
  }

  function createTimeElement(ts) {
    const mode = resolveShowTime();
    if (!mode || !ts) return null;
    const el = document.createElement('time');
    el.className = 'time';
    const date = new Date(Number(ts) * 1000);
    if (!Number.isNaN(date.getTime())) el.dateTime = date.toISOString();
    el.textContent = '[' + formatClock(ts, mode === 2) + ']';
    el.title = formatDateTime(ts);
    return el;
  }

  function appendTime(row, ts) {
    const time = createTimeElement(ts);
    if (!time) return;
    row.append(time, document.createTextNode(' '));
  }

  // -------------------------------------------------------------------------
  // User styles (nick / text)
  // -------------------------------------------------------------------------

  function safeColor(value) {
    if (typeof value !== 'string') return '';
    const color = value.trim();
    return COLOR_RE.test(color) ? color : '';
  }

  function fontFamilyFor(value) {
    if (typeof value !== 'string') return '';
    return FONT_FAMILIES[value.trim().toLowerCase()] || '';
  }

  function applyUserStyle(el, style, kind, own) {
    if (!el || !style || typeof style !== 'object') return;
    const settings = selfSettings();
    if (!own) {
      if (kind === 'nick' && settings.ignore_nicks) return;
      if (kind === 'text' && settings.ignore_texts) return;
    }
    const ignoreFonts = !own && settings.ignore_fonts;
    if (!ignoreFonts) {
      const family = fontFamilyFor(style.font);
      if (family) el.style.fontFamily = family;
      const rawSize = Number(style.size);
      if (Number.isFinite(rawSize) && rawSize >= 8) {
        el.style.fontSize = Math.min(60, Math.round(rawSize)) + 'px';
      }
      if (typeof style.bold === 'boolean') {
        el.style.fontWeight = style.bold ? 'bold' : 'normal';
      }
    }
    const color = safeColor(style.color);
    const color2 = safeColor(style.color2);
    const color3 = safeColor(style.color3);
    const background = safeColor(style.background);
    if (color && color2) {
      const stops = color3 ? [color, color2, color3] : [color, color2];
      el.style.backgroundImage = 'linear-gradient(90deg, ' + stops.join(', ') + ')';
      el.style.webkitBackgroundClip = 'text';
      el.style.backgroundClip = 'text';
      el.style.color = 'transparent';
      el.style.webkitTextFillColor = 'transparent';
    } else {
      if (color) el.style.color = color;
      if (background) el.style.backgroundColor = background;
    }
  }

  // -------------------------------------------------------------------------
  // Mention detection (legacy rules: "ник:", " ник", "ник ", "ник,", exact)
  // -------------------------------------------------------------------------

  function mentionsSelf(text) {
    if (typeof text !== 'string' || !text || !state.selfNick) return false;
    const haystack = text.toLowerCase();
    const needle = state.selfNick.toLowerCase();
    let pos = haystack.indexOf(needle);
    while (pos !== -1) {
      const before = pos > 0 ? haystack[pos - 1] : '';
      const after = pos + needle.length < haystack.length ? haystack[pos + needle.length] : '';
      if ((!before || MENTION_BOUNDARY_RE.test(before)) && (!after || MENTION_BOUNDARY_RE.test(after))) {
        return true;
      }
      pos = haystack.indexOf(needle, pos + 1);
    }
    return false;
  }

  // -------------------------------------------------------------------------
  // Message rendering
  // -------------------------------------------------------------------------

  function starSpan() {
    return makeEl('span', 'msg-star', '*');
  }

  function createNickButton(nick, style, own, options) {
    const opts = options || {};
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'nick-link' + (opts.className ? ' ' + opts.className : '');
    button.dataset.action = 'nick';
    button.dataset.nick = String(nick);
    button.title = 'Вставить ник <' + nick + '> в поле ввода';
    button.setAttribute('aria-label', 'Вставить ник ' + nick + ' в поле ввода');

    const name = opts.graphic
      ? createGraphicNickImage(opts.graphic, nick)
      : makeEl('span', 'nick-name', String(nick));
    if (style && !opts.graphic) applyUserStyle(name, style, 'nick', own);

    if (opts.brackets !== false) {
      button.append(makeEl('span', 'nick-br', '<'), name, makeEl('span', 'nick-br', '>'));
    } else {
      button.append(name);
    }
    return button;
  }

  function createGraphicNickImage(url, nick) {
    const img = document.createElement('img');
    img.className = 'graphic-nick';
    img.src = String(url);
    img.alt = String(nick);
    img.title = String(nick);
    img.loading = 'lazy';
    img.decoding = 'async';
    img.addEventListener('error', () => {
      img.replaceWith(makeEl('span', 'nick-name', String(nick)));
    });
    return img;
  }

  function createPrivateLabel(view, from, to) {
    const fromNick = from && from.nick ? String(from.nick) : '';
    const toNick = to && to.nick ? String(to.nick) : '';
    const ownFrom = fromNick && isSelfNick(fromNick);
    const labelText = ownFrom ? 'Лично для' : 'Лично от';
    const targetNick = ownFrom ? toNick : fromNick;
    const label = document.createElement('button');
    label.type = 'button';
    label.className = 'priv-label' + (ownFrom ? '' : ' priv-get');
    label.dataset.action = 'private';
    if (targetNick) label.dataset.nick = targetNick;
    label.title = targetNick ? 'Написать лично ' + targetNick : 'Личное сообщение';

    if (!targetNick) {
      label.textContent = labelText;
      return label;
    }
    label.append(
      makeEl('span', 'priv-text', labelText + ' <'),
      makeEl('span', 'priv-nick', targetNick),
      makeEl('span', 'priv-text', '>')
    );
    return label;
  }

  function appendJoinPartContent(body, view, from, kind) {
    const phrase = typeof view.phrase === 'string' && view.phrase ? view.phrase : '';
    const nick = from && from.nick ? String(from.nick) : '';
    const nickClass = kind === 'join' ? 'join-nick' : 'part-nick';
    const graphic = from && from.graphic_nick ? from.graphic_nick : '';

    if (phrase) {
      const pieces = phrase.split('{@nick}');
      pieces.forEach((piece, index) => {
        if (piece) body.append(document.createTextNode(piece));
        if (index < pieces.length - 1) {
          if (nick) {
            body.append(createNickButton(nick, null, false, { brackets: true, className: nickClass, graphic }));
          } else {
            body.append(document.createTextNode('{@nick}'));
          }
        }
      });
    } else if (typeof view.text === 'string' && view.text) {
      body.append(document.createTextNode(view.text));
    } else if (nick) {
      body.append(createNickButton(nick, null, false, { brackets: true, className: nickClass, graphic }));
    }

    if (kind === 'part' && view.reason) {
      body.append(document.createTextNode(' (' + String(view.reason) + ')'));
    }
    if (view.host) {
      body.append(document.createTextNode('  '));
      const host = document.createElement('tt');
      host.className = 'msg-host';
      host.textContent = String(view.host);
      body.append(host);
    }
  }

  function appendMusicMessage(body, view) {
    const music = view && view.music && typeof view.music === 'object' ? view.music : null;
    if (!music || !(Number(music.track_id) > 0)) {
      body.append(makeEl('span', 'msg-text', view && typeof view.text === 'string' ? view.text : ''));
      return;
    }
    const attach = makeEl('span', 'music-attach');
    attach.append(makeEl('span', 'music-attach-note', '♪'));
    attach.append(makeEl('span', 'music-attach-title', music.title || 'Без названия'));
    if (music.artist) {
      attach.append(makeEl('span', 'music-attach-artist', ' — ' + music.artist));
    }
    const button = makeEl('button', 'retro-button music-play-button', '▶ Плей');
    button.type = 'button';
    button.dataset.musicPlay = String(music.track_id);
    button.setAttribute('aria-label', 'Включить ' + (music.title || 'трек'));
    button.setAttribute('aria-pressed', 'false');
    attach.append(' ', button);
    body.append(attach);
  }

  function createMessageRow(view) {
    const kind = typeof view.kind === 'string' && view.kind ? view.kind : 'public';
    const from = view.from && typeof view.from === 'object' ? view.from : null;
    const to = view.to && typeof view.to === 'object' ? view.to : null;
    const own = !!(from && from.nick && isSelfNick(from.nick));
    const row = makeEl('div', 'msg');
    row.dataset.kind = kind;
    if (view.id !== undefined && view.id !== null) row.dataset.id = String(view.id);
    appendTime(row, view.ts);

    const body = makeEl('span', 'msg-body');

    if (JOIN_PART_KINDS.has(kind)) {
      row.classList.add(kind === 'join' ? 'msg-join' : 'msg-part');
      body.append(starSpan(), document.createTextNode(' '));
      appendJoinPartContent(body, view, from, kind);
      row.append(body);
      return row;
    }

    if (kind === 'music') {
      row.classList.add('msg-music');
      if (from && from.nick) {
        body.append(createNickButton(String(from.nick), from.nick_style, own, {
          brackets: true,
          graphic: from.graphic_nick || '',
        }));
        body.append(document.createTextNode(' '));
      }
      appendMusicMessage(body, view);
      if (own && selfSet('highlight_own')) row.classList.add('own');
      row.append(body);
      return row;
    }

    if (!HTML_KINDS.has(kind)) {
      // Unknown kinds are rendered as plain safe text, never as HTML.
      row.classList.add('msg-notice');
      body.append(starSpan(), document.createTextNode(' '));
      const text = makeEl('span', 'msg-text', typeof view.text === 'string' ? view.text : '');
      body.append(text);
      row.append(body);
      return row;
    }

    if (kind === 'notice' || kind === 'mode') {
      row.classList.add(kind === 'mode' ? 'msg-mode' : 'msg-notice');
      if (kind === 'notice') body.append(starSpan(), document.createTextNode(' '));
      const content = makeEl('span', 'msg-text');
      if (typeof view.html === 'string' && view.html) content.innerHTML = view.html;
      else content.textContent = typeof view.text === 'string' ? view.text : '';
      body.append(content);
      row.append(body);
      return row;
    }

    // public / action / private / big
    if (kind === 'private') {
      row.classList.add('msg-private');
      body.append(createPrivateLabel(view, from, to), document.createTextNode(' '));
    } else {
      if (kind === 'action') {
        row.classList.add('msg-action');
        body.append(starSpan(), document.createTextNode(' '));
      }
      if (kind === 'big') row.classList.add('msg-big');
      if (from && from.nick) {
        body.append(createNickButton(String(from.nick), from.nick_style, own, {
          brackets: kind !== 'action',
          className: kind === 'action' ? 'nickme' : '',
          graphic: from.graphic_nick || '',
        }));
        body.append(document.createTextNode(' '));
      }
    }

    const content = makeEl('span', 'msg-text');
    if (typeof view.html === 'string' && view.html) content.innerHTML = view.html;
    else content.textContent = typeof view.text === 'string' ? view.text : '';
    applyUserStyle(content, from ? from.text_style : null, 'text', own);
    body.append(content);
    row.append(body);

    if (own && selfSet('highlight_own')) row.classList.add('own');
    if (!own && kind !== 'private' && selfSet('highlight_mention') && view.text && mentionsSelf(view.text)) {
      row.classList.add('mention');
    }
    return row;
  }

  function createNoticeRow(payload, mode) {
    const row = makeEl('div', 'msg ' + (mode ? 'msg-mode' : 'msg-notice'));
    row.dataset.kind = mode ? 'mode' : 'notice';
    if (payload && payload.admin) row.classList.add('admin-notice');
    appendTime(row, (payload && payload.ts) || Math.floor(Date.now() / 1000));

    const body = makeEl('span', 'msg-body');
    if (!mode) body.append(starSpan(), document.createTextNode(' '));
    const content = makeEl('span', 'msg-text');
    if (payload && typeof payload.html === 'string' && payload.html) content.innerHTML = payload.html;
    else content.textContent = payload && typeof payload.text === 'string' ? payload.text : '';
    body.append(content);
    row.append(body);
    return row;
  }

  function appendLocalNotice(text) {
    if (!text) return;
    addFeedRow(createNoticeRow({ text: String(text), ts: Math.floor(Date.now() / 1000) }, false));
  }

  // -------------------------------------------------------------------------
  // Feed / scrolling
  // -------------------------------------------------------------------------

  function removeFeedPlaceholder() {
    const placeholder = els.messages.querySelector('.feed-empty');
    if (placeholder) placeholder.remove();
  }

  function makeFeedPlaceholder(text) {
    return makeEl('div', 'feed-empty', text);
  }

  function isAtBottom() {
    const el = els.messages;
    return el.scrollHeight - el.scrollTop - el.clientHeight <= 80;
  }

  function scrollToBottom(behavior) {
    const reduceMotion = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const mode = (reduceMotion || document.hidden) ? 'auto' : (behavior || 'auto');
    try {
      els.messages.scrollTo({ top: els.messages.scrollHeight, behavior: mode });
    } catch (err) {
      els.messages.scrollTop = els.messages.scrollHeight;
    }
    state.atBottom = true;
  }

  function hideNewMessagesButton() {
    els.newMessages.hidden = true;
  }

  function showNewMessagesButton() {
    if (state.unseen <= 0) {
      hideNewMessagesButton();
      return;
    }
    els.newMessages.hidden = false;
    els.newMessages.textContent = 'Новые сообщения (' + state.unseen + ') ↓';
    els.newMessages.setAttribute('aria-label', 'Новых сообщений: ' + state.unseen + '. Прокрутить вниз');
  }

  function clearFeed(placeholderText) {
    stopMusicPlayback();
    els.messages.replaceChildren();
    if (placeholderText) els.messages.append(makeFeedPlaceholder(placeholderText));
    state.unseen = 0;
    state.atBottom = true;
    hideNewMessagesButton();
    scrollToBottom('auto');
  }

  function renderHistory(history) {
    stopMusicPlayback();
    els.messages.replaceChildren();
    const fragment = document.createDocumentFragment();
    let count = 0;
    (Array.isArray(history) ? history : []).forEach((view) => {
      if (!view || typeof view !== 'object') return;
      if (view.room && state.room && !sameName(view.room, state.room)) return;
      fragment.append(createMessageRow(view));
      count += 1;
    });
    if (count === 0) els.messages.append(makeFeedPlaceholder('Сообщений пока нет.'));
    else els.messages.append(fragment);
    state.unseen = 0;
    state.atBottom = true;
    hideNewMessagesButton();
    scrollToBottom('auto');
  }

  function addFeedRow(row, options) {
    const opts = options || {};
    removeFeedPlaceholder();
    const wasAtBottom = isAtBottom();
    els.messages.append(row);
    if (wasAtBottom || opts.forceScroll) {
      state.unseen = 0;
      hideNewMessagesButton();
      scrollToBottom('smooth');
    } else {
      state.unseen += 1;
      showNewMessagesButton();
    }
  }

  function handleFeedScroll() {
    if (isAtBottom()) {
      state.atBottom = true;
      state.unseen = 0;
      hideNewMessagesButton();
    } else {
      state.atBottom = false;
    }
  }

  function handleFeedImageLoad(event) {
    if (event.target instanceof HTMLImageElement && state.atBottom) {
      scrollToBottom('auto');
    }
  }

  // -------------------------------------------------------------------------
  // Private recipient and composer
  // -------------------------------------------------------------------------

  function updatePrivateUi() {
    const active = !!state.privateTo;
    els.privateChip.hidden = !active;
    els.privateNick.textContent = active ? state.privateTo : '';
    updateInputPlaceholder();
  }

  function updateInputPlaceholder() {
    let placeholder;
    if (state.ready) {
      placeholder = state.privateTo ? 'Лично для ' + state.privateTo + ':…' : 'Введите сообщение…';
    } else {
      placeholder = state.everReady ? 'Нет соединения…' : 'Подключение…';
    }
    els.input.placeholder = placeholder;
    els.input.setAttribute('aria-label', state.privateTo ? 'Личное сообщение для ' + state.privateTo : 'Сообщение');
  }

  function focusInput() {
    if (!els.input.disabled) {
      try {
        els.input.focus();
      } catch (err) {
        // ignore
      }
    }
  }

  function setPrivateRecipient(nick) {
    const target = String(nick || '').trim();
    if (!target) return;
    if (isSelfNick(target)) {
      addToast('Нельзя написать лично самому себе.', 'warn', 3500);
      return;
    }
    if (state.privateTo && sameName(state.privateTo, target)) {
      clearPrivateRecipient();
      return;
    }
    state.privateTo = target;
    updatePrivateUi();
    focusInput();
  }

  function clearPrivateRecipient(options) {
    const opts = options || {};
    if (!state.privateTo) return;
    state.privateTo = '';
    updatePrivateUi();
    if (!opts.silent) focusInput();
  }

  function maybeClearPrivateIfGone(announce) {
    if (!state.privateTo) return;
    const nick = state.privateTo;
    const present = state.users.some((u) => u && u.nick && sameName(u.nick, nick));
    if (!isSelfNick(nick) && present) return;
    clearPrivateRecipient({ silent: true });
    if (announce) {
      addToast('Получатель ' + nick + ' больше не в сети — личный режим отменён.', 'warn', 5000);
    }
  }

  function updateSendButton() {
    const text = els.input.value;
    els.sendButton.disabled = !state.ready || !text.trim() || countChars(text.trim()) > state.maxText;
  }

  function autoGrowInput() {
    const input = els.input;
    input.style.height = 'auto';
    const maxHeight = 120;
    input.style.height = Math.min(input.scrollHeight, maxHeight) + 'px';
    input.style.overflowY = input.scrollHeight > maxHeight ? 'auto' : 'hidden';
  }

  function updateStatusSelectDisabled() {
    const statuses = state.config && Array.isArray(state.config.statuses) ? state.config.statuses : [];
    els.statusSelect.disabled = !state.ready || statuses.length === 0;
  }

  function setReadyUi(ready) {
    if (ready) state.everReady = true;
    els.input.disabled = !ready;
    if (els.formatBar) {
      els.formatBar.querySelectorAll('button').forEach((button) => {
        button.disabled = !ready;
      });
    }
    els.roomSelect.disabled = !ready || state.rooms.length === 0;
    updateStatusSelectDisabled();
    updateSendButton();
    updateInputPlaceholder();
  }

  function applyComposerConfig() {
    const max = Math.max(1, Number(state.config && state.config.msg_max_text) || 1000);
    state.maxText = max;
    els.input.maxLength = max;
    updateSendButton();
  }

  function insertTextIntoInput(text, options) {
    if (els.input.disabled) {
      addToast('Нет соединения с чатом.', 'warn', 3000);
      return;
    }
    const shouldFocus = !options || options.focus !== false;
    const input = els.input;
    const start = typeof input.selectionStart === 'number' ? input.selectionStart : input.value.length;
    const end = typeof input.selectionEnd === 'number' ? input.selectionEnd : start;
    const before = input.value.slice(0, start);
    const after = input.value.slice(end);
    let next = before + text + after;
    if (countChars(next) > state.maxText) next = Array.from(next).slice(0, state.maxText).join('');
    input.value = next;
    const pos = Math.min(before.length + text.length, next.length);
    if (shouldFocus) input.focus();
    try {
      input.setSelectionRange(pos, pos);
    } catch (err) {
      // ignore
    }
    state.historyIndex = state.inputHistory.length;
    state.inputDraft = '';
    autoGrowInput();
    updateSendButton();
  }

  function insertNickIntoInput(nick) {
    if (!nick) return;
    insertTextIntoInput(String(nick) + ': ');
  }

  function setCaret(input, position) {
    try {
      input.setSelectionRange(position, position);
    } catch (err) {
      // ignore
    }
  }

  function rememberInput(text) {
    if (!text) return;
    const history = state.inputHistory;
    if (history[history.length - 1] !== text) history.push(text);
    while (history.length > MAX_INPUT_HISTORY) history.shift();
    state.historyIndex = history.length;
    state.inputDraft = '';
    safeSetStorage(INPUT_HISTORY_KEY, JSON.stringify(history.slice(-MAX_INPUT_HISTORY)));
  }

  function clearComposerInput() {
    els.input.value = '';
    state.historyIndex = state.inputHistory.length;
    state.inputDraft = '';
    autoGrowInput();
    updateSendButton();
  }

  function sendCurrentMessage() {
    if (!state.ready || !isSocketOpen()) {
      addToast('Нет соединения с чатом. Подождите переподключения.', 'warn', 4000);
      return;
    }
    const text = els.input.value.trim();
    if (!text) return;
    if (countChars(text) > state.maxText) {
      addToast('Слишком длинное сообщение (максимум ' + state.maxText + ' символов).', 'warn', 4000);
      return;
    }

    if (LOCAL_PING_RE.test(text)) {
      if (!sendPing(true)) {
        addToast('Нет соединения с чатом.', 'warn', 3000);
        return;
      }
      rememberInput(text);
      clearComposerInput();
      focusInput();
      return;
    }

    const payload = { type: 'send', text };
    if (state.privateTo) payload.to = state.privateTo;
    if (!sendWS(payload)) {
      addToast('Сообщение не отправлено: нет соединения.', 'warn', 4000);
      return;
    }
    rememberInput(text);
    clearComposerInput();
    focusInput();
  }

  function handleInputChanged() {
    state.historyIndex = state.inputHistory.length;
    state.inputDraft = '';
    autoGrowInput();
    updateSendButton();
  }

  function applyComposerFormatTag(tag) {
    const input = els.input;
    if (!input || input.disabled) return;
    const name = String(tag || '').toLowerCase();
    if (name !== 'b' && name !== 'i' && name !== 'u') return;
    const value = input.value;
    const start = typeof input.selectionStart === 'number' ? input.selectionStart : value.length;
    const end = typeof input.selectionEnd === 'number' ? input.selectionEnd : start;
    const selected = value.slice(start, end);
    const open = '[' + name + ']';
    const close = '[/' + name + ']';
    const next = value.slice(0, start) + open + selected + close + value.slice(end);
    if (countChars(next) > (Number(state.maxText) || 1000)) {
      addToast('Слишком длинное сообщение.', 'warn', 3000);
      return;
    }
    input.value = next;
    input.focus();
    if (selected) {
      input.setSelectionRange(start + open.length, start + open.length + selected.length);
    } else {
      input.setSelectionRange(start + open.length, start + open.length);
    }
    handleInputChanged();
  }

  function transliterateComposerText(text) {
    return String(text).split(/(\[(?:\/?)(?:b|i|u)\])/gi).map((part) => {
      if (/^\[(?:\/?)(?:b|i|u)\]$/i.test(part)) return part;
      let out = '';
      for (const ch of part) {
        const index = FORMAT_TRANSLIT_FROM.indexOf(ch);
        out += index >= 0 ? FORMAT_TRANSLIT_TO.charAt(index) : ch;
      }
      return out;
    }).join('');
  }

  function applyComposerTransliteration() {
    const input = els.input;
    if (!input || input.disabled) return;
    const value = input.value;
    const start = typeof input.selectionStart === 'number' ? input.selectionStart : value.length;
    const end = typeof input.selectionEnd === 'number' ? input.selectionEnd : start;
    if (start === end) {
      const next = transliterateComposerText(value);
      if (next === value) return;
      input.value = next;
      input.focus();
      input.setSelectionRange(next.length, next.length);
    } else {
      const selected = value.slice(start, end);
      const next = transliterateComposerText(selected);
      if (next === selected) return;
      input.value = value.slice(0, start) + next + value.slice(end);
      input.focus();
      input.setSelectionRange(start, start + next.length);
    }
    handleInputChanged();
  }

  function handleFormatBarClick(event) {
    const target = event.target instanceof Element
      ? event.target.closest('button[data-format-tag],button[data-format-translit]')
      : null;
    if (!target || !els.formatBar || !els.formatBar.contains(target)) return;
    if (target.dataset.formatTag) {
      applyComposerFormatTag(target.dataset.formatTag);
      return;
    }
    if (target.dataset.formatTranslit) applyComposerTransliteration();
  }

  function handleHistoryKey(event) {
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    const input = els.input;
    const length = state.inputHistory.length;
    if (!length) return;
    if (input.selectionStart !== input.selectionEnd) return;

    if (event.key === 'ArrowUp') {
      if (input.selectionStart !== 0) return;
      event.preventDefault();
      if (state.historyIndex <= 0) return;
      if (state.historyIndex >= length) state.inputDraft = input.value;
      state.historyIndex -= 1;
      input.value = state.inputHistory[state.historyIndex];
      setCaret(input, input.value.length);
      autoGrowInput();
      updateSendButton();
      return;
    }

    if (event.key === 'ArrowDown') {
      if (input.selectionEnd !== input.value.length) return;
      if (state.historyIndex >= length) return;
      event.preventDefault();
      state.historyIndex += 1;
      input.value = state.historyIndex >= length
        ? (state.inputDraft || '')
        : state.inputHistory[state.historyIndex];
      setCaret(input, input.value.length);
      autoGrowInput();
      updateSendButton();
    }
  }

  function handleInputKeyDown(event) {
    if (event.isComposing || event.keyCode === 229) return;
    if (event.key === 'Enter' && !event.shiftKey) {
      event.preventDefault();
      sendCurrentMessage();
      return;
    }
    if (event.key === 'Escape' && state.privateTo) {
      event.preventDefault();
      clearPrivateRecipient();
      return;
    }
    if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
      handleHistoryKey(event);
    }
  }

  // -------------------------------------------------------------------------
  // Room and status controls
  // -------------------------------------------------------------------------

  function renderRoomSelect() {
    const select = els.roomSelect;
    select.replaceChildren();
    const rooms = Array.isArray(state.rooms) ? state.rooms : [];
    if (rooms.length === 0) {
      const option = makeEl('option', '', state.room || 'Комната');
      option.value = state.room || '';
      select.append(option);
      select.disabled = true;
      return;
    }
    const seen = new Set();
    rooms.forEach((room) => {
      if (!room || !room.name) return;
      const name = String(room.name);
      if (seen.has(name)) return;
      seen.add(name);
      const title = room.title ? String(room.title) : '';
      const label = title && title !== name ? title + ' (#' + name + ')' : '#' + name;
      const option = makeEl('option', '', label);
      option.value = name;
      select.append(option);
    });
    if (state.room && !seen.has(state.room)) {
      const option = makeEl('option', '', '#' + state.room);
      option.value = state.room;
      select.append(option);
    }
    select.value = state.room;
    select.disabled = !state.ready;
  }

  function handleRoomSelectChange() {
    const room = els.roomSelect.value;
    if (!room || sameName(room, state.room)) return;
    if (!state.ready) {
      els.roomSelect.value = state.room;
      addToast('Нет соединения с чатом.', 'warn', 3000);
      return;
    }
    if (!sendWS({ type: 'room', room })) {
      els.roomSelect.value = state.room;
      addToast('Не удалось перейти в комнату.', 'warn', 3000);
      return;
    }
    state.pendingRoom = room;
  }

  function renderStatusSelect() {
    const select = els.statusSelect;
    select.replaceChildren();
    const statuses = state.config && Array.isArray(state.config.statuses) ? state.config.statuses : [];
    if (statuses.length === 0) {
      const option = makeEl('option', '', '—');
      option.value = '';
      select.append(option);
      updateStatusSelectDisabled();
      return;
    }
    statuses.forEach((label, index) => {
      const option = makeEl('option', '', String(label));
      option.value = String(index);
      select.append(option);
    });
    let current = state.self && state.self.settings && typeof state.self.settings.status_index === 'number'
      ? state.self.settings.status_index
      : (state.self && typeof state.self.status_index === 'number' ? state.self.status_index : 0);
    if (!Number.isInteger(current) || current < 0 || current >= statuses.length) current = 0;
    select.value = String(current);
    updateStatusSelectDisabled();
  }

  function handleStatusSelectChange() {
    if (!state.ready) {
      renderStatusSelect();
      return;
    }
    const index = Number(els.statusSelect.value);
    if (!Number.isInteger(index)) return;
    if (!sendWS({ type: 'status', index })) {
      addToast('Не удалось изменить статус: нет соединения.', 'warn', 3000);
      renderStatusSelect();
    }
  }

  // -------------------------------------------------------------------------
  // Topic
  // -------------------------------------------------------------------------

  function renderTopic(topic) {
    const html = topic && typeof topic.topic_html === 'string' ? topic.topic_html : '';
    const text = topic && typeof topic.topic_text === 'string' ? topic.topic_text : '';
    if (!html && !text) {
      els.topicBanner.hidden = true;
      els.topicBody.replaceChildren();
      els.topicMeta.replaceChildren();
      return;
    }
    els.topicBody.replaceChildren();
    if (html) els.topicBody.innerHTML = html;
    else els.topicBody.textContent = text;

    let meta = '';
    if (topic && topic.topic_author) meta += 'Топик изменил ' + String(topic.topic_author);
    if (topic && topic.topic_updated_at) {
      meta += (meta ? ' в ' : 'Топик изменён в ') + formatDateTime(topic.topic_updated_at);
    }
    els.topicMeta.textContent = meta;
    els.topicMeta.hidden = !meta;
    els.topicBanner.hidden = false;
  }

  function handleTopicEvent(payload) {
    if (!payload || typeof payload !== 'object') return;
    if (payload.room && state.room && !sameName(payload.room, state.room)) return;
    if (!state.roomInfo) state.roomInfo = { name: state.room };
    state.roomInfo.topic_html = typeof payload.topic_html === 'string' ? payload.topic_html : '';
    state.roomInfo.topic_text = typeof payload.topic_text === 'string' ? payload.topic_text : '';
    state.roomInfo.topic_author = typeof payload.topic_author === 'string' ? payload.topic_author : '';
    state.roomInfo.topic_updated_at = Number(payload.topic_updated_at) || 0;
    renderTopic(state.roomInfo);
  }

  // -------------------------------------------------------------------------
  // Title / unread
  // -------------------------------------------------------------------------

  function updateTitle() {
    const base = state.title || initialTitle || 'Чат';
    document.title = (state.unread > 0 ? '(' + state.unread + ') ' : '') + base;
  }

  function applyTitle(title) {
    const next = (typeof title === 'string' && title.trim()) ? title.trim() : (initialTitle || 'Чат');
    state.title = next;
    els.chatTitle.replaceChildren();
    const dot = next.indexOf('.');
    if (dot > 0 && dot < next.length - 1) {
      els.chatTitle.append(
        makeEl('span', 'titlelogo1', next.slice(0, dot + 1)),
        makeEl('span', 'titlelogo2', next.slice(dot + 1))
      );
    } else {
      els.chatTitle.append(makeEl('span', 'titlelogo1', next));
    }
    els.chatTitle.setAttribute('aria-label', next);
    updateTitle();
  }

  function markRead() {
    if (state.unread === 0) return;
    state.unread = 0;
    updateTitle();
  }

  function isUserAttending() {
    return !document.hidden && document.hasFocus();
  }

  // -------------------------------------------------------------------------
  // Toasts, browser notifications, sound
  // -------------------------------------------------------------------------

  function addToast(text, kind, timeout) {
    const message = String(text || '').trim();
    if (!message) return;
    const toast = makeEl('div', 'toast toast-' + (kind || 'info'));
    const textEl = makeEl('span', 'toast-text', message);
    const close = makeEl('button', 'toast-close', '×');
    close.type = 'button';
    close.setAttribute('aria-label', 'Закрыть уведомление');
    close.addEventListener('click', () => toast.remove());
    toast.append(textEl, close);
    els.toasts.append(toast);
    while (els.toasts.children.length > 4) {
      els.toasts.firstElementChild.remove();
    }
    if (els.notificationRegion) els.notificationRegion.textContent = message;
    window.setTimeout(() => toast.remove(), timeout || 6000);
  }

  function notificationsSupported() {
    return 'Notification' in window;
  }

  function notificationPermission() {
    return notificationsSupported() ? Notification.permission : 'unsupported';
  }

  function updateNotifyButton() {
    if (!els.notifyToggle) return;
    const permission = notificationPermission();
    if (permission === 'unsupported') {
      els.notifyToggle.textContent = 'Уведомления: н/д';
      els.notifyToggle.disabled = true;
      els.notifyToggle.title = 'Браузер не поддерживает уведомления';
      return;
    }
    els.notifyToggle.disabled = false;
    els.notifyToggle.setAttribute('aria-pressed', permission === 'granted' ? 'true' : 'false');
    if (permission === 'granted') {
      els.notifyToggle.textContent = 'Уведомления: вкл';
      els.notifyToggle.title = 'Браузерные уведомления включены';
    } else if (permission === 'denied') {
      els.notifyToggle.textContent = 'Уведомления: выкл';
      els.notifyToggle.title = 'Уведомления запрещены в настройках браузера';
    } else {
      els.notifyToggle.textContent = 'Уведомления: выкл';
      els.notifyToggle.title = 'Нажмите, чтобы запросить разрешение на уведомления';
    }
  }

  function handleNotifyToggle() {
    if (!notificationsSupported()) {
      addToast('Браузер не поддерживает уведомления.', 'warn', 4000);
      return;
    }
    const permission = Notification.permission;
    if (permission === 'granted') {
      addToast('Браузерные уведомления уже включены.', 'info', 3000);
      return;
    }
    if (permission === 'denied') {
      addToast('Уведомления запрещены в настройках браузера для этого сайта.', 'warn', 6000);
      return;
    }
    try {
      const result = Notification.requestPermission();
      Promise.resolve(result).then((value) => {
        updateNotifyButton();
        if (value === 'granted') addToast('Браузерные уведомления включены.', 'info', 3500);
        else addToast('Браузерные уведомления не разрешены.', 'warn', 3500);
      }).catch(() => {
        updateNotifyButton();
        addToast('Не удалось запросить разрешение на уведомления.', 'warn', 4000);
      });
    } catch (err) {
      addToast('Не удалось запросить разрешение на уведомления.', 'warn', 4000);
    }
  }

  function showBrowserNotification(title, body) {
    if (!notificationsSupported() || Notification.permission !== 'granted' || !document.hidden) return;
    try {
      const notification = new Notification(title, { body, silent: true });
      notification.onclick = () => {
        window.focus();
        try {
          notification.close();
        } catch (err) {
          // ignore
        }
      };
    } catch (err) {
      // Some browsers do not allow constructing Notification directly.
    }
  }

  function eventsSoundAllowed() {
    const globalEvents = state.config && state.config.events;
    return !!(globalEvents && globalEvents.enabled === true && selfSettings().events_enabled === true);
  }

  function eventsActive() {
    const globalEvents = state.config && state.config.events;
    return !!(globalEvents && globalEvents.enabled === true && selfSettings().events_enabled === true);
  }

  function eventPref(name) {
    const globalEvents = (state.config && state.config.events) || {};
    const base = globalEvents[name] && typeof globalEvents[name] === 'object' ? globalEvents[name] : {};
    const overrides = selfSettings().events;
    const override = overrides && typeof overrides === 'object' &&
      overrides[name] && typeof overrides[name] === 'object' ? overrides[name] : {};
    const pick = (key, fallback) => {
      if (Object.prototype.hasOwnProperty.call(override, key) && typeof override[key] === typeof fallback) {
        return override[key];
      }
      return fallback;
    };
    const cooldown = pick('cooldown_seconds', Number(base.cooldown_seconds) || 0);
    return {
      notify: pick('notify', base.notify === true),
      sound: pick('sound', base.sound === true),
      save: pick('save', base.save === true),
      cooldown: Math.max(0, Number(cooldown) || 0),
    };
  }

  function eventHistoryLimit() {
    const raw = state.config && state.config.events && state.config.events.history_size;
    const n = Number(raw);
    if (!Number.isFinite(n)) return 50;
    return Math.max(0, Math.min(100, Math.trunc(n)));
  }

  function messageEventText(view) {
    let text = '';
    if (view && typeof view.text === 'string') text = view.text;
    if (!text && view && typeof view.phrase === 'string') text = view.phrase;
    return truncateText(text.replace(/\s+/g, ' ').trim(), 500);
  }

  function pushEventHistory(name, nick, text, now) {
    if (!eventPref(name).save) return;
    const limit = eventHistoryLimit();
    if (limit <= 0) return;
    state.eventHistory.push({
      type: name,
      label: EVENT_LABELS[name] || name,
      time: now,
      nick: String(nick || ''),
      text: String(text || ''),
    });
    if (state.eventHistory.length > limit) {
      state.eventHistory.splice(0, state.eventHistory.length - limit);
    }
    if (els.eventsDialog && els.eventsDialog.open) renderEventHistory();
  }

  function renderEventHistory() {
    if (!els.eventHistory) return;
    els.eventHistory.replaceChildren();
    if (!state.eventHistory.length) {
      els.eventHistory.append(makeEl('p', 'modal-note', 'Важных событий пока нет.'));
      return;
    }
    const list = makeEl('div', 'event-list');
    const items = state.eventHistory.slice().reverse();
    for (const ev of items) {
      const item = makeEl('div', 'event-item');
      const meta = makeEl('div', 'event-meta');
      meta.append(makeEl('span', 'event-type', ev.label || ev.type || 'Событие'));
      meta.append(document.createTextNode(' · '));
      meta.append(makeEl('time', 'event-time', formatDateTime(Number(ev.time) / 1000)));
      const body = makeEl('div', 'event-body');
      if (ev.nick) {
        body.append(makeEl('b', 'event-nick', ev.nick));
        body.append(document.createTextNode(': '));
      }
      body.append(makeEl('span', 'event-text', ev.text));
      item.append(meta, body);
      list.append(item);
    }
    els.eventHistory.append(list);
  }

  function processEvent(name, info) {
    if (!eventsActive()) return;
    const prefs = eventPref(name);
    const now = Date.now();
    if (prefs.save) pushEventHistory(name, info.nick, info.text, now);
    if (prefs.cooldown > 0) {
      const last = state.eventLastEffect.get(name) || 0;
      if (now - last < prefs.cooldown * 1000) return;
    }
    let effected = false;
    if (prefs.notify) {
      if (!info.suppressToast && info.message) {
        addToast(info.message, info.toastKind || 'info', 7000);
      }
      if (info.countUnread && !isUserAttending()) {
        state.unread += 1;
        updateTitle();
      }
      if (info.message) {
        showBrowserNotification(state.title || 'Чат', info.message);
      }
      effected = true;
    }
    if (prefs.sound) {
      playNotificationSound();
      effected = true;
    }
    if (effected) state.eventLastEffect.set(name, now);
  }

  function ensureAudio() {
    if (state.audioCtx) {
      if (state.audioCtx.state === 'suspended') state.audioCtx.resume().catch(() => {});
      return;
    }
    const AudioCtor = window.AudioContext || window.webkitAudioContext;
    if (!AudioCtor) return;
    try {
      state.audioCtx = new AudioCtor();
    } catch (err) {
      state.audioCtx = null;
    }
  }

  function playNotificationSound() {
    if (!state.soundEnabled) return;
    if (!eventsSoundAllowed()) return;
    const ctx = state.audioCtx;
    if (!ctx) return;
    if (ctx.state === 'suspended') ctx.resume().catch(() => {});
    if (ctx.state !== 'running') return;
    const now = Date.now();
    if (now - state.lastBeepAt < 500) return;
    state.lastBeepAt = now;
    try {
      const t0 = ctx.currentTime;
      const oscillator = ctx.createOscillator();
      const gain = ctx.createGain();
      oscillator.type = 'sine';
      oscillator.frequency.setValueAtTime(880, t0);
      oscillator.frequency.setValueAtTime(660, t0 + 0.14);
      gain.gain.setValueAtTime(0.0001, t0);
      gain.gain.exponentialRampToValueAtTime(0.09, t0 + 0.02);
      gain.gain.exponentialRampToValueAtTime(0.0001, t0 + 0.3);
      oscillator.connect(gain);
      gain.connect(ctx.destination);
      oscillator.start(t0);
      oscillator.stop(t0 + 0.32);
      oscillator.onended = () => {
        try {
          oscillator.disconnect();
          gain.disconnect();
        } catch (err) {
          // ignore
        }
      };
    } catch (err) {
      // Sound must never break the chat.
    }
  }

  function updateSoundButton() {
    if (!els.soundToggle) return;
    const on = state.soundEnabled;
    els.soundToggle.textContent = on ? 'Звук: вкл' : 'Звук: выкл';
    els.soundToggle.setAttribute('aria-pressed', on ? 'true' : 'false');
    els.soundToggle.title = on ? 'Звук уведомлений включён' : 'Звук уведомлений выключен';
  }

  function handleSoundToggle() {
    state.soundEnabled = !state.soundEnabled;
    safeSetStorage(SOUND_PREF_KEY, state.soundEnabled ? '1' : '0');
    if (state.soundEnabled) ensureAudio();
    updateSoundButton();
    addToast(state.soundEnabled ? 'Звук уведомлений включён.' : 'Звук уведомлений выключен.', 'info', 2500);
  }

  function messagePreview(view) {
    let text = '';
    if (view && typeof view.text === 'string') text = view.text;
    if (!text && view && typeof view.phrase === 'string') text = view.phrase;
    return truncateText(text.replace(/\s+/g, ' ').trim(), 140);
  }

  function notifyForMessage(view) {
    const from = view && view.from;
    if (!from || !from.nick) return;
    const kind = typeof view.kind === 'string' ? view.kind : '';
    const nick = String(from.nick);
    const self = isSelfNick(nick);

    if (kind === 'join') {
      if (self) return;
      const text = messageEventText(view) || 'входит в чат';
      processEvent('join', {
        nick,
        text,
        message: nick + ' вошёл в чат',
        toastKind: 'info',
        countUnread: false,
      });
      return;
    }
    if (self) return;

    let category = '';
    let seen = null;
    if (kind === 'private') {
      category = 'private';
      seen = state.eventSeen.private;
    } else if (kind === 'public' || kind === 'action' || kind === 'big') {
      if (mentionsSelf(view.text)) {
        category = 'mention';
        seen = state.eventSeen.mention;
      }
    }
    if (!category) return;

    const key = nick.toLowerCase();
    const repeated = !!(seen && seen.has(key));
    if (seen) seen.add(key);
    const eventName = category === 'private'
      ? (repeated ? 'private_repeat' : 'private_first')
      : (repeated ? 'mention_repeat' : 'mention_first');
    const preview = messagePreview(view);
    const heading = category === 'private' ? 'Лично от ' + nick : nick + ' упоминает вас';
    const message = preview ? heading + ': ' + preview : heading;
    processEvent(eventName, {
      nick,
      text: messageEventText(view),
      message,
      toastKind: category === 'private' ? 'private' : 'mention',
      countUnread: true,
    });
  }

  // -------------------------------------------------------------------------
  // Ping / latency
  // -------------------------------------------------------------------------

  function updateLatency(rtt) {
    if (!els.latency) return;
    if (rtt === null || rtt === undefined) {
      els.latency.textContent = 'Лаг: —';
      els.latency.dataset.quality = 'none';
      els.latency.setAttribute('aria-label', 'Задержка: нет данных');
      els.latency.title = 'Задержка до сервера';
      return;
    }
    const value = Math.max(0, Math.round(Number(rtt) || 0));
    els.latency.textContent = 'Лаг: ' + value + ' мс';
    els.latency.dataset.quality = value < 150 ? 'good' : (value < 400 ? 'ok' : 'bad');
    els.latency.setAttribute('aria-label', 'Задержка: ' + value + ' миллисекунд');
    els.latency.title = 'Задержка до сервера: ' + value + ' мс';
  }

  function clearPendingPings() {
    state.pings.forEach((entry) => window.clearTimeout(entry.timer));
    state.pings.clear();
  }

  function stopPingLoop() {
    if (state.pingTimer !== null) {
      window.clearInterval(state.pingTimer);
      state.pingTimer = null;
    }
  }

  function sendPing(showNotice) {
    if (!isSocketOpen()) {
      if (showNotice) appendLocalNotice('Ping: нет соединения.');
      return false;
    }
    const t = Date.now();
    const existing = state.pings.get(t);
    if (existing) window.clearTimeout(existing.timer);
    const expiration = showNotice ? 5000 : Math.max(10000, state.pingIntervalMs * 2);
    const entry = { t, showNotice: !!showNotice, timer: 0 };
    entry.timer = window.setTimeout(() => {
      if (state.pings.get(t) !== entry) return;
      state.pings.delete(t);
      if (entry.showNotice) appendLocalNotice('Ping: нет ответа.');
    }, expiration);
    state.pings.set(t, entry);
    if (!sendWS({ type: 'ping', t })) {
      window.clearTimeout(entry.timer);
      state.pings.delete(t);
      if (showNotice) appendLocalNotice('Ping: нет соединения.');
      return false;
    }
    return true;
  }

  function startPingLoop() {
    stopPingLoop();
    const seconds = Math.max(10, Number(state.config && state.config.ping_interval_seconds) || 15);
    state.pingIntervalMs = seconds * 1000;
    state.lastPongAt = Date.now();
    state.pingTimer = window.setInterval(() => {
      if (!state.ready || !isSocketOpen()) return;
      const staleLimit = Math.max(45000, state.pingIntervalMs * 3);
      if (!document.hidden && state.lastPongAt && Date.now() - state.lastPongAt > staleLimit) {
        try {
          state.ws.close(4000, 'ping timeout');
        } catch (err) {
          // ignore
        }
        return;
      }
      sendPing(false);
    }, state.pingIntervalMs);
    sendPing(false);
  }

  function handlePong(payload) {
    const now = Date.now();
    let sentAt = payload && payload.t !== undefined ? Number(payload.t) : NaN;
    let entry = state.pings.get(sentAt);
    if (!entry) {
      const first = state.pings.keys().next();
      if (!first.done) {
        sentAt = first.value;
        entry = state.pings.get(sentAt);
      }
    }
    if (entry) {
      window.clearTimeout(entry.timer);
      state.pings.delete(sentAt);
    }
    const rtt = Number.isFinite(sentAt) ? Math.max(0, now - sentAt) : 0;
    state.lastPongAt = now;
    updateLatency(rtt);
    if (entry && entry.showNotice) appendLocalNotice('Ping: ' + Math.round(rtt) + ' мс.');
  }

  function handlePingAll(payload) {
    if (!payload || payload.id === undefined || payload.id === null) return;
    sendWS({ type: 'pingall_result', id: String(payload.id) });
  }

  // -------------------------------------------------------------------------
  // Connection / reconnect
  // -------------------------------------------------------------------------

  function isSocketOpen() {
    return !!(state.ws && state.ws.readyState === WebSocket.OPEN);
  }

  function sendWS(payload) {
    if (!isSocketOpen()) return false;
    try {
      state.ws.send(JSON.stringify(payload));
      return true;
    } catch (err) {
      return false;
    }
  }

  function setConnectionState(status, text) {
    if (!els.connIndicator) return;
    els.connIndicator.dataset.state = status;
    els.connText.textContent = text || CONNECTION_LABELS[status] || status;
  }

  function updateBootLoading() {
    if (!els.chatLoading || state.bootHidden) return;
    const elapsed = Date.now() - state.bootStartedAt;
    const percent = Math.min(100, Math.floor((elapsed * 100) / state.bootMinMs));
    if (els.chatLoadingFill) els.chatLoadingFill.style.width = percent + '%';
    if (els.chatLoadingPercent) els.chatLoadingPercent.textContent = percent + '%';
    if (els.chatLoadingBar) els.chatLoadingBar.setAttribute('aria-valuenow', String(percent));
    if (percent >= 100 && !state.bootInitSeen) {
      if (els.chatLoadingText) els.chatLoadingText.textContent = 'Ожидание ответа сервера…';
      if (els.chatLoadingNote) {
        els.chatLoadingNote.textContent = 'Сервер пока не отвечает. Пожалуйста, подождите…';
      }
    }
    if (state.bootInitSeen && elapsed >= state.bootMinMs) {
      hideBootLoading();
    }
  }

  function markBootInit() {
    state.bootInitSeen = true;
    if (els.chatLoading && !state.bootHidden && els.chatLoadingText) {
      els.chatLoadingText.textContent = 'Загрузка сообщений…';
    }
    updateBootLoading();
  }

  function startBootLoading() {
    if (!els.chatLoading) return;
    const fast = hasChatBootCookie();
    state.bootStartedAt = Date.now();
    state.bootNeedsCookie = !fast;
    state.bootMinMs = fast ? BOOT_LOADING_FAST_MS : BOOT_LOADING_MIN_MS;
    state.bootInitSeen = false;
    state.bootHidden = false;
    els.chatLoading.hidden = false;
    if (els.chatWindow) els.chatWindow.setAttribute('aria-busy', 'true');
    if (els.chatLoadingText) els.chatLoadingText.textContent = 'Подключение к серверу…';
    if (els.chatLoadingNote) {
      els.chatLoadingNote.textContent = 'Пожалуйста, подождите. Подключаемся к серверу и загружаем сообщения.';
    }
    updateBootLoading();
    state.bootInterval = window.setInterval(updateBootLoading, 100);
    state.bootMaxTimer = window.setTimeout(hideBootLoading, BOOT_LOADING_MAX_MS);
  }

  function hideBootLoading() {
    if (state.bootHidden) return;
    state.bootHidden = true;
    if (state.bootInterval !== null) {
      window.clearInterval(state.bootInterval);
      state.bootInterval = null;
    }
    if (state.bootMaxTimer !== null) {
      window.clearTimeout(state.bootMaxTimer);
      state.bootMaxTimer = null;
    }
    if (els.chatWindow) els.chatWindow.removeAttribute('aria-busy');
    if (els.chatLoading) els.chatLoading.hidden = true;
    if (state.bootInitSeen && state.bootNeedsCookie) {
      issueChatBootCookie();
      state.bootNeedsCookie = false;
    }
    if (state.ready && state.ws && state.ws.readyState === WebSocket.OPEN) {
      setConnectionState('online');
    }
  }

  function clearReconnectTimer() {
    if (state.reconnectTimer !== null) {
      window.clearTimeout(state.reconnectTimer);
      state.reconnectTimer = null;
    }
    if (state.reconnectCountdown !== null) {
      window.clearInterval(state.reconnectCountdown);
      state.reconnectCountdown = null;
    }
    state.reconnectAt = 0;
  }

  function updateReconnectCountdown() {
    if (!state.reconnectAt) return;
    const left = Math.max(0, Math.ceil((state.reconnectAt - Date.now()) / 1000));
    els.connText.textContent = left > 0 ? 'Переподключение через ' + left + ' с…' : 'Подключение…';
  }

  function scheduleReconnect() {
    if (state.stopped) return;
    if (state.reconnectTimer !== null) return;
    const socket = state.ws;
    if (socket && (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)) return;
    const exponent = Math.min(state.reconnectAttempt, 8);
    state.reconnectAttempt = Math.min(state.reconnectAttempt + 1, 30);
    const base = Math.min(RECONNECT_MAX_MS, RECONNECT_BASE_MS * Math.pow(2, exponent));
    const delay = base + Math.floor(Math.random() * 400);
    state.reconnectAt = Date.now() + delay;
    setConnectionState('reconnecting');
    updateReconnectCountdown();
    const timer = window.setTimeout(() => {
      if (state.reconnectTimer !== timer) return;
      state.reconnectTimer = null;
      if (state.reconnectCountdown !== null) {
        window.clearInterval(state.reconnectCountdown);
        state.reconnectCountdown = null;
      }
      connect();
    }, delay);
    state.reconnectTimer = timer;
    state.reconnectCountdown = window.setInterval(updateReconnectCountdown, 500);
  }

  function connect() {
    if (state.stopped) return;
    clearReconnectTimer();
    if (state.ws && (state.ws.readyState === WebSocket.OPEN || state.ws.readyState === WebSocket.CONNECTING)) return;
    const room = state.pendingRoom || state.room || '';
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const url = protocol + '//' + window.location.host + '/ws?room=' + encodeURIComponent(room);
    let socket;
    try {
      socket = new WebSocket(url);
    } catch (err) {
      setConnectionState('reconnecting');
      scheduleReconnect();
      return;
    }
    state.ws = socket;
    setConnectionState('connecting');

    socket.addEventListener('open', () => {
      if (state.ws !== socket) return;
      state.lastPongAt = Date.now();
      setConnectionState('syncing');
    });
    socket.addEventListener('message', (event) => {
      if (state.ws !== socket) return;
      handleSocketMessage(event.data);
    });
    socket.addEventListener('close', () => {
      if (state.ws !== socket) return;
      state.ws = null;
      handleSocketClosed();
    });
    socket.addEventListener('error', () => {
      // The close event that follows schedules the reconnect.
    });
  }

  function handleSocketClosed() {
    state.ready = false;
    stopPingLoop();
    clearPendingPings();
    updateLatency(null);
    setReadyUi(false);
    if (state.stopped) {
      setConnectionState('offline');
      return;
    }
    setConnectionState('reconnecting');
    scheduleReconnect();
  }

  function stopConnection() {
    state.stopped = true;
    state.ready = false;
    hideBootLoading();
    clearReconnectTimer();
    stopPingLoop();
    clearPendingPings();
    updateLatency(null);
    setReadyUi(false);
    setConnectionState('offline');
    const socket = state.ws;
    state.ws = null;
    if (socket) {
      try {
        socket.close(1000, 'client stop');
      } catch (err) {
        // ignore
      }
    }
  }

  function handleWindowOnline() {
    if (state.stopped) return;
    if (state.ws && (state.ws.readyState === WebSocket.OPEN || state.ws.readyState === WebSocket.CONNECTING)) {
      if (state.ready) sendPing(false);
      return;
    }
    clearReconnectTimer();
    connect();
  }

  function handleWindowOffline() {
    addToast('Соединение с интернетом потеряно.', 'warn', 4000);
  }

  function handlePageHide() {
    stopConnection();
  }

  function handlePageShow(event) {
    if (!event.persisted) return;
    state.stopped = false;
    state.ready = false;
    state.reconnectAttempt = 0;
    connect();
  }

  // -------------------------------------------------------------------------
  // Dialogs
  // -------------------------------------------------------------------------

  function openDialog(dialog) {
    if (!dialog || dialog.open) return;
    try {
      if (typeof dialog.showModal === 'function') dialog.showModal();
      else dialog.setAttribute('open', '');
    } catch (err) {
      try {
        dialog.setAttribute('open', '');
      } catch (ignored) {
        // ignore
      }
    }
  }

  function closeKickedTimers() {
    if (state.kickedTimer) {
      window.clearTimeout(state.kickedTimer);
      state.kickedTimer = 0;
    }
    if (state.kickedCountdownTimer) {
      window.clearInterval(state.kickedCountdownTimer);
      state.kickedCountdownTimer = 0;
    }
  }

  function safeRedirectTarget(target) {
    if (typeof target !== 'string' || !target.trim()) return '/';
    try {
      const url = new URL(target, window.location.href);
      if (url.origin === window.location.origin) return url.pathname + url.search + url.hash;
    } catch (err) {
      // ignore
    }
    return '/';
  }

  function navigateFromKick() {
    closeKickedTimers();
    window.location.assign(state.kickedTarget || '/');
  }

  function openKickedDialog(message, redirect) {
    state.kickedTarget = safeRedirectTarget(redirect);
    els.kickedMessage.textContent = message || 'Соединение с чатом закрыто.';
    closeKickedTimers();
    let secondsLeft = 3;
    els.kickedCountdown.textContent = 'Переход через ' + secondsLeft + ' с…';
    openDialog(els.kickedDialog);
    state.kickedTimer = window.setTimeout(navigateFromKick, secondsLeft * 1000);
    state.kickedCountdownTimer = window.setInterval(() => {
      secondsLeft -= 1;
      if (secondsLeft > 0) els.kickedCountdown.textContent = 'Переход через ' + secondsLeft + ' с…';
      else els.kickedCountdown.textContent = 'Переход…';
    }, 1000);
  }

  // -------------------------------------------------------------------------
  // Mobile userlist drawer
  // -------------------------------------------------------------------------

  function isMobileLayout() {
    return MOBILE_QUERY.matches;
  }

  function isDrawerOpen() {
    return els.onlinePanel.classList.contains('is-open');
  }

  function openDrawer() {
    if (!isMobileLayout() || isDrawerOpen()) return;
    els.onlinePanel.classList.add('is-open');
    els.drawerBackdrop.hidden = false;
    els.onlineToggle.setAttribute('aria-expanded', 'true');
    try {
      els.onlineClose.focus({ preventScroll: true });
    } catch (err) {
      els.onlineClose.focus();
    }
  }

  function closeDrawer(restoreFocus) {
    if (!isDrawerOpen()) return;
    els.onlinePanel.classList.remove('is-open');
    els.drawerBackdrop.hidden = true;
    els.onlineToggle.setAttribute('aria-expanded', 'false');
    if (restoreFocus && isMobileLayout()) {
      try {
        els.onlineToggle.focus({ preventScroll: true });
      } catch (err) {
        els.onlineToggle.focus();
      }
    }
  }

  function handleMobileLayoutChange(event) {
    if (!event.matches) closeDrawer(false);
  }

  // -------------------------------------------------------------------------
  // Online list
  // -------------------------------------------------------------------------

  function renderUsers() {
    if (!els.onlineList) return;
    const active = document.activeElement;
    let focusAction = '';
    let focusNick = '';
    if (active instanceof Element && els.onlineList.contains(active)) {
      focusAction = active.dataset.action || '';
      focusNick = active.dataset.nick || '';
    }

    const all = (Array.isArray(state.users) ? state.users.slice() : [])
      .filter((user) => user && user.nick)
      .sort((a, b) => String(a.nick).toLowerCase().localeCompare(String(b.nick).toLowerCase(), 'ru'));

    const fragment = document.createDocumentFragment();
    if (all.length === 0) {
      const tr = makeEl('tr', 'online-empty-row');
      const td = makeEl('td', '', 'В комнате пока никого нет.');
      td.colSpan = 3;
      tr.append(td);
      fragment.append(tr);
    } else {
      all.forEach((user) => fragment.append(createUserRow(user)));
    }
    els.onlineList.replaceChildren(fragment);
    els.onlineCount.textContent = String(all.length);
    els.onlineToggleCount.textContent = String(all.length);

    if (focusAction && focusNick) {
      const buttons = els.onlineList.querySelectorAll('button[data-action]');
      for (const button of buttons) {
        if (button.dataset.action === focusAction && button.dataset.nick === focusNick) {
          try {
            button.focus({ preventScroll: true });
          } catch (err) {
            button.focus();
          }
          break;
        }
      }
    }
  }

  function createUserRow(user) {
    const nick = String(user.nick);
    const self = isSelfNick(nick);
    const ignored = state.ignore.has(nick.toLowerCase());
    const tr = document.createElement('tr');
    tr.className = 'ul-row';
    if (self) tr.classList.add('is-self');
    if (user.lost) tr.classList.add('is-lost');
    if (ignored) tr.classList.add('is-ignored');

    const tdIgnore = makeEl('td', 'ul-ignore');
    if (!self) {
      const checkbox = makeEl('button', 'ignore-check');
      checkbox.type = 'button';
      checkbox.dataset.action = 'ignore';
      checkbox.dataset.nick = nick;
      checkbox.setAttribute('role', 'checkbox');
      checkbox.setAttribute('aria-checked', ignored ? 'true' : 'false');
      checkbox.title = ignored ? 'Снять игнор с ' + nick : 'Игнорировать ' + nick;
      checkbox.setAttribute('aria-label', checkbox.title);
      if (ignored) {
        const check = document.createElement('img');
        check.src = '/static/orig/box-check.gif';
        check.width = 14;
        check.height = 14;
        check.alt = '';
        checkbox.append(check);
      }
      tdIgnore.append(checkbox);
    }
    tr.append(tdIgnore);

    const tdNick = makeEl('td', 'ul-nick');
    if (!self && hasRight('ip')) {
      const ban = document.createElement('a');
      ban.className = 'ban-link';
      ban.href = '/admin/bans?nick=' + encodeURIComponent(nick) +
        '&host=' + encodeURIComponent(String(user.host || ''));
      ban.target = '_blank';
      ban.rel = 'noopener noreferrer';
      ban.textContent = '[B]';
      ban.title = 'Бан ' + nick;
      ban.setAttribute('aria-label', 'Открыть бан-панель для ' + nick);
      tdNick.append(ban);
    }

    const copy = makeEl('button', 'nick-copy', '<');
    copy.type = 'button';
    copy.dataset.action = 'nick';
    copy.dataset.nick = nick;
    copy.title = 'Написать ник <' + nick + '> в поле для ввода';
    copy.setAttribute('aria-label', 'Вставить ник ' + nick + ' в поле ввода');
    tdNick.append(copy);

    const nickButton = makeEl('button', 'user-nick', nick);
    nickButton.type = 'button';
    nickButton.dataset.action = 'nick';
    nickButton.dataset.nick = nick;
    nickButton.className = 'user-nick ' + (self ? 'is-self' : (nick.length > 12 ? 'long' : 'nicklist'));
    nickButton.title = 'Подставить «' + nick + ': » в поле ввода';
    nickButton.setAttribute('aria-label', 'Вставить ник ' + nick + ' в поле ввода');
    if (user.graphic_nick) {
      nickButton.textContent = '';
      nickButton.append(createGraphicNickImage(user.graphic_nick, nick));
      nickButton.classList.add('has-graphic-nick');
    }
    tdNick.append(nickButton);

    if (!self) {
      const pm = makeEl('button', 'priv-link', 'ЛС');
      pm.type = 'button';
      pm.dataset.action = 'private';
      pm.dataset.nick = nick;
      pm.title = 'Личное сообщение для ' + nick;
      pm.setAttribute('aria-label', 'Написать лично ' + nick);
      tdNick.append(document.createTextNode(' '), pm);
    }

    if (user.auth) {
      const sex = Number(user.sex) === 1 ? 'М' : (Number(user.sex) === 2 ? 'Ж' : '?');
      const sexLabel = makeEl('span', 'statlist', ' (' + sex + ')');
      sexLabel.title = 'Пол (виден только у авторизованных)';
      tdNick.append(sexLabel);
    }
    if (Number(user.access) > 0) {
      const access = makeEl('span', 'statlist', ' [' + user.access + ']');
      access.title = 'Уровень доступа: ' + user.access;
      tdNick.append(access);
    }
    tr.append(tdNick);

    const tdStatus = makeEl('td', 'ul-status');
    if (user.lost) {
      tdStatus.append(makeEl('span', 'clistc2', 'нет связи'));
      if (user.away) {
        const away = makeEl('span', 'clistaway', 'AWAY: ' + String(user.away));
        away.title = 'Отошёл: ' + String(user.away);
        tdStatus.append(document.createElement('br'), away);
      }
    } else {
      if (user.status) {
        const status = makeEl('span', 'clist', String(user.status));
        status.title = 'Статус';
        tdStatus.append(status);
      }
      if (user.away) {
        if (user.status) tdStatus.append(document.createElement('br'));
        const away = makeEl('span', 'clistaway', 'AWAY: ' + String(user.away));
        away.title = 'Отошёл: ' + String(user.away);
        tdStatus.append(away);
      }
    }
    tr.append(tdStatus);

    const tip = [];
    if (user.host) tip.push('Хост: ' + user.host);
    if (user.ip) tip.push('IP: ' + user.ip);
    if (tip.length) tr.title = tip.join('\n');
    return tr;
  }

  function handleOnlineClick(event) {
    const target = event.target instanceof Element ? event.target.closest('button[data-action]') : null;
    if (!target || !els.onlineList.contains(target)) return;
    const action = target.dataset.action;
    const nick = target.dataset.nick || '';
    if (!nick) return;

    if (action === 'nick') {
      if (isDrawerOpen()) closeDrawer(false);
      insertNickIntoInput(nick);
      return;
    }
    if (action === 'private') {
      setPrivateRecipient(nick);
      if (isDrawerOpen()) closeDrawer(false);
      focusInput();
      return;
    }
    if (action === 'ignore') {
      toggleIgnore(nick);
    }
  }

  function toggleIgnore(nick) {
    if (!state.ready) {
      addToast('Нет соединения с чатом.', 'warn', 3000);
      return;
    }
    const action = state.ignore.has(String(nick).toLowerCase()) ? 'remove' : 'add';
    if (!sendWS({ type: 'ignore', nick, action })) {
      addToast('Не удалось изменить игнор.', 'warn', 3000);
    }
  }

  // -------------------------------------------------------------------------
  // Server events
  // -------------------------------------------------------------------------

  function handleInit(payload) {
    const config = payload.config && typeof payload.config === 'object' ? payload.config : {};
    const room = payload.room && typeof payload.room === 'object' ? payload.room : {};
    const self = payload.self && typeof payload.self === 'object' ? payload.self : null;
    const previousRoom = state.room;

    state.config = config;
    applySelf(self);
    state.roomInfo = room;
    state.room = String(room.name || state.pendingRoom || state.room || config.default_room || 'main').trim();
    state.pendingRoom = '';
    state.rooms = Array.isArray(payload.rooms) ? payload.rooms : [];
    state.users = Array.isArray(payload.users) ? payload.users : [];
    state.ready = true;
    state.reconnectAttempt = 0;

    if (previousRoom && !sameName(previousRoom, state.room)) {
      clearPrivateRecipient({ silent: true });
    } else if (state.privateTo) {
      maybeClearPrivateIfGone(false);
    }

    applyTitle(config.title || initialTitle);
    applyComposerConfig();
    updateSelfUi();
    renderRoomSelect();
    renderStatusSelect();
    renderTopic(state.roomInfo);
    renderUsers();
    renderHistory(Array.isArray(payload.history) ? payload.history : []);
    updatePrivateUi();
    markBootInit();
    if (state.bootHidden) {
      setConnectionState('online');
    } else {
      setConnectionState('syncing', 'Загрузка сообщений…');
    }
    setReadyUi(true);
    startPingLoop();
    updateNotifyButton();
    updateSoundButton();
    autoGrowInput();
  }

  function handleMessageEvent(payload) {
    const view = payload && payload.message;
    if (!view || typeof view !== 'object') return;
    const kind = typeof view.kind === 'string' && view.kind ? view.kind : 'public';
    const own = !!(view.from && view.from.nick && isSelfNick(view.from.nick));
    // Public room traffic only belongs to the current room; private messages
    // are addressed to the recipient regardless of which room they are in.
    if (kind !== 'private' && view.room && state.room && !sameName(view.room, state.room)) return;
    const row = createMessageRow(view);
    addFeedRow(row, { forceScroll: own && CONTENT_KINDS.has(kind) });
    notifyForMessage(view);
  }

  function handleUsersEvent(payload) {
    if (!payload || typeof payload !== 'object') return;
    if (payload.room && state.room && !sameName(payload.room, state.room)) return;
    state.users = Array.isArray(payload.users) ? payload.users : [];
    renderUsers();
    maybeClearPrivateIfGone(true);
  }

  function handleNoticeEvent(payload) {
    if (!payload || typeof payload !== 'object') return;
    const html = typeof payload.html === 'string' ? payload.html : '';
    const text = typeof payload.text === 'string' ? payload.text : '';
    if (!html && !text) return;

    if (state.pendingRoom && text.indexOf('Комната не найдена') === 0) {
      state.pendingRoom = '';
      renderRoomSelect();
    }

    const mode = /^\s*\*\*\*/.test(text);
    addFeedRow(createNoticeRow(payload, mode));
    if (payload.admin) addToast(text || 'Уведомление администратора', 'admin', 7000);
    processEvent('notice', {
      nick: payload.admin ? 'Администратор' : 'Сервер',
      text,
      message: text || (payload.admin ? 'Уведомление администратора' : 'Служебное сообщение'),
      toastKind: payload.admin ? 'admin' : 'info',
      suppressToast: !!payload.admin,
      countUnread: false,
    });
  }

  function handleSelfUpdateEvent(payload) {
    if (!payload || !payload.self || typeof payload.self !== 'object') return;
    applySelf(payload.self);
    updateSelfUi();
    renderStatusSelect();
    renderUsers();
    maybeClearPrivateIfGone(false);
    updatePrivateUi();
    updateSendButton();
    updateSoundButton();
  }

  function handleIgnoreUpdatedEvent(payload) {
    const list = payload && Array.isArray(payload.ignore) ? payload.ignore : [];
    state.ignore = new Set(list.map((n) => String(n).toLowerCase()));
    if (state.self) state.self.ignore = list.map((n) => String(n));
    renderUsers();
  }

  function handleHistoryClearedEvent() {
    clearFeed('Сообщений пока нет.');
  }

  function handleKickedEvent(payload) {
    const message = payload && typeof payload.message === 'string' ? payload.message : '';
    const reconnect = !!(payload && payload.reconnect === true);
    if (!reconnect) {
      stopConnection();
      openKickedDialog(message, payload && payload.redirect);
      return;
    }
    addToast(message || 'Соединение закрыто сервером. Переподключение…', 'warn', 7000);
    const socket = state.ws;
    if (socket && socket.readyState <= WebSocket.OPEN) {
      try {
        socket.close(4001, 'kicked, reconnecting');
      } catch (err) {
        // ignore
      }
    } else if (!socket) {
      scheduleReconnect();
    }
  }

  function handleErrorEvent(payload) {
    const message = payload && typeof payload.message === 'string' && payload.message
      ? payload.message
      : 'Неизвестная ошибка.';
    if (payload && payload.fatal) {
      stopConnection();
      setConnectionState('offline', 'Ошибка');
      els.errorMessage.textContent = message;
      els.errorHint.hidden = false;
      openDialog(els.errorDialog);
    } else {
      addToast(message, 'error', 6000);
      appendLocalNotice('Ошибка: ' + message);
    }
  }

  function handleShutdownEvent(payload) {
    const reason = payload && typeof payload.message === 'string' ? payload.message : '';
    const announcement = reason
      ? 'Сервер перезапускается: ' + reason + '. Переподключение…'
      : 'Сервер перезапускается. Переподключение…';
    addToast(announcement, 'warn', 9000);
    appendLocalNotice(announcement);
    state.ready = false;
    setReadyUi(false);
    stopPingLoop();
    clearPendingPings();
    updateLatency(null);
    state.reconnectAttempt = 0;
    const socket = state.ws;
    if (!socket) {
      setConnectionState('reconnecting');
      scheduleReconnect();
      return;
    }
    setConnectionState('reconnecting');
    if (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING) {
      try {
        socket.close(4001, 'server shutdown');
      } catch (err) {
        // ignore
      }
    }
    window.setTimeout(() => {
      if (state.stopped) return;
      if (state.ws === socket) {
        state.ws = null;
        try {
          socket.close();
        } catch (err) {
          // ignore
        }
        scheduleReconnect();
      }
    }, 2500);
  }

  function handleSocketMessage(data) {
    if (typeof data !== 'string') return;
    let payload;
    try {
      payload = JSON.parse(data);
    } catch (err) {
      return;
    }
    if (!payload || typeof payload !== 'object') return;
    switch (payload.type) {
      case 'init':
        handleInit(payload);
        break;
      case 'message':
        handleMessageEvent(payload);
        break;
      case 'users':
        handleUsersEvent(payload);
        break;
      case 'notice':
        handleNoticeEvent(payload);
        break;
      case 'topic':
        handleTopicEvent(payload);
        break;
      case 'self_update':
        handleSelfUpdateEvent(payload);
        break;
      case 'ignore_updated':
        handleIgnoreUpdatedEvent(payload);
        break;
      case 'history_cleared':
        handleHistoryClearedEvent();
        break;
      case 'pong':
        handlePong(payload);
        break;
      case 'ping_request':
        sendPing(true);
        break;
      case 'pingall':
        handlePingAll(payload);
        break;
      case 'kicked':
        handleKickedEvent(payload);
        break;
      case 'error':
        handleErrorEvent(payload);
        break;
      case 'shutdown':
        handleShutdownEvent(payload);
        break;
      default:
        break;
    }
  }

  function closeNickMenu() {
    if (!els.nickMenu || els.nickMenu.hidden) return;
    els.nickMenu.hidden = true;
    els.nickMenu.replaceChildren();
  }

  function copyTextToClipboard(text) {
    const value = String(text || '');
    if (!value) return;
    const success = () => addToast('Ник скопирован: ' + value, 'info', 2400);
    const fallback = () => {
      try {
        const area = document.createElement('textarea');
        area.value = value;
        area.setAttribute('readonly', '');
        area.style.position = 'fixed';
        area.style.opacity = '0';
        document.body.append(area);
        area.select();
        const ok = document.execCommand('copy');
        area.remove();
        if (ok) success();
        else addToast('Не удалось скопировать ник.', 'warn', 3000);
      } catch (err) {
        addToast('Не удалось скопировать ник.', 'warn', 3000);
      }
    };
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      navigator.clipboard.writeText(value).then(success, fallback);
    } else {
      fallback();
    }
  }

  function openNickMenu(nick, x, y) {
    if (!els.nickMenu || !nick) return;
    const self = isSelfNick(nick);
    const ignored = state.ignore.has(String(nick).toLowerCase());
    const user = state.users.find((u) => u && u.nick && sameName(u.nick, nick));
    const addItem = (label, handler, className) => {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'nick-menu-item' + (className ? ' ' + className : '');
      button.setAttribute('role', 'menuitem');
      button.textContent = label;
      button.addEventListener('click', () => {
        closeNickMenu();
        handler();
      });
      els.nickMenu.append(button);
    };
    const addSeparator = () => {
      const separator = document.createElement('div');
      separator.className = 'nick-menu-sep';
      separator.setAttribute('role', 'separator');
      els.nickMenu.append(separator);
    };

    els.nickMenu.replaceChildren();
    addItem('Анкета', () => window.open('/user?nick=' + encodeURIComponent(nick), '_blank', 'noopener,noreferrer'));
    if (!self) {
      addItem('Личное сообщение', () => {
        setPrivateRecipient(nick);
        focusInput();
      });
    }
    addItem('Вставить ник', () => insertNickIntoInput(nick));
    addItem('Скопировать ник', () => copyTextToClipboard(nick));
    if (!self) {
      addSeparator();
      addItem(ignored ? 'Снять игнор' : 'Игнорировать', () => toggleIgnore(nick));
    }
    if (!self && hasRight('ip')) {
      const host = user && user.host ? String(user.host) : '';
      addSeparator();
      addItem('Бан / модерация', () => {
        window.open('/admin/bans?nick=' + encodeURIComponent(nick) +
          '&host=' + encodeURIComponent(host), '_blank', 'noopener,noreferrer');
      }, 'nick-menu-danger');
    }

    els.nickMenu.hidden = false;
    els.nickMenu.style.visibility = 'hidden';
    els.nickMenu.style.left = '0px';
    els.nickMenu.style.top = '0px';
    const rect = els.nickMenu.getBoundingClientRect();
    const left = Math.max(4, Math.min(x, window.innerWidth - rect.width - 4));
    const top = Math.max(4, Math.min(y, window.innerHeight - rect.height - 4));
    els.nickMenu.style.left = left + 'px';
    els.nickMenu.style.top = top + 'px';
    els.nickMenu.style.visibility = '';
    const first = els.nickMenu.querySelector('button');
    if (first) first.focus();
  }

  function handleNickMenuContext(event) {
    if (!els.nickMenu) return;
    const target = event.target instanceof Element
      ? event.target.closest('.nick-link[data-nick], .user-nick[data-nick], .nick-copy[data-nick], .priv-label[data-nick]')
      : null;
    if (!target) return;
    const nick = String(target.dataset.nick || '').trim();
    if (!nick) return;
    event.preventDefault();
    openNickMenu(nick, event.clientX, event.clientY);
  }

  function handleNickMenuKeyDown(event) {
    if (!els.nickMenu || els.nickMenu.hidden) return;
    const items = Array.from(els.nickMenu.querySelectorAll('button'));
    if (!items.length) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      closeNickMenu();
      return;
    }
    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp' && event.key !== 'Home' && event.key !== 'End') return;
    event.preventDefault();
    const current = items.indexOf(document.activeElement);
    let next = 0;
    if (event.key === 'Home') next = 0;
    else if (event.key === 'End') next = items.length - 1;
    else {
      const delta = event.key === 'ArrowDown' ? 1 : -1;
      next = current < 0 ? 0 : (current + delta + items.length) % items.length;
    }
    items[next].focus();
  }

  // -------------------------------------------------------------------------
  // Event wiring
  // -------------------------------------------------------------------------

  function handleDocumentClick(event) {
    const target = event.target instanceof Element ? event.target : null;
    if (!target) return;
    const serviceCommand = target.closest('[data-service-command]');
    if (serviceCommand) {
      const dialog = serviceCommand.closest('dialog');
      if (dialog && dialog.open) dialog.close();
      insertTextIntoInput(serviceCommand.dataset.serviceCommand || '');
      focusInput();
      return;
    }
    const closer = target.closest('[data-close-dialog]');
    if (closer) {
      const dialog = closer.closest('dialog');
      if (dialog && dialog.open) dialog.close();
    }
    const openGallery = target.closest('[data-open-smile-gallery]');
    if (openGallery) {
      openSmileGallery(openGallery.dataset.openSmileGallery || '1');
      return;
    }
    const smileTab = target.closest('[data-smile-tab]');
    if (smileTab) {
      selectSmileTab(smileTab.dataset.smileTab);
      return;
    }
    const panelToggle = target.closest('[data-smile-panel-toggle]');
    if (panelToggle) {
      toggleSmilePanel();
      return;
    }
  }

  function handleDocumentKeyDown(event) {
    if (event.key === 'Escape' && isDrawerOpen()) {
      closeDrawer(true);
    }
  }

  function handleFeedClick(event) {
    const target = event.target instanceof Element ? event.target.closest('.nick-link[data-nick]') : null;
    if (!target || !els.messages.contains(target)) return;
    const nick = target.dataset.nick || '';
    if (nick) insertNickIntoInput(nick);
  }

  function handlePrivateLabelClick(event) {
    const target = event.target instanceof Element ? event.target.closest('.priv-label[data-action="private"]') : null;
    if (!target || !els.messages.contains(target)) return;
    const nick = target.dataset.nick || '';
    if (nick) setPrivateRecipient(nick);
  }

  function createSmileButton(entry, compact) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'smile-btn';
    button.dataset.smile = entry.code;
    button.title = entry.title + ' — ' + entry.code;
    button.setAttribute('aria-label', entry.title);
    const img = document.createElement('img');
    img.src = entry.src;
    img.alt = '';
    img.width = compact ? 18 : 24;
    img.height = compact ? 18 : 24;
    img.draggable = false;
    if (!compact) img.loading = 'lazy';
    button.append(img);
    return button;
  }

  function addSmileQuickGroup(groupName, label, entries) {
    if (!els.smileQuick || !entries.length) return;
    const group = makeEl('span', 'smile-quick-group');
    group.setAttribute('role', 'group');
    group.setAttribute('aria-label', label);
    group.dataset.quickGroup = groupName;
    entries.forEach((entry) => group.append(createSmileButton(entry, true)));
    els.smileQuick.append(group);
  }

  function renderSmileQuick() {
    if (!els.smileQuick) return;
    const entries = [];
    Object.keys(state.smileUsage).forEach((code) => {
      const entry = SMILE_BY_CODE.get(code);
      const record = state.smileUsage[code];
      if (!entry || !record) return;
      entries.push({
        code: entry.code,
        file: entry.file,
        galleryId: entry.galleryId,
        title: entry.title,
        src: entry.src,
        count: record.count,
        last: record.last,
      });
    });
    const recent = entries
      .slice()
      .sort((a, b) => (b.last - a.last) || (b.count - a.count))
      .slice(0, SMILE_QUICK_RECENT_LIMIT);
    const recentCodes = new Set(recent.map((entry) => entry.code));
    const frequent = entries
      .filter((entry) => !recentCodes.has(entry.code))
      .sort((a, b) => (b.count - a.count) || (b.last - a.last))
      .slice(0, SMILE_QUICK_FREQUENT_LIMIT);
    els.smileQuick.replaceChildren();
    if (!recent.length && !frequent.length) {
      els.smileQuick.append(makeEl('span', 'smile-quick-empty', 'Пока нет использованных смайлов.'));
      return;
    }
    addSmileQuickGroup('recent', 'Последние использованные', recent);
    addSmileQuickGroup('frequent', 'Часто используемые', frequent);
  }

  function renderSmileGalleries() {
    SMILE_GALLERIES.forEach((gallery) => {
      const container = document.getElementById('smile-gallery-' + gallery.id);
      if (!container) return;
      container.replaceChildren();
      if (!gallery.items.length) {
        container.append(makeEl('span', 'smile-gallery-empty',
          gallery.id === 'my' ? 'Личных смайлов пока нет. Добавьте их в профиле.' : 'Галерея пуста.'));
        return;
      }
      gallery.items.forEach((entry) => container.append(createSmileButton(entry, false)));
    });
  }

  function applyPersonalSmiles(codes) {
    if (!document.querySelector('[data-smile-tab="my"]')) return;
    const items = [];
    const seen = new Set();
    (Array.isArray(codes) ? codes : []).forEach((raw) => {
      const code = String(raw || '').trim();
      if (!code || seen.has(code)) return;
      const entry = SMILE_BY_CODE.get(code);
      if (!entry) return;
      seen.add(code);
      items.push(entry);
    });
    const existing = SMILE_GALLERIES.findIndex((gallery) => gallery.id === 'my');
    if (existing >= 0) SMILE_GALLERIES.splice(existing, 1);
    SMILE_GALLERIES.push({ id: 'my', label: 'Личные', items });
    renderSmileGalleries();
  }

  function recordSmileUse(code) {
    if (!SMILE_BY_CODE.has(code)) return;
    const previous = state.smileUsage[code] || { count: 0, last: 0 };
    state.smileUsage[code] = {
      count: Math.min(100000, previous.count + 1),
      last: Date.now(),
    };
    saveSmileUsage(state.smileUsage);
    renderSmileQuick();
  }

  function updateSmilePanelUi() {
    if (els.smileBar) els.smileBar.hidden = !state.smilePanelVisible;
    document.querySelectorAll('[data-smile-panel-toggle]').forEach((button) => {
      const mode = button.dataset.smilePanelToggle || '';
      button.setAttribute('aria-expanded', state.smilePanelVisible ? 'true' : 'false');
      button.title = state.smilePanelVisible ? 'Скрыть панель смайлов' : 'Показать панель смайлов';
      if (mode === 'more') {
        button.textContent = state.smilePanelVisible ? 'скрыть' : 'показать';
      } else {
        button.textContent = 'Скрыть';
      }
    });
  }

  function toggleSmilePanel() {
    state.smilePanelVisible = !state.smilePanelVisible;
    safeSetStorage(SMILE_PANEL_KEY, state.smilePanelVisible ? '1' : '0');
    updateSmilePanelUi();
    if (!state.smilePanelVisible) {
      const moreToggle = document.querySelector('[data-smile-panel-toggle="more"]');
      if (moreToggle && typeof moreToggle.focus === 'function') moreToggle.focus();
    }
  }

  function selectSmileTab(galleryId) {
    if (!els.smileDialog) return;
    const tabs = Array.from(els.smileDialog.querySelectorAll('[data-smile-tab]'));
    if (!tabs.length) return;
    let active = String(galleryId || '');
    if (!tabs.some((tab) => tab.dataset.smileTab === active)) {
      active = tabs[0].dataset.smileTab || '';
    }
    tabs.forEach((tab) => {
      const selected = tab.dataset.smileTab === active;
      tab.setAttribute('aria-selected', selected ? 'true' : 'false');
      tab.tabIndex = selected ? 0 : -1;
      const panelId = tab.getAttribute('aria-controls') || '';
      const panel = panelId ? document.getElementById(panelId) : null;
      if (panel) panel.hidden = !selected;
    });
    if (els.smileDialogTitle) {
      els.smileDialogTitle.textContent = active === 'music' ? 'Музыка' : 'Смайлы';
    }
    if (els.smileDialog) els.smileDialog.classList.toggle('music-mode', active === 'music');
    if (els.smileDialog) {
      const closeButton = els.smileDialog.querySelector('.win-close');
      if (closeButton) {
        closeButton.setAttribute('aria-label', active === 'music' ? 'Закрыть музыку' : 'Закрыть смайлы');
      }
    }
    syncMusicPolling();
  }

  function openSmileGallery(galleryId) {
    if (!els.smileDialog) return;
    openDialog(els.smileDialog);
    selectSmileTab(galleryId);
    const activeTab = els.smileDialog.querySelector('[data-smile-tab][aria-selected="true"]');
    if (activeTab && typeof activeTab.focus === 'function') {
      try {
        activeTab.focus({ preventScroll: true });
      } catch (err) {
        activeTab.focus();
      }
    }
  }

  function initSmiles() {
    renderSmileGalleries();
    renderSmileQuick();
    selectMusicTab('library');
    selectSmileTab('1');
    updateSmilePanelUi();
  }

  function handleSmileTabsKeyDown(event) {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    const tab = event.target instanceof Element ? event.target.closest('[data-smile-tab]') : null;
    if (!tab || !els.smileDialog || !els.smileDialog.contains(tab)) return;
    const tabs = Array.from(els.smileDialog.querySelectorAll('[data-smile-tab]'));
    const index = tabs.indexOf(tab);
    if (index < 0) return;
    const nextIndex = (index + (event.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length;
    const next = tabs[nextIndex];
    if (!next) return;
    selectSmileTab(next.dataset.smileTab);
    next.focus();
    event.preventDefault();
  }

  function showMusicError(message) {
    if (!els.musicError) return;
    els.musicError.textContent = message || '';
    els.musicError.hidden = !message;
    if (state.musicErrorTimer !== null) {
      window.clearTimeout(state.musicErrorTimer);
      state.musicErrorTimer = null;
    }
    if (message) {
      state.musicErrorTimer = window.setTimeout(() => {
        els.musicError.hidden = true;
        els.musicError.textContent = '';
        state.musicErrorTimer = null;
      }, 7000);
    }
  }

  function showMusicStatus(message) {
    if (!els.musicStatus) return;
    els.musicStatus.textContent = message || '';
    els.musicStatus.hidden = !message;
    if (state.musicStatusTimer !== null) {
      window.clearTimeout(state.musicStatusTimer);
      state.musicStatusTimer = null;
    }
    if (message) {
      state.musicStatusTimer = window.setTimeout(() => {
        els.musicStatus.hidden = true;
        els.musicStatus.textContent = '';
        state.musicStatusTimer = null;
      }, 5000);
    }
  }

  async function musicFetch(path, options) {
    const opts = Object.assign({ credentials: 'same-origin', cache: 'no-store' }, options || {});
    const headers = new Headers(opts.headers || {});
    headers.set('Accept', 'application/json');
    if (opts.method && String(opts.method).toUpperCase() !== 'GET') {
      headers.set('X-CSRF-Token', csrfToken());
    }
    opts.headers = headers;
    const response = await fetch(path, opts);
    const text = await response.text();
    let data = null;
    if (text) {
      try {
        data = JSON.parse(text);
      } catch (err) {
        data = null;
      }
    }
    if (!response.ok) {
      let message = data && data.error ? String(data.error) : '';
      if (!message) {
        if (response.status === 403) message = 'Сессия истекла или недостаточно прав.';
        else if (response.status === 413) message = 'Файл слишком большой.';
        else message = 'Ошибка запроса (' + response.status + ').';
      }
      throw new Error(message);
    }
    return data || {};
  }

  function musicPost(path, body) {
    const opts = { method: 'POST' };
    if (body instanceof FormData) {
      opts.body = body;
    } else if (body) {
      const params = body instanceof URLSearchParams ? body : new URLSearchParams(body);
      opts.body = params;
      opts.headers = { 'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8' };
    }
    return musicFetch(path, opts);
  }

  function musicTabActive() {
    return !!(els.smileDialog && els.smileDialog.open &&
      els.musicPanel && !els.musicPanel.hidden);
  }

  function stopMusicPolling() {
    if (state.musicPollTimer !== null) {
      window.clearInterval(state.musicPollTimer);
      state.musicPollTimer = null;
    }
  }

  function startMusicPolling() {
    if (!musicTabActive()) return;
    if (state.musicPollTimer === null) {
      state.musicPollTimer = window.setInterval(refreshMusic, MUSIC_REFRESH_MS);
    }
    refreshMusic();
  }

  function syncMusicPolling() {
    if (musicTabActive()) startMusicPolling();
    else stopMusicPolling();
  }

  function musicSizeText(size) {
    const bytes = Number(size) || 0;
    if (bytes <= 0) return '';
    if (bytes >= 1024 * 1024) {
      return (bytes / (1024 * 1024)).toFixed(1).replace('.', ',') + ' МБ';
    }
    return Math.max(1, Math.round(bytes / 1024)) + ' КБ';
  }

  function musicActionButton(label, action, id, extraClass) {
    const button = makeEl('button', 'retro-button music-btn' + (extraClass ? ' ' + extraClass : ''), label);
    button.type = 'button';
    button.dataset.musicAction = action;
    button.dataset.id = String(id);
    return button;
  }

  function selectMusicTab(name) {
    if (!els.musicPanel) return;
    const tabs = Array.from(els.musicPanel.querySelectorAll('[data-music-tab]'));
    let active = String(name || 'library');
    if (!tabs.some((tab) => tab.dataset.musicTab === active && !tab.hidden)) {
      active = 'library';
    }
    tabs.forEach((tab) => {
      const selected = tab.dataset.musicTab === active;
      tab.setAttribute('aria-selected', selected ? 'true' : 'false');
      tab.tabIndex = selected ? 0 : -1;
      const panelId = tab.getAttribute('aria-controls') || '';
      const panel = panelId ? document.getElementById(panelId) : null;
      if (panel) panel.hidden = !selected;
    });
    state.musicSubtab = active;
  }

  function applyMusicAdminVisibility(canManage) {
    if (!els.musicPanel) return;
    els.musicPanel.querySelectorAll('[data-admin-only]').forEach((node) => {
      node.hidden = !canManage;
    });
    if (!canManage && ['requests', 'suggestions', 'manage'].includes(state.musicSubtab)) {
      state.musicSubtab = 'library';
    }
  }

  function renderMusicTracks(container, groupName, tracks, data) {
    const section = makeEl('div', 'music-section');
    section.append(makeEl('h3', 'music-section-title', groupName + ' (' + tracks.length + ')'));
    tracks.forEach((track) => {
      const row = makeEl('div', 'music-track');
      const main = makeEl('div', 'music-track-main');
      main.append(makeEl('div', 'music-track-title', track.title || 'Без названия'));
      const meta = [];
      if (track.artist) meta.push(String(track.artist));
      const sizeText = musicSizeText(track.size);
      if (sizeText) meta.push(sizeText);
      if (meta.length) main.append(makeEl('div', 'music-track-meta', meta.join(' · ')));

      const actions = makeEl('div', 'music-track-actions');
      const requested = track.requested === true;
      const limitReached = Number(data.my_pending_play) >= Number(data.play_limit);
      const requestLabel = requested ? 'Заказано' : (limitReached ? 'Лимит 10' : 'Заказать');
      const requestButton = makeEl('button', 'retro-button music-btn', requestLabel);
      requestButton.type = 'button';
      requestButton.disabled = requested || limitReached;
      if (!requestButton.disabled) {
        requestButton.dataset.musicAction = 'request-track';
        requestButton.dataset.id = String(track.id);
        requestButton.title = 'Попросить администратора включить этот трек';
      } else if (requested) {
        requestButton.title = 'Этот трек уже заказан';
      } else {
        requestButton.title = 'В очереди уже 10 ваших заказов';
      }
      actions.append(requestButton);
      if (data.can_manage) {
        actions.append(
          musicActionButton('▶ Включить', 'play-track', track.id, 'music-btn-primary'),
          musicActionButton('Изменить', 'edit-track', track.id),
          musicActionButton('Убрать', 'delete-track', track.id, 'music-btn-danger')
        );
      }
      row.append(main, actions);
      section.append(row);
    });
    container.append(section);
  }

  function renderMusicLibrary(data) {
    if (!els.musicLibrary) return;
    els.musicLibrary.replaceChildren();
    const tracks = Array.isArray(data.tracks) ? data.tracks : [];
    if (!tracks.length) {
      els.musicLibrary.append(makeEl('div', 'music-empty', 'В библиотеке пока нет треков.'));
      return;
    }
    const sections = Array.isArray(data.sections) ? data.sections : [];
    const groups = new Map();
    sections.forEach((section) => groups.set(Number(section.id), { name: section.name, tracks: [] }));
    const noSection = { name: 'Без раздела', tracks: [] };
    tracks.forEach((track) => {
      const key = track.section_id === null || track.section_id === undefined ? 0 : Number(track.section_id);
      const group = key && groups.has(key) ? groups.get(key) : noSection;
      group.tracks.push(track);
    });
    groups.forEach((group) => {
      if (group.tracks.length) renderMusicTracks(els.musicLibrary, group.name, group.tracks, data);
    });
    if (noSection.tracks.length) renderMusicTracks(els.musicLibrary, noSection.name, noSection.tracks, data);
  }

  function renderMusicQueueItem(container, item, kind) {
    const row = makeEl('div', 'music-queue-item');
    const main = makeEl('div', 'music-queue-main');
    if (kind === 'play') {
      main.append(makeEl('div', 'music-queue-title', (item.title || 'Без названия') + (item.artist ? ' — ' + item.artist : '')));
      main.append(makeEl('div', 'music-queue-meta', 'Заказал(а): ' + (item.nick || '—') + ' · ' + formatDateTime(Number(item.created_at) || 0)));
    } else {
      main.append(makeEl('div', 'music-queue-title', (item.title || 'Без названия') + (item.artist ? ' — ' + item.artist : '')));
      main.append(makeEl('div', 'music-queue-meta', 'Заявка от: ' + (item.nick || '—') + ' · ' + formatDateTime(Number(item.created_at) || 0)));
      const link = makeEl('a', 'music-queue-link', item.url || '');
      link.href = item.url || '#';
      link.target = '_blank';
      link.rel = 'noopener noreferrer';
      main.append(link);
    }
    const actions = makeEl('div', 'music-queue-actions');
    if (kind === 'play') {
      actions.append(
        musicActionButton('Включить', 'play-request', item.id, 'music-btn-primary'),
        musicActionButton('Отклонить', 'reject-request', item.id)
      );
    } else {
      actions.append(
        musicActionButton('Принять', 'fulfill-suggestion', item.id, 'music-btn-primary'),
        musicActionButton('Отклонить', 'reject-suggestion', item.id)
      );
    }
    row.append(main, actions);
    container.append(row);
  }

  function renderMusicRequests(data) {
    if (!els.musicRequests) return;
    els.musicRequests.replaceChildren();
    const requests = Array.isArray(data.requests) ? data.requests : [];
    if (!requests.length) {
      els.musicRequests.append(makeEl('div', 'music-empty', 'Очередь заказов пуста.'));
      return;
    }
    requests.forEach((request) => renderMusicQueueItem(els.musicRequests, request, 'play'));
  }

  function renderMusicSuggestions(data) {
    if (!els.musicSuggestions) return;
    els.musicSuggestions.replaceChildren();
    const suggestions = Array.isArray(data.suggestions) ? data.suggestions : [];
    if (!suggestions.length) {
      els.musicSuggestions.append(makeEl('div', 'music-empty', 'Заявок на добавление пусто.'));
      return;
    }
    suggestions.forEach((suggestion) => renderMusicQueueItem(els.musicSuggestions, suggestion, 'add'));
  }

  function renderMusicSections(data) {
    const sections = Array.isArray(data.sections) ? data.sections : [];
    const fillSectionSelect = (select) => {
      if (!select) return;
      const previous = select.value;
      select.replaceChildren();
      const none = document.createElement('option');
      none.value = '0';
      none.textContent = 'Без раздела';
      select.append(none);
      sections.forEach((section) => {
        const option = document.createElement('option');
        option.value = String(section.id);
        option.textContent = section.name;
        select.append(option);
      });
      if (previous && Array.from(select.options).some((option) => option.value === previous)) {
        select.value = previous;
      }
    };
    fillSectionSelect(els.musicUploadSection);
    fillSectionSelect(els.musicEditSection);
    if (!els.musicSections) return;
    els.musicSections.replaceChildren();
    if (!sections.length) {
      els.musicSections.append(makeEl('div', 'music-empty', 'Разделов пока нет.'));
      return;
    }
    sections.forEach((section) => {
      const row = makeEl('div', 'music-section-admin');
      const input = makeEl('input', 'isel music-input');
      input.type = 'text';
      input.maxLength = 80;
      input.value = section.name;
      input.setAttribute('aria-label', 'Название раздела');
      row.append(
        input,
        musicActionButton('Сохранить', 'rename-section', section.id),
        musicActionButton('Удалить', 'delete-section', section.id, 'music-btn-danger')
      );
      els.musicSections.append(row);
    });
  }

  function renderMusic(data) {
    if (!els.musicPanel || !data) return;
    const canManage = data.can_manage === true;
    applyMusicAdminVisibility(canManage);
    if (els.musicSummary) {
      const parts = [
        'Ваши заказы в очереди: ' + (Number(data.my_pending_play) || 0) + ' из ' + (Number(data.play_limit) || 10),
        'Ваши заявки на добавление: ' + (Number(data.my_pending_add) || 0) + ' из ' + (Number(data.add_limit) || 10),
      ];
      if (canManage) {
        parts.push('Всего в очереди: ' + (Array.isArray(data.requests) ? data.requests.length : 0) + ' заказов, ' +
          (Array.isArray(data.suggestions) ? data.suggestions.length : 0) + ' заявок');
      }
      els.musicSummary.textContent = parts.join(' · ');
    }
    if (els.musicSuggestNote) {
      els.musicSuggestNote.textContent = 'Ваши активные заявки на добавление: ' +
        (Number(data.my_pending_add) || 0) + ' из ' + (Number(data.add_limit) || 10) + '.';
    }
    if (canManage && els.musicPanel) {
      const requestsTab = els.musicPanel.querySelector('[data-music-tab="requests"]');
      const suggestionsTab = els.musicPanel.querySelector('[data-music-tab="suggestions"]');
      if (requestsTab) {
        const count = Array.isArray(data.requests) ? data.requests.length : 0;
        requestsTab.textContent = 'Заказы' + (count ? ' (' + count + ')' : '');
      }
      if (suggestionsTab) {
        const count = Array.isArray(data.suggestions) ? data.suggestions.length : 0;
        suggestionsTab.textContent = 'Заявки' + (count ? ' (' + count + ')' : '');
      }
    }
    if (canManage) {
      renderMusicRequests(data);
      renderMusicSuggestions(data);
      renderMusicSections(data);
    }
    renderMusicLibrary(data);
    selectMusicTab(state.musicSubtab);
  }

  async function refreshMusic() {
    if (state.musicLoading) {
      state.musicReloadQueued = true;
      return;
    }
    if (!els.musicPanel) return;
    state.musicLoading = true;
    if (!state.musicData && els.musicLibrary) {
      els.musicLibrary.replaceChildren(makeEl('div', 'music-empty', 'Загрузка музыки…'));
    }
    try {
      const data = await musicFetch('/api/music/library');
      state.musicData = data;
      renderMusic(data);
    } catch (err) {
      if (!state.musicData) showMusicError(err.message || 'Не удалось загрузить музыку.');
    } finally {
      state.musicLoading = false;
      if (state.musicReloadQueued) {
        state.musicReloadQueued = false;
        refreshMusic();
      }
    }
  }

  async function handleMusicAction(button) {
    const action = button.dataset.musicAction || '';
    const id = button.dataset.id || '';
    if (!action || !id) return;
    if (action === 'edit-track') {
      beginMusicTrackEdit(id);
      return;
    }
    let path = '';
    let body = null;
    let success = '';
    if (action === 'request-track') {
      path = '/api/music/tracks/' + encodeURIComponent(id) + '/request';
      success = 'Заказ отправлен администратору.';
    } else if (action === 'play-track') {
      path = '/api/music/tracks/' + encodeURIComponent(id) + '/play';
      success = 'Песня отправлена в чат.';
    } else if (action === 'delete-track') {
      if (!window.confirm('Убрать трек из библиотеки? Уже отправленные в чат сообщения с ним останутся.')) return;
      path = '/api/music/tracks/' + encodeURIComponent(id) + '/delete';
      success = 'Трек убран из библиотеки.';
    } else if (action === 'play-request') {
      path = '/api/music/requests/' + encodeURIComponent(id) + '/play';
      success = 'Песня отправлена в чат.';
    } else if (action === 'reject-request') {
      path = '/api/music/requests/' + encodeURIComponent(id) + '/reject';
      success = 'Заказ отклонён.';
    } else if (action === 'fulfill-suggestion') {
      path = '/api/music/suggestions/' + encodeURIComponent(id) + '/fulfill';
      success = 'Заявка принята.';
    } else if (action === 'reject-suggestion') {
      path = '/api/music/suggestions/' + encodeURIComponent(id) + '/reject';
      success = 'Заявка отклонена.';
    } else if (action === 'rename-section') {
      const row = button.closest('.music-section-admin');
      const input = row ? row.querySelector('input') : null;
      const name = input ? input.value.trim() : '';
      if (!name) {
        showMusicError('Укажите название раздела.');
        return;
      }
      path = '/api/music/sections/' + encodeURIComponent(id);
      body = { name };
      success = 'Раздел переименован.';
    } else if (action === 'delete-section') {
      if (!window.confirm('Удалить раздел? Треки из него останутся без раздела.')) return;
      path = '/api/music/sections/' + encodeURIComponent(id) + '/delete';
      success = 'Раздел удалён.';
    } else {
      return;
    }
    button.disabled = true;
    try {
      await musicPost(path, body);
      showMusicError('');
      showMusicStatus(success);
      await refreshMusic();
    } catch (err) {
      showMusicError(err.message || 'Не удалось выполнить действие.');
    } finally {
      button.disabled = false;
    }
  }

  function beginMusicTrackEdit(trackID) {
    if (!els.musicEditForm) return;
    const tracks = state.musicData && Array.isArray(state.musicData.tracks) ? state.musicData.tracks : [];
    const track = tracks.find((item) => String(item.id) === String(trackID));
    if (!track) {
      showMusicError('Трек не найден в библиотеке.');
      return;
    }
    if (els.musicEditId) els.musicEditId.value = String(track.id);
    if (els.musicEditTitle) els.musicEditTitle.value = track.title || '';
    if (els.musicEditArtist) els.musicEditArtist.value = track.artist || '';
    if (els.musicEditSection) {
      const value = track.section_id === null || track.section_id === undefined ? '0' : String(track.section_id);
      if (Array.from(els.musicEditSection.options).some((option) => option.value === value)) {
        els.musicEditSection.value = value;
      }
    }
    selectMusicTab('manage');
    if (typeof els.musicEditForm.scrollIntoView === 'function') {
      els.musicEditForm.scrollIntoView({ block: 'nearest' });
    }
    if (els.musicEditTitle) els.musicEditTitle.focus();
  }

  function handleMusicClick(event) {
    if (!els.musicPanel || !(event.target instanceof Element)) return;
    const tab = event.target.closest('[data-music-tab]');
    if (tab && els.musicPanel.contains(tab)) {
      selectMusicTab(tab.dataset.musicTab);
      return;
    }
    const button = event.target.closest('button[data-music-action]');
    if (!button || !els.musicPanel.contains(button)) return;
    handleMusicAction(button);
  }

  function handleMusicTabsKeyDown(event) {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    const tab = event.target instanceof Element ? event.target.closest('[data-music-tab]') : null;
    if (!tab || !els.musicPanel || !els.musicPanel.contains(tab)) return;
    const tabs = Array.from(els.musicPanel.querySelectorAll('[data-music-tab]')).filter((node) => !node.hidden);
    const index = tabs.indexOf(tab);
    if (index < 0) return;
    const next = tabs[(index + (event.key === 'ArrowRight' ? 1 : -1) + tabs.length) % tabs.length];
    if (!next) return;
    selectMusicTab(next.dataset.musicTab);
    next.focus();
    event.preventDefault();
  }

  async function handleMusicSuggestSubmit(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const submit = form.querySelector('button[type="submit"]');
    if (submit) submit.disabled = true;
    try {
      await musicPost('/api/music/suggest', new URLSearchParams(new FormData(form)));
      form.reset();
      showMusicError('');
      showMusicStatus('Заявка на добавление отправлена.');
      await refreshMusic();
    } catch (err) {
      showMusicError(err.message || 'Не удалось отправить заявку.');
    } finally {
      if (submit) submit.disabled = false;
    }
  }

  async function handleMusicUploadSubmit(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const fileInput = form.querySelector('input[type="file"]');
    const file = fileInput && fileInput.files && fileInput.files[0];
    if (!file) {
      showMusicError('Выберите файл трека.');
      return;
    }
    if (file.size > 50 * 1024 * 1024) {
      showMusicError('Файл больше 50 МБ.');
      return;
    }
    const submit = form.querySelector('button[type="submit"]');
    if (submit) submit.disabled = true;
    try {
      await musicFetch('/api/music/upload', { method: 'POST', body: new FormData(form) });
      form.reset();
      showMusicError('');
      showMusicStatus('Трек загружен.');
      await refreshMusic();
    } catch (err) {
      showMusicError(err.message || 'Не удалось загрузить трек.');
    } finally {
      if (submit) submit.disabled = false;
    }
  }

  async function handleMusicEditSubmit(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const id = els.musicEditId ? String(els.musicEditId.value || '').trim() : '';
    if (!id) {
      showMusicError('Сначала нажмите «Изменить» у трека в библиотеке.');
      return;
    }
    const title = els.musicEditTitle ? String(els.musicEditTitle.value || '').trim() : '';
    const artist = els.musicEditArtist ? String(els.musicEditArtist.value || '').trim() : '';
    const section = els.musicEditSection ? String(els.musicEditSection.value || '0') : '0';
    const submit = form.querySelector('button[type="submit"]');
    if (submit) submit.disabled = true;
    try {
      await musicPost('/api/music/tracks/' + encodeURIComponent(id) + '/update', {
        title,
        artist,
        section_id: section,
      });
      form.reset();
      showMusicError('');
      showMusicStatus('Трек изменён.');
      await refreshMusic();
    } catch (err) {
      showMusicError(err.message || 'Не удалось изменить трек.');
    } finally {
      if (submit) submit.disabled = false;
    }
  }

  async function handleMusicSectionAddSubmit(event) {
    event.preventDefault();
    const form = event.currentTarget;
    const submit = form.querySelector('button[type="submit"]');
    if (submit) submit.disabled = true;
    try {
      await musicPost('/api/music/sections', new URLSearchParams(new FormData(form)));
      form.reset();
      showMusicError('');
      showMusicStatus('Раздел добавлен.');
      await refreshMusic();
    } catch (err) {
      showMusicError(err.message || 'Не удалось добавить раздел.');
    } finally {
      if (submit) submit.disabled = false;
    }
  }

  function stopMusicPlayback() {
    const audio = state.musicAudio;
    const button = state.musicPlayButton;
    state.musicAudio = null;
    state.musicPlayButton = null;
    if (audio) {
      try {
        audio.pause();
        audio.removeAttribute('src');
        audio.load();
      } catch (err) {
        // ignore
      }
    }
    if (button) {
      button.textContent = '▶ Плей';
      button.setAttribute('aria-pressed', 'false');
    }
  }

  function toggleMusicPlayback(button, trackID) {
    if (!trackID) return;
    if (state.musicAudio && state.musicPlayButton === button) {
      if (state.musicAudio.paused) {
        state.musicAudio.play().catch(() => {
          showMusicError('Не удалось воспроизвести трек.');
        });
      } else {
        state.musicAudio.pause();
      }
      return;
    }
    stopMusicPlayback();
    const audio = new Audio('/music/track/' + encodeURIComponent(String(trackID)) + '/audio');
    audio.preload = 'metadata';
    state.musicAudio = audio;
    state.musicPlayButton = button;
    audio.addEventListener('play', () => {
      if (state.musicAudio !== audio) return;
      button.textContent = '⏸ Пауза';
      button.setAttribute('aria-pressed', 'true');
    });
    audio.addEventListener('pause', () => {
      if (state.musicAudio !== audio) return;
      button.textContent = '▶ Плей';
      button.setAttribute('aria-pressed', 'false');
    });
    audio.addEventListener('ended', () => {
      if (state.musicAudio !== audio) return;
      button.textContent = '▶ Плей';
      button.setAttribute('aria-pressed', 'false');
    });
    audio.addEventListener('error', () => {
      if (state.musicAudio !== audio) return;
      button.textContent = '▶ Плей';
      button.setAttribute('aria-pressed', 'false');
    });
    audio.play().catch(() => {
      if (state.musicAudio !== audio) return;
      button.textContent = '▶ Плей';
      button.setAttribute('aria-pressed', 'false');
      showMusicError('Не удалось воспроизвести трек.');
    });
  }

  function handleMusicPlayClick(event) {
    const target = event.target instanceof Element ? event.target.closest('button[data-music-play]') : null;
    if (!target || !els.messages.contains(target)) return;
    toggleMusicPlayback(target, Number(target.dataset.musicPlay) || 0);
  }

  function sidebarMoreBounds() {
    if (!els.onlinePanel || !els.morePanel) return { min: 0, max: 0 };
    const title = els.onlinePanel.querySelector('.online-win-title');
    const titleHeight = title ? title.offsetHeight : 0;
    const splitterHeight = els.sidebarSplitter ? els.sidebarSplitter.offsetHeight : 0;
    const min = 64;
    const max = Math.max(min, els.onlinePanel.clientHeight - titleHeight - splitterHeight - 90);
    return { min, max };
  }

  function applySidebarMoreHeight() {
    if (!els.morePanel || !els.sidebarSplitter || state.sidebarDrag) return;
    if (isMobileLayout()) {
      els.morePanel.style.height = '';
      els.morePanel.style.flexBasis = '';
      return;
    }
    const bounds = sidebarMoreBounds();
    els.sidebarSplitter.setAttribute('aria-valuemin', String(bounds.min));
    els.sidebarSplitter.setAttribute('aria-valuemax', String(bounds.max));
    if (!state.sidebarMoreHeight) {
      els.morePanel.style.height = '';
      els.morePanel.style.flexBasis = '';
      els.sidebarSplitter.setAttribute('aria-valuenow', String(Math.round(els.morePanel.getBoundingClientRect().height)));
      return;
    }
    const height = Math.max(bounds.min, Math.min(bounds.max, Math.round(state.sidebarMoreHeight)));
    state.sidebarMoreHeight = height;
    els.morePanel.style.height = height + 'px';
    els.morePanel.style.flexBasis = height + 'px';
    els.sidebarSplitter.setAttribute('aria-valuenow', String(height));
  }

  function setSidebarMoreHeight(height, persist) {
    if (!els.morePanel || !els.sidebarSplitter) return;
    const bounds = sidebarMoreBounds();
    const next = Math.max(bounds.min, Math.min(bounds.max, Math.round(height)));
    state.sidebarMoreHeight = next;
    els.morePanel.style.height = next + 'px';
    els.morePanel.style.flexBasis = next + 'px';
    els.sidebarSplitter.setAttribute('aria-valuenow', String(next));
    if (persist) safeSetStorage(SIDEBAR_MORE_KEY, String(next));
  }

  function resetSidebarMoreHeight() {
    state.sidebarMoreHeight = 0;
    safeSetStorage(SIDEBAR_MORE_KEY, '0');
    applySidebarMoreHeight();
  }

  function handleSidebarSplitterDown(event) {
    if (!els.morePanel || !els.sidebarSplitter || isMobileLayout() || event.button !== 0) return;
    event.preventDefault();
    state.sidebarDrag = {
      pointerId: event.pointerId,
      startY: event.clientY,
      startHeight: els.morePanel.getBoundingClientRect().height,
    };
    document.body.classList.add('is-resizing-sidebar');
    if (typeof els.sidebarSplitter.setPointerCapture === 'function') {
      try {
        els.sidebarSplitter.setPointerCapture(event.pointerId);
      } catch (err) {
        // ignore
      }
    }
  }

  function handleSidebarSplitterMove(event) {
    const drag = state.sidebarDrag;
    if (!drag || event.pointerId !== drag.pointerId) return;
    event.preventDefault();
    setSidebarMoreHeight(drag.startHeight + (drag.startY - event.clientY), false);
  }

  function handleSidebarSplitterUp(event) {
    const drag = state.sidebarDrag;
    if (!drag || event.pointerId !== drag.pointerId) return;
    state.sidebarDrag = null;
    document.body.classList.remove('is-resizing-sidebar');
    if (els.sidebarSplitter && typeof els.sidebarSplitter.releasePointerCapture === 'function') {
      try {
        els.sidebarSplitter.releasePointerCapture(drag.pointerId);
      } catch (err) {
        // ignore
      }
    }
    if (els.morePanel) {
      setSidebarMoreHeight(els.morePanel.getBoundingClientRect().height, true);
    }
  }

  function handleSidebarSplitterKeyDown(event) {
    const handled = ['ArrowUp', 'ArrowDown', 'Home', 'End'];
    if (!handled.includes(event.key) || !els.morePanel || isMobileLayout()) return;
    event.preventDefault();
    const bounds = sidebarMoreBounds();
    const current = state.sidebarMoreHeight || els.morePanel.getBoundingClientRect().height;
    let next = current;
    if (event.key === 'ArrowUp') next = current + 16;
    else if (event.key === 'ArrowDown') next = current - 16;
    else if (event.key === 'Home') next = bounds.min;
    else if (event.key === 'End') next = bounds.max;
    setSidebarMoreHeight(next, true);
  }

  function handleSmileClick(event) {
    const target = event.target instanceof Element ? event.target.closest('button[data-smile]') : null;
    if (!target) return;
    const code = target.dataset.smile || '';
    if (!code || !SMILE_BY_CODE.has(code)) return;
    const fromDialog = !!(els.smileDialog && els.smileDialog.contains(target));
    const disabled = els.input.disabled;
    insertTextIntoInput(' ' + code + ' ', { focus: !fromDialog });
    if (!disabled) recordSmileUse(code);
  }

  function handleClearButton() {
    clearComposerInput();
    if (state.privateTo) clearPrivateRecipient({ silent: true });
    focusInput();
  }

  function wireEvents() {
    els.composerForm.addEventListener('submit', (event) => {
      event.preventDefault();
      sendCurrentMessage();
    });
    els.input.addEventListener('input', handleInputChanged);
    els.input.addEventListener('keydown', handleInputKeyDown);
    if (els.formatBar) els.formatBar.addEventListener('click', handleFormatBarClick);
    els.privateCancel.addEventListener('click', () => clearPrivateRecipient());
    els.clearButton.addEventListener('click', handleClearButton);
    els.smileBar.addEventListener('click', handleSmileClick);
    if (els.smileDialog) {
      els.smileDialog.addEventListener('click', handleSmileClick);
      els.smileDialog.addEventListener('keydown', handleSmileTabsKeyDown);
      els.smileDialog.addEventListener('close', stopMusicPolling);
    }
    if (els.musicPanel) {
      els.musicPanel.addEventListener('click', handleMusicClick);
      els.musicPanel.addEventListener('keydown', handleMusicTabsKeyDown);
    }
    if (els.musicUploadForm) els.musicUploadForm.addEventListener('submit', handleMusicUploadSubmit);
    if (els.musicEditForm) els.musicEditForm.addEventListener('submit', handleMusicEditSubmit);
    if (els.musicSuggestForm) els.musicSuggestForm.addEventListener('submit', handleMusicSuggestSubmit);
    if (els.musicSectionAddForm) els.musicSectionAddForm.addEventListener('submit', handleMusicSectionAddSubmit);
    els.messages.addEventListener('scroll', handleFeedScroll, { passive: true });
    els.messages.addEventListener('click', handleFeedClick);
    els.messages.addEventListener('click', handlePrivateLabelClick);
    els.messages.addEventListener('click', handleMusicPlayClick);
    els.messages.addEventListener('load', handleFeedImageLoad, true);
    els.newMessages.addEventListener('click', () => {
      state.unseen = 0;
      hideNewMessagesButton();
      scrollToBottom('smooth');
    });
    els.onlineList.addEventListener('click', handleOnlineClick);
    els.roomSelect.addEventListener('change', handleRoomSelectChange);
    els.statusSelect.addEventListener('change', handleStatusSelectChange);
    els.openHelp.addEventListener('click', () => openDialog(els.helpDialog));
    if (els.openEvents) {
      els.openEvents.addEventListener('click', () => {
        renderEventHistory();
        openDialog(els.eventsDialog);
      });
    }
    if (els.openServices && els.servicesDialog) {
      els.openServices.addEventListener('click', () => openDialog(els.servicesDialog));
    }
    if (els.eventsClear) {
      els.eventsClear.addEventListener('click', () => {
        state.eventHistory = [];
        renderEventHistory();
      });
    }
    els.soundToggle.addEventListener('click', handleSoundToggle);
    els.notifyToggle.addEventListener('click', handleNotifyToggle);
    els.onlineToggle.addEventListener('click', () => {
      if (isDrawerOpen()) closeDrawer(true);
      else openDrawer();
    });
    els.onlineClose.addEventListener('click', () => closeDrawer(true));
    if (els.sidebarSplitter) {
      els.sidebarSplitter.addEventListener('pointerdown', handleSidebarSplitterDown);
      els.sidebarSplitter.addEventListener('keydown', handleSidebarSplitterKeyDown);
      els.sidebarSplitter.addEventListener('dblclick', resetSidebarMoreHeight);
    }
    document.addEventListener('pointermove', handleSidebarSplitterMove);
    document.addEventListener('pointerup', handleSidebarSplitterUp);
    document.addEventListener('pointercancel', handleSidebarSplitterUp);
    els.drawerBackdrop.addEventListener('click', () => closeDrawer(true));
    els.kickedContinue.addEventListener('click', navigateFromKick);
    els.errorReload.addEventListener('click', () => window.location.reload());

    document.addEventListener('click', handleDocumentClick);
    document.addEventListener('keydown', handleDocumentKeyDown);
    document.addEventListener('contextmenu', handleNickMenuContext);
    document.addEventListener('keydown', handleNickMenuKeyDown);
    document.addEventListener('pointerdown', (event) => {
      if (!els.nickMenu || els.nickMenu.hidden) return;
      if (event.target instanceof Node && els.nickMenu.contains(event.target)) return;
      closeNickMenu();
    }, true);
    document.addEventListener('scroll', closeNickMenu, true);
    window.addEventListener('resize', closeNickMenu);
    window.addEventListener('blur', closeNickMenu);
    els.helpDialog.addEventListener('click', (event) => {
      if (event.target === els.helpDialog) els.helpDialog.close();
    });
    if (els.eventsDialog) {
      els.eventsDialog.addEventListener('click', (event) => {
        if (event.target === els.eventsDialog) els.eventsDialog.close();
      });
    }
    if (els.servicesDialog) {
      els.servicesDialog.addEventListener('click', (event) => {
        if (event.target === els.servicesDialog) els.servicesDialog.close();
      });
    }
    els.errorDialog.addEventListener('click', (event) => {
      if (event.target === els.errorDialog) els.errorDialog.close();
    });
    if (els.smileDialog) {
      els.smileDialog.addEventListener('click', (event) => {
        if (event.target === els.smileDialog) els.smileDialog.close();
      });
    }
    els.kickedDialog.addEventListener('click', (event) => {
      if (event.target === els.kickedDialog) els.kickedDialog.close();
    });

    window.addEventListener('focus', () => {
      markRead();
      updateNotifyButton();
    });
    document.addEventListener('visibilitychange', () => {
      if (!document.hidden) markRead();
      updateNotifyButton();
    });
    window.addEventListener('online', handleWindowOnline);
    window.addEventListener('offline', handleWindowOffline);
    window.addEventListener('resize', applySidebarMoreHeight);
    window.addEventListener('pagehide', handlePageHide);
    window.addEventListener('pageshow', handlePageShow);

    if (typeof MOBILE_QUERY.addEventListener === 'function') {
      MOBILE_QUERY.addEventListener('change', handleMobileLayoutChange);
    } else if (typeof MOBILE_QUERY.addListener === 'function') {
      MOBILE_QUERY.addListener(handleMobileLayoutChange);
    }

    ['pointerdown', 'keydown', 'touchstart'].forEach((name) => {
      document.addEventListener(name, ensureAudio, { passive: true });
    });
  }

  function initApp() {
    startBootLoading();
    initSmiles();
    wireEvents();
    applySidebarMoreHeight();
    applyTitle(initialTitle);
    updateSelfUi();
    updatePrivateUi();
    updateSoundButton();
    updateNotifyButton();
    updateLatency(null);
    setConnectionState('connecting');
    setReadyUi(false);
    connect();
  }

  initApp();
})();
