(() => {
'use strict';

// ---------------------------------------------------------------- helpers
const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => Array.from(el.querySelectorAll(s));
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
// ---------------------------------------------------------------- language
// Interface languages. '' = follow the browser (Portuguese if it prefers pt, else British English).
const LANGS = { 'en-GB': 'English (UK)', 'pt-PT': 'Português (Portugal)' };
function detectLang() {
  for (const l of (navigator.languages && navigator.languages.length ? navigator.languages : [navigator.language || 'en'])) {
    const x = String(l).toLowerCase();
    if (x.startsWith('pt')) return 'pt-PT';
    if (x.startsWith('en')) return 'en-GB';
  }
  return 'en-GB';
}
let LANG = 'en-GB';
function setLang(choice) {
  LANG = LANGS[choice] ? choice : detectLang();
  document.documentElement.lang = LANG;
}
// t('Text {name}', { name }) translates a British-English source string; unknown strings stay as they are.
function t(str, vars) {
  let r = (LANG !== 'en-GB' && window.PHOS_I18N && window.PHOS_I18N[LANG] && window.PHOS_I18N[LANG][str]) || str;
  if (vars) r = r.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? vars[k] : m));
  return r;
}
// tn(n, 'one item', '{n} items') picks singular or plural; {n} is the formatted number.
function tn(n, one, many, vars) { return t(n === 1 ? one : many, Object.assign({ n: nf(n) }, vars || {})); }
const nf = n => Number(n || 0).toLocaleString(LANG);
const KIND = k => t({ albums: 'Albums', videos: 'Videos', photos: 'Photos' }[k] || k);

const ICONS = {
  sort: '<path d="M7 4v16M4 17l3 3 3-3M14 6h7M14 11h5M14 16h3"/>',
  folder: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  home: '<path d="M3 11l9-7 9 7v9a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z"/>',
  list: '<path d="M4 6h12M4 12h12M4 18h8"/><path d="M17 15l4 2.5-4 2.5z" fill="currentColor"/>',
  listadd: '<path d="M4 6h12M4 12h12M4 18h8M18 14v6M15 17h6"/>',
  heart: '<path d="M12 20s-7-4.4-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.6-7 10-7 10z"/>',
  scan: '<path d="M20 12a8 8 0 1 1-2.3-5.7M20 4v4h-4"/>',
  trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12M9 7V4h6v3"/>',
  check: '<path d="M5 12l5 5 9-10"/>',
  checkbox: '<rect x="3" y="3" width="18" height="18" rx="4"/><path d="M8 12l3 3 5-6"/>',
  x: '<path d="M6 6l12 12M18 6L6 18"/>',
  left: '<path d="M15 5l-7 7 7 7"/>',
  right: '<path d="M9 5l7 7-7 7"/>',
  play: '<path d="M8 5l11 7-11 7z" fill="currentColor" stroke="none"/>',
  pause: '<rect x="6" y="5" width="4" height="14" rx="1" fill="currentColor" stroke="none"/><rect x="14" y="5" width="4" height="14" rx="1" fill="currentColor" stroke="none"/>',
  full: '<path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"/>',
  image: '<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="2"/><path d="M21 17l-5-5-9 8"/>',
  video: '<rect x="3" y="5" width="13" height="14" rx="2"/><path d="M16 10l5-3v10l-5-3z"/>',
  exitfull: '<path d="M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5"/>',
  stack: '<rect x="3" y="7" width="14" height="13" rx="2"/><path d="M7 4h12a2 2 0 0 1 2 2v11"/>',
  move: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M10 13h6M13 10l3 3-3 3"/>',
  edit: '<path d="M4 20h4L19 9l-4-4L4 16z"/><path d="M14 6l4 4"/>',
  users: '<circle cx="9" cy="8" r="3.5"/><path d="M2.5 20a6.5 6.5 0 0 1 13 0"/><circle cx="17" cy="9" r="2.5"/><path d="M16 14.2A5 5 0 0 1 21.5 19"/>',
  gauge: '<path d="M4 18a8 8 0 1 1 16 0"/><path d="M12 18l4-6"/><circle cx="12" cy="18" r="1.4" fill="currentColor"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/>',
  download: '<path d="M12 4v11M7 10l5 5 5-5M5 20h14"/>',
  wifi: '<path d="M2 9a15 15 0 0 1 20 0M5 12.5a10 10 0 0 1 14 0M8.5 16a5 5 0 0 1 7 0"/><circle cx="12" cy="19" r="1" fill="currentColor"/>',
  pin: '<path d="M12 21s-6-5.3-6-11a6 6 0 0 1 12 0c0 5.7-6 11-6 11z"/><circle cx="12" cy="10" r="2"/>',
  cal: '<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M3 10h18M8 3v4M16 3v4"/>',
  shuffle: '<path d="M4 7h3l10 10h3M4 17h3l3-3M14 10l3-3h3M18 4l3 3-3 3M18 14l3 3-3 3"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  join: '<rect x="2" y="7" width="8" height="10" rx="1.5"/><rect x="14" y="7" width="8" height="10" rx="1.5"/><path d="M10 12h4"/>',
  lock: '<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
  vol: '<path d="M4 9h4l5-4v14l-5-4H4z"/><path d="M16.5 8.5a5 5 0 0 1 0 7M19 6a8.5 8.5 0 0 1 0 12"/>',
  mute: '<path d="M4 9h4l5-4v14l-5-4H4z"/><path d="M17 9l5 6M22 9l-5 6"/>',
  merge: '<path d="M6 4v5a5 5 0 0 0 5 5h7"/><path d="M18 4v5"/><path d="M15 11l3 3-3 3"/><path d="M6 20v-3"/>',
  down: '<path d="M6 9l6 6 6-6"/>',
  restore: '<path d="M4 12a8 8 0 1 0 2.3-5.7M4 4v4h4"/>',
  gear: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>',
  logout: '<path d="M15 4h4a1 1 0 0 1 1 1v14a1 1 0 0 1-1 1h-4M10 17l-5-5 5-5M5 12h11"/>'
};
const icon = (n, extra = '') => `<svg class="i" viewBox="0 0 24 24" aria-hidden="true" ${extra}>${ICONS[n] || ''}</svg>`;

// Per-device preferences (older Atrium keys are still read).
function pref(k, d) { try { let v = localStorage.getItem('phos.' + k); if (v === null) v = localStorage.getItem('atrium.' + k); return v === null ? d : JSON.parse(v); } catch { return d; } }
function setPref(k, v) { try { localStorage.setItem('phos.' + k, JSON.stringify(v)); } catch {} }
const WORDMARK = '<span class="wordmark">phos<b>.</b></span>';

function fmtDur(s) {
  s = Math.max(0, Math.floor(s || 0));
  const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), x = s % 60;
  return h ? `${h}:${String(m).padStart(2, '0')}:${String(x).padStart(2, '0')}` : `${m}:${String(x).padStart(2, '0')}`;
}
function fmtSize(b) {
  if (!b) return '—';
  const u = ['B', 'KB', 'MB', 'GB', 'TB']; let i = 0;
  while (b >= 1024 && i < u.length - 1) { b /= 1024; i++; }
  return `${b.toFixed(b >= 100 || i === 0 ? 0 : 1)} ${u[i]}`;
}
function timeAgo(d) {
  if (!d) return t('never');
  const s = (Date.now() - new Date(d).getTime()) / 1000;
  if (s < 60) return t('just now');
  if (s < 3600) return t('{n} min ago', { n: Math.floor(s / 60) });
  if (s < 86400) return t('{n} h ago', { n: Math.floor(s / 3600) });
  return tn(Math.floor(s / 86400), '1 day ago', '{n} days ago');
}
function countBadge(o) {
  const p = o.photos || 0, v = o.videos || 0;
  if (!p && !v) return `<span class="n">${nf(o.count)}</span>`;
  return `<span class="n" aria-label="${tn(p, '1 photo', '{n} photos')}, ${tn(v, '1 video', '{n} videos')}">${p ? `<span class="nc">${icon('image')}${nf(p)}</span>` : ''}${v ? `<span class="nc">${icon('video')}${nf(v)}</span>` : ''}</span>`;
}
function thumbUrl(id, v) { return `/api/v1/media/${id}/thumb?r=${encodeURIComponent(S.me?.thumb_rev || '')}${v ? '&v=' + v : ''}`; }
const qLabel = q => ({ '4K': '4K', FHD: '1080p', HD: '720p', SD: 'SD' }[q] || '');
const QUALITY = { orig: 'Original', '3m': '3 Mbps · 720p', '1m5': '1.5 Mbps · 480p' };
const qName = k => k === 'orig' ? t('Original') : QUALITY[k];

function toast(msg) {
  const el = $('#toast'); el.textContent = msg; el.classList.add('show');
  clearTimeout(toast._t); toast._t = setTimeout(() => el.classList.remove('show'), 2600);
}

// On touch screens a field that gets focus by itself opens the keyboard and can zoom the page,
// so fields are only focused automatically with a mouse.
const COARSE = matchMedia('(pointer: coarse)').matches;
function autoFocus(el) { if (el && !COARSE) el.focus(); }

async function api(path, opts = {}) {
  const o = { method: opts.method || 'GET', headers: {}, credentials: 'same-origin' };
  if (opts.body !== undefined) { o.headers['Content-Type'] = 'application/json'; o.body = JSON.stringify(opts.body); }
  const r = await fetch(path, o);
  if (r.status === 401 && !path.endsWith('/login')) {
    S.me = null;
    if (!location.hash.startsWith('#/login')) location.hash = '#/login';
    throw new Error('login required');
  }
  if (r.status === 423) { showPinLock(); throw new Error(t('Locked')); }
  const data = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(t(data.error || r.statusText));
  return data;
}

// ---------------------------------------------------------------- state
const S = { renderSeq: 0, asel: new Set(), aselecting: false, collections: [], me: null, libs: [], playlists: [], scan: null, shell: false, selecting: false, sel: new Set(), items: [], ctx: null, viewer: null };

function route() {
  const h = location.hash.replace(/^#\/?/, '');
  const [p, qs] = h.split('?');
  return { parts: p.split('/').filter(Boolean), q: new URLSearchParams(qs || '') };
}
function go(hash) { if (location.hash === hash) render(); else location.hash = hash; }
// Same page, different view (filter, sort, page): replace the history entry so Back leaves the album.
function nav(hash) { if (location.hash === hash) render(); else location.replace(hash); }
function withQ(changes) {
  const r = route(); const q = r.q;
  for (const [k, v] of Object.entries(changes)) { if (v === null || v === undefined || v === '') q.delete(k); else q.set(k, v); }
  const s = q.toString();
  return '#/' + r.parts.join('/') + (s ? '?' + s : '');
}

// ---------------------------------------------------------------- modals
function modal(html) {
  return new Promise(resolve => {
    const bg = document.createElement('div');
    bg.className = 'modal-bg';
    bg.innerHTML = `<div class="modal" role="dialog" aria-modal="true">${html}</div>`;
    document.body.appendChild(bg);
    const close = v => { bg.remove(); document.removeEventListener('keydown', onKey, true); resolve(v); };
    const onKey = e => { if (e.key === 'Escape') { e.stopPropagation(); close(null); } };
    document.addEventListener('keydown', onKey, true);
    bg.addEventListener('click', e => {
      if (e.target === bg) return close(null);
      const b = e.target.closest('[data-v]');
      if (b) close(b.dataset.v === '__input' ? ($('input', bg)?.value ?? '') : b.dataset.v);
    });
    bg.addEventListener('submit', e => { e.preventDefault(); close($('input', bg).value); });
    setTimeout(() => autoFocus(($('input', bg) || $('[data-v]:last-child', bg))), 30);
  });
}
async function confirmBox(title, text, ok = 'OK', danger = false) {
  const v = await modal(`<h2>${esc(title)}</h2><p>${text}</p><div class="acts"><button class="btn" data-v="0">${t('Cancel')}</button><button class="btn ${danger ? 'danger' : 'primary'}" data-v="1">${esc(ok)}</button></div>`);
  return v === '1';
}
async function promptBox(title, label, value = '') {
  const v = await modal(`<h2>${esc(title)}</h2><form><label class="field" style="display:flex;flex-direction:column;gap:6px;font-size:13px;color:var(--muted)">${esc(label)}<input type="text" value="${esc(value)}" maxlength="120"></label></form><div class="acts"><button class="btn" data-v="">${t('Cancel')}</button><button class="btn primary" data-v="__input">${t('Save')}</button></div>`);
  return v && v.trim() ? v.trim() : null;
}
// Add items/albums to one or more playlists or collections, or a new one.
async function pickLists(kind, ids) {
  if (!ids.length) return;
  const isColl = kind === 'collection';
  const base = isColl ? '/api/v1/collections' : '/api/v1/playlists';
  const lists = await api(base);
  const title = isColl ? tn(ids.length, 'Add 1 album to a collection', 'Add {n} albums to a collection') : tn(ids.length, 'Add 1 item to a playlist', 'Add {n} items to a playlist');
  return new Promise(resolve => {
    const bg = document.createElement('div');
    bg.className = 'modal-bg';
    bg.innerHTML = `<form class="modal libform" role="dialog" aria-modal="true" style="max-width:480px">
      <h2>${title}</h2>
      ${lists.length ? `<div class="checklist">${lists.map(l => `<label class="checkrow"><input type="checkbox" value="${l.id}"><span>${esc(l.name)}</span><span class="muted mono" style="font-size:12px">${nf(l.count)}</span></label>`).join('')}</div>` : ''}
      <label class="fld">${lists.length ? t(isColl ? 'Or create a new collection' : 'Or create a new playlist') : t(isColl ? 'New collection' : 'New playlist')}<input type="text" name="newname" placeholder="${t('Name')}" maxlength="120"></label>
      <div class="formerr" role="alert"></div>
      <div class="acts"><button type="button" class="btn" data-x="cancel">${t('Cancel')}</button><button type="submit" class="btn primary">${t('Add')}</button></div>
    </form>`;
    document.body.appendChild(bg);
    const close = v => { bg.remove(); resolve(v); };
    bg.addEventListener('click', e => { if (e.target === bg || e.target.closest('[data-x=cancel]')) close(false); });
    bg.addEventListener('submit', async e => {
      e.preventDefault();
      const picked = $$('.checklist input:checked', bg).map(i => +i.value);
      const name = bg.querySelector('[name=newname]').value.trim();
      if (!picked.length && !name) { $('.formerr', bg).textContent = t(isColl ? 'Pick a collection or type a name for a new one.' : 'Pick a playlist or type a name for a new one.'); return; }
      try {
        const sub = isColl ? 'folders' : 'items';
        for (const id of picked) await api(`${base}/${id}/${sub}`, { method: 'POST', body: { ids } });
        if (name) await api(base, { method: 'POST', body: { name, ids } });
        const total = picked.length + (name ? 1 : 0);
        toast(total === 1 ? t('Added to “{name}”', { name: name || lists.find(l => l.id === picked[0]).name }) : t(isColl ? 'Added to {n} collections' : 'Added to {n} playlists', { n: total }));
        refreshSidebar();
        close(true);
      } catch (er) { $('.formerr', bg).textContent = er.message; }
    });
    setTimeout(() => autoFocus((lists.length ? null : bg.querySelector('[name=newname]'))), 30);
  });
}
async function addToPlaylist(ids) { return pickLists('playlist', ids); }
async function addToCollection(ids) { return pickLists('collection', ids); }

function albumCardHTML(ch, letter, sub) {
  return `<a class="card${S.asel.has(ch.id) ? ' sel' : ''}" href="#/folder/${ch.id}" data-folder="${ch.id}"${letter ? ` data-letter="${letter}"` : ''} data-photos="${ch.photos || 0}" data-videos="${ch.videos || 0}" data-count="${ch.count || 0}">
    <div class="cover">${ch.cover_id ? `<img loading="lazy" src="${thumbUrl(ch.cover_id)}" alt="">` : `<span class="empty">${t('No preview')}</span>`}${countBadge(ch)}<span class="abox">${icon('check')}</span></div>
    <div class="t"><b>${esc(ch.name)}</b>${sub ? `<span>${esc(sub)}</span>` : (ch.year ? `<span>${ch.year}</span>` : '')}</div>
  </a>`;
}

// ---------- selection (long press on albums and/or photos and videos) ----------
// One selection holds albums (S.asel) and items (S.sel) together; one bar shows what
// can be done with exactly what is selected.
function startAlbumSelect(card) { startSelect(card); }
function startSelecting(tile) { startSelect(tile); }
function startSelect(el) {
  if (!S.selecting) { S.selecting = true; S.sel.clear(); S.asel.clear(); }
  const isTile = el.classList.contains('tile');
  const on = isTile ? S.sel.has(+el.dataset.id) : S.asel.has(+el.dataset.folder);
  if (!on) (isTile ? toggleSel : toggleAlbum)(el); else renderSelBar();
}
function toggleAlbum(card) {
  const id = +card.dataset.folder;
  if (S.asel.has(id)) S.asel.delete(id); else S.asel.add(id);
  card.classList.toggle('sel', S.asel.has(id));
  if (!S.asel.size && !S.sel.size) return exitSelect();
  renderSelBar();
}
function exitSelect() {
  S.selecting = false; S.asel.clear(); S.sel.clear();
  $$('.card.sel[data-folder], #grid .tile.sel').forEach(c => c.classList.remove('sel'));
  renderSelBar();
}
function exitAlbumSelect() { exitSelect(); }
function renderAlbumBar() { renderSelBar(); }

// Move the selection: photos and videos into an album, albums into an album or to a
// library's top level, also in another library. Albums move as a task (with Undo).
async function moveSelection(ids, albumIds) {
  if (!ids.length && !albumIds.length) return false;
  const srcLib = S.ctx?.libId, curFolder = S.ctx?.opt?.folderId;
  let libs;
  try { libs = (await api('/api/v1/libraries')).filter(l => l.root_folder_id); } catch (e) { toast(e.message); return false; }
  const what = albumIds.length && ids.length ? `${tn(albumIds.length, '1 album', '{n} albums')} · ${tn(ids.length, '1 item', '{n} items')}`
    : albumIds.length ? tn(albumIds.length, '1 album', '{n} albums') : tn(ids.length, '1 item', '{n} items');
  const st = { lib: srcLib || libs[0]?.id, folders: null, q: '', busy: false };
  const srcPaths = []; // display paths of the chosen albums (to hide them and what's inside them)
  return new Promise(resolve => {
    const bg = document.createElement('div');
    bg.className = 'modal-bg';
    document.body.appendChild(bg);
    const close = v => { bg.remove(); resolve(v); };
    const draw = () => {
      const q = st.q.toLowerCase();
      const hide = f => (f.id === curFolder && !albumIds.length) || (st.lib === srcLib && srcPaths.some(p => f.path === p || f.path.startsWith(p + ' / ')));
      const list = (st.folders || []).filter(f => !hide(f) && (!q || f.path.toLowerCase().includes(q))).slice(0, 300);
      bg.innerHTML = `<div class="modal" role="dialog" aria-modal="true" style="max-width:560px">
        <h2>${t('Move {what} to…', { what })}</h2>
        <select id="mvlib" aria-label="${t('Library')}">${libs.map(l => `<option value="${l.id}" ${l.id === st.lib ? 'selected' : ''}>${esc(l.name)}</option>`).join('')}</select>
        <input type="text" placeholder="${t('Search albums')}" aria-label="${t('Search albums')}" id="mvq" value="${esc(st.q)}">
        <div class="list picklist" id="mvlist">${st.folders === null ? `<p class="muted" style="margin:6px 2px">${t('Loading…')}</p>` :
          list.map(f => `<button data-f="${f.id}" ${st.busy ? 'disabled' : ''}><span>${icon(f.root ? 'stack' : 'folder')} ${f.root ? t('Top level of {name}', { name: esc(f.name) }) : esc(f.path)}</span><span class="muted mono" style="font-size:12px">${nf(f.count)}</span></button>`).join('')
          || `<p class="muted" style="margin:6px 2px">${t('No album matches.')}</p>`}</div>
        <p class="muted" style="font-size:12px;margin:0">${albumIds.length ? t('Albums move with everything inside them. You can undo it in Admin → Tools.') : t('The files are moved on disk into the chosen album.')}</p>
        <div class="acts"><button class="btn" data-x="cancel">${t('Cancel')}</button></div></div>`;
    };
    const load = async () => {
      st.folders = null; draw();
      try {
        const fs = await api(`/api/v1/libraries/${st.lib}/folders`);
        fs.sort((x, y) => (y.root - x.root) || x.path.localeCompare(y.path, undefined, { numeric: true }));
        if (st.lib === srcLib && !srcPaths.length) albumIds.forEach(id => { const f = fs.find(x => x.id === id); if (f) srcPaths.push(f.path); });
        st.folders = fs;
      } catch (e) { st.folders = []; toast(e.message); }
      draw(); const q = $('#mvq', bg); if (q && !COARSE) { q.focus(); q.setSelectionRange(q.value.length, q.value.length); }
    };
    bg.addEventListener('change', e => { if (e.target.id === 'mvlib') { st.lib = +e.target.value; st.q = ''; load(); } });
    bg.addEventListener('input', e => { if (e.target.id === 'mvq') { st.q = e.target.value; draw(); const q = $('#mvq', bg); q.focus(); q.setSelectionRange(st.q.length, st.q.length); } });
    bg.addEventListener('click', async e => {
      if (e.target === bg || e.target.closest('[data-x=cancel]')) return close(false);
      const f = e.target.closest('[data-f]'); if (!f || st.busy) return;
      const dest = st.folders.find(x => x.id === +f.dataset.f);
      const destName = dest.root ? libs.find(l => l.id === st.lib)?.name : dest.path;
      st.busy = true; draw();
      let changed = false;
      try {
        if (ids.length) {
          const r = await api('/api/v1/media/move', { method: 'POST', body: { ids, folder_id: dest.id } });
          toast(r.failed?.length ? t('Moved {n}, {f} not moved: {why}', { n: r.moved, f: r.failed.length, why: r.failed[0] }) : t('Moved {n} to “{name}”', { n: r.moved, name: destName }));
          changed = r.moved > 0;
        }
        if (albumIds.length) {
          const r = await api('/api/v1/admin/tasks', { method: 'POST', body: { plugin: 'album-move', library_id: srcLib, folder_id: 0,
            params: { albums: albumIds, dest_folder: dest.id, dest_label: destName }, auto_run: true } });
          toast(t('Moving {what}…', { what: tn(albumIds.length, '1 album', '{n} albums') }));
          // Small albums are done in a moment; big moves across disks keep going in Admin → Tools.
          for (let i = 0; i < 40; i++) {
            await new Promise(res => setTimeout(res, 500));
            const tk = (await api('/api/v1/admin/tasks/' + r.id)).task;
            if (tk.state === 'done') { toast(tk.failed ? t('{n} albums could not be moved. See Admin → Tools.', { n: tk.failed }) : t('Moved to “{name}”', { name: destName })); break; }
            if (tk.state === 'failed') { toast(tk.message || t('Move failed')); break; }
            if (i === 39) toast(t('Still moving. Follow it in Admin → Tools.'));
          }
          changed = true;
        }
      } catch (er) { toast(er.message); }
      close(changed);
    });
    load();
  });
}

async function albumSheet(folderId) {
  const f = await api('/api/v1/folders/' + folderId).catch(() => null);
  if (!f) return;
  const v = await modal(`<h2>${esc(f.name)}</h2>
    <p>${tn(f.count, '1 item', '{n} items')}${f.year ? ' · ' + f.year : ''}${f.location ? ' · ' + esc(f.location) : ''}</p>
    <div class="list">
      <button data-v="open"><span>${icon('folder')} ${t('Open')}</span></button>
      ${S.me.admin ? `<button data-v="edit"><span>${icon('edit')} ${t('Rename / edit info')}</span></button>` : ''}
      <button data-v="shuffle"><span>${icon('shuffle')} ${t('New random cover')}</span></button>
    </div>
    <div class="acts"><button class="btn" data-v="">${t('Close')}</button></div>`);
  if (v === 'open') go('#/folder/' + folderId);
  if (v === 'edit' && await editAlbumInfo(folderId)) render();
  if (v === 'shuffle') { await api(`/api/v1/folders/${folderId}/shuffle-cover`, { method: 'POST' }); render(); }
}

async function editAlbumInfo(folderId) {
  const f = await api('/api/v1/folders/' + folderId).catch(() => null);
  if (!f) return false;
  return new Promise(resolve => {
    const bg = document.createElement('div');
    bg.className = 'modal-bg';
    bg.innerHTML = `<form class="modal libform" role="dialog" aria-modal="true" style="max-width:520px">
      <h2>${t('Album info')}</h2>
      <p class="muted" style="font-size:13px">${t('Saved to <span class="mono">.info</span> in the album\'s folder. The folder itself keeps its name:')} <span class="mono">${esc(f.folder_name)}</span></p>
      <label class="fld">${t('Display name')}<input type="text" name="title" value="${esc(f.title || '')}" placeholder="${esc(f.folder_name)}" maxlength="120"></label>
      <div class="row" style="gap:12px">
        <label class="fld" style="flex:0 0 110px">${t('Year')}<input type="text" name="year" inputmode="numeric" value="${f.year || ''}" maxlength="4"></label>
        <label class="fld" style="flex:1 1 200px">${t('Location')}<input type="text" name="location" value="${esc(f.location || '')}" maxlength="120"></label>
      </div>
      <label class="fld">${t('Tags')} <small class="muted">${t('comma separated')}</small><input type="text" name="tags" value="${esc((f.tags || []).join(', '))}" maxlength="300"></label>
      <label class="fld">${t('Description')}<input type="text" name="description" value="${esc(f.description || '')}" maxlength="500"></label>
      <div class="formerr" role="alert"></div>
      <div class="acts"><button type="button" class="btn" data-x="cancel">${t('Cancel')}</button><button type="submit" class="btn primary">${t('Save')}</button></div>
    </form>`;
    document.body.appendChild(bg);
    const close = v => { bg.remove(); resolve(v); };
    bg.addEventListener('click', e => { if (e.target === bg || e.target.closest('[data-x=cancel]')) close(false); });
    bg.addEventListener('submit', async e => {
      e.preventDefault();
      const fm = e.target;
      const body = { title: fm.title.value, year: +fm.year.value || 0, location: fm.location.value,
        tags: fm.tags.value.split(','), description: fm.description.value };
      try { await api(`/api/v1/folders/${folderId}/info`, { method: 'PUT', body }); toast(t('Album info saved')); close(true); }
      catch (er) { $('.formerr', bg).textContent = er.message; }
    });
    setTimeout(() => autoFocus($('input[name=title]', bg)), 30);
  });
}

// Albums go to the Bin whole (one entry each, with everything inside); photos and videos one by one.
async function deleteSelection(ids, albumIds) {
  if (!albumIds.length) return deleteItems(ids);
  const what = ids.length ? `${tn(albumIds.length, '1 album', '{n} albums')} · ${tn(ids.length, '1 item', '{n} items')}` : tn(albumIds.length, '1 album', '{n} albums');
  const ok = await confirmBox(t('Move {what} to the bin?', { what }),
    t('Albums go to the Bin with everything inside them, sub-albums too. You can restore them from Admin → Bin for {days} days.', { days: S.me.trash_days }), t('Move to bin'), true);
  if (!ok) return false;
  const r = await api('/api/v1/folders/delete', { method: 'POST', body: { ids: albumIds } });
  let msg = r.failed?.length ? t('{n} albums could not be moved to the bin: {why}', { n: r.failed.length, why: r.failed[0] }) : tn(r.moved, '1 album moved to the bin', '{n} albums moved to the bin');
  if (ids.length) {
    const m = await api('/api/v1/media/delete', { method: 'POST', body: { ids } });
    msg += ' · ' + t('Moved {n} to the bin', { n: m.moved });
  }
  toast(msg);
  return true;
}

async function deleteItems(ids) {
  if (!ids.length) return false;
  const ok = await confirmBox(tn(ids.length, 'Delete 1 item?', 'Delete {n} items?'),
    t('The files are moved to the library\'s <span class="mono">.trash</span> folder and removed for good after {days} days. You can restore them from Bin until then.', { days: S.me.trash_days }), t('Move to bin'), true);
  if (!ok) return false;
  const r = await api('/api/v1/media/delete', { method: 'POST', body: { ids } });
  toast(r.failed?.length ? t('Moved {n}, {f} failed', { n: r.moved, f: r.failed.length }) : t('Moved {n} to the bin', { n: r.moved }));
  return true;
}

// ---------------------------------------------------------------- login
function renderLogin(err = '') {
  S.shell = false;
  setLang(pref('lang', ''));
  const hues = [['#2B4D63', '#E9A14A'], ['#3A2451', '#C9B5FF'], ['#5A2B1C', '#FFB36B'], ['#1D4A3A', '#C6F0A8'], ['#0F1C33', '#7FB6FF'],
    ['#4A1616', '#FF7A45'], ['#3B3220', '#F2D48A'], ['#24323D', '#9AD7D0'], ['#13303A', '#FFD3A1'], ['#262626', '#F0A53A']];
  const tiles = Array.from({ length: 36 }, (_, i) => {
    const h = hues[(i * 7) % hues.length], x = 20 + (i * 37) % 60, y = 20 + (i * 53) % 50;
    return `<i style="opacity:${(0.5 + ((i * 13) % 40) / 100).toFixed(2)};background:radial-gradient(circle at ${x}% ${y}%, ${h[1]}cc 0%, ${h[1]}33 30%, transparent 60%), linear-gradient(165deg, ${h[0]} 0%, #08090C 100%)"></i>`;
  }).join('');
  $('#app').innerHTML = `<div class="login">
    <div class="login-art" aria-hidden="true"><div class="tiles">${tiles}</div>
      <div class="glow"><svg width="160" height="160" viewBox="0 0 64 64"><circle cx="32" cy="33" r="13" fill="none" stroke="#F5B547" stroke-width="2.6"/><line x1="32" y1="4" x2="32" y2="62" stroke="#F5B547" stroke-width="2.6" stroke-linecap="round"/><circle cx="32" cy="33" r="3" fill="#FFF6E2"/></svg></div></div>
    <div class="login-side"><form autocomplete="on">
    <div class="brand">${WORDMARK}</div>
    <p class="tagline">${t('Home photos and videos, in their best light.')}</p>
    <label class="field">${t('Username')}<input type="text" name="username" autocomplete="username" autocapitalize="none" required autofocus></label>
    <label class="field">${t('Password')}<input type="password" name="password" autocomplete="current-password" required></label>
    <div class="err" role="alert">${esc(err)}</div>
    <button class="btn primary" type="submit" style="min-height:46px">${t('Sign in')}</button>
  </form></div></div>`;
  $('.login form').addEventListener('submit', async e => {
    e.preventDefault();
    const f = e.target;
    try {
      S.me = await api('/api/v1/login', { method: 'POST', body: { username: f.username.value, password: f.password.value } });
      location.hash = '#/';
      render();
    } catch (er) { $('.err', f).textContent = er.message; }
  });
}

// ---------------------------------------------------------------- shell
function renderShell() {
  $('#app').innerHTML = `
  <header class="topbar">
    <a class="brand" href="#/" aria-label="Phos home"><img src="/icon.svg" alt="">${WORDMARK}</a>
    <nav class="crumbs" id="crumbs" aria-label="Breadcrumb"></nav>
    <a id="scanpill" class="scanpill" hidden></a>
    <button class="avatar" id="userbtn" aria-label="${t('Account: {name}', { name: esc(S.me.name) })}">${esc(S.me.name[0].toUpperCase())}</button>
  </header>
  <div class="layout">
    <aside class="sidebar" id="sidebar"></aside>
    <main class="content" id="content"></main>
  </div>
  <nav class="bottomnav" id="bottomnav" aria-label="${t('Main')}">
    <a href="#/" data-nav="home">${icon('folder')}${t('Libraries')}</a>
    <a href="#/playlists" data-nav="playlists">${icon('list')}${t('Lists')}</a>
    <a href="#/favorites" data-nav="favorites">${icon('heart')}${t('Favourites')}</a>
    <a href="${S.me.admin ? '#/admin' : '#/settings'}" data-nav="admin">${icon(S.me.admin ? 'scan' : 'gear')}${S.me.admin ? t('Admin') : t('More')}</a>
  </nav>`;
  S.shell = true;
  $('#userbtn').addEventListener('click', async () => {
    const v = await modal(`<h2>${esc(S.me.name)}</h2><p>${S.me.admin ? t('Administrator') : t('User')} · ${t('transcoding')}: ${esc(S.me.hwaccel)}<br><span class="mono muted" style="font-size:12px">Phos ${esc(revLabel())}</span></p><div class="list">
      ${S.me.admin ? `<button data-v="admin"><span>${t('Libraries &amp; scan')}</span></button><button data-v="tools"><span>${t('Tools')}</span></button><button data-v="users"><span>${t('Users')}</span></button><button data-v="system"><span>${t('System &amp; performance')}</span></button><button data-v="trash"><span>${t('Bin')}</span></button>` : ''}
      <button data-v="__display"><span>${t('Display')}</span><span class="muted" style="font-size:13px">${t(SORT_LABEL[pref('sort', 'asc')] || 'Name A–Z')} · ${pref('size', 100)} · ${qName(pref('quality', 'orig'))}</span></button>
      <button data-v="__lang"><span>${t('Language')}</span><span class="muted" style="font-size:13px">${esc(S.me.lang ? LANGS[S.me.lang] : t('Automatic'))}</span></button>
      <button data-v="__pin"><span>${t('Privacy PIN')}</span><span class="muted" style="font-size:13px">${S.me.pin ? t('On') + ' · ' + lockLabel(S.me.lock_minutes) : t('Off')}</span></button>
      ${S.me.pin ? `<button data-v="__lock"><span>${t('Lock now')}</span>${icon('lock')}</button>` : ''}
      <button data-v="__pw"><span>${t('Change password')}</span></button>
      <button data-v="logout"><span>${t('Sign out')}</span>${icon('logout')}</button></div><div class="acts"><button class="btn" data-v="">${t('Close')}</button></div>`);
    if (v === '__pw') { changePassword(); return; }
    if (v === '__pin') { pinSettings(); return; }
    if (v === '__lock') { lockNow(); return; }
    if (v === '__lang') { chooseLanguage(); return; }
    if (v === '__display') { displaySettings(); return; }
    if (v === 'logout') { await api('/api/v1/logout', { method: 'POST' }).catch(() => {}); S.me = null; location.hash = '#/login'; render(); }
    else if (v) go('#/' + v);
  });
  $('#content').addEventListener('click', onContentClick);
  $('#content').addEventListener('change', onContentChange);
  setupLongPress($('#content'));
}

async function refreshSidebar() {
  try {
    [S.libs, S.playlists, S.collections] = await Promise.all([api('/api/v1/libraries'), api('/api/v1/playlists'), api('/api/v1/collections')]);
  } catch { return; }
  renderSidebar();
}

function renderSidebar() {
  const el = $('#sidebar'); if (!el) return;
  const r = route(); const key = r.parts.join('/');
  const curLib = S.ctx?.libId;
  el.innerHTML = `
  <section><h2>${t('Libraries')}</h2>
    ${S.libs.map(l => `<a class="nav-item ${curLib === l.id || key === 'lib/' + l.id ? 'active' : ''}" href="#/lib/${l.id}">${icon('folder')}<span class="label">${esc(l.name)}</span><span class="badge">${esc(KIND(l.kind))}</span></a>`).join('') || `<p class="muted" style="padding:0 10px;font-size:13px">${t('No libraries')}</p>`}
  </section>
  <section><h2>${t('Collections')}</h2>
    ${S.collections.map(c => `<a class="nav-item ${key === 'collection/' + c.id ? 'active' : ''}" href="#/collection/${c.id}">${icon('stack')}<span class="label">${esc(c.name)}</span><span class="count">${c.count}</span></a>`).join('') || `<p class="muted" style="padding:0 10px;margin:0 0 4px;font-size:12px">${t('Long-press albums to add them')}</p>`}
  </section>
  <section><h2>${t('Global playlists')}</h2>
    ${S.playlists.map(p => `<a class="nav-item ${key === 'playlist/' + p.id ? 'active' : ''}" href="#/playlist/${p.id}">${icon('list')}<span class="label">${esc(p.name)}</span><span class="count">${p.count}</span></a>`).join('')}
    <a class="nav-item ${key === 'playlists' ? 'active' : ''}" href="#/playlists">${icon('plus')}<span class="label">${t('All lists')}</span></a>
    <a class="nav-item ${key === 'favorites' ? 'active' : ''}" href="#/favorites" style="margin-top:8px">${icon('heart')}<span class="label">${t('Favourites')}</span></a>
  </section>
  ${S.me.admin ? `<section><h2>${t('Admin')}</h2>
    <a class="nav-item ${key === 'admin' ? 'active' : ''}" href="#/admin">${icon('scan')}<span class="label">${t('Libraries &amp; scan')}</span></a>
    <a class="nav-item ${key === 'tools' || key.startsWith('task/') ? 'active' : ''}" href="#/tools">${icon('tools')}<span class="label">${t('Tools')}</span></a>
    <a class="nav-item ${key === 'users' ? 'active' : ''}" href="#/users">${icon('users')}<span class="label">${t('Users')}</span></a>
    <a class="nav-item ${key === 'system' ? 'active' : ''}" href="#/system">${icon('gauge')}<span class="label">${t('System')}</span></a>
    <a class="nav-item ${key === 'trash' ? 'active' : ''}" href="#/trash">${icon('trash')}<span class="label">${t('Bin')}</span></a></section>` : ''}
  <div id="scanmini"></div>
  <div class="muted mono" style="font-size:11px;padding:0 10px">Phos ${esc(revLabel())}</div>`;
  renderScanMini();
  $$('#bottomnav a').forEach(a => a.classList.toggle('active',
    (a.dataset.nav === 'home' && (key === '' || key.startsWith('lib') || key.startsWith('folder'))) ||
    (a.dataset.nav === 'playlists' && (key.startsWith('playlist') || key.startsWith('collection'))) || (a.dataset.nav === 'favorites' && key === 'favorites') ||
    (a.dataset.nav === 'admin' && (key === 'admin' || key === 'trash' || key === 'settings' || key === 'system' || key === 'users' || key === 'tools' || key.startsWith('task/')))));
}

function renderScanPill() {
  const pill = $('#scanpill'); if (!pill) return;
  const s = S.scan;
  let line = $('#scanline');
  if (!s || s.state !== 'scanning') {
    pill.hidden = true;
    if (line) line.remove();
    $$('[data-scanlib]').forEach(x => x.remove());
    return;
  }
  const pct = Math.floor(s.percent || 0);
  pill.hidden = false;
  pill.href = S.me.admin ? '#/admin' : location.hash || '#/';
  pill.title = t('Scanning {name}: {phase}', { name: s.library_name, phase: t(s.phase_label) });
  pill.innerHTML = `${icon('scan')}<span class="lbl">${t('Scanning {name}', { name: esc(s.library_name) })}</span><b>${pct}%</b>${s.eta_seconds != null ? `<span class="eta">· ${fmtEta(s.eta_seconds)}</span>` : ''}`;
  if (!line) { line = document.createElement('div'); line.id = 'scanline'; line.innerHTML = '<div></div>'; $('.topbar')?.appendChild(line); }
  line.firstChild.style.width = (s.percent || 0) + '%';
  // Badge on the library card being scanned (home page).
  $$('.card[data-lib]').forEach(c => {
    const on = c.dataset.lib === s.library;
    let b = $('[data-scanlib]', c);
    if (on && !b) { $('.cover', c)?.insertAdjacentHTML('beforeend', `<span class="scanbadge" data-scanlib>${icon('scan')}<span></span></span>`); b = $('[data-scanlib]', c); }
    if (on && b) b.lastChild.textContent = t('Scanning {pct}%', { pct });
    if (!on && b) b.remove();
  });
}

function renderScanMini() {
  renderScanPill();
  const el = $('#scanmini'); if (!el) return;
  const s = S.scan;
  if (!s || s.state !== 'scanning') { el.innerHTML = ''; return; }
  el.innerHTML = `<a class="scan-mini" href="${S.me.admin ? '#/admin' : '#/'}" style="color:inherit">
    <div class="row"><b>${t('Scanning {name}', { name: esc(s.library_name) })}</b><span class="mono" style="color:var(--accent)">${Math.floor(s.percent)}%</span></div>
    <div class="bar"><div style="width:${s.percent}%"></div></div>
    <span class="muted" style="font-size:12px">${esc(t(s.phase_label))}${s.eta_seconds != null ? ' · ' + t('about {t} left', { t: fmtEta(s.eta_seconds) }) : ''}</span></a>`;
}
function fmtEta(s) { if (s < 60) return `${s} s`; if (s < 3600) return `${Math.round(s / 60)} min`; return `${Math.floor(s / 3600)} h ${Math.round((s % 3600) / 60)} min`; }

async function pollScan() {
  if (S.me) {
    try {
      const prev = S.scan?.state;
      S.scan = await api('/api/v1/scan/status');
      renderScanMini();
      if (route().parts[0] === 'admin') renderScanCard();
      if (prev === 'scanning' && S.scan.state !== 'scanning') {
        await refreshSidebar();
        toast(t('Scan ' + S.scan.state) + ': ' + S.scan.library_name);
        const p0 = route().parts[0];
        if (!S.viewer && (!p0 || p0 === 'lib' || p0 === 'folder')) render();
      }
    } catch {}
  }
  const fast = S.scan?.state === 'scanning' || route().parts[0] === 'admin';
  setTimeout(pollScan, fast ? 2000 : 5000);
}

function setCrumbs(list) {
  const el = $('#crumbs'); if (!el) return;
  el.innerHTML = list.map((c, i) => i === list.length - 1
    ? `<span class="cur">${esc(c.name)}</span>`
    : `<a href="${c.href}">${esc(c.name)}</a><span aria-hidden="true">/</span>`).join('');
}

// The server says which web files it serves (S.me.rev). If this page runs older ones (a cached
// page, or a proxy caching it), load it again once from a new address so nothing in between
// can hand back the old copy.
const LOADED_REV = (() => { try { return new URL(document.querySelector('script[src*="/app.js"]').src).searchParams.get('v') || ''; } catch { return ''; } })();
function staleApp() {
  const want = S.me?.rev;
  if (!want || !LOADED_REV || want === LOADED_REV) return false;
  let tried = '';
  try { tried = sessionStorage.getItem('phos.reload') || ''; } catch {}
  if (tried === want) { setTimeout(() => toast(t('This page is older than the server ({rev}). If it keeps happening, a proxy may be caching Phos.', { rev: want })), 1500); return false; }
  try { sessionStorage.setItem('phos.reload', want); } catch {}
  location.replace('/?r=' + encodeURIComponent(want) + location.hash);
  return true;
}
function revLabel() { return (S.me?.version || '?') + (LOADED_REV.includes('-') ? ' · ' + LOADED_REV.split('-').pop() : ''); }

// ---------------------------------------------------------------- router
async function render() {
  const r = route();
  if (r.parts[0] === 'login') { S.me = null; return renderLogin(); }
  if (!S.me) {
    try { S.me = await api('/api/v1/me'); } catch { return renderLogin(); }
    if (staleApp()) return;
    setLang(S.me.lang || pref('lang', ''));
    if (S.me.locked) return showPinLock();
  }
  if (!S.shell) { renderShell(); await refreshSidebar(); }
  // Back/forward lands on a history entry that remembers its scroll position;
  // a fresh navigation (link click) has none and starts at the top.
  const saved = history.state && typeof history.state.scroll === 'number' ? history.state.scroll : null;
  const myRender = ++S.renderSeq;
  closeViewer(true);
  S.selecting = false; S.keepSelecting = false; S.sel.clear(); S.ctx = null; S.asel.clear();
  const content = $('#content');
  if (saved === null) {
    content.innerHTML = `<div class="skeleton" style="height:120px;border-radius:14px"></div>`;
    window.scrollTo(0, 0);
  }
  try {
    const [p0, p1] = r.parts;
    if (!p0) await viewHome();
    else if (p0 === 'lib') await viewLibrary(+p1);
    else if (p0 === 'folder') await viewFolder(+p1);
    else if (p0 === 'favorites') await viewBrowse({ scope: { favorites: 1 }, title: t('Favourites'), eyebrow: t('List'), crumbs: [{ name: t('Favourites') }], kind: 'mixed', fav: true });
    else if (p0 === 'playlists') await viewPlaylists();
    else if (p0 === 'playlist') await viewPlaylist(+p1);
    else if (p0 === 'collection') await viewCollection(+p1);
    else if (p0 === 'collections') await viewPlaylists();
    else if (p0 === 'admin' && S.me.admin) await viewAdmin();
    else if (p0 === 'trash' && S.me.admin) await viewTrash();
    else if (p0 === 'system' && S.me.admin) await viewSystem();
    else if (p0 === 'users' && S.me.admin) await viewUsers();
    else if (p0 === 'tools' && S.me.admin) await viewTools();
    else if (p0 === 'task' && S.me.admin) await viewTask(+p1);
    else if (p0 === 'settings') await viewSettings();
    else content.innerHTML = `<div class="empty-state">${t('Page not found.')} <a href="#/">${t('Go home')}</a></div>`;
  } catch (e) {
    if (e.message !== 'login required') content.innerHTML = `<div class="empty-state">${t('Something went wrong:')} ${esc(e.message)}</div>`;
  }
  renderSidebar();
  if (myRender === S.renderSeq) {
    if (saved !== null) {
      window.scrollTo(0, saved);
      // Late layout (fonts, images) can shift things: settle once more.
      requestAnimationFrame(() => { if (Math.abs(window.scrollY - saved) > 2) window.scrollTo(0, saved); });
    } else if (!r.q.has('at')) window.scrollTo(0, 0);
  }
}

// Remember the scroll position in the current history entry.
if ('scrollRestoration' in history) history.scrollRestoration = 'manual';
function saveScroll() {
  if (S.viewer || !S.shell) return;
  try { history.replaceState(Object.assign({}, history.state || {}, { scroll: Math.round(window.scrollY) }), ''); } catch {}
}
let scrollSaveT = null;
window.addEventListener('scroll', () => { clearTimeout(scrollSaveT); scrollSaveT = setTimeout(saveScroll, 120); }, { passive: true });
document.addEventListener('click', e => { if (e.target.closest('a[href^="#"]')) saveScroll(); }, true);
window.addEventListener('pagehide', saveScroll);

// ---------------------------------------------------------------- views
async function viewHome() {
  setTimeout(renderScanPill, 0);
  setCrumbs([{ name: t('Libraries') }]);
  S.libs = await api('/api/v1/libraries');
  const c = $('#content');
  if (!S.libs.length) { c.innerHTML = `<div class="empty-state">${t('No libraries yet.')} ${S.me.admin ? `<a href="#/admin">${t('Add one in Admin → Libraries &amp; scan')}</a>.` : t('Ask an admin to give you access.')}</div>`; return; }
  c.innerHTML = `
  <div class="page-head"><div class="info"><span class="eyebrow">${t('Welcome, {name}', { name: esc(S.me.name) })}</span><h1>${t('Libraries')}</h1></div></div>
  <div class="cards big">${S.libs.map(l => `
    <a class="card" href="#/lib/${l.id}" data-lib="${esc(l.slug)}">
      <div class="cover">${l.cover_id ? `<img loading="lazy" src="${thumbUrl(l.cover_id)}" alt="">` : `<span class="empty">${l.root_folder_id ? t('No preview yet') : t('Not scanned yet')}</span>`}${countBadge(l)}</div>
      <div class="t"><b>${esc(l.name)}</b><span>${esc(KIND(l.kind))}</span></div>
    </a>`).join('')}</div>`;
}

async function viewLibrary(id) {
  const lib = S.libs.find(l => l.id === id) || (await api('/api/v1/libraries')).find(l => l.id === id);
  if (!lib) throw new Error(t('library not found'));
  if (lib.kind === 'albums') {
    if (!lib.root_folder_id) return notScanned(lib);
    return viewFolder(lib.root_folder_id, true);
  }
  if (!lib.root_folder_id) return notScanned(lib);
  return viewBrowse({ scope: { library: id }, itemRail: true, title: lib.name, eyebrow: t('Library'),
    crumbs: [{ name: lib.name }], kind: lib.kind, libId: id, coverId: lib.cover_id, count: lib.count });
}

function notScanned(lib) {
  setCrumbs([{ name: lib.name }]);
  $('#content').innerHTML = `<div class="page-head"><div class="info"><span class="eyebrow">${esc(KIND(lib.kind))}</span><h1>${esc(lib.name)}</h1></div></div>
    <div class="empty-state">${t("This library hasn't been scanned yet.")}${S.me.admin ? `<div style="margin-top:14px"><button class="btn primary" data-act="scan" data-slug="${esc(lib.slug)}">${icon('scan')}${t('Scan now')}</button></div>` : ''}</div>`;
}

async function viewFolder(id, fromLib) {
  const f = await api('/api/v1/folders/' + id);
  if (f.is_root && !fromLib && f.library.kind !== 'albums') { location.replace('#/lib/' + f.library.id); return; }
  const crumbs = f.breadcrumbs.map((b, i) => ({ name: b.name, href: i === 0 ? `#/lib/${f.library.id}` : `#/folder/${b.id}` }));
  const sub = [f.year || '', f.location ? esc(f.location) : ''].filter(Boolean).join(' · ');
  const firstLetter = n => { const c = (n || '').trim().charAt(0).toUpperCase(); return c >= 'A' && c <= 'Z' ? c : '#'; };
  const have = new Set(f.children.map(ch => firstLetter(ch.name)));
  const showRail = f.children.length >= 6; // A–Z and filters for the albums: library top level and any album with 6+ sub-albums
  const children = f.children.length ? `
    <section style="display:flex;flex-direction:column;gap:12px" id="albums">
      <div class="albumhead"><h2 class="section">${f.is_root ? t('Albums') : t('Sub-albums')} <span id="albumcount">${nf(f.children.length)}</span>
        <button class="btn ghost small" data-act="aletter" data-v="" id="albumclear" hidden style="margin-left:8px;color:var(--accent)">${t('Show all')}</button></h2>
        ${showRail ? albumFilterMenus(f.children) : ''}</div>
      <div class="gridwrap">
        <div class="cards" id="albumcards" style="flex:1 1 auto;min-width:0">${f.children.map(ch => albumCardHTML(ch, firstLetter(ch.name))).join('')}</div>
        ${showRail ? `<nav class="rail" id="arail" aria-label="${t('Show albums starting with')}">${'#ABCDEFGHIJKLMNOPQRSTUVWXYZ'.split('').map(L =>
          `<button data-act="aletter" data-v="${L}" class="${have.has(L) ? '' : 'off'}" ${have.has(L) ? '' : 'disabled'} aria-label="${t('Albums starting with {l}', { l: L })}">${L}</button>`).join('')}</nav>` : ''}
      </div>
    </section>` : '';
  await viewBrowse({
    scope: { folder: id }, title: f.name, eyebrow: f.is_root ? t('Library') : t('Album'), count: f.count,
    crumbs, kind: 'mixed', libId: f.library.id, sub, tags: f.tags, desc: f.description,
    children, folderId: id, hideIfEmpty: f.children.length > 0,
    itemRail: f.is_root && !showRail
  });
  if (showRail) {
    // Remember the chosen letter per library top level and per album (also when coming back).
    const q = route().q;
    const key = f.is_root ? 'al.' + f.library.id : 'al.f' + id;
    const L = q.has('al') ? q.get('al') : pref(key, '');
    if (L && !q.has('al')) { try { history.replaceState(history.state, '', withQ({ al: L })); } catch {} }
    S.albumKey = key;
    // The content and size filters, also remembered (in the URL and per library / album).
    for (const [qk, pk] of [['ac', key + '.c'], ['as', key + '.s']]) {
      const v = q.has(qk) ? q.get(qk) : pref(pk, '');
      if (v && !q.has(qk)) { try { history.replaceState(history.state, '', withQ({ [qk]: v })); } catch {} }
    }
    redrawAlbumFilters();
    applyAlbumLetter(L);
  } else S.albumKey = null;
}

function redrawAlbumFilters() {
  const box = $('.albumfilters'); if (!box) return;
  const children = $$('#albumcards .card').map(c => c.dataset);
  box.outerHTML = albumFilterMenus(children);
}

// Album filters by what is inside: photos only, videos only, both; and more than N items.
const ALBUM_CONTENT = [['', 'All albums'], ['photos', 'Photos only'], ['videos', 'Videos only'], ['both', 'Photos and videos']];
const ALBUM_SIZE = [['', 'Any size'], ['50', 'More than 50'], ['100', 'More than 100'], ['200', 'More than 200']];
function albumMatches(c, content, min) {
  const p = +c.photos || 0, v = +c.videos || 0, n = +c.count || 0;
  if (content === 'photos' && !(p > 0 && v === 0)) return false;
  if (content === 'videos' && !(v > 0 && p === 0)) return false;
  if (content === 'both' && !(p > 0 && v > 0)) return false;
  return !min || n > +min;
}
function albumFilterMenus(children) {
  const q = route().q;
  const content = q.get('ac') || '', min = q.get('as') || '';
  const menu = (chg, list, cur, label, icn, count) => `<label class="chip chipsel${cur ? ' on' : ''}" title="${t(label)}">${icon(icn)}<span>${t(list.find(x => x[0] === cur)?.[1] || list[0][1])}</span>
    <select data-chg="${chg}" aria-label="${t(label)}">${list.map(([k, l]) => `<option value="${k}" ${k === cur ? 'selected' : ''}>${t(l)}${k ? ' · ' + nf(count(k)) : ''}</option>`).join('')}</select>${icon('down')}</label>`;
  return `<div class="albumfilters">
    ${menu('acontent', ALBUM_CONTENT, content, 'What the album holds', 'image', k => children.filter(c => albumMatches(c, k, min)).length)}
    ${menu('asize', ALBUM_SIZE, min, 'How many photos and videos', 'stack', k => children.filter(c => albumMatches(c, content, k)).length)}
  </div>`;
}

// Album A–Z and filters: show only albums whose name starts with the letter ('' = all) and
// that match the content and size menus.
function applyAlbumLetter(L) {
  const cards = $$('#albumcards .card'); if (!cards.length) return;
  const q = route().q, content = q.get('ac') || '', min = q.get('as') || '';
  let n = 0;
  cards.forEach(c => { const on = (!L || c.dataset.letter === L) && albumMatches(c.dataset, content, min); c.hidden = !on; if (on) n++; });
  $$('#arail button').forEach(b => { b.classList.toggle('cur', b.dataset.v === L); b.setAttribute('aria-pressed', b.dataset.v === L); });
  const filtered = L || content || min;
  const cnt = $('#albumcount'); if (cnt) cnt.textContent = filtered ? `${t('{n} of {total}', { n: nf(n), total: nf(cards.length) })}${L ? ' · ' + L : ''}` : nf(cards.length);
  const clr = $('#albumclear'); if (clr) clr.hidden = !filtered;
}

async function viewPlaylists() {
  setCrumbs([{ name: t('Lists') }]);
  [S.playlists, S.collections] = await Promise.all([api('/api/v1/playlists'), api('/api/v1/collections')]);
  $('#content').innerHTML = `
  <div class="page-head"><div class="info"><span class="eyebrow">${t('Shared with everyone')}</span><h1>${t('Lists')}</h1></div></div>
  <section style="display:flex;flex-direction:column;gap:12px" id="collections">
    <div style="display:flex;justify-content:space-between;align-items:center;gap:10px"><h2 class="section">${t('Collections')} <span>${S.collections.length} · ${t('lists of albums')}</span></h2>
      <button class="btn small" data-act="newcoll">${icon('plus')}${t('New collection')}</button></div>
    ${S.collections.length ? `<div class="cards">${S.collections.map(c => `
      <a class="card" href="#/collection/${c.id}"><div class="cover">${c.cover_id ? `<img loading="lazy" src="${thumbUrl(c.cover_id)}" alt="">` : `<span class="empty">${t('Empty')}</span>`}<span class="n">${icon('stack', 'style="width:12px;height:12px"')} ${nf(c.count)}</span></div>
      <div class="t"><b>${esc(c.name)}</b><span>${t('by {name}', { name: esc(c.created_by) })}</span></div></a>`).join('')}</div>`
      : `<div class="empty-state" style="padding:28px">${t('No collections yet. Long-press an album (or right-click on a computer) and choose “Add to collection”.')}</div>`}
  </section>
  <div style="display:flex;justify-content:space-between;align-items:center;gap:10px"><h2 class="section">${t('Playlists')} <span>${S.playlists.length} · ${t('lists of photos and videos')}</span></h2>
    <button class="btn small" data-act="newpl">${icon('plus')}${t('New playlist')}</button></div>
  ${S.playlists.length ? `<div class="cards">${S.playlists.map(p => `
    <a class="card" href="#/playlist/${p.id}"><div class="cover">${p.cover_id ? `<img loading="lazy" src="${thumbUrl(p.cover_id)}" alt="">` : `<span class="empty">${t('Empty')}</span>`}<span class="n">${nf(p.count)}</span></div>
    <div class="t"><b>${esc(p.name)}</b><span>${t('by {name}', { name: esc(p.created_by) })}</span></div></a>`).join('')}</div>`
    : `<div class="empty-state" style="padding:28px">${t('No playlists yet. Long-press a photo or video and choose “Add to playlist”.')}</div>`}`;
}

async function viewCollection(id) {
  const c = await api('/api/v1/collections/' + id);
  setCrumbs([{ name: t('Lists'), href: '#/playlists' }, { name: c.name }]);
  S.ctx = { collectionId: id, title: c.name, opt: {} };
  $('#content').innerHTML = `
  ${pageHead(t('Collection'), c.name, tn(c.albums.length, '1 album', '{n} albums'))}
  <div id="selhost"></div>
  <section style="display:flex;flex-direction:column;gap:12px" id="albums">
    ${c.albums.length ? `<div class="cards" id="albumcards">${c.albums.map(a => albumCardHTML(a, '', a.year ? `${a.year} · ${a.library}` : a.library)).join('')}</div>`
      : `<div class="empty-state">${t('This collection is empty. Long-press albums anywhere and choose “Add to collection”.')}</div>`}
  </section>`;
}

async function viewPlaylist(id) {
  const p = await api('/api/v1/playlists/' + id);
  await viewBrowse({ scope: { playlist: id }, title: p.name, eyebrow: t('Playlist'), by: p.created_by,
    crumbs: [{ name: t('Playlists'), href: '#/playlists' }, { name: p.name }], kind: 'mixed', playlistId: id, noSort: true });
}

async function viewSettings() {
  setCrumbs([{ name: t('More') }]);
  $('#content').innerHTML = `<div class="page-head"><div class="info"><span class="eyebrow">${t('Signed in as {name}', { name: esc(S.me.name) })}</span><h1>${t('Settings')}</h1></div></div>
  <div class="panel"><h2>${t('Streaming quality on this device')}</h2>
    <select id="qsel2" aria-label="${t('Streaming quality')}">${Object.keys(QUALITY).map(k => `<option value="${k}" ${k === pref('quality', 'orig') ? 'selected' : ''}>${qName(k)}</option>`).join('')}</select>
    <h2>${t('Language')}</h2>
    <select id="langsel" aria-label="${t('Language')}">${langOptions(S.me.lang || '')}</select>
    <div class="row" style="gap:10px;flex-wrap:wrap"><button class="btn" data-act="display">${t('Display')}</button><button class="btn" data-act="changepw">${t('Change password')}</button><button class="btn" data-act="pinsettings">${icon('lock')}${t('Privacy PIN')}</button>
    <button class="btn" data-act="logout">${icon('logout')}${t('Sign out')}</button></div></div>`;
  $('#qsel2').addEventListener('change', e => { setPref('quality', e.target.value); toast(t('Saved')); });
  $('#langsel').addEventListener('change', e => saveLanguage(e.target.value));
}

// ---------------------------------------------------------------- browse (grid)
const VIDEO_FILTERS = ['video', '4K', 'FHD', 'HD', 'SD'];
// Video length buttons: key (the "len" parameter), label, tooltip.
const DUR_BANDS = [
  ['lt1', '< 1 min', 'Videos under 1 minute'],
  ['1-3', '1–3 min', 'Videos of 1 to 3 minutes'],
  ['3-5', '3–5 min', 'Videos of 3 to 5 minutes'],
  ['gt5', '> 5 min', 'Videos over 5 minutes'],
];
const SORT_LABEL = { asc: 'Name A–Z', desc: 'Name Z–A', dur: 'Longest first', dur_asc: 'Shortest first' };
async function viewBrowse(opt) {
  const r = route();
  const page = Math.max(1, +r.q.get('page') || 1);
  const filter = r.q.get('filter') || 'all';
  const lenBand = DUR_BANDS.some(([k]) => k === r.q.get('len')) ? r.q.get('len') : '';
  // Only videos on screen (video or quality filter, a length button, a Videos library):
  // sorted by length, longest first, unless chosen otherwise (remembered per device).
  const videoMode = !opt.noSort && (VIDEO_FILTERS.includes(filter) || !!lenBand || opt.kind === 'videos');
  const sort = opt.noSort ? 'asc' : (r.q.get('sort') || (videoMode ? pref('vsort', 'dur') : pref('sort', 'asc')));
  const size = pref('size', 100);
  const params = new URLSearchParams({ ...opt.scope, page, size, filter, sort });
  if (lenBand) params.set('len', lenBand);
  const nameSort = sort === 'asc' || sort === 'desc';
  const data = await api('/api/v1/items?' + params);
  S.items = data.items;
  S.ctx = { opt, data, page, filter, sort, size, libId: opt.libId, videoMode };
  setCrumbs(opt.crumbs);

  const chipDefs = opt.kind === 'photos' ? [] :
    opt.kind === 'videos' ? [['all', t('All')], ['4K', t('Video 4K')], ['FHD', t('Video Full HD')], ['HD', t('Video HD')], ['SD', t('Video SD')]] :
    [['all', t('All')], ['photo', t('Photos')], ['video', t('Videos')], ['4K', '4K'], ['FHD', 'Full HD'], ['HD', 'HD'], ['SD', 'SD']];
  const chips = chipDefs.filter(([k]) => k === 'all' || k === filter || data.counts[k] > 0)
    .map(([k, l]) => `<button class="chip" data-act="filter" data-v="${k}" aria-pressed="${k === filter}">${l}<span class="c">${nf(data.counts[k])}</span></button>`).join('');
  // Video length bands (under 1 min, 1–3, 3–5, over 5), and the sort order while only videos show.
  const dc = data.dur_counts || {};
  const durChips = opt.kind === 'photos' || filter === 'photo' || !(data.counts.video > 0) ? '' :
    `<span class="chipsep" aria-hidden="true"></span>` +
    // One menu for the length (a native select: the phone's own picker), after the type filters.
    `<label class="chip chipsel${lenBand ? ' on' : ''}" title="${t('Video length')}">${icon('video')}<span>${lenBand ? `${t(DUR_BANDS.find(b => b[0] === lenBand)[1])}<span class="c">${nf(dc[lenBand] || 0)}</span>` : t('Any length')}</span><select data-chg="len" aria-label="${t('Video length')}">
      <option value="">${t('Any length')}</option>
      ${DUR_BANDS.map(([k, label, title]) => `<option value="${k}" ${k === lenBand ? 'selected' : ''}>${t(label)} · ${nf(dc[k] || 0)}</option>`).join('')}
    </select>${icon('down')}</label>` +
    (videoMode ? `<button class="chip sortchip" data-act="vsort" data-v="${sort}" title="${t('Sort')}">${icon('sort')}${SORT_LABEL[sort] ? t(SORT_LABEL[sort]) : t('Name A–Z')}</button>` : '');

  const pages = Math.max(1, Math.ceil(data.total / size));
  const head = pageHead(opt.eyebrow, opt.title, tn(opt.count ?? data.counts.all, '1 item', '{n} items'), opt.sub);

  const showGrid = data.counts.all > 0 || !opt.hideIfEmpty;
  const grid = !showGrid ? '' : `
  <section style="display:flex;flex-direction:column;gap:16px" id="browse">
    ${data.items.length ? `<div class="gridwrap">
      <div class="grid" id="grid">${data.items.map(tileHTML).join('')}</div>
      ${opt.itemRail && nameSort ? `<nav class="rail" id="rail" aria-label="${t('Jump to letter')}"></nav>` : ''}
    </div>` : `<div class="empty-state">${opt.fav ? t('No favourites yet. Tap the heart on any photo or video.') : t('Nothing here with this filter.')}</div>`}
    ${data.total > size ? pagerHTML(page, pages, size, data.total) : (data.total ? `<div class="pager"><span class="muted" style="font-size:13px">${tn(data.total, '1 item', '{n} items')}</span></div>` : '')}
  </section>`;

  const topPager = showGrid && pages > 1 ? `<nav class="toppager" aria-label="${t('Pagination')}">
      <button class="pg" data-act="page" data-v="${page - 1}" ${page <= 1 ? 'disabled' : ''} aria-label="${t('Previous page')}">‹</button>
      <span class="mono">${page}/${pages}</span>
      <button class="pg" data-act="page" data-v="${page + 1}" ${page >= pages ? 'disabled' : ''} aria-label="${t('Next page')}">›</button></nav>` : '';
  const filters = (chips && showGrid) || topPager ? `<div class="filterline">${chips && showGrid ? `<div class="chips" role="group" aria-label="${t('Filter by type')}">${chips}${durChips}</div>` : '<span></span>'}${topPager}</div>` : '';
  $('#content').innerHTML = head + filters + '<div id="selhost"></div>' + (opt.children || '') + grid;
  if (data.items.length && opt.itemRail && nameSort) loadRail(params);
  // On phones the filter chips scroll sideways: keep the chosen length button in view.
  const chipRow = $('.filterline .chips'), onChip = chipRow && [...chipRow.querySelectorAll('.chip[aria-pressed="true"]')].pop();
  if (onChip && chipRow.scrollWidth > chipRow.clientWidth) {
    const over = onChip.offsetLeft + onChip.offsetWidth - (chipRow.scrollLeft + chipRow.clientWidth);
    if (over > 0) chipRow.scrollLeft += over + 16;
  }
  const at = r.q.get('at');
  if (at !== null) {
    const t = $(`#grid .tile[data-idx="${at}"]`);
    if (t) { t.scrollIntoView({ block: 'center' }); t.classList.add('flash'); setTimeout(() => t.classList.remove('flash'), 1600); }
  }
}

// Page header on one line: what it is · its name (opens the page menu) · how many items.
function pageHead(kind, title, count, sub) {
  return `<div class="page-head ph-line">
    <span class="eyebrow ph-kind">${esc(kind || '')}</span>
    <h1 class="ph-title"><button type="button" data-act="pagemenu" aria-haspopup="dialog" title="${t('Options')}"><span class="ph-name">${esc(title)}</span>${icon('down')}</button>
      ${sub ? `<span class="ph-sub">${sub}</span>` : ''}</h1>
    <span class="ph-count">${count}</span>
  </div>`;
}

// The menu behind the page title: slideshow, select, and what the page itself allows.
async function pageMenu() {
  const ctx = S.ctx || {}, o = ctx.opt || {};
  if (ctx.collectionId) {
    const v = await modal(`<h2>${esc(ctx.title)}</h2><div class="list">
      <button data-v="rename"><span>${icon('edit')} ${t('Rename')}</span></button>
      <button data-v="delete"><span>${icon('trash')} ${t('Delete collection')}</span></button></div>
      <div class="acts"><button class="btn" data-v="">${t('Close')}</button></div>`);
    if (v === 'rename') return runAct('renamecoll');
    if (v === 'delete') return runAct('deletecoll');
    return;
  }
  const items = ctx.data?.total || 0;
  const tags = o.tags?.length ? `<div class="tags">${o.tags.map(x => `<span class="tag">#${esc(x)}</span>`).join('')}</div>` : '';
  const desc = o.desc ? `<p class="muted" style="margin:0;font-size:14px">${esc(o.desc)}</p>` : '';
  const by = o.by ? `<p class="muted" style="margin:0;font-size:13px">${t('by {name}', { name: esc(o.by) })}</p>` : '';
  const v = await modal(`<h2>${esc(o.title || '')}</h2>${by}${o.sub ? `<p class="muted" style="margin:0">${o.sub}</p>` : ''}${tags}${desc}<div class="list">
    ${items ? `<button data-v="slideshow"><span>${icon('play')} ${t('Slideshow')}</span></button>` : ''}
    ${items ? `<button data-v="select"><span>${icon('checkbox')} ${t('Select items')}</span><span class="muted" style="font-size:12px">${t('or long-press')}</span></button>` : ''}
    ${o.folderId && S.me.admin ? `<button data-v="editinfo"><span>${icon('edit')} ${t('Rename / edit info')}</span></button>` : ''}
    ${o.folderId ? `<button data-v="shuffle"><span>${icon('shuffle')} ${t('New random cover')}</span></button>` : ''}
    ${o.folderId && S.me.admin ? `<button data-v="tools"><span>${icon('tools')} ${t('Tools')}</span></button>` : ''}
    ${o.playlistId ? `<button data-v="renamepl"><span>${icon('edit')} ${t('Rename')}</span></button><button data-v="deletepl"><span>${icon('trash')} ${t('Delete playlist')}</span></button>` : ''}
    </div><div class="acts"><button class="btn" data-v="">${t('Close')}</button></div>`);
  if (!v) return;
  if (v === 'tools') return chooseTool(o.folderId, o.title);
  if (v === 'editinfo') { if (await editAlbumInfo(o.folderId)) render(); return; }
  return runAct(v);
}

// Run a content action by name (shared by buttons and menus).
function runAct(act) {
  const b = document.createElement('button');
  b.dataset.act = act; b.hidden = true;
  $('#content').appendChild(b); b.click(); b.remove();
}

// Display settings that apply to every grid on this device.
async function displaySettings() {
  const sort = pref('sort', 'asc'), size = pref('size', 100), vsort = pref('vsort', 'dur'), quality = pref('quality', 'orig');
  let picked = null;
  const grab = e => { if (e.target.closest?.('[data-v="save"]')) picked = { sort: $('#ds_sort')?.value, vsort: $('#ds_vsort')?.value, size: +$('#ds_size')?.value, quality: $('#ds_quality')?.value }; };
  document.addEventListener('click', grab, true);
  const v = await modal(`<h2>${t('Display')}</h2>
    <form style="display:flex;flex-direction:column;gap:14px">
      <label class="field" style="display:flex;flex-direction:column;gap:6px;font-size:13px;color:var(--muted)">${t('Sort')}
        <select id="ds_sort"><option value="asc" ${sort === 'asc' ? 'selected' : ''}>${t('Name A–Z')}</option><option value="desc" ${sort === 'desc' ? 'selected' : ''}>${t('Name Z–A')}</option><option value="dur" ${sort === 'dur' ? 'selected' : ''}>${t('Longest first')}</option><option value="dur_asc" ${sort === 'dur_asc' ? 'selected' : ''}>${t('Shortest first')}</option></select></label>
      <label class="field" style="display:flex;flex-direction:column;gap:6px;font-size:13px;color:var(--muted)">${t('Sort when only videos show')}
        <select id="ds_vsort">${['dur', 'dur_asc', 'asc', 'desc'].map(k => `<option value="${k}" ${k === vsort ? 'selected' : ''}>${t(SORT_LABEL[k])}</option>`).join('')}</select></label>
      <label class="field" style="display:flex;flex-direction:column;gap:6px;font-size:13px;color:var(--muted)">${t('Items per page')}
        <select id="ds_size">${[50, 100, 150, 200, 250, 500].map(n => `<option ${n === size ? 'selected' : ''}>${n}</option>`).join('')}</select></label>
      <label class="field" style="display:flex;flex-direction:column;gap:6px;font-size:13px;color:var(--muted)">${t('Streaming quality')}
        <select id="ds_quality">${Object.keys(QUALITY).map(k => `<option value="${k}" ${k === quality ? 'selected' : ''}>${qName(k)}</option>`).join('')}</select></label>
      <p class="muted" style="margin:0;font-size:12px">${t('Saved on this device.')}</p>
    </form>
    <div class="acts"><button class="btn" data-v="">${t('Cancel')}</button><button class="btn primary" data-v="save">${t('Save')}</button></div>`);
  document.removeEventListener('click', grab, true);
  if (v !== 'save' || !picked) return;
  setPref('sort', SORT_LABEL[picked.sort] ? picked.sort : 'asc');
  setPref('vsort', SORT_LABEL[picked.vsort] ? picked.vsort : 'dur');
  setPref('size', [50, 100, 150, 200, 250, 500].includes(picked.size) ? picked.size : 100);
  if (QUALITY[picked.quality]) setPref('quality', picked.quality);
  toast(t('Saved'));
  if (S.ctx?.data) nav(withQ({ sort: null, page: null, at: null }));
}

function tileHTML(it, idx) {
  const q = qLabel(it.quality);
  return `<button class="tile${S.sel.has(it.id) ? ' sel' : ''}" data-idx="${idx}" data-id="${it.id}" aria-label="${esc(it.name)}">
    <div class="th">${it.thumb ? `<img loading="lazy" decoding="async" src="${thumbUrl(it.id, it.v)}" alt="">` : `<span class="nothumb">${it.kind === 'video' ? t('Video') : t('No preview')}</span>`}
      ${it.kind === 'video' ? `${q ? `<span class="q">${q}</span>` : ''}<span class="dur">${icon('play', 'style="width:9px;height:9px"')}${fmtDur(it.duration)}</span>` : ''}
      ${it.fav ? `<span class="fav">${icon('heart')}</span>` : ''}
      <span class="box">${icon('check')}</span>
    </div>
    <span class="nm">${esc(it.name)}</span>
  </button>`;
}

function pagerHTML(page, pages, size, total) {
  const set = new Set([1, pages, page - 1, page, page + 1].filter(p => p >= 1 && p <= pages));
  const list = [...set].sort((a, b) => a - b);
  let html = '', prev = 0;
  for (const p of list) {
    if (p - prev > 1) html += `<span class="muted" style="padding:0 4px">…</span>`;
    html += `<button class="pg" data-act="page" data-v="${p}" ${p === page ? 'aria-current="page"' : ''}>${p}</button>`;
    prev = p;
  }
  const from = (page - 1) * size + 1, to = Math.min(total, page * size);
  return `<nav class="pager" aria-label="${t('Pagination')}"><span class="muted" style="font-size:13px">${t('{n} of {total}', { n: `${nf(from)}–${nf(to)}`, total: nf(total) })}</span>
    <div class="pages"><button class="pg" data-act="page" data-v="${page - 1}" ${page <= 1 ? 'disabled' : ''} aria-label="${t('Previous page')}">‹</button>${html}
    <button class="pg" data-act="page" data-v="${page + 1}" ${page >= pages ? 'disabled' : ''} aria-label="${t('Next page')}">›</button></div></nav>`;
}

async function loadRail(params) {
  try {
    const p = new URLSearchParams(params); p.delete('page'); p.delete('size');
    const letters = await api('/api/v1/letters?' + p);
    const el = $('#rail'); if (!el) return;
    const { page, size } = S.ctx;
    const curOffset = (page - 1) * size;
    let cur = null;
    for (const l of letters) if (l.count > 0 && l.offset <= curOffset) cur = l.letter;
    if (S.ctx.sort === 'desc') { cur = null; for (const l of [...letters].sort((a, b) => a.offset - b.offset)) if (l.count > 0 && l.offset <= curOffset) cur = l.letter; }
    el.innerHTML = letters.map(l => `<button data-act="letter" data-off="${l.offset}" class="${l.count ? '' : 'off'} ${l.letter === cur ? 'cur' : ''}" ${l.count ? '' : 'disabled'} aria-label="${t('Jump to {l}', { l: l.letter })}">${l.letter}</button>`).join('');
  } catch {}
}

// ---------------------------------------------------------------- selection
function renderSelBar() {
  const btn = $('[data-act="select"]');
  if (btn) btn.setAttribute('aria-pressed', S.selecting);
  $('#browse')?.classList.toggle('selecting', S.selecting);
  $('#albums')?.classList.toggle('aselecting', S.selecting);
  const el = $('#selhost'); if (!el) return;
  if (!S.selecting) { el.innerHTML = ''; S.barAt = 0; return; }
  if (!el.firstChild) S.barAt = Date.now(); // just appeared: ignore taps for a moment (see onContentClick)
  const n = S.sel.size, a = S.asel.size, o = S.ctx?.opt || {};
  const admin = S.me.admin, inLib = !!S.ctx?.libId, inColl = S.ctx?.collectionId;
  const label = a && n ? `${tn(a, '1 album', '{n} albums')} · ${tn(n, '1 item', '{n} items')}` : a ? tn(a, '1 album', '{n} albums') : tn(n, '1 selected', '{n} selected');
  // Each action: icon + full label (computer) + short label (phone, under the icon).
  const B = (act, ic, text, short, extra = '') => `<button class="btn small act${extra}" data-act="${act}" aria-label="${t(text)}" title="${t(text)}">${icon(ic)}<span class="lbl">${t(text)}</span><span class="sl">${t(short)}</span></button>`;
  el.innerHTML = `<div class="selbar" role="toolbar" aria-label="${t('Selection actions')}"><div class="selhead">
    <button class="btn ghost icon" data-act="sel-exit" aria-label="${t('Exit selection')}">${icon('x')}</button>
    <span class="n">${label}</span>
    ${S.items?.length ? `<button class="btn ghost small" data-act="selall" style="color:var(--accent)" aria-label="${t('All on page')}">${icon('checkbox')}<span class="lbl">${t('All on page')}</span></button>` : ''}
    ${n || a ? `<button class="btn ghost small" data-act="selclear">${t('Clear')}</button>` : ''}
    </div><div class="selacts">
    ${n ? B('sel-playlist', 'listadd', 'Add to playlist', 'To playlist') : ''}
    ${n ? (o.fav ? B('sel-unfav', 'heart', 'Remove favourite', 'Unfavourite') : B('sel-fav', 'heart', 'Favourite', 'Favourite')) : ''}
    ${n && o.playlistId ? B('sel-plremove', 'x', 'Remove', 'Remove') : ''}
    ${a ? B('asel-coll', 'stack', 'Add to collection', 'Collection') : ''}
    ${a && inColl ? B('asel-collremove', 'x', 'Remove from collection', 'Remove') : ''}
    ${admin && inLib && (n || a) ? B('sel-move', 'move', 'Move', 'Move') : ''}
    ${admin && inLib && n >= 2 && !a && [...S.sel].every(id => S.items.find(x => x.id === id)?.kind === 'video') ? B('sel-join', 'join', 'Join videos', 'Join') : ''}
    ${admin && inLib && a >= 2 && !n ? B('asel-merge', 'merge', 'Merge', 'Merge') : ''}
    ${admin && a === 1 && !n ? B('asel-edit', 'edit', 'Rename', 'Edit') : ''}
    ${admin && inLib && (a || n) ? B('asel-tools', 'tools', 'Tools', 'Run tool') : ''}
    ${a === 1 && !n ? B('asel-cover', 'shuffle', 'Cover', 'Cover') : ''}
    ${admin && (n || a) ? B('sel-delete', 'trash', 'Delete', 'Delete', ' danger') : ''}
  </div></div>`;
}
function toggleSel(tile) {
  const id = +tile.dataset.id;
  if (S.sel.has(id)) S.sel.delete(id); else S.sel.add(id);
  tile.classList.toggle('sel', S.sel.has(id));
  if (!S.sel.size && !S.asel.size && !S.keepSelecting) return exitSelect();
  renderSelBar();
}
function setupLongPress(root) {
  let timer = null, startX = 0, startY = 0, target = null, fired = false;
  const begin = (x, y, el) => {
    clearTimeout(timer);
    startX = x; startY = y; target = el; fired = false;
    timer = setTimeout(() => {
      timer = null; fired = true; S.lpAt = Date.now();
      target._suppress = true;
      if (navigator.vibrate) navigator.vibrate(15);
      if (target.classList.contains('tile')) startSelecting(target);
      else if (target.dataset.folder) startAlbumSelect(target);
    }, 450);
  };
  const cancel = () => { clearTimeout(timer); timer = null; };
  const moved = (x, y) => { if (timer && Math.hypot(x - startX, y - startY) > 10) cancel(); };
  // Touch events: the most reliable way on iPhone/iPad Safari.
  root.addEventListener('touchstart', e => {
    const el = e.target.closest('.tile, .card[data-folder]');
    if (!el || e.touches.length !== 1) return cancel();
    begin(e.touches[0].clientX, e.touches[0].clientY, el);
  }, { passive: true });
  root.addEventListener('touchmove', e => moved(e.touches[0].clientX, e.touches[0].clientY), { passive: true });
  // Lifting the finger after a long press must not also "tap": the selection bar has just
  // pushed the grid down, so that tap would land on a different item.
  root.addEventListener('touchend', e => { cancel(); if (fired) { fired = false; S.lpAt = Date.now(); if (e.cancelable) e.preventDefault(); const el = target; if (el) setTimeout(() => { el._suppress = false; }, 350); } });
  root.addEventListener('touchcancel', cancel);
  // Pens and other pointers without touch events.
  root.addEventListener('pointerdown', e => {
    if (e.pointerType !== 'pen') return;
    const el = e.target.closest('.tile, .card[data-folder]'); if (el) begin(e.clientX, e.clientY, el);
  });
  root.addEventListener('pointerup', e => { if (e.pointerType === 'pen') cancel(); });
  // Right click on desktop does the same as a long press.
  root.addEventListener('contextmenu', e => {
    const el = e.target.closest('.tile, .card[data-folder]'); if (!el) return;
    e.preventDefault();
    if (e.pointerType === 'touch' || el._suppress) return;
    if (el.classList.contains('tile')) startSelecting(el); else startAlbumSelect(el);
  });
}

// ---------------------------------------------------------------- content events
async function onContentClick(e) {
  if (S.lpAt && Date.now() - S.lpAt < 300 && e.target.closest('.tile, .card[data-folder]')) { e.preventDefault(); return; }
  const card = e.target.closest('.card[data-folder]');
  if (card && card._suppress) { e.preventDefault(); card._suppress = false; return; }
  if (card && S.selecting) { e.preventDefault(); toggleAlbum(card); return; }
  const tile = e.target.closest('.tile');
  if (tile) {
    if (tile._suppress) { tile._suppress = false; return; }
    if (S.selecting) toggleSel(tile); else openViewer(S.items, +tile.dataset.idx);
    return;
  }
  const row = e.target.closest('tr.rowlink');
  if (row && !e.target.closest('a,button,input')) { go(row.dataset.href); return; }
  const b = e.target.closest('[data-act]'); if (!b) return;
  // A tap that lands on the selection bar right as it appears was meant for what was there before.
  if (b.closest('.selbar') && S.barAt && Date.now() - S.barAt < 450) return;
  const act = b.dataset.act; const ctx = S.ctx;
  try {
    switch (act) {
      case 'filter': nav(withQ({ filter: b.dataset.v === 'all' ? null : b.dataset.v, page: null, at: null })); break;
      case 'page': nav(withQ({ page: b.dataset.v, at: null })); break;
      case 'vsort': { // longest first → shortest first → name A–Z
        const order = ['dur', 'dur_asc', 'asc'];
        const next = order[(order.indexOf(b.dataset.v) + 1) % order.length];
        setPref('vsort', next);
        nav(withQ({ sort: null, page: null, at: null }));
        break;
      }
      case 'aletter': {
        const cur = route().q.get('al') || '';
        const L = b.dataset.v === cur ? '' : b.dataset.v;
        if (b.id === 'albumclear') { // Show all: also clear the content and size menus
          try { history.replaceState(history.state, '', withQ({ al: null, ac: null, as: null })); } catch {}
          if (S.albumKey) { setPref(S.albumKey, ''); setPref(S.albumKey + '.c', ''); setPref(S.albumKey + '.s', ''); }
          redrawAlbumFilters(); applyAlbumLetter(''); break;
        }
        try { history.replaceState(history.state, '', withQ({ al: L || null })); } catch {}
        if (S.albumKey) setPref(S.albumKey, L);
        applyAlbumLetter(L);
        $('#albums')?.scrollIntoView({ block: 'start', behavior: 'smooth' });
        break;
      }
      case 'letter': {
        const off = +b.dataset.off; const p = Math.floor(off / ctx.size) + 1;
        const idx = off % ctx.size;
        if (p === ctx.page) {
          const t = $(`#grid .tile[data-idx="${idx}"]`);
          if (t) { t.scrollIntoView({ block: 'center', behavior: 'smooth' }); t.classList.add('flash'); setTimeout(() => t.classList.remove('flash'), 1600); }
          $$('#rail button').forEach(x => x.classList.toggle('cur', x === b));
        } else nav(withQ({ page: p, at: idx }));
        break;
      }
      case 'select': if (S.selecting) exitSelect(); else { S.selecting = true; S.keepSelecting = true; S.sel.clear(); S.asel.clear(); renderSelBar(); } break;
      case 'sel-exit': exitSelect(); break;
      case 'selall': S.items.forEach(it => S.sel.add(it.id)); $$('#grid .tile').forEach(t => t.classList.add('sel')); renderSelBar(); break;
      case 'selclear': S.sel.clear(); S.asel.clear(); S.keepSelecting = true; $$('#grid .tile.sel, .card.sel[data-folder]').forEach(x => x.classList.remove('sel')); renderSelBar(); break;
      case 'sel-playlist': await addToPlaylist([...S.sel]); break;
      case 'sel-fav': await api('/api/v1/favorites', { method: 'POST', body: { ids: [...S.sel], on: true } }); toast(t('{n} added to favourites', { n: nf(S.sel.size) })); render(); break;
      case 'sel-unfav': await api('/api/v1/favorites', { method: 'POST', body: { ids: [...S.sel], on: false } }); toast(t('Removed from favourites')); render(); break;
      case 'sel-plremove': await api(`/api/v1/playlists/${ctx.opt.playlistId}/items`, { method: 'POST', body: { ids: [...S.sel], remove: true } }); toast(t('Removed from playlist')); refreshSidebar(); render(); break;
      case 'sel-delete': if (await deleteSelection([...S.sel], [...S.asel])) { exitSelect(); render(); } break;
      case 'asel-exit': exitAlbumSelect(); break;
      case 'asel-coll': await addToCollection([...S.asel]); exitAlbumSelect(); break;
      case 'asel-collremove': await api(`/api/v1/collections/${ctx.collectionId}/folders`, { method: 'POST', body: { ids: [...S.asel], remove: true } }); toast(t('Removed from collection')); exitSelect(); refreshSidebar(); render(); break;
      case 'asel-edit': { const id = [...S.asel][0]; if (await editAlbumInfo(id)) { exitSelect(); render(); } break; }
      case 'asel-cover': { const id = [...S.asel][0]; await api(`/api/v1/folders/${id}/shuffle-cover`, { method: 'POST' }); toast(t('New cover picked')); exitSelect(); render(); break; }
      case 'newcoll': { const name = await promptBox(t('New collection'), t('Name')); if (name) { await api('/api/v1/collections', { method: 'POST', body: { name } }); await refreshSidebar(); render(); } break; }
      case 'renamecoll': { const name = await promptBox(t('Rename collection'), t('Name'), ctx.title); if (name) { await api('/api/v1/collections/' + ctx.collectionId, { method: 'PATCH', body: { name } }); await refreshSidebar(); render(); } break; }
      case 'deletecoll': if (await confirmBox(t('Delete collection?'), t('The collection is removed. The albums stay where they are.'), t('Delete'), true)) { await api('/api/v1/collections/' + ctx.collectionId, { method: 'DELETE' }); await refreshSidebar(); go('#/playlists'); } break;
      case 'user-add': if (await userEditor(null)) { toast(t('User added')); render(); } break;
      case 'user-edit': { const u = S.userMeta.users.find(x => x.name === b.dataset.name); const r = await userEditor(u); if (r) { toast(r === 'deleted' ? t('User deleted') : t('User saved')); render(); } break; }
      case 'sel-join': {
        const r = await api('/api/v1/admin/tasks', { method: 'POST', body: { plugin: 'video-join', library_id: ctx.libId, folder_id: 0, params: { videos: [...S.sel] } } });
        exitSelect(); go('#/task/' + r.id); break;
      }
      case 'sel-move': if (await moveSelection([...S.sel], [...S.asel])) { exitSelect(); render(); } break;
      case 'editinfo': if (await editAlbumInfo(+b.dataset.id)) render(); break;
      case 'slideshow': openViewer(S.items, 0, true); break;
      case 'shuffle': { const r = await api(`/api/v1/folders/${ctx.opt.folderId}/shuffle-cover`, { method: 'POST' }); toast(r.cover_id ? t('New cover picked') : t('No images to pick from')); break; }
      case 'newpl': { const name = await promptBox(t('New playlist'), t('Name')); if (name) { await api('/api/v1/playlists', { method: 'POST', body: { name } }); await refreshSidebar(); render(); } break; }
      case 'renamepl': { const name = await promptBox(t('Rename playlist'), t('Name'), ctx.opt.title); if (name) { await api('/api/v1/playlists/' + ctx.opt.playlistId, { method: 'PATCH', body: { name } }); await refreshSidebar(); render(); } break; }
      case 'deletepl': if (await confirmBox(t('Delete playlist?'), t('The playlist is removed. The photos and videos stay where they are.'), t('Delete'), true)) { await api('/api/v1/playlists/' + ctx.opt.playlistId, { method: 'DELETE' }); await refreshSidebar(); go('#/playlists'); } break;
      case 'scan': await api('/api/v1/scan/' + b.dataset.slug, { method: 'POST' }); toast(t('Scan started')); S.scan = await api('/api/v1/scan/status'); renderScanMini(); renderScanCard(); break;
      case 'scancancel': await api('/api/v1/scan/cancel', { method: 'POST' }); toast(t('Cancelling scan')); break;
      case 'changepw': changePassword(); break;
      case 'pinsettings': pinSettings(); break;
      case 'pagemenu': await pageMenu(); break;
      case 'display': await displaySettings(); break;
      case 'asel-merge': { const ids = [...S.asel], lib = S.ctx?.libId; exitAlbumSelect(); await taskEditor('album-merge', { libId: lib, albums: ids }); break; }
      case 'asel-tools': {
        const albums = [...S.asel], items = [...S.sel], lib = S.ctx?.libId;
        if (albums.length === 1 && !items.length) { // one album: every tool, on that album
          const card = $(`.card[data-folder="${albums[0]}"] .t b`); const nm = card ? card.textContent : '';
          exitAlbumSelect(); await chooseTool(albums[0], nm); break;
        }
        // Several albums and/or photos and videos: the tools run on just these.
        if (!S.plugins) S.plugins = (await api('/api/v1/admin/plugins')).plugins;
        const onlyVideos = items.length >= 2 && !albums.length && items.every(id => S.items.find(x => x.id === id)?.kind === 'video');
        const ok = S.plugins.filter(x => !x.error && (x.scope === 'albums' ? albums.length >= 2 && !items.length : x.id !== 'video-join' || onlyVideos));
        const what = selLabel(albums.length, items.length);
        const v = await modal(`<h2>${t('Tools for {what}', { what })}</h2><div class="list">
          ${ok.map(x => `<button data-v="${esc(x.id)}"><span>${icon('tools')} ${esc(t(x.name))}</span></button>`).join('')}</div>
          <p class="muted" style="margin:0;font-size:13px">${t('They work on the selection only (albums with their sub-albums).')}</p>
          <div class="acts"><button class="btn" data-v="">${t('Cancel')}</button></div>`);
        if (!v) break;
        exitSelect();
        if (v === 'video-join') { // the joiner has its own way of taking chosen videos
          const r = await api('/api/v1/admin/tasks', { method: 'POST', body: { plugin: 'video-join', library_id: lib, folder_id: 0, params: { videos: items } } });
          go('#/task/' + r.id); break;
        }
        if (S.plugins.find(x => x.id === v)?.scope === 'albums') await taskEditor(v, { libId: lib, albums });
        else await taskEditor(v, { libId: lib, scopeAlbums: albums, scopeItems: items });
        break;
      }
      case 'tool-new': await taskEditor(b.dataset.id); break;
      case 'tool-reload': await api('/api/v1/admin/plugins?reload=1'); S.plugins = null; toast(t('Plugins reloaded')); render(); break;
      case 'task-run': await taskCommand('run'); break;
      case 'task-cancel': await taskCommand('cancel'); break;
      case 'task-undo': await taskCommand('undo'); break;
      case 'review-play': await reviewPlay(+b.dataset.id); break;
      case 'qplay': { // every flagged video on this page, starting with this one
        const list = (S.task?.d.actions || []).filter(x => Array.isArray(x.why) && x.media_id);
        const i = list.findIndex(x => x.id === +b.dataset.id);
        openViewer(list.map(x => ({ id: x.media_id, name: x.after.split('/').pop(), kind: 'video', duration: x.duration || 0 })), Math.max(0, i));
        break;
      }
      case 'review-one': await reviewDecide(+b.dataset.id, b.dataset.v); break;
      case 'review-all': await reviewDecide(0, b.dataset.v); break;
      case 'task-delete': if (await confirmBox(t('Remove this task from the list?'), t('Only the record is removed. Files are not touched, and this task can no longer be undone.'), t('Remove'), true)) { await api('/api/v1/admin/tasks/' + S.task.id, { method: 'DELETE' }); go('#/tools'); } break;
      case 'task-filter': nav(withQ({ state: b.dataset.v || null, page: null })); break;
      case 'task-page': nav(withQ({ page: b.dataset.v })); break;
      case 'task-tick': await api(`/api/v1/admin/tasks/${S.task.id}/actions`, { method: 'POST', body: { all: true, include: b.dataset.v === '1' } }); await viewTask(S.task.id); break;
      case 'logout': await api('/api/v1/logout', { method: 'POST' }).catch(() => {}); S.me = null; location.hash = '#/login'; render(); break;
      case 'scanall-sched': if (await scanAllSchedule()) { toast(t('Saved')); render(); } break;
      case 'lib-add': { const r = await libraryEditor(null, S.adminLibs); if (r) { toast(t('Library added, scan started')); S.scan = await api('/api/v1/scan/status'); renderScanMini(); await refreshSidebar(); render(); } break; }
      case 'lib-edit': { const l = S.adminLibs.libraries.find(x => x.id === +b.dataset.id); const r = await libraryEditor(l, S.adminLibs); if (r) { toast(r === 'deleted' ? t('Library deleted') : t('Library saved')); await refreshSidebar(); render(); } break; }
      case 'rebuildthumbs': {
        if (!await confirmBox(t('Rebuild all thumbnails?'), t('All thumbnails are deleted and recreated at the current size by a scan of every library. Covers are rebuilt on the fly while you browse, so the app stays usable.'), t('Rebuild'))) break;
        const r = await api('/api/v1/admin/rebuild-thumbs', { method: 'POST' });
        toast(t('Rebuilding {n} thumbnails at {size} px', { n: nf(r.queued), size: r.size })); S.scan = await api('/api/v1/scan/status'); renderScanMini(); refreshSystem(); break;
      }
      case 'disktest': {
        b.disabled = true; const out = $('#disktest'); if (out) out.textContent = t('Reading a few large files…');
        try { const r = await api('/api/v1/admin/disktest', { method: 'POST' }); S.lastDiskTest = `${t('Read speed:')} <b style="color:var(--text)">${r.mb_s} MB/s</b> (${t('{size} from {n} files in {s} s', { size: fmtSize(r.bytes), n: r.files, s: r.seconds })}). ${esc(t(r.note))}`; if (out) out.innerHTML = S.lastDiskTest; }
        catch (er) { if (out) out.textContent = er.message; }
        b.disabled = false; break;
      }
      case 'trash-restore': await trashAction('restore', b); break;
      case 'trash-purge': await trashAction('purge', b); break;
      case 'trash-empty': await trashAction('empty', b); break;
      case 'trash-toggle': b.closest('tr').classList.toggle('sel'); updateTrashBar(); break;
    }
  } catch (er) { if (er.message !== 'login required') toast(er.message); }
}

function onContentChange(e) {
  const s = e.target.closest('[data-chg]'); if (!s) return;
  if (s.dataset.chg === 'size') { setPref('size', +s.value); nav(withQ({ page: null, at: null })); }
  if (s.dataset.chg === 'sort') nav(withQ({ sort: s.value === 'asc' ? null : s.value, page: null, at: null }));
  if (s.dataset.chg === 'len') nav(withQ({ len: s.value || null, page: null, at: null }));
  if (s.dataset.chg === 'acontent' || s.dataset.chg === 'asize') { // album filters: no reload, only show/hide cards
    const qk = s.dataset.chg === 'acontent' ? 'ac' : 'as';
    try { history.replaceState(history.state, '', withQ({ [qk]: s.value || null })); } catch {}
    if (S.albumKey) setPref(S.albumKey + (qk === 'ac' ? '.c' : '.s'), s.value);
    redrawAlbumFilters();
    applyAlbumLetter(route().q.get('al') || '');
  }
  if (s.dataset.chg === 'task-include') {
    api(`/api/v1/admin/tasks/${S.task.id}/actions`, { method: 'POST', body: { ids: [+s.dataset.id], include: s.checked } })
      .then(() => { s.closest('tr').classList.toggle('off', !s.checked); }).catch(er => { toast(er.message); s.checked = !s.checked; });
    return;
  }
  if (s.dataset.chg === 'lib-enable') { libEnable(+s.dataset.id, s.checked).catch(er => { toast(er.message); s.checked = !s.checked; }); return; }
  if (s.dataset.chg === 'trash-all') { $$('#trash tbody tr').forEach(tr => { tr.classList.toggle('sel', s.checked); $('input', tr).checked = s.checked; }); updateTrashBar(); }
}

// ---------------------------------------------------------------- viewer
function openViewer(list, idx, slideshow = false) {
  if (!list.length) return;
  const el = document.createElement('div');
  el.className = 'viewer';
  el.setAttribute('role', 'dialog'); el.setAttribute('aria-modal', 'true'); el.setAttribute('aria-label', t('Viewer'));
  $('#overlay').appendChild(el);
  document.body.style.overflow = 'hidden';
  if (S.viewerInfo) el.classList.add('info-open');
  applyFit(el);
  el.addEventListener('change', e => {
    if (!e.target.matches('[data-fit]')) return;
    setPref('fit', e.target.value); applyFit(el); S.viewer?.zoom?.reset(); e.target.blur(); wake();
  });
  S.viewer = { el, list, idx, slideshow, timer: null, cleanup: null, idleT: null };
  history.pushState({ viewer: 1, scroll: Math.round(window.scrollY) }, '');
  document.addEventListener('keydown', viewerKey);
  ['mousemove', 'touchstart', 'pointerdown'].forEach(t => el.addEventListener(t, wake, { passive: true }));
  showItem(idx);
  wake();
}

// Hide the top bar, arrows and video controls after a moment without input.
function wake() {
  const v = S.viewer; if (!v) return;
  v.el.classList.remove('idle');
  clearTimeout(v.idleT);
  v.idleT = setTimeout(() => {
    if (!S.viewer || v.el.classList.contains('info-open')) return;
    if (v.video && v.video.paused) return;
    if (v.el.querySelector('select:focus')) return;
    v.el.classList.add('idle');
  }, 2600);
}
function toggleFull() {
  const v = S.viewer; if (!v) return;
  if (document.fullscreenElement) document.exitFullscreen?.();
  else (v.el.requestFullscreen?.() || v.video?.webkitEnterFullscreen?.());
}
document.addEventListener('fullscreenchange', () => {
  const b = S.viewer && $('[data-v="full"]', S.viewer.el);
  if (b) b.innerHTML = icon(document.fullscreenElement ? 'exitfull' : 'full');
});

function closeViewer(silent) {
  const v = S.viewer; if (!v) return;
  if (v.cleanup) v.cleanup();
  clearTimeout(v.timer);
  clearTimeout(v.idleT);
  if (document.fullscreenElement) document.exitFullscreen?.();
  v.el.remove();
  S.viewer = null;
  document.body.style.overflow = '';
  document.removeEventListener('keydown', viewerKey);
  if (!silent && history.state?.viewer) history.back();
  if (v.dirty) setTimeout(render, 50);
}
window.addEventListener('popstate', () => { if (S.viewer) closeViewer(true); });
// Turning the phone or resizing the window: back to the normal view.
window.addEventListener('resize', () => S.viewer?.zoom?.reset());

function viewerKey(e) {
  if (!S.viewer || e.target.closest('input,select')) return;
  wake();
  if (e.key === 'Escape' && S.viewer.zoom?.on) { S.viewer.zoom.reset(); return; }
  if (e.key === 'Escape') { if (S.viewer.el.classList.contains('info-open')) { S.viewer.el.classList.remove('info-open'); S.viewerInfo = false; } else closeViewer(); }
  else if (e.key === 'i') $('[data-v="info"]', S.viewer.el)?.click();
  else if (e.key === 'f') toggleFull();
  else if (e.key === 'm' && S.viewer.video) S.viewer.setMuted?.(!S.viewer.video.muted);
  else if (e.key === 'z') {
    const keys = Object.keys(FITS); const n = keys[(keys.indexOf(pref('fit', 'contain')) + 1) % keys.length];
    setPref('fit', n); applyFit(S.viewer.el); S.viewer.zoom?.reset(); const sel = $('[data-fit]', S.viewer.el); if (sel) sel.value = n; toast(t(FITS[n]));
  }
  else if (e.key === 'ArrowRight') step(1);
  else if (e.key === 'ArrowLeft') step(-1);
  else if (e.key === ' ' && S.viewer.video) { e.preventDefault(); S.viewer.video.paused ? S.viewer.video.play() : S.viewer.video.pause(); }
}
function step(d) {
  const v = S.viewer; if (!v) return;
  const n = v.idx + d;
  if (n < 0 || n >= v.list.length) { if (v.slideshow && d > 0) { v.slideshow = false; toast(t('End of page')); } return; }
  showItem(n);
}

async function showItem(idx) {
  const v = S.viewer; if (!v) return;
  if (v.cleanup) { v.cleanup(); v.cleanup = null; }
  clearTimeout(v.timer);
  v.idx = idx; v.video = null; v.zoom = null;
  const it = v.list[idx];
  const el = v.el;
  el.innerHTML = `
    <div class="vtop">
      <button class="btn ghost icon" data-v="close" aria-label="${t('Close')}">${icon('left')}</button>
      <span class="name">${esc(it.name)} · ${t('{n} of {total}', { n: idx + 1, total: v.list.length })}${v.slideshow ? ' · ' + t('slideshow') : ''}</span>
      <button class="btn ghost icon" data-v="slide" aria-label="${v.slideshow ? t('Stop slideshow') : t('Slideshow')}" aria-pressed="${!!v.slideshow}">${icon(v.slideshow ? 'pause' : 'play')}</button>
      <button class="btn ghost icon" data-v="fav" aria-label="${t('Favourite')}" aria-pressed="${!!it.fav}">${icon('heart', it.fav ? 'style="fill:var(--accent);stroke:var(--accent)"' : '')}</button>
      <select class="fitsel" data-fit aria-label="${t('Picture size')}">${Object.entries(FITS).map(([k, l]) => `<option value="${k}" ${k === pref('fit', 'contain') ? 'selected' : ''}>${t(l)}</option>`).join('')}</select>
      <button class="btn ghost icon" data-v="info" aria-label="${t('Details')}" aria-pressed="${v.el.classList.contains('info-open')}">${icon('info')}</button>
      <button class="btn ghost icon" data-v="full" aria-label="${t('Full screen')}">${icon(document.fullscreenElement ? 'exitfull' : 'full')}</button>
    </div>
    <div class="vbody">
      <div class="stage" id="stage"></div>
      <aside class="side" id="side"><span class="muted">${t('Loading…')}</span></aside>
    </div>`;
  const stage = $('#stage', el);
  if (it.kind === 'photo') {
    // Show the thumbnail at once (never a black screen), swap in the full photo when ready.
    const full = preloadPhoto(it);
    const ready = full.complete && full.naturalWidth > 0;
    stage.innerHTML = `<img class="photo${ready ? '' : ' loading'}" src="${ready ? full.src : (it.thumb ? thumbUrl(it.id, it.v) : full.src)}" alt="${esc(it.name)}">`;
    const img = $('img', stage);
    attachZoom(img, stage, v);
    const done = () => {
      if (S.viewer !== v || v.idx !== idx) return;
      img.src = full.src; img.classList.remove('loading');
      if (v.slideshow) { clearTimeout(v.timer); v.timer = setTimeout(() => step(1), 4000); }
    };
    if (ready) { if (v.slideshow) v.timer = setTimeout(() => step(1), 4000); }
    else {
      full.addEventListener('load', done, { once: true });
      full.addEventListener('error', () => { img.classList.remove('loading'); if (v.slideshow) v.timer = setTimeout(() => step(1), 2000); }, { once: true });
    }
  }
  // Warm up the neighbours: previous one and the next two photos.
  [idx - 1, idx + 1, idx + 2].forEach(i => { const n = v.list[i]; if (n && n.kind === 'photo') preloadPhoto(n); });
  stage.insertAdjacentHTML('beforeend', `
    ${idx > 0 ? `<button class="navbtn prev" data-v="prev" aria-label="${t('Previous')}">${icon('left')}</button>` : ''}
    ${idx < v.list.length - 1 ? `<button class="navbtn next" data-v="next" aria-label="${t('Next')}">${icon('right')}</button>` : ''}`);
  el.onclick = async e => {
    const b = e.target.closest('[data-v]'); if (!b) return;
    const a = b.dataset.v;
    try {
      if (a === 'close') closeViewer();
      else if (a === 'prev') step(-1);
      else if (a === 'next') step(1);
      else if (a === 'info') { el.classList.toggle('info-open'); S.viewerInfo = el.classList.contains('info-open'); b.setAttribute('aria-pressed', S.viewerInfo); wake(); }
      else if (a === 'full') toggleFull();
      else if (a === 'slide') {
        v.slideshow = !v.slideshow; clearTimeout(v.timer);
        if (v.slideshow && !v.video) v.timer = setTimeout(() => step(1), 4000);
        b.innerHTML = icon(v.slideshow ? 'pause' : 'play'); b.setAttribute('aria-pressed', v.slideshow);
        b.setAttribute('aria-label', v.slideshow ? t('Stop slideshow') : t('Slideshow'));
        toast(v.slideshow ? t('Slideshow on') : t('Slideshow off'));
      }
      else if (a === 'fav') { it.fav = !it.fav; await api('/api/v1/favorites', { method: 'POST', body: { ids: [it.id], on: it.fav } }); toast(it.fav ? t('Added to favourites') : t('Removed from favourites')); showItemFavIcon(it); }
      else if (a === 'playlist') await addToPlaylist([it.id]);
      else if (a === 'delete') { if (await deleteItems([it.id])) { v.list.splice(v.idx, 1); S.items = v.list; if (!v.list.length) { closeViewer(); render(); } else showItem(Math.min(v.idx, v.list.length - 1)); v.dirty = true; } }
      else if (a === 'album') { closeViewer(true); go('#/folder/' + it.folder_id); }
    } catch (er) { toast(er.message); }
  };
  // swipe for phones
  let sx = null;
  stage.addEventListener('touchstart', e => { sx = e.touches.length === 1 ? e.touches[0].clientX : null; }, { passive: true });
  stage.addEventListener('touchend', e => { if (sx === null || v.video || v.zoom?.on || e.touches.length) { sx = null; return; } const dx = e.changedTouches[0].clientX - sx; if (Math.abs(dx) > 60) step(dx < 0 ? 1 : -1); sx = null; }, { passive: true });

  let m;
  try { m = await api('/api/v1/media/' + it.id); } catch (er) { $('#side', el).textContent = er.message; return; }
  if (S.viewer !== v || v.idx !== idx) return;
  if (it.kind === 'video') mountPlayer(stage, m, v);
  const f = m.folder;
  $('#side', el).innerHTML = `
    <div style="display:flex;gap:8px;flex-wrap:wrap">
      <button class="btn" data-v="playlist" style="flex:1 1 auto">${icon('listadd')}${t('Add to playlist')}</button>
      <a class="btn icon" href="/api/v1/media/${m.id}/original?download=1" aria-label="${t('Download original')}" title="${t('Download original')}">${icon('download')}</a>
      ${S.me.admin ? `<button class="btn icon" data-v="delete" aria-label="${t('Delete')}" title="${t('Move to bin')}">${icon('trash')}</button>` : ''}
    </div>
    <div class="panel" style="padding:16px"><h2>${t('File details')}</h2><dl>
      <dt>${t('Name')}</dt><dd class="mono" style="font-size:12px">${esc(m.name)}</dd>
      <dt>${t('Path')}</dt><dd class="mono" style="font-size:12px">${esc(m.path)}</dd>
      ${m.kind === 'video' ? `<dt>${t('Resolution')}</dt><dd>${m.width} × ${m.height}${m.quality ? ` · <b style="color:var(--accent)">${qLabel(m.quality)}</b>` : ''}</dd>
        <dt>${t('Video')}</dt><dd>${esc(m.vcodec || '—')}${m.bitrate ? ' · ' + (m.bitrate / 1e6).toFixed(1) + ' Mbps' : ''}</dd>
        <dt>${t('Audio')}</dt><dd>${esc(m.acodec || t('none'))}</dd><dt>${t('Duration')}</dt><dd>${fmtDur(m.duration)}</dd>` : ''}
      <dt>${t('Size')}</dt><dd>${fmtSize(m.size)}</dd>
    </dl></div>
    <div class="panel" style="padding:16px"><h2>${t('Album')}</h2>
      <span style="font-size:14px">${esc(f.title || f.name)}${f.year ? ' · ' + f.year : ''}</span>
      ${f.location ? `<span class="muted" style="font-size:13px">${esc(f.location)}</span>` : ''}
      ${f.tags.length ? `<div class="tags">${f.tags.map(t => `<span class="tag">#${esc(t)}</span>`).join('')}</div>` : ''}
      <button class="btn small" data-v="album" style="align-self:flex-start">${icon('folder')}${t('Open album')}</button>
    </div>`;
}
// Zoom in the viewer. Double-click / double-tap: close-up of the spot you pointed at
// (real pixels, at least 2.5×); again: back to the normal view. Drag to look around,
// mouse wheel or pinch to zoom in and out. Swiping to the next photo pauses while zoomed.
// Works for photos (an <img>) and videos (the <video>, inside its own box).
function attachZoom(img, stage, v) {
  const z = { k: 1, tx: 0, ty: 0 };
  const apply = anim => {
    img.style.transition = anim ? 'transform .22s ease-out' : 'none';
    img.style.transform = z.k > 1 ? `translate(${z.tx}px, ${z.ty}px) scale(${z.k})` : '';
    v.el?.classList.toggle('zoomed', z.k > 1);
  };
  // Where the picture is drawn inside the image box (it fills the stage), before zooming.
  const content = () => {
    const bw = stage.clientWidth, bh = stage.clientHeight;
    const nw = img.naturalWidth || img.videoWidth || bw, nh = img.naturalHeight || img.videoHeight || bh;
    const fit = pref('fit', 'contain');
    let sx, sy;
    if (fit === 'cover') sx = sy = Math.max(bw / nw, bh / nh);
    else if (fit === 'fill') { sx = bw / nw; sy = bh / nh; }
    else if (fit === 'none') sx = sy = 1;
    else sx = sy = Math.min(bw / nw, bh / nh);
    const w = nw * sx, h = nh * sy;
    return { x: (bw - w) / 2, y: (bh - h) / 2, w, h, bw, bh, s: Math.min(sx, sy) };
  };
  // Keep the picture covering the screen (or centred when it is smaller).
  const clamp = () => {
    const c = content(), k = z.k;
    const fix = (t, pos, size, box) => {
      const len = size * k, start = pos * k;
      if (len <= box) return (box - len) / 2 - start;
      return Math.min(-start, Math.max(box - start - len, t));
    };
    z.tx = fix(z.tx, c.x, c.w, c.bw);
    z.ty = fix(z.ty, c.y, c.h, c.bh);
  };
  const zoomTo = (px, py, k) => {
    k = Math.max(1, Math.min(8, k));
    const ux = (px - z.tx) / z.k, uy = (py - z.ty) / z.k; // the picture point under the finger
    z.k = k; z.tx = px - k * ux; z.ty = py - k * uy;
    if (k <= 1.001) { z.k = 1; z.tx = 0; z.ty = 0; } else clamp();
  };
  const local = (cx, cy) => { const r = stage.getBoundingClientRect(); return [cx - r.left, cy - r.top]; };
  const toggleAt = (cx, cy) => {
    const [px, py] = local(cx, cy);
    if (z.k > 1) zoomTo(px, py, 1);
    else zoomTo(px, py, Math.min(8, Math.max(2.5, 1 / content().s)));
    apply(true); wake();
  };
  const reset = () => { z.k = 1; z.tx = 0; z.ty = 0; apply(true); };
  v.zoom = { get on() { return z.k > 1; }, reset };

  img.addEventListener('dblclick', e => { e.preventDefault(); toggleAt(e.clientX, e.clientY); });
  // mouse: drag to pan
  let drag = null;
  img.addEventListener('pointerdown', e => {
    if (e.pointerType !== 'mouse' || z.k <= 1 || e.button !== 0) return;
    drag = { x: e.clientX, y: e.clientY, tx: z.tx, ty: z.ty }; img.setPointerCapture(e.pointerId); img.classList.add('dragging');
  });
  img.addEventListener('pointermove', e => {
    if (!drag) return;
    z.tx = drag.tx + e.clientX - drag.x; z.ty = drag.ty + e.clientY - drag.y; clamp(); apply(false);
  });
  const endDrag = () => { drag = null; img.classList.remove('dragging'); };
  img.addEventListener('pointerup', endDrag);
  img.addEventListener('pointercancel', endDrag);
  // mouse wheel / trackpad pinch
  img.addEventListener('wheel', e => {
    e.preventDefault();
    const [px, py] = local(e.clientX, e.clientY);
    zoomTo(px, py, z.k * Math.exp(-e.deltaY * (e.ctrlKey ? 0.01 : 0.0025))); apply(false); wake();
  }, { passive: false });
  // touch: double-tap, pinch, one-finger pan when zoomed
  let lastTap = 0, tapX = 0, tapY = 0, moved = false, pinch = null, pan = null;
  img.addEventListener('touchstart', e => {
    moved = false;
    if (e.touches.length === 2) {
      const [a, b] = e.touches;
      const [mx, my] = local((a.clientX + b.clientX) / 2, (a.clientY + b.clientY) / 2);
      pinch = { d: Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY), k: z.k, ux: (mx - z.tx) / z.k, uy: (my - z.ty) / z.k };
      pan = null;
    } else if (e.touches.length === 1 && z.k > 1) {
      pan = { x: e.touches[0].clientX, y: e.touches[0].clientY, tx: z.tx, ty: z.ty };
    }
  }, { passive: true });
  img.addEventListener('touchmove', e => {
    if (pinch && e.touches.length === 2) {
      e.preventDefault(); moved = true;
      const [a, b] = e.touches;
      const [mx, my] = local((a.clientX + b.clientX) / 2, (a.clientY + b.clientY) / 2);
      z.k = Math.max(1, Math.min(8, pinch.k * Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY) / pinch.d));
      z.tx = mx - z.k * pinch.ux; z.ty = my - z.k * pinch.uy;
      clamp(); apply(false);
    } else if (pan && e.touches.length === 1) {
      e.preventDefault();
      const t = e.touches[0];
      if (Math.hypot(t.clientX - pan.x, t.clientY - pan.y) > 6) moved = true;
      z.tx = pan.tx + t.clientX - pan.x; z.ty = pan.ty + t.clientY - pan.y; clamp(); apply(false);
    } else if (e.touches.length === 1) moved = true;
  }, { passive: false });
  img.addEventListener('touchend', e => {
    if (pinch && e.touches.length < 2) { pinch = null; if (z.k <= 1.02) reset(); return; }
    if (e.touches.length || e.changedTouches.length !== 1) return;
    pan = null;
    const t = e.changedTouches[0], now = Date.now();
    if (!moved && now - lastTap < 320 && Math.hypot(t.clientX - tapX, t.clientY - tapY) < 40) {
      e.preventDefault(); lastTap = 0; toggleAt(t.clientX, t.clientY); return;
    }
    if (!moved) { lastTap = now; tapX = t.clientX; tapY = t.clientY; }
  });
}

// Small cache of full-size photos (keeps the last few decoded in memory).
const photoCache = new Map();
function preloadPhoto(it) {
  const url = `/api/v1/media/${it.id}/original`;
  let img = photoCache.get(url);
  if (img) { photoCache.delete(url); photoCache.set(url, img); return img; }
  img = new Image();
  img.decoding = 'async';
  img.src = url;
  if (img.decode) img.decode().catch(() => {});
  photoCache.set(url, img);
  while (photoCache.size > 8) photoCache.delete(photoCache.keys().next().value);
  return img;
}

function showItemFavIcon(it) {
  const b = $('[data-v="fav"]', S.viewer.el);
  if (b) { b.setAttribute('aria-pressed', it.fav); b.innerHTML = icon('heart', it.fav ? 'style="fill:var(--accent);stroke:var(--accent)"' : ''); }
  const t = $(`#grid .tile[data-id="${it.id}"] .th`);
  if (t) { $('.fav', t)?.remove(); if (it.fav) t.insertAdjacentHTML('beforeend', `<span class="fav">${icon('heart')}</span>`); }
}

// Fit modes for photos and videos in the viewer.
const FITS = { contain: 'Fit', cover: 'Fill (crop)', fill: 'Stretch', none: 'Original size' };
function applyFit(el) {
  const f = pref('fit', 'contain');
  el.classList.remove('fit-contain', 'fit-cover', 'fit-fill', 'fit-none');
  el.classList.add('fit-' + (FITS[f] ? f : 'contain'));
}

function loadHlsLib() {
  if (window.Hls) return Promise.resolve();
  if (!loadHlsLib.p) loadHlsLib.p = new Promise((res, rej) => {
    const sc = document.createElement('script'); sc.src = '/vendor/hls.min.js'; sc.onload = res; sc.onerror = () => { loadHlsLib.p = null; rej(new Error('hls.js failed to load')); };
    document.head.appendChild(sc);
  });
  return loadHlsLib.p;
}
const IS_IOS = /iPad|iPhone|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
const IS_SAFARI = /^((?!chrome|android|crios|fxios).)*safari/i.test(navigator.userAgent);
function newSid() {
  const a = new Uint8Array(16); crypto.getRandomValues(a);
  return Array.from(a, b => b.toString(16).padStart(2, '0')).join('');
}

function mountPlayer(stage, m, v) {
  let q = pref('quality', 'orig');
  let forced = '';
  if (q === 'orig' && !m.direct_playable) { q = '3m'; forced = t("This file can't play directly in the browser, so it's transcoded."); }
  let offset = 0, dragging = false, pendingSeek = 0, hls = null, sid = null, token = 0, retried = false, recovered = false;
  const dur = m.duration || 0;
  const nav = $$('.navbtn', stage).map(n => n.outerHTML).join('');
  // Sound on or off is remembered on this device. A muted video doesn't take the sound over,
  // so music playing on the phone keeps playing.
  const startMuted = !!pref('muted', false);
  stage.innerHTML = `<div class="player">
    <div class="vwrap"><video playsinline autoplay preload="metadata" ${startMuted ? 'muted' : ''}></video>${nav}</div>
    <div class="controls">
      <input type="range" min="0" max="${dur || 1}" step="0.1" value="0" aria-label="${t('Seek')}">
      <div class="row">
        <button class="btn ghost icon" data-p="play" aria-label="${t('Play or pause')}">${icon('pause')}</button>
        <span class="time">0:00 / ${fmtDur(dur)}</span>
        <button class="btn ghost icon" data-p="mute" aria-pressed="${startMuted}" aria-label="${startMuted ? t('Sound on') : t('Sound off')}" title="${startMuted ? t('Sound on') : t('Sound off')}">${icon(startMuted ? 'mute' : 'vol')}</button>
        <span class="spacer"></span>
        <select data-p="q" aria-label="${t('Quality')}">${Object.keys(QUALITY).map(k => `<option value="${k}" ${k === q ? 'selected' : ''}>${qName(k)}</option>`).join('')}</select>
        <button class="btn ghost icon" data-p="full" aria-label="${t('Full screen')}">${icon('full')}</button>
      </div>
      <div class="note"><span class="dot"></span><span class="ntext"></span></div>
    </div></div>`;
  const video = $('video', stage), range = $('input[type=range]', stage), time = $('.time', stage), playBtn = $('[data-p=play]', stage);
  v.video = video;
  video.muted = video.defaultMuted = startMuted;
  const setMuted = m => {
    video.muted = m; setPref('muted', m);
    const mb = $('[data-p=mute]', stage);
    if (mb) { mb.innerHTML = icon(m ? 'mute' : 'vol'); mb.setAttribute('aria-pressed', m); mb.title = mb.ariaLabel = m ? t('Sound on') : t('Sound off'); }
  };
  v.setMuted = setMuted;
  attachZoom(video, $('.vwrap', stage), v);
  const cur = () => q === 'orig' ? video.currentTime : offset + video.currentTime;
  const total = () => dur || (isFinite(video.duration) ? video.duration : 0);
  const setNote = (extra) => {
    const hw = { qsv: 'Intel QuickSync', vaapi: 'VA-API', v4l2m2m: 'V4L2 (Raspberry Pi)', none: t('software') }[S.me.hwaccel] || S.me.hwaccel;
    $('.dot', stage).className = 'dot' + (q === 'orig' ? ' ok' : '');
    $('.ntext', stage).textContent = extra || ((forced ? forced + ' ' : '') + (q === 'orig' ? t('Direct play · original file') : `${t('Transcoding')} · ${qName(q)} · ${hw}`));
  };
  const stopSession = () => {
    if (hls) { hls.destroy(); hls = null; }
    if (sid) { fetch('/api/v1/hls/' + sid, { method: 'DELETE', keepalive: true, credentials: 'same-origin' }).catch(() => {}); sid = null; }
  };
  const fail = (msg) => {
    if (q === 'orig') { forced = t('Direct play failed, switched to transcoding.'); q = '3m'; $('[data-p=q]', stage).value = q; load(cur()); return; }
    if (!recovered) { recovered = true; load(cur(), true); return; }
    setNote(t('Playback failed:') + ' ' + msg);
    toast(t('Playback failed'));
  };
  const load = async (at, isRecovery) => {
    at = Math.max(0, at || 0);
    const my = ++token;
    stopSession();
    retried = false;
    if (!isRecovery) recovered = false;
    if (q === 'orig') {
      offset = 0; pendingSeek = at;
      video.src = m.base ? `${m.base}/preview` : `/api/v1/media/${m.id}/stream`;
      video.play().catch(() => {});
      setNote();
      return;
    }
    offset = at; pendingSeek = 0; sid = newSid();
    const url = `${m.base || '/api/v1/media/' + m.id}/hls/${sid}/index.m3u8?q=${q}&t=${at.toFixed(1)}`;
    setNote(`${t('Starting transcode')} · ${qName(q)}…`);
    const native = IS_IOS || IS_SAFARI;
    if (!native) {
      try { await loadHlsLib(); } catch (e) { /* fall back to native below */ }
      if (my !== token) return;
    }
    if (!native && window.Hls && Hls.isSupported()) {
      hls = new Hls({ startPosition: 0, lowLatencyMode: false, manifestLoadingTimeOut: 40000, manifestLoadingMaxRetry: 1,
        levelLoadingTimeOut: 40000, fragLoadingTimeOut: 30000, fragLoadingMaxRetry: 4, backBufferLength: 90 });
      hls.on(Hls.Events.MANIFEST_PARSED, () => { setNote(); video.play().catch(() => {}); setTimeout(() => { if (my === token) recovered = false; }, 15000); });
      hls.on(Hls.Events.ERROR, (_, d) => {
        if (!d.fatal) return;
        if (d.type === Hls.ErrorTypes.MEDIA_ERROR && !retried) { retried = true; hls.recoverMediaError(); return; }
        fail(d.details || d.type);
      });
      hls.loadSource(url);
      hls.attachMedia(video);
    } else {
      video.src = url;
      video.play().catch(() => {});
      video.addEventListener('loadedmetadata', () => { if (video.currentTime > 1) video.currentTime = 0; setNote(); }, { once: true });
    }
  };
  video.addEventListener('loadedmetadata', () => {
    if (pendingSeek) { video.currentTime = pendingSeek; pendingSeek = 0; }
    if (!dur && q === 'orig') range.max = total();
  });
  video.addEventListener('timeupdate', () => {
    if (!dragging) range.value = cur();
    time.textContent = `${fmtDur(cur())} / ${fmtDur(total())}`;
  });
  video.addEventListener('play', () => { playBtn.innerHTML = icon('pause'); });
  video.addEventListener('pause', () => { playBtn.innerHTML = icon('play'); wake(); });
  video.addEventListener('ended', () => {
    if (v.slideshow) step(1);
    else if (S.viewer === v) closeViewer();
  });
  video.addEventListener('error', () => { if (!hls && video.getAttribute('src')) fail(video.error?.message || 'media error'); });
  range.addEventListener('input', () => { dragging = true; time.textContent = `${fmtDur(+range.value)} / ${fmtDur(total())}`; });
  range.addEventListener('change', () => {
    dragging = false;
    const t = +range.value;
    if (q === 'orig') { video.currentTime = t; return; }
    // Already transcoded part? Seek inside it; otherwise restart the transcode there.
    const rel = t - offset;
    const sk = video.seekable;
    const canStay = rel >= 0 && rel >= video.currentTime - 90 && sk.length && rel <= sk.end(sk.length - 1) - 1;
    if (canStay) video.currentTime = rel;
    else load(t);
  });
  stage.addEventListener('click', e => {
    const b = e.target.closest('[data-p]'); if (!b) return;
    if (b.dataset.p === 'play') video.paused ? video.play() : video.pause();
    if (b.dataset.p === 'mute') setMuted(!video.muted);
    if (b.dataset.p === 'full') toggleFull();
  });
  $('[data-p=q]', stage).addEventListener('change', e => { const t = cur(); q = e.target.value; forced = ''; load(t); });
  v.cleanup = () => { token++; stopSession(); video.pause(); video.removeAttribute('src'); video.load(); };
  load(0);
}

// ---------------------------------------------------------------- admin
// The schedule for scanning all libraries together (next to Scan all).
async function scanAllSchedule() {
  const cur = S.adminLibs?.scan_all || { schedule: 'off', interval_hours: 24, daily_hour: 3 };
  const st = { schedule: cur.schedule || 'off', interval_hours: cur.interval_hours || 24, daily_hour: cur.daily_hour ?? 3 };
  return new Promise(resolve => {
    const bg = document.createElement('div');
    bg.className = 'modal-bg';
    document.body.appendChild(bg);
    let err = '';
    const close = v => { bg.remove(); resolve(v); };
    const draw = () => {
      bg.innerHTML = `<form class="modal" role="dialog" aria-modal="true" novalidate>
        <h2>${t('Scan all libraries')}</h2>
        <p class="muted" style="margin:0;font-size:13px">${t('Scans every enabled library, one after the other, on this schedule. Each library can still have its own schedule too.')}</p>
        <div class="row" style="gap:10px;flex-wrap:wrap">
          <select name="schedule" aria-label="${t('Schedule')}">
            <option value="off" ${st.schedule === 'off' ? 'selected' : ''}>${t('Off (manual only)')}</option>
            <option value="interval" ${st.schedule === 'interval' ? 'selected' : ''}>${t('Every few hours')}</option>
            <option value="daily" ${st.schedule === 'daily' ? 'selected' : ''}>${t('Once a day')}</option>
          </select>
          ${st.schedule === 'interval' ? `<label class="inline">${t('every')}<input type="number" name="interval_hours" min="1" max="720" value="${st.interval_hours}" style="width:84px">${t('hours')}</label>` : ''}
          ${st.schedule === 'daily' ? `<label class="inline">${t('at')}<select name="daily_hour">${Array.from({ length: 24 }, (_, h) => `<option value="${h}" ${h === st.daily_hour ? 'selected' : ''}>${String(h).padStart(2, '0')}:00</option>`).join('')}</select></label>` : ''}
        </div>
        ${cur.last_at ? `<small class="muted">${t('Last started {when}', { when: timeAgo(cur.last_at) })}</small>` : ''}
        <div class="formerr" role="alert">${esc(err)}</div>
        <div class="acts"><button type="button" class="btn" data-x="cancel">${t('Cancel')}</button><button type="submit" class="btn primary">${t('Save')}</button></div>
      </form>`;
    };
    const read = () => {
      const f = $('form', bg);
      st.schedule = f.schedule.value;
      if (f.interval_hours) st.interval_hours = parseInt(f.interval_hours.value, 10) || 24;
      if (f.daily_hour) st.daily_hour = +f.daily_hour.value;
    };
    bg.addEventListener('change', e => { if (e.target.name === 'schedule') { read(); draw(); } });
    bg.addEventListener('click', e => { if (e.target === bg || e.target.closest('[data-x=cancel]')) close(false); });
    bg.addEventListener('submit', async e => {
      e.preventDefault(); read();
      try { await api('/api/v1/admin/scan-schedule', { method: 'PUT', body: st }); close(true); }
      catch (er) { err = er.message; draw(); }
    });
    draw();
  });
}
function schedLabel(l) {
  if (l.schedule === 'interval') return t('Every {n} h', { n: l.interval_hours });
  if (l.schedule === 'daily') return t('Daily at {time}', { time: String(l.daily_hour).padStart(2, '0') + ':00' });
  return t('Manual');
}
function shortWhen(d) {
  if (!d) return '';
  const dt = new Date(d), now = new Date();
  const time = dt.toLocaleTimeString(LANG, { hour: '2-digit', minute: '2-digit' });
  return dt.toDateString() === now.toDateString() ? t('today {time}', { time }) : `${dt.toLocaleDateString(LANG, { day: 'numeric', month: 'short' })} ${time}`;
}

async function viewAdmin() {
  setCrumbs([{ name: t('Admin') }, { name: t('Libraries & scan') }]);
  const meta = await api('/api/v1/admin/libraries');
  S.adminLibs = meta;
  S.scan = await api('/api/v1/scan/status');
  const origin = location.origin;
  const libs = meta.libraries;
  $('#content').innerHTML = `
  <div class="page-head"><div class="info"><span class="eyebrow">${t('Admin')}</span><h1>${t('Libraries &amp; scanning')}</h1>
    ${meta.scan_all?.schedule && meta.scan_all.schedule !== 'off' ? `<span class="muted" style="font-size:13px">${t('All libraries are scanned: {when}', { when: `<b style="color:var(--text)">${schedLabel(meta.scan_all)}</b>` })}${meta.scan_all.next_at ? ' · ' + t('next {when}', { when: shortWhen(meta.scan_all.next_at) }) : ''}</span>` : ''}
    <span class="muted" style="font-size:13px">${t('Folders available from <span class="mono" style="color:var(--text)">.env</span>:')} ${meta.media_roots.map(r => `<span class="mono" style="color:var(--text)">${esc(r)}</span>`).join(', ')} · ${t('Transcoding')}: <b style="color:var(--text)">${esc(S.me.hwaccel)}</b> · ${t('Version')} <b class="mono" style="color:var(--text)">${esc(revLabel())}</b></span></div>
    <div class="actions">
      <a class="btn" href="#/tools">${icon('tools')}${t('Tools')}</a>
      <a class="btn" href="#/users">${icon('users')}${t('Users')}</a>
      <a class="btn" href="#/system">${icon('gauge')}${t('System')}</a>
      <span class="btngroup"><button class="btn" data-act="scan" data-slug="all" ${libs.some(l => l.enabled) ? '' : 'disabled'}>${icon('scan')}${t('Scan all')}</button><button class="btn" data-act="scanall-sched" title="${t('Schedule scanning all libraries')}" aria-label="${t('Schedule scanning all libraries')}">${icon('cal')}<span class="lbl">${meta.scan_all?.schedule && meta.scan_all.schedule !== 'off' ? schedLabel(meta.scan_all) : t('Schedule')}</span></button></span>
      <button class="btn primary" data-act="lib-add">${icon('plus')}${t('Add library')}</button>
    </div></div>
  ${libs.length ? `<div class="tablewrap"><table class="t libtable">
    <thead><tr><th>${t('Library')}</th><th>${t('View')}</th><th>${t('Folders')}</th><th style="text-align:right">${t('Items')}</th><th>${t('Scan schedule')}</th><th>${t('Last scan')}</th><th>${t('Enabled')}</th><th><span class="sr-only">${t('Actions')}</span></th></tr></thead>
    <tbody>${libs.map(l => `<tr class="${l.enabled ? '' : 'off'}">
      <td><b>${esc(l.name)}</b><div class="muted mono" style="font-size:11px">${esc(l.slug)}${l.users.length ? ` · ${tn(l.users.length, '1 user', '{n} users')}` : ''}</div></td>
      <td><span class="kbadge">${esc(KIND(l.kind))}</span></td>
      <td class="path">${l.paths.map(p => `<div class="${p.ok ? '' : 'bad'}" title="${p.ok ? '' : t('Folder not found')}">${esc(p.path)}${p.ok ? '' : ' ' + t('(missing)')}</div>`).join('')}</td>
      <td class="num">${nf(l.count)}</td>
      <td>${schedLabel(l)}${l.next_scan_at && l.enabled ? `<div class="muted" style="font-size:12px">${t('next {when}', { when: shortWhen(l.next_scan_at) })}</div>` : ''}</td>
      <td class="muted">${timeAgo(l.last_scan_at)}</td>
      <td><label class="switch" title="${l.enabled ? t('Disable') : t('Enable')}"><input type="checkbox" data-chg="lib-enable" data-id="${l.id}" ${l.enabled ? 'checked' : ''} aria-label="${t('Enable {name}', { name: esc(l.name) })}"><span></span></label></td>
      <td style="text-align:right;white-space:nowrap">
        <button class="btn small" data-act="scan" data-slug="${esc(l.slug)}" ${l.enabled ? '' : 'disabled'}>${t('Scan now')}</button>
        <button class="btn small" data-act="lib-edit" data-id="${l.id}">${t('Edit')}</button>
      </td></tr>`).join('')}</tbody>
  </table></div>` : `<div class="empty-state">${t('No libraries yet.')} <div style="margin-top:14px"><button class="btn primary" data-act="lib-add">${icon('plus')}${t('Add your first library')}</button></div></div>`}
  <div class="cols">
    <section class="panel scan-card" id="scancard"></section>
    <div style="display:flex;flex-direction:column;gap:24px">
      <section class="panel"><h2>Home Assistant API</h2>
        <p class="muted" style="margin:0;font-size:13px">${t('Send the API key from <span class="mono">.env</span> as header')} <span class="mono" style="color:var(--text)">X-Api-Key</span>.</p>
        <div><span class="method get">GET</span> <span class="mono" style="font-size:12px">/api/v1/scan/status</span></div>
        <div><span class="method post">POST</span> <span class="mono" style="font-size:12px">/api/v1/scan/{slug|all}</span> · <span class="method post">POST</span> <span class="mono" style="font-size:12px">/api/v1/scan/cancel</span></div>
        <div class="muted" style="font-size:13px">${t('Push events to')} <span class="mono">HA_WEBHOOK_URL</span>: scan.started, scan.progress (${t('every 1%')}), scan.finished, scan.failed, scan.cancelled.</div>
        <pre class="code">rest:
  - resource: ${esc(origin)}/api/v1/scan/status
    headers:
      X-Api-Key: !secret phos_api_key
    scan_interval: 10
    sensor:
      - name: Phos scan
        value_template: "{{ value_json.state }}"
        json_attributes: [library, phase, percent,
          files_done, files_total, eta_seconds]</pre>
      </section>
      <section class="panel"><h2>${t('Folder metadata')} <span class="mono muted" style="font-size:12px">.info</span></h2>
        <p class="muted" style="margin:0;font-size:13px">${t('Optional file in any folder. Missing fields fall back to the folder name; no cover means a random image.')}</p>
        <pre class="code">title: Algarve Summer
year: 2019
location: Lagos, Portugal
tags: [beach, family, holiday]
cover: IMG_20190714_1832.jpg
description: Two weeks in the south.
skip: true            # hide this folder
skip_dirs: [Raw, Edits]  # hide sub-folders</pre>
      </section>
    </div>
  </div>`;
  renderScanCard();
}

function renderScanCard() {
  const el = $('#scancard'); if (!el) return;
  const s = S.scan || { state: 'idle' };
  const steps = s.last_steps || [];
  const names = ['Discover files', 'Read folders & .info', 'Probe videos', 'Thumbnails'].map(x => t(x));
  if (s.state === 'idle') {
    el.innerHTML = `<span class="eyebrow">${t('Scanner')}</span><h2 style="font-size:22px">${t('Idle')}</h2><p class="muted" style="margin:0">${t('Start a scan from the table. Progress, phase and time left appear here.')}</p>`;
    return;
  }
  const running = s.state === 'scanning';
  el.innerHTML = `
    <div style="display:flex;flex-wrap:wrap;justify-content:space-between;gap:12px;align-items:baseline">
      <div><span class="eyebrow" style="color:var(--accent)">${running ? t('Scan in progress') : t('Last scan') + ' · ' + esc(t(s.state))}</span><h2 style="font-size:22px;margin-top:4px">${esc(s.library_name)}</h2></div>
      <span class="big">${s.state === 'failed' || s.state === 'cancelled' ? '—' : (s.percent || 0).toFixed(1) + '%'}</span>
    </div>
    <div class="bar" style="height:10px;border-radius:5px;background:#2B2A22"><div style="width:${s.percent || 0}%"></div></div>
    <ol class="phases">${names.map((n, i) => `<li class="${i < s.phase_index || s.state === 'finished' ? 'done' : (i === s.phase_index && running ? 'cur' : '')}"><span></span>${i + 1} · ${n}</li>`).join('')}</ol>
    <dl class="stats">
      <div><dt>${running ? t('Phase progress') : t('Files')}</dt><dd>${nf(s.files_done)} / ${nf(s.files_total)}</dd></div>
      <div><dt>${t('Time left (est.)')}</dt><dd>${running && s.eta_seconds != null ? '~' + fmtEta(s.eta_seconds) : '—'}</dd></div>
      <div><dt>${t('Started')}</dt><dd>${s.started_at ? new Date(s.started_at).toLocaleTimeString(LANG, { hour: '2-digit', minute: '2-digit' }) : '—'}</dd></div>
      <div><dt>${t('New / changed / removed')}</dt><dd>${running ? '…' : `${nf(s.new)} / ${nf(s.changed)} / ${nf(s.removed)}`}</dd></div>
    </dl>
    ${s.error ? `<div class="note" style="color:#FF8A8E">${esc(s.error)}</div>` : ''}
    ${steps.length ? `<div style="display:flex;flex-direction:column;gap:8px"><h3 style="margin:0;font-size:14px">${t('Last {n} percent steps', { n: steps.length })} <span class="muted" style="font-weight:500">· ${t('used for the estimate')}</span></h3>
      <table class="t mono" style="font-size:13px"><tbody>${[...steps].reverse().map(st => `<tr><td style="padding:6px 0;color:var(--text-2)">${new Date(st.at).toLocaleTimeString(LANG)}</td><td style="padding:6px 0">${st.percent - 1}% → ${st.percent}%</td><td style="padding:6px 0;text-align:right">${st.seconds.toFixed(1)} s</td></tr>`).join('')}</tbody></table></div>` : ''}
    ${s.queue?.length ? `<div class="muted" style="font-size:13px">${t('Queued:')} ${s.queue.map(esc).join(', ')}</div>` : ''}
    ${running ? `<button class="btn" data-act="scancancel" style="align-self:flex-start">${t('Cancel scan')}</button>` : ''}`;
}


// ---------------------------------------------------------------- library editor
function folderPicker(start) {
  return new Promise(resolve => {
    const bg = document.createElement('div');
    bg.className = 'modal-bg'; bg.style.zIndex = 90;
    document.body.appendChild(bg);
    let cur = '';
    const close = v => { bg.remove(); document.removeEventListener('keydown', onKey, true); resolve(v); };
    const onKey = e => { if (e.key === 'Escape') { e.stopPropagation(); close(null); } };
    document.addEventListener('keydown', onKey, true);
    const load = async p => {
      let d;
      try { d = await api('/api/v1/admin/browse?path=' + encodeURIComponent(p)); }
      catch (er) { toast(er.message); if (p) return load(''); return; }
      cur = d.path;
      bg.innerHTML = `<div class="modal" role="dialog" aria-modal="true" style="max-width:520px">
        <h2>${t('Choose a folder')}</h2>
        <div class="pickpath mono">${cur ? esc(cur) : t('Media folders from .env')}</div>
        <div class="list picklist">
          ${d.parent !== null ? `<button data-go="${esc(d.parent)}"><span>${icon('left')} ${t('Up')}</span></button>` : ''}
          ${d.dirs.map(x => `<button data-go="${esc(x.path)}" ${x.ok === false ? 'disabled' : ''}><span>${icon('folder')} ${esc(x.name)}</span>${x.ok === false ? `<span class="muted" style="font-size:12px">${t('not mounted')}</span>` : icon('right')}</button>`).join('') || `<p class="muted" style="margin:6px 2px">${t('No sub-folders here.')}</p>`}
        </div>
        <div class="acts"><button class="btn" data-x="cancel">${t('Cancel')}</button><button class="btn primary" data-x="use" ${cur ? '' : 'disabled'}>${t('Use this folder')}</button></div>
      </div>`;
    };
    bg.addEventListener('click', e => {
      if (e.target === bg) return close(null);
      const g = e.target.closest('[data-go]'); if (g) return load(g.dataset.go);
      const x = e.target.closest('[data-x]'); if (!x) return;
      close(x.dataset.x === 'use' ? cur : null);
    });
    load(start || '');
  });
}

function libraryEditor(lib, meta) {
  const st = lib ? {
    name: lib.name, kind: lib.kind, paths: lib.paths.map(p => p.path), enabled: lib.enabled, schedule: lib.schedule,
    interval_hours: lib.interval_hours, daily_hour: lib.daily_hour, vis: lib.users.length ? 'some' : 'all', users: new Set(lib.users)
  } : { name: '', kind: 'albums', paths: [], enabled: true, schedule: 'off', interval_hours: 24, daily_hour: 3, vis: 'all', users: new Set() };
  return new Promise(resolve => {
    const bg = document.createElement('div');
    bg.className = 'modal-bg';
    document.body.appendChild(bg);
    let err = '', busy = false;
    const close = v => { bg.remove(); document.removeEventListener('keydown', onKey, true); resolve(v); };
    const onKey = e => { if (e.key === 'Escape' && !document.querySelector('.modal-bg[style*="z-index: 90"]')) { e.stopPropagation(); close(null); } };
    document.addEventListener('keydown', onKey, true);
    const draw = () => {
      bg.innerHTML = `<form class="modal libform" role="dialog" aria-modal="true" aria-labelledby="libtitle" style="max-width:560px" novalidate>
        <h2 id="libtitle">${lib ? t('Edit library') : t('Add library')}</h2>
        <label class="fld">${t('Name')}<input type="text" name="libname" value="${esc(st.name)}" maxlength="80" placeholder="${t('Family Albums')}" required></label>
        <fieldset class="fld"><legend>${t('View')}</legend><div class="seg">
          ${[['albums', 'Albums', 'Folder tree'], ['videos', 'Videos', 'All videos'], ['photos', 'Photos', 'All photos']].map(([k, l, d]) =>
            `<label><input type="radio" name="kind" value="${k}" ${st.kind === k ? 'checked' : ''}><span><b>${t(l)}</b><small>${t(d)}</small></span></label>`).join('')}
        </div></fieldset>
        <fieldset class="fld"><legend>${t('Folders')} <small class="muted">· ${t('merged into one library')}</small></legend>
          <div class="pathlist">${st.paths.map((p, i) => `<div class="pathrow"><span class="mono">${esc(p)}</span><button type="button" class="btn ghost icon" data-rm="${i}" aria-label="${t('Remove {name}', { name: esc(p) })}">${icon('x')}</button></div>`).join('') || `<p class="muted" style="margin:0;font-size:13px">${t('No folder yet.')}</p>`}</div>
          <button type="button" class="btn small" data-x="addpath" style="align-self:flex-start">${icon('plus')}${t('Add folder')}</button>
        </fieldset>
        <fieldset class="fld"><legend>${t('Scheduled scan')}</legend>
          <div class="row">
            <select name="schedule" aria-label="${t('Schedule')}">
              <option value="off" ${st.schedule === 'off' ? 'selected' : ''}>${t('Off (manual only)')}</option>
              <option value="interval" ${st.schedule === 'interval' ? 'selected' : ''}>${t('Every few hours')}</option>
              <option value="daily" ${st.schedule === 'daily' ? 'selected' : ''}>${t('Once a day')}</option>
            </select>
            ${st.schedule === 'interval' ? `<label class="inline">${t('every')}<input type="number" name="interval_hours" min="1" max="720" value="${st.interval_hours}" style="width:84px">${t('hours')}</label>` : ''}
            ${st.schedule === 'daily' ? `<label class="inline">${t('at')}<select name="daily_hour">${Array.from({ length: 24 }, (_, h) => `<option value="${h}" ${h === st.daily_hour ? 'selected' : ''}>${String(h).padStart(2, '0')}:00</option>`).join('')}</select></label>` : ''}
          </div>
        </fieldset>
        <fieldset class="fld"><legend>${t('Who can see it')}</legend>
          <div class="row">
            <label class="inline radio"><input type="radio" name="vis" value="all" ${st.vis === 'all' ? 'checked' : ''}>${t('Everyone')}</label>
            <label class="inline radio"><input type="radio" name="vis" value="some" ${st.vis === 'some' ? 'checked' : ''}>${t('Selected users')}</label>
          </div>
          ${st.vis === 'some' ? `<div class="userlist">${meta.users.map(u => `<label class="inline radio"><input type="checkbox" name="u" value="${esc(u)}" ${st.users.has(u) ? 'checked' : ''}>${esc(u)}</label>`).join('')}</div>` : ''}
          ${st.vis === 'some' && !meta.users.length ? `<small class="muted">${t('No other users yet. Add them in Admin → Users.')}</small>` : ''}
          <small class="muted">${t('Admins always see every library.')}</small>
        </fieldset>
        <label class="inline radio" style="color:var(--text);font-size:14px"><input type="checkbox" name="enabled" ${st.enabled ? 'checked' : ''}>${t('Enabled')}</label>
        <div class="formerr" role="alert">${esc(err)}</div>
        <div class="acts" style="justify-content:space-between">
          <span>${lib ? `<button type="button" class="btn ghost" data-x="delete" style="color:#FF8A8E">${icon('trash')}${t('Delete library')}</button>` : ''}</span>
          <span style="display:flex;gap:10px"><button type="button" class="btn" data-x="cancel">${t('Cancel')}</button>
          <button type="submit" class="btn primary" ${busy ? 'disabled' : ''}>${lib ? t('Save') : t('Add &amp; scan')}</button></span>
        </div>
      </form>`;
    };
    const readForm = () => {
      const f = $('form', bg); if (!f) return;
      st.name = f.libname.value;
      st.kind = f.querySelector('[name=kind]:checked')?.value || st.kind;
      st.schedule = f.schedule.value;
      if (f.interval_hours) st.interval_hours = +f.interval_hours.value || 24;
      if (f.daily_hour) st.daily_hour = +f.daily_hour.value;
      st.vis = f.querySelector('[name=vis]:checked')?.value || 'all';
      if (f.querySelector('[name=u]')) st.users = new Set($$('[name=u]:checked', f).map(x => x.value));
      st.enabled = f.enabled.checked;
    };
    bg.addEventListener('change', e => {
      if (['schedule', 'vis'].includes(e.target.name)) { readForm(); draw(); }
    });
    bg.addEventListener('click', async e => {
      if (e.target === bg) return close(null);
      const rm = e.target.closest('[data-rm]');
      if (rm) { readForm(); st.paths.splice(+rm.dataset.rm, 1); draw(); return; }
      const x = e.target.closest('[data-x]'); if (!x) return;
      readForm();
      if (x.dataset.x === 'cancel') close(null);
      if (x.dataset.x === 'addpath') {
        const last = st.paths[st.paths.length - 1];
        const p = await folderPicker(last ? last.replace(/\/[^/]+$/, '') : '');
        if (p && !st.paths.includes(p)) st.paths.push(p);
        if (p && !st.name.trim()) st.name = p.split('/').pop().replace(/[-_]+/g, ' ').replace(/^\w/, c => c.toUpperCase());
        draw();
      }
      if (x.dataset.x === 'delete') {
        const ok = await confirmBox(t('Delete “{name}”?', { name: lib.name }), t('The library, its thumbnails and its favourites/playlist entries are removed from Phos. <b>Your files on disk are not touched.</b>'), t('Delete library'), true);
        if (!ok) return;
        try { await api('/api/v1/admin/libraries/' + lib.id, { method: 'DELETE' }); close('deleted'); }
        catch (er) { err = er.message; draw(); }
      }
    });
    bg.addEventListener('submit', async e => {
      e.preventDefault(); readForm();
      const body = { name: st.name, kind: st.kind, paths: st.paths, enabled: st.enabled, schedule: st.schedule,
        interval_hours: st.interval_hours, daily_hour: st.daily_hour, users: st.vis === 'some' ? [...st.users] : [] };
      if (st.vis === 'some' && !body.users.length) { err = t('Pick at least one user, or choose Everyone.'); draw(); return; }
      busy = true; err = ''; draw();
      try {
        if (lib) await api('/api/v1/admin/libraries/' + lib.id, { method: 'PUT', body });
        else await api('/api/v1/admin/libraries', { method: 'POST', body });
        close('saved');
      } catch (er) { busy = false; err = er.message; draw(); }
    });
    draw();
    setTimeout(() => autoFocus($("input[name=libname]", bg)), 30);
  });
}

async function libEnable(id, on) {
  const l = S.adminLibs.libraries.find(x => x.id === id); if (!l) return;
  await api('/api/v1/admin/libraries/' + id, { method: 'PUT', body: {
    name: l.name, kind: l.kind, paths: l.paths.map(p => p.path), enabled: on, schedule: l.schedule,
    interval_hours: l.interval_hours, daily_hour: l.daily_hour, users: l.users } });
  toast(t(on ? '{name} enabled' : '{name} disabled', { name: l.name }));
  await refreshSidebar(); render();
}

// ---------------------------------------------------------------- users
async function viewUsers() {
  setCrumbs([{ name: t('Admin'), href: '#/admin' }, { name: t('Users') }]);
  const d = await api('/api/v1/admin/users');
  S.userMeta = d;
  const libName = slug => d.libraries.find(l => l.slug === slug)?.name || slug;
  $('#content').innerHTML = `
  <div class="page-head"><div class="info"><span class="eyebrow">${t('Admin')}</span><h1>${t('Users')}</h1>
    <span class="muted" style="font-size:13px">${t('Administrators from <span class="mono" style="color:var(--text)">.env</span> always work and are changed there. Everyone else is managed here.')}</span></div>
    <div class="actions"><button class="btn primary" data-act="user-add">${icon('plus')}${t('Add user')}</button></div></div>
  <div class="tablewrap"><table class="t">
    <thead><tr><th>${t('User')}</th><th>${t('Role')}</th><th>${t('Libraries')}</th><th>${t('Last seen')}</th><th>${t('Status')}</th><th><span class="sr-only">${t('Actions')}</span></th></tr></thead>
    <tbody>${d.users.map(u => `<tr class="${u.disabled ? 'off' : ''}">
      <td><b>${esc(u.name)}</b>${u.name.toLowerCase() === S.me.name.toLowerCase() ? ` <span class="muted" style="font-size:12px">${t('(you)')}</span>` : ''}</td>
      <td>${u.admin ? `<span class="kbadge" style="color:var(--accent);border-color:#5A4520">${t('Admin')}</span>` : `<span class="kbadge">${t('User')}</span>`}</td>
      <td style="font-size:13px">${u.admin || u.all_libs ? t('All') : (u.libs.length ? u.libs.map(l => esc(libName(l))).join(', ') : `<span class="muted">${t('none')}</span>`)}</td>
      <td class="muted" style="font-size:13px">${u.source === 'env' ? '—' : timeAgo(u.last_seen)}</td>
      <td>${u.source === 'env' ? `<span class="kbadge mono">.env</span>${u.pw_changed ? ` <span class="muted" style="font-size:12px">${t('password changed in app')}</span>` : ''}` : (u.disabled ? `<span class="lv bad">${t('Disabled')}</span>` : `<span class="lv good">${t('Active')}</span>`)}</td>
      <td style="text-align:right"><button class="btn small" data-act="user-edit" data-name="${esc(u.name)}">${u.source === 'env' ? t('Password') : t('Edit')}</button></td>
    </tr>`).join('')}</tbody></table></div>`;
}

function envPasswordEditor(user) {
  return new Promise(resolve => {
    const bg = document.createElement('div');
    bg.className = 'modal-bg';
    bg.innerHTML = `<form class="modal libform" role="dialog" aria-modal="true" style="max-width:460px">
      <h2>${t('Password for {name}', { name: esc(user.name) })}</h2>
      <p class="muted" style="margin:0;font-size:13px">${t('{name} is an administrator from <span class="mono" style="color:var(--text)">.env</span>. The new password is used until the container is recreated (<span class="mono">docker compose up -d --build</span>) or the password in <span class="mono">.env</span> is changed. Then the <span class="mono">.env</span> password works again. A normal restart keeps it.', { name: esc(user.name) })}</p>
      <label class="fld">${t('New password')} <small class="muted">${t('at least 8 characters')}</small><input type="password" name="pw" autocomplete="new-password" minlength="8" required></label>
      <div class="formerr" role="alert"></div>
      <div class="acts"><button type="button" class="btn" data-x="cancel">${t('Cancel')}</button><button type="submit" class="btn primary">${t('Set password')}</button></div></form>`;
    document.body.appendChild(bg);
    const close = v => { bg.remove(); resolve(v); };
    bg.addEventListener('click', e => { if (e.target === bg || e.target.closest('[data-x=cancel]')) close(false); });
    bg.addEventListener('submit', async e => {
      e.preventDefault();
      try { await api('/api/v1/admin/users/' + encodeURIComponent(user.name), { method: 'PUT', body: { password: e.target.pw.value } }); close('saved'); }
      catch (er) { $('.formerr', bg).textContent = er.message; }
    });
    setTimeout(() => autoFocus($('input', bg)), 30);
  });
}

function userEditor(user) {
  if (user && user.source === 'env') return envPasswordEditor(user);
  const d = S.userMeta;
  const st = user ? { name: user.name, admin: user.admin, all: user.all_libs, libs: new Set(user.libs), disabled: user.disabled }
                  : { name: '', admin: false, all: true, libs: new Set(), disabled: false };
  return new Promise(resolve => {
    const bg = document.createElement('div');
    bg.className = 'modal-bg';
    let err = '';
    const close = v => { bg.remove(); resolve(v); };
    const draw = () => {
      bg.innerHTML = `<form class="modal libform" role="dialog" aria-modal="true" style="max-width:500px" autocomplete="off">
        <h2>${user ? t('Edit {name}', { name: esc(user.name) }) : t('Add user')}</h2>
        ${user ? '' : `<label class="fld">${t('Username')}<input type="text" name="uname" value="${esc(st.name)}" maxlength="32" autocapitalize="none" autocomplete="off" required></label>`}
        <label class="fld">${user ? `${t('New password')} <small class="muted">${t('leave empty to keep the current one')}</small>` : `${t('Password')} <small class="muted">${t('at least 8 characters')}</small>`}
          <input type="password" name="pw" autocomplete="new-password" minlength="8"></label>
        <fieldset class="fld"><legend>${t('Role')}</legend><div class="row">
          <label class="inline radio"><input type="radio" name="role" value="user" ${st.admin ? '' : 'checked'}>${t('User')}</label>
          <label class="inline radio"><input type="radio" name="role" value="admin" ${st.admin ? 'checked' : ''}>${t('Admin')} <small class="muted">${t('(manages libraries, users, deletes)')}</small></label>
        </div></fieldset>
        ${st.admin ? `<p class="muted" style="margin:0;font-size:13px">${t('Admins see every library.')}</p>` : `<fieldset class="fld"><legend>${t('Libraries')}</legend>
          <div class="row"><label class="inline radio"><input type="radio" name="scope" value="all" ${st.all ? 'checked' : ''}>${t('All libraries')}</label>
          <label class="inline radio"><input type="radio" name="scope" value="some" ${st.all ? '' : 'checked'}>${t('Only these')}</label></div>
          ${st.all ? '' : `<div class="userlist">${d.libraries.map(l => `<label class="inline radio"><input type="checkbox" name="lib" value="${esc(l.slug)}" ${st.libs.has(l.slug) ? 'checked' : ''}>${esc(l.name)}</label>`).join('')}</div>`}
          <small class="muted">${t('A library set to “selected users” in the library manager also needs this user ticked there.')}</small></fieldset>`}
        ${user ? `<label class="inline radio" style="color:var(--text);font-size:14px"><input type="checkbox" name="enabled" ${st.disabled ? '' : 'checked'}>${t('Account enabled')}</label>` : ''}
        <div class="formerr" role="alert">${esc(err)}</div>
        <div class="acts" style="justify-content:space-between">
          <span>${user && user.name.toLowerCase() !== S.me.name.toLowerCase() ? `<button type="button" class="btn ghost" data-x="delete" style="color:#FF8A8E">${icon('trash')}${t('Delete user')}</button>` : ''}</span>
          <span style="display:flex;gap:10px"><button type="button" class="btn" data-x="cancel">${t('Cancel')}</button><button type="submit" class="btn primary">${user ? t('Save') : t('Add user')}</button></span>
        </div></form>`;
    };
    const read = () => {
      const f = $('form', bg);
      if (f.uname) st.name = f.uname.value;
      st.admin = f.querySelector('[name=role]:checked')?.value === 'admin';
      const sc = f.querySelector('[name=scope]:checked'); if (sc) st.all = sc.value === 'all';
      if (f.querySelector('[name=lib]')) st.libs = new Set($$('[name=lib]:checked', f).map(x => x.value));
      if (f.enabled) st.disabled = !f.enabled.checked;
      return f.pw.value;
    };
    bg.addEventListener('change', e => { if (['role', 'scope'].includes(e.target.name)) { const pw = read(); draw(); $('[name=pw]', bg).value = pw; } });
    bg.addEventListener('click', async e => {
      if (e.target === bg || e.target.closest('[data-x=cancel]')) return close(false);
      if (e.target.closest('[data-x=delete]')) {
        if (!await confirmBox(t('Delete {name}?', { name: user.name }), t('The account and its favourites are removed. Photos, playlists and collections are not touched.'), t('Delete user'), true)) return;
        try { await api('/api/v1/admin/users/' + encodeURIComponent(user.name), { method: 'DELETE' }); close('deleted'); }
        catch (er) { err = er.message; draw(); }
      }
    });
    bg.addEventListener('submit', async e => {
      e.preventDefault();
      const pw = read();
      const body = { name: st.name.trim(), password: pw, admin: st.admin, all_libs: st.admin || st.all, libs: [...st.libs], disabled: st.disabled };
      try {
        if (user) await api('/api/v1/admin/users/' + encodeURIComponent(user.name), { method: 'PUT', body });
        else await api('/api/v1/admin/users', { method: 'POST', body });
        close('saved');
      } catch (er) { err = er.message; draw(); $('[name=pw]', bg).value = pw; }
    });
    draw();
    document.body.appendChild(bg);
    setTimeout(() => autoFocus($('input', bg)), 30);
  });
}

// ---------------------------------------------------------------- privacy PIN
// With a PIN set, Phos locks after a while away (or as soon as the app is left). The server
// refuses everything but this screen until the PIN is entered; the password always works too.
const LOCK_CHOICES = [0, 1, 5, 15, 60];
function lockLabel(m) { return m === 0 ? t('as soon as you leave') : tn(m, 'after 1 minute', 'after {n} minutes'); }

function showPinLock() {
  if (document.getElementById('pinlock')) return;
  const len = S.me?.pin_len || 0;
  const el = document.createElement('div');
  el.id = 'pinlock';
  el.setAttribute('role', 'dialog'); el.setAttribute('aria-modal', 'true'); el.setAttribute('aria-label', t('Enter your PIN'));
  el.innerHTML = `<div class="pinbox">
    <svg width="56" height="56" viewBox="0 0 64 64" aria-hidden="true"><circle cx="32" cy="33" r="13" fill="none" stroke="#F5B547" stroke-width="2.6"/><line x1="32" y1="4" x2="32" y2="62" stroke="#F5B547" stroke-width="2.6" stroke-linecap="round"/><circle cx="32" cy="33" r="3" fill="#FFF6E2"/></svg>
    <h2>${t('Enter your PIN')}</h2>
    <div class="pindots" aria-hidden="true">${'<span></span>'.repeat(len || 4)}</div>
    <input type="password" inputmode="numeric" pattern="[0-9]*" autocomplete="off" id="pinin" maxlength="8" aria-label="${t('PIN')}">
    <div class="pinerr" role="alert"></div>
    <div class="pinpad">${[1, 2, 3, 4, 5, 6, 7, 8, 9].map(d => `<button data-d="${d}">${d}</button>`).join('')}
      <button data-k="signout" class="pinlink">${t('Sign out')}</button><button data-d="0">0</button><button data-k="back" aria-label="${t('Delete')}">⌫</button></div>
    ${len ? '' : `<button class="btn primary" data-k="ok">${t('Unlock')}</button>`}
  </div>`;
  document.body.appendChild(el);
  document.body.classList.add('pinlocked');
  const input = $('#pinin', el);
  let busy = false;
  const dots = () => $$('.pindots span', el).forEach((d, i) => d.classList.toggle('on', i < input.value.length));
  const submit = async () => {
    if (busy || !input.value) return;
    busy = true;
    try {
      const r = await fetch('/api/v1/me/unlock', { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ pin: input.value }) });
      const d = await r.json().catch(() => ({}));
      if (r.ok) { S.me = d; el.remove(); document.body.classList.remove('pinlocked'); lastInput = Date.now(); render(); return; }
      if (r.status === 401) { el.remove(); document.body.classList.remove('pinlocked'); S.me = null; location.hash = '#/login'; render(); toast(t(d.error || 'Signed out')); return; }
      $('.pinerr', el).textContent = t(d.error || 'Wrong PIN');
      el.querySelector('.pinbox').classList.remove('shake'); void el.offsetWidth; el.querySelector('.pinbox').classList.add('shake');
    } catch { $('.pinerr', el).textContent = t('No connection'); }
    input.value = ''; dots(); busy = false;
  };
  el.addEventListener('click', async e => {
    const b = e.target.closest('button'); if (!b) return;
    if (b.dataset.d !== undefined) { if (input.value.length < 8) input.value += b.dataset.d; }
    else if (b.dataset.k === 'back') input.value = input.value.slice(0, -1);
    else if (b.dataset.k === 'ok') return submit();
    else if (b.dataset.k === 'signout') { await api('/api/v1/logout', { method: 'POST' }).catch(() => {}); el.remove(); document.body.classList.remove('pinlocked'); S.me = null; location.hash = '#/login'; render(); return; }
    dots(); if (len && input.value.length === len) submit();
  });
  input.addEventListener('input', () => { input.value = input.value.replace(/\D/g, ''); dots(); if (len && input.value.length === len) submit(); });
  input.addEventListener('keydown', e => { if (e.key === 'Enter') submit(); });
  if (!matchMedia('(pointer: coarse)').matches) setTimeout(() => input.focus(), 50);
}

async function lockNow() {
  showPinLock();
  await fetch('/api/v1/me/lock', { method: 'POST', credentials: 'same-origin', keepalive: true }).catch(() => {});
}

// When to lock: after the chosen time away from the app, or without any touch, click or key.
let lastInput = Date.now(), hiddenAt = 0;
['pointerdown', 'keydown', 'wheel', 'touchstart'].forEach(ev => addEventListener(ev, () => { lastInput = Date.now(); }, { passive: true, capture: true }));
document.addEventListener('visibilitychange', () => {
  if (!S.me?.pin || document.getElementById('pinlock')) return;
  if (document.hidden) {
    hiddenAt = Date.now();
    if (S.me.lock_minutes === 0) lockNow(); // also hides the photos from the app switcher
  } else if (hiddenAt && Date.now() - hiddenAt >= S.me.lock_minutes * 60000) lockNow();
});
setInterval(() => {
  if (!S.me?.pin || document.getElementById('pinlock')) return;
  const idle = Math.max(S.me.lock_minutes, 1) * 60000;
  const v = S.viewer?.video;
  if (v && !v.paused) { lastInput = Date.now(); return; } // watching a video is not being away
  if (Date.now() - lastInput >= idle) lockNow();
}, 15000);

async function pinSettings() {
  const has = S.me.pin;
  const bg = document.createElement('div');
  bg.className = 'modal-bg';
  bg.innerHTML = `<form class="modal libform" role="dialog" aria-modal="true" style="max-width:440px">
    <h2>${t('Privacy PIN')}</h2>
    <p class="muted" style="margin:0;font-size:13px">${t('While you stay signed in, Phos asks for this PIN after you have been away. Your password always works too.')}</p>
    <label class="fld">${t('Lock')}<select name="mins">${LOCK_CHOICES.map(m => `<option value="${m}" ${m === (S.me.lock_minutes ?? 5) ? 'selected' : ''}>${lockLabel(m)}</option>`).join('')}</select></label>
    <label class="fld">${has ? t('New PIN') + ` <small class="muted">${t('empty = keep the current one')}</small>` : t('PIN') + ` <small class="muted">${t('4 to 8 digits')}</small>`}<input type="password" name="pin" inputmode="numeric" pattern="[0-9]*" maxlength="8" autocomplete="new-password"></label>
    <label class="fld">${t('Repeat the PIN')}<input type="password" name="pin2" inputmode="numeric" pattern="[0-9]*" maxlength="8" autocomplete="new-password"></label>
    <label class="fld">${t('Your password')} <small class="muted">${has ? t('needed to change or remove the PIN') : t('needed to set a PIN')}</small><input type="password" name="pw" autocomplete="current-password"></label>
    <div class="formerr" role="alert"></div>
    <div class="acts">${has ? `<button type="button" class="btn danger" data-x="remove">${t('Remove PIN')}</button>` : ''}<span style="flex:1"></span>
      <button type="button" class="btn" data-x="cancel">${t('Cancel')}</button><button type="submit" class="btn primary">${t('Save')}</button></div></form>`;
  document.body.appendChild(bg);
  const f = $('form', bg), err = $('.formerr', bg);
  const save = async body => {
    try { S.me = await api('/api/v1/me/pin', { method: 'PUT', body }); bg.remove(); toast(S.me.pin ? t('PIN saved · locks {when}', { when: lockLabel(S.me.lock_minutes) }) : t('PIN removed')); if (route().parts[0] === 'settings') render(); }
    catch (er) { err.textContent = er.message; }
  };
  bg.addEventListener('click', e => {
    if (e.target === bg || e.target.closest('[data-x=cancel]')) bg.remove();
    if (e.target.closest('[data-x=remove]')) { if (!f.pw.value) { err.textContent = t('Enter your password to remove the PIN.'); return; } save({ remove: true, password: f.pw.value }); }
  });
  f.addEventListener('submit', e => {
    e.preventDefault();
    const pin = f.pin.value, mins = +f.mins.value;
    if (pin || !has) {
      if (!/^\d{4,8}$/.test(pin)) { err.textContent = t('the PIN must be 4 to 8 digits'); return; }
      if (pin !== f.pin2.value) { err.textContent = t('The two PINs are not the same.'); return; }
      if (!f.pw.value) { err.textContent = t('Enter your password.'); return; }
      return save({ pin, password: f.pw.value, lock_minutes: mins });
    }
    save({ lock_minutes: mins }); // only the timing
  });
}

async function changePassword() {
  const bg = document.createElement('div');
  bg.className = 'modal-bg';
  bg.innerHTML = `<form class="modal libform" role="dialog" aria-modal="true" style="max-width:420px">
    <h2>${t('Change password')}</h2>
    ${S.me.source === 'env' ? `<p class="muted" style="margin:0;font-size:13px">${t('Your account is in <span class="mono" style="color:var(--text)">.env</span>. The new password works until the container is recreated (e.g. <span class="mono">docker compose up -d --build</span>). Then the <span class="mono">.env</span> password applies again.')}</p>` : ''}
    <label class="fld">${t('Current password')}<input type="password" name="cur" autocomplete="current-password" required></label>
    <label class="fld">${t('New password')} <small class="muted">${t('at least 8 characters')}</small><input type="password" name="nw" autocomplete="new-password" minlength="8" required></label>
    <div class="formerr" role="alert"></div>
    <div class="acts"><button type="button" class="btn" data-x="cancel">${t('Cancel')}</button><button type="submit" class="btn primary">${t('Change')}</button></div></form>`;
  document.body.appendChild(bg);
  bg.addEventListener('click', e => { if (e.target === bg || e.target.closest('[data-x=cancel]')) bg.remove(); });
  bg.addEventListener('submit', async e => {
    e.preventDefault();
    try { await api('/api/v1/me/password', { method: 'POST', body: { current: e.target.cur.value, new: e.target.nw.value } }); bg.remove(); toast(t('Password changed. Other devices are signed out.')); if (location.hash.startsWith('#/users')) render(); }
    catch (er) { $('.formerr', bg).textContent = er.message; }
  });
  setTimeout(() => autoFocus($('input', bg)), 30);
}

// ---------------------------------------------------------------- tools (plugins and tasks)
const TASK_KIND = { join_videos: 'Join videos', move_folder: 'Move album', rename_media: 'Rename', move_media: 'Move', rename_folder: 'Rename album', trash_media: 'To the bin', optimize_image: 'Optimise photo', reencode_video: 'Re-encode video' };
const TASK_STATE = { review: 'Waiting for your approval', planning: 'Planning', planned: 'Ready to run', queued: 'Waiting', running: 'Running', done: 'Done', failed: 'Failed', cancelled: 'Cancelled', undoing: 'Undoing', undone: 'Undone' };
const ACT_STATE = { review: 'To check', rejected: 'Parts kept', pending: 'To do', excluded: 'Left out', committing: 'Finishing', done: 'Changed', failed: 'Failed', skipped: 'Skipped', undone: 'Undone' };
// Labels for select options in plugin settings.
const OPT_LABEL = { off: 'Leave them', bin: 'Keep one, the others to the Bin', top: 'Top albums only', all: 'All albums', keep: 'Keep names', hash: 'ph-/vi- + hash', date: 'Date taken', needed: 'Only when needed', '1080': '1080p (Full HD)', '720': '720p', relaxed: 'Relaxed', normal: 'Normal', strict: 'Strict', each: 'In each video\'s album', one: 'One album for the library' };
const ICON_TOOLS = '<path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18l3 3 6.3-6.3a4 4 0 0 0 5.4-5.4l-2.6 2.6-2.4-.6-.6-2.4z"/>';
ICONS.tools = ICON_TOOLS;

function stateTone(s) { return { done: 'good', undone: 'good', failed: 'bad', cancelled: 'warn', running: 'run', queued: 'run', planning: 'run', undoing: 'run', planned: 'ready', review: 'ready' }[s] || ''; }
function statePill(s) { return `<span class="spill ${stateTone(s)}">${esc(t(TASK_STATE[s] || s))}</span>`; }
function scopeName(tk) {
  if (tk.plugin === 'album-move') return `${esc(tk.library)} → ${esc(tk.params?.dest_label || '')}`;
  if (tk.plugin === 'video-join' && tk.params?.videos?.length) return `${esc(tk.library)} · ${tn(tk.params.videos.length, '1 video', '{n} videos')}`;
  if (tk.params?.scope_albums?.length || tk.params?.scope_items?.length) return `${esc(tk.library)} · ${t('selected')}: ${selLabel(tk.params.scope_albums?.length || 0, tk.params.scope_items?.length || 0)}`;
  return tk.folder ? `${esc(tk.library)} / ${esc(tk.folder)}` : `${esc(tk.library)} · ${t('whole library')}`;
}

async function viewTools() {
  setCrumbs([{ name: t('Admin'), href: '#/admin' }, { name: t('Tools') }]);
  const [pl, tasks] = await Promise.all([api('/api/v1/admin/plugins'), api('/api/v1/admin/tasks')]);
  S.plugins = pl.plugins;
  $('#content').innerHTML = `
  <div class="page-head"><div class="info"><span class="eyebrow">${t('Admin')}</span><h1>${t('Tools')}</h1>
    <span class="muted" style="font-size:13px;max-width:70ch">${t('Run a tool on a library or an album. You get a preview first and nothing changes until you run it. Every change can be undone.')}</span></div>
    <div class="actions"><button class="btn" data-act="tool-reload">${icon('restore')}${t('Reload plugins')}</button></div></div>
  <section style="display:flex;flex-direction:column;gap:12px">
    <h2 class="section">${t('Tools')} <span>${pl.plugins.length}</span></h2>
    <div class="toolcards">${pl.plugins.map(p => `
      <article class="toolcard ${p.error ? 'broken' : ''}">
        <div class="tc-head"><span class="tc-icon">${icon('tools')}</span><div style="min-width:0"><b>${esc(t(p.name))}</b>
          <span class="muted mono" style="font-size:11px">${p.source === 'builtin' ? t('Built in') : t('Your plugin')}${p.version ? ' · v' + esc(p.version) : ''}</span></div></div>
        <p>${p.error ? `<span class="lv bad">${esc(p.error)}</span>` : esc(t(p.description || ''))}</p>
        ${p.error ? '' : `<button class="btn small" data-act="tool-new" data-id="${esc(p.id)}">${t('Use')}…</button>`}
      </article>`).join('')}</div>
    <p class="muted" style="font-size:12px;margin:0">${t('Your own plugins go in')} <span class="mono">${esc(pl.plugins_dir || '/plugins')}</span> ${t('(one folder each, with a plugin.json). See the README.')}</p>
  </section>
  <section style="display:flex;flex-direction:column;gap:12px;margin-top:28px">
    <h2 class="section">${t('Recent tasks')} <span>${tasks.length}</span></h2>
    ${tasks.length ? `<div class="tablewrap"><table class="t">
      <thead><tr><th>${t('Tool')}</th><th>${t('Where')}</th><th>${t('Status')}</th><th style="text-align:right">${t('Changes')}</th><th style="text-align:right">${t('Size')}</th><th>${t('Created')}</th></tr></thead>
      <tbody>${tasks.map(tk => `<tr class="rowlink" data-href="#/task/${tk.id}">
        <td><a href="#/task/${tk.id}"><b>${esc(t(tk.plugin_name))}</b></a> <span class="muted mono" style="font-size:11px">#${tk.id}</span></td>
        <td style="font-size:13px">${scopeName(tk)}</td>
        <td>${statePill(tk.state)}${tk.auto_run ? ` <span class="muted" style="font-size:12px" title="${t('Runs automatically')}">· ${t('auto')}</span>` : ''}</td>
        <td class="num">${tk.state === 'planning' ? '…' : `${nf(tk.done)} / ${nf(tk.total)}${tk.failed ? ` <span class="lv bad">· ${nf(tk.failed)}</span>` : ''}`}</td>
        <td class="num">${tk.bytes_before ? `${fmtSize(tk.bytes_before)} → ${fmtSize(tk.bytes_after)}` : '—'}</td>
        <td class="muted" style="font-size:13px">${timeAgo(tk.created_at)} · ${esc(tk.created_by)}</td></tr>`).join('')}</tbody></table></div>`
      : `<div class="empty-state" style="padding:28px">${t('No tasks yet. Pick a tool above, or long-press an album and choose Tools.')}</div>`}
  </section>`;
  const busy = tasks.some(tk => ['planning', 'queued', 'running', 'undoing'].includes(tk.state));
  clearTimeout(S.toolsTimer);
  if (busy) S.toolsTimer = setTimeout(() => { if (route().parts[0] === 'tools' && !document.querySelector('.modal-bg')) viewTools().catch(() => {}); }, 3000);
}

// "2 albums · 5 items", for tools that run on a selection.
function selLabel(a, n) {
  return [a ? tn(a, '1 album', '{n} albums') : '', n ? tn(n, '1 item', '{n} items') : ''].filter(Boolean).join(' · ');
}

// Pick a tool for one album (from the album long-press bar).
async function chooseTool(folderId, folderName) {
  if (!S.plugins) S.plugins = (await api('/api/v1/admin/plugins')).plugins;
  const ok = S.plugins.filter(p => !p.error);
  const v = await modal(`<h2>${t('Tools for “{name}”', { name: esc(folderName) })}</h2><div class="list">
    ${ok.map(p => `<button data-v="${esc(p.id)}"><span>${icon('tools')} ${esc(t(p.name))}</span></button>`).join('')}</div>
    <div class="acts"><button class="btn" data-v="">${t('Cancel')}</button></div>`);
  if (v) await taskEditor(v, { folderId, folderName });
}

// The settings form for a new task, built from the plugin's parameters.
async function taskEditor(pluginId, preset = {}) {
  if (!S.plugins) S.plugins = (await api('/api/v1/admin/plugins')).plugins;
  const p = S.plugins.find(x => x.id === pluginId); if (!p) return;
  const libs = (await api('/api/v1/libraries')).filter(l => l.root_folder_id);
  const st = { libId: preset.libId || S.ctx?.libId || libs[0]?.id, folderId: preset.folderId || 0, folderName: preset.folderName || '', folders: null, q: '' };
  // Started from a selection: the tool runs on those albums and files only.
  const selScope = (preset.scopeAlbums?.length || preset.scopeItems?.length) ? { albums: preset.scopeAlbums || [], items: preset.scopeItems || [] } : null;
  // Tools that work on several albums (the Album merger): a list of albums and the one to merge into.
  const multi = p.scope === 'albums';
  if (multi) {
    st.albums = (preset.albums || (preset.folderId ? [preset.folderId] : [])).map(id => ({ id, path: id === preset.folderId ? preset.folderName : '' }));
    st.into = st.albums[0]?.id || 0;
    st.picking = !st.albums.length || st.albums.length < 2;
  }
  const vals = {};
  // Text defaults in the user's language (e.g. the "Low quality" album name).
  for (const q of p.params || []) vals[q.key] = q.type === 'text' && typeof q.default === 'string' && /[a-z]/i.test(q.default) ? t(q.default) : q.default;
  let autoRun = !!pref('tool.auto.' + pluginId, false);
  return new Promise(resolve => {
    const bg = document.createElement('div');
    bg.className = 'modal-bg';
    document.body.appendChild(bg);
    let err = '', busy = false;
    const close = v => { bg.remove(); resolve(v); };
    const field = q => {
      const id = 'tp_' + q.key, help = q.help ? `<small class="muted">${esc(t(q.help))}</small>` : '';
      if (q.type === 'bool') return `<label class="inline radio" style="color:var(--text);font-size:14px;align-items:flex-start"><input type="checkbox" id="${id}" data-k="${esc(q.key)}" ${vals[q.key] ? 'checked' : ''}><span>${esc(t(q.label))}${help ? '<br>' + help : ''}</span></label>`;
      if (q.type === 'select') return `<label class="fld" for="${id}">${esc(t(q.label))}<select id="${id}" data-k="${esc(q.key)}">${(q.options || []).map(o => `<option value="${esc(o)}" ${String(vals[q.key]) === o ? 'selected' : ''}>${esc(t(OPT_LABEL[o] || o))}</option>`).join('')}</select>${help}</label>`;
      return `<label class="fld" for="${id}">${esc(t(q.label))}<input id="${id}" data-k="${esc(q.key)}" type="${q.type === 'int' ? 'number' : 'text'}" value="${esc(vals[q.key] ?? '')}">${help}</label>`;
    };
    const whereAlbums = hits => {
      const pathOf = a => a.path || (st.folders || []).find(f => f.id === a.id)?.path || '…';
      const chosen = new Set(st.albums.map(a => a.id));
      const avail = hits.filter(f => !chosen.has(f.id));
      return `<fieldset class="fld"><legend>${t('Albums')}</legend>
        <select id="tp_lib" aria-label="${t('Library')}">${libs.map(l => `<option value="${l.id}" ${l.id === st.libId ? 'selected' : ''}>${esc(l.name)}</option>`).join('')}</select>
        ${st.albums.length ? `<small class="muted">${t('Tick the album to merge into. Files from the others move into it.')}</small>
        <div class="mergelist">${st.albums.map(a => `<div class="pathrow">
          <label class="inline radio" style="flex:1 1 auto;min-width:0;color:var(--text)"><input type="radio" name="tp_into" value="${a.id}" ${a.id === st.into ? 'checked' : ''}>
            <span class="mono" style="font-size:13px">${esc(pathOf(a))}</span></label>
          ${a.id === st.into ? `<span class="tag">${t('Merge into')}</span>` : ''}
          <button type="button" class="btn ghost icon" data-rm="${a.id}" aria-label="${t('Remove')}">${icon('x')}</button></div>`).join('')}</div>` : ''}
        ${st.picking ? `<input type="text" id="tp_q" placeholder="${t('Search albums')}" value="${esc(st.q)}" aria-label="${t('Search albums')}">
          <div class="list picklist" style="max-height:220px">${st.folders === null ? `<p class="muted" style="margin:6px 2px">${t('Loading…')}</p>` :
            avail.map(f => `<button type="button" data-add="${f.id}"><span>${icon('plus')} ${esc(f.path)}</span><span class="muted mono" style="font-size:12px">${nf(f.count)}</span></button>`).join('') || `<p class="muted" style="margin:6px 2px">${t('No album matches.')}</p>`}</div>`
          : `<button type="button" class="btn small" data-x="addalb" style="align-self:flex-start">${icon('plus')}${t('Add albums')}</button>`}
      </fieldset>`;
    };
    const draw = () => {
      const folders = st.folders || [];
      const ql = st.q.toLowerCase();
      const hits = folders.filter(f => !f.root && (!ql || f.path.toLowerCase().includes(ql))).slice(0, 150);
      bg.innerHTML = `<form class="modal libform" role="dialog" aria-modal="true" style="max-width:600px" novalidate>
        <h2>${esc(t(p.name))}</h2>
        <p class="muted" style="margin:0;font-size:13px">${esc(t(p.description || ''))}</p>
        ${multi ? whereAlbums(hits) : selScope ? `<fieldset class="fld"><legend>${t('Where')}</legend>
          <div class="pathrow"><span>${icon('checkbox')} ${esc(libs.find(l => l.id === st.libId)?.name || '')} · ${t('selected')}: ${selLabel(selScope.albums.length, selScope.items.length)}</span></div>
          ${selScope.albums.length ? `<small class="muted">${t('Albums include their sub-albums.')}</small>` : ''}</fieldset>` : `<fieldset class="fld"><legend>${t('Where')}</legend>
          <div class="row" style="gap:10px;flex-wrap:wrap">
            <select id="tp_lib" aria-label="${t('Library')}">${libs.map(l => `<option value="${l.id}" ${l.id === st.libId ? 'selected' : ''}>${esc(l.name)}</option>`).join('')}</select>
            <label class="inline radio"><input type="radio" name="tp_scope" value="lib" ${st.folderId || st.picking ? '' : 'checked'}>${t('Whole library')}</label>
            <label class="inline radio"><input type="radio" name="tp_scope" value="album" ${st.folderId || st.picking ? 'checked' : ''}>${t('One album')}</label>
          </div>
          ${st.folderId ? `<div class="pathrow"><span>${icon('folder')} ${esc(st.folderName)}</span><button type="button" class="btn ghost small" data-x="pick">${t('Change')}</button></div>
            <small class="muted">${t('Includes its sub-albums.')}</small>` : ''}
          ${!st.folderId && st.picking ? `<input type="text" id="tp_q" placeholder="${t('Search albums')}" value="${esc(st.q)}" aria-label="${t('Search albums')}">
            <div class="list picklist" style="max-height:220px">${st.folders === null ? `<p class="muted" style="margin:6px 2px">${t('Loading…')}</p>` :
              hits.map(f => `<button type="button" data-f="${f.id}"><span>${icon('folder')} ${esc(f.path)}</span><span class="muted mono" style="font-size:12px">${nf(f.count)}</span></button>`).join('') || `<p class="muted" style="margin:6px 2px">${t('No album matches.')}</p>`}</div>` : ''}
        </fieldset>`}
        ${(p.params || []).length ? `<fieldset class="fld"><legend>${t('Settings')}</legend><div style="display:flex;flex-direction:column;gap:12px">${p.params.map(field).join('')}</div></fieldset>` : ''}
        <fieldset class="fld"><legend>${t('Approval')}</legend>
          <label class="inline radio" style="color:var(--text);font-size:14px;align-items:flex-start"><input type="radio" name="tp_auto" value="0" ${autoRun ? '' : 'checked'}>
            <span>${t('Ask me first')}<br><small class="muted">${t('Make the plan, show the preview, and wait until you press Run.')}</small></span></label>
          <label class="inline radio" style="color:var(--text);font-size:14px;align-items:flex-start"><input type="radio" name="tp_auto" value="1" ${autoRun ? 'checked' : ''}>
            <span>${t('Run automatically')}<br><small class="muted">${t('Starts as soon as the plan is ready. For big libraries, ideally after a volume snapshot. The plan and Undo are still kept.')}</small></span></label>
        </fieldset>
        <div class="formerr" role="alert">${esc(err)}</div>
        <div class="acts"><button type="button" class="btn" data-x="cancel">${t('Cancel')}</button>
          <button type="submit" class="btn primary" ${busy ? 'disabled' : ''}>${autoRun ? t('Plan and run') : t('Make the plan')}</button></div>
      </form>`;
    };
    const read = () => {
      const ar = bg.querySelector('[name=tp_auto]:checked'); if (ar) autoRun = ar.value === '1';
      $$('[data-k]', bg).forEach(el => {
        const q = p.params.find(x => x.key === el.dataset.k);
        vals[q.key] = q.type === 'bool' ? el.checked : q.type === 'int' ? (parseInt(el.value, 10) || 0) : el.value;
      });
    };
    const loadFolders = async () => {
      st.folders = null; draw();
      try { st.folders = (await api(`/api/v1/libraries/${st.libId}/folders`)).sort((a, b) => a.path.localeCompare(b.path, undefined, { numeric: true })); }
      catch (e) { st.folders = []; err = e.message; }
      draw(); autoFocus($('#tp_q', bg));
    };
    bg.addEventListener('change', e => {
      read();
      if (e.target.name === 'tp_auto') { draw(); return; }
      if (e.target.id === 'tp_lib') {
        st.libId = +e.target.value; st.folderId = 0; st.folderName = ''; st.folders = null; st.picking = false;
        if (multi) { st.albums = []; st.into = 0; st.picking = true; loadFolders(); return; }
        draw();
      }
      if (e.target.name === 'tp_into') { st.into = +e.target.value; draw(); return; }
      if (e.target.name === 'tp_scope') {
        if (e.target.value === 'lib') { st.folderId = 0; st.picking = false; draw(); }
        else { st.picking = true; st.folderId = 0; loadFolders(); }
      }
    });
    bg.addEventListener('input', e => { if (e.target.id === 'tp_q') { read(); st.q = e.target.value; const pos = e.target.selectionStart; draw(); const q = $('#tp_q', bg); q.focus(); q.setSelectionRange(pos, pos); } });
    bg.addEventListener('click', e => {
      if (e.target === bg || e.target.closest('[data-x=cancel]')) return close(null);
      const add = e.target.closest('[data-add]');
      if (add) { read(); const x = st.folders.find(y => y.id === +add.dataset.add); st.albums.push({ id: x.id, path: x.path }); if (!st.into) st.into = x.id; st.q = ''; draw(); autoFocus($('#tp_q', bg)); return; }
      const rm = e.target.closest('[data-rm]');
      if (rm) { read(); st.albums = st.albums.filter(a => a.id !== +rm.dataset.rm); if (st.into === +rm.dataset.rm) st.into = st.albums[0]?.id || 0; draw(); return; }
      if (e.target.closest('[data-x=addalb]')) { read(); st.picking = true; if (st.folders === null) loadFolders(); else { draw(); autoFocus($('#tp_q', bg)); } return; }
      const f = e.target.closest('[data-f]');
      if (f) { read(); const x = st.folders.find(y => y.id === +f.dataset.f); st.folderId = x.id; st.folderName = x.path; st.picking = false; draw(); return; }
      if (e.target.closest('[data-x=pick]')) { read(); st.folderId = 0; st.picking = true; loadFolders(); }
    });
    bg.addEventListener('submit', async e => {
      e.preventDefault(); read();
      busy = true; err = ''; draw();
      try {
        setPref('tool.auto.' + p.id, autoRun);
        if (multi && st.albums.length < 2) throw new Error(t('Choose at least two albums.'));
        const body = multi
          ? { plugin: p.id, library_id: st.libId, folder_id: st.into, params: { ...vals, albums: st.albums.map(a => a.id) }, auto_run: autoRun }
          : selScope ? { plugin: p.id, library_id: st.libId, folder_id: 0, params: { ...vals, scope_albums: selScope.albums, scope_items: selScope.items }, auto_run: autoRun }
          : { plugin: p.id, library_id: st.libId, folder_id: st.folderId || 0, params: vals, auto_run: autoRun };
        const r = await api('/api/v1/admin/tasks', { method: 'POST', body });
        close(r.id); go('#/task/' + r.id);
      } catch (er) { busy = false; err = er.message; draw(); }
    });
    draw();
    if (multi) loadFolders();
  });
}

async function viewTask(id) {
  const r0 = route();
  const filter = r0.q.get('state') || '';
  const page = Math.max(1, +r0.q.get('page') || 1);
  const d = await api(`/api/v1/admin/tasks/${id}?page=${page}${filter ? '&state=' + filter : ''}`);
  const tk = d.task, c = d.counts, live = tk.live || {};
  S.task = { id, d };
  setCrumbs([{ name: t('Admin'), href: '#/admin' }, { name: t('Tools'), href: '#/tools' }, { name: '#' + id }]);
  const pending = (c.pending || 0) + (c.committing || 0);
  const doneN = (c.done || 0) + (c.skipped || 0);
  const saved = tk.bytes_before - tk.bytes_after;
  let banner = '';
  switch (tk.state) {
    case 'planning': banner = `<div class="tbanner run"><b>${t('Making the plan…')}</b> ${live.total ? t('{n} of {total} files checked', { n: nf(live.planned), total: nf(live.total) }) : ''}${tk.auto_run ? ' · ' + t('it starts by itself when ready') : ''}
      <button class="btn small" data-act="task-cancel">${t('Cancel')}</button></div>`; break;
    case 'planned': banner = tk.total ? `<div class="tbanner ready"><span><b>${t('Nothing has changed yet.')}</b> ${t('Check the list, untick anything you want to leave out, then run it.')}</span>
      <span class="row" style="gap:8px"><button class="btn primary" data-act="task-run" ${pending ? '' : 'disabled'}>${icon('play')}${tn(pending, 'Run 1 change', 'Run {n} changes')}</button>
      <button class="btn" data-act="task-cancel">${t('Discard')}</button></span></div>`
      : `<div class="tbanner good"><b>${t('Nothing to change.')}</b> ${t('Everything in this scope already matches the settings.')}</div>`; break;
    case 'queued': banner = `<div class="tbanner run"><b>${t('Waiting to start…')}</b> ${t('Another task or a scan of this library is running.')} <button class="btn small" data-act="task-cancel">${t('Cancel')}</button></div>`; break;
    case 'running': {
      const pct = tk.total ? Math.round((tk.done + tk.failed) / tk.total * 100) : 0;
      banner = `<div class="tbanner run" style="flex-direction:column;align-items:stretch">
        <div class="row" style="justify-content:space-between;gap:10px"><b>${t('Running')} · ${nf(tk.done + tk.failed)} / ${nf(tk.total)}</b><button class="btn small" data-act="task-cancel">${t('Stop')}</button></div>
        <div class="bar" style="height:8px"><div style="width:${pct}%"></div></div>
        ${live.current ? `<span class="muted mono" style="font-size:12px;overflow-wrap:anywhere">${esc(live.current)}${live.pct ? ` · ${Math.round(live.pct)}%` : ''}</span>` : ''}</div>`; break;
    }
    case 'done': banner = `<div class="tbanner good"><span><b>${t('Finished.')}</b> ${tn(doneN, '1 change made', '{n} changes made')}${tk.failed ? ', ' + tn(tk.failed, '1 failed', '{n} failed') : ''}.${saved > 0 ? ' ' + t('{size} saved.', { size: fmtSize(saved) }) : ''}</span>
      <span class="row" style="gap:8px">${tk.failed ? `<button class="btn" data-act="task-filter" data-v="failed">${t('Show failures')}</button>` : ''}<button class="btn" data-act="task-undo">${icon('restore')}${t('Undo')}</button></span></div>`; break;
    case 'failed': case 'cancelled': banner = `<div class="tbanner ${tk.state === 'failed' ? 'bad' : 'warn'}"><span><b>${t(TASK_STATE[tk.state])}.</b> ${esc(t(tk.message || ''))} ${doneN ? tn(doneN, '1 change was made.', '{n} changes were made.') : ''}</span>
      <span class="row" style="gap:8px">${pending ? `<button class="btn primary" data-act="task-run">${tn(pending, 'Run the last change', 'Run the {n} left')}</button>` : ''}${c.done ? `<button class="btn" data-act="task-undo">${icon('restore')}${t('Undo')}</button>` : ''}</span></div>`; break;
    case 'review': banner = `<div class="tbanner ready"><span><b>${tn(c.review || 0, '1 joined video waits for you.', '{n} joined videos wait for you.')}</b> ${t('Play each one, then approve it (it takes the place of the parts) or reject it (the parts stay as they are).')}</span>
      <span class="row" style="gap:8px"><button class="btn primary" data-act="review-all" data-v="approve">${icon('check')}${t('Approve all')}</button><button class="btn" data-act="review-all" data-v="reject">${icon('x')}${t('Reject all')}</button></span></div>`; break;
    case 'undoing': banner = `<div class="tbanner run"><b>${t('Undoing…')}</b></div>`; break;
    case 'undone': banner = `<div class="tbanner good"><b>${t('Undone.')}</b> ${t('Everything is back as it was.')} ${tk.message ? esc(t(tk.message)) : ''}</div>`; break;
  }
  const chipList = [['', t('All'), tk.total], ...Object.keys(ACT_STATE).filter(k => c[k]).map(k => [k, t(ACT_STATE[k]), c[k]])];
  const canTick = tk.state === 'planned';
  const pages = Math.max(1, Math.ceil(d.count / d.size));
  if (!S.plugins) { try { S.plugins = (await api('/api/v1/admin/plugins')).plugins; } catch { S.plugins = []; } }
  const pdef = (S.plugins.find(x => x.id === tk.plugin) || {}).params || [];
  // The settings it ran with, in the form's words. Switched-off options and empty fields are left out.
  const params = pdef.map(q => {
    const v = (tk.params || {})[q.key];
    if (v === undefined || v === false || v === '') return '';
    const val = v === true ? '' : `: ${esc(t(OPT_LABEL[String(v)] || String(v)))}`;
    return `<span class="tag">${esc(t(q.label))}${val}</span>`;
  }).join('');
  $('#content').innerHTML = `
  <div class="page-head"><div class="info"><span class="eyebrow">${esc(t(tk.plugin_name))} · #${tk.id}</span><h1>${scopeName(tk)}</h1>
    <div class="meta">${statePill(tk.state)}${tk.auto_run ? `<span class="spill">${t('Runs automatically')}</span>` : ''}<span class="sep">·</span><span>${t('by {name}', { name: esc(tk.created_by) })}, ${timeAgo(tk.created_at)}</span></div>
    ${params ? `<div class="tags">${params}</div>` : ''}</div>
    <div class="actions">${['planning', 'queued', 'running', 'undoing'].includes(tk.state) ? '' : `<button class="btn ghost" data-act="task-delete" title="${t('Removes this record only; no files are touched.')}">${icon('trash')}<span class="lbl">${t('Remove from list')}</span></button>`}</div></div>
  ${banner}
  <div class="kpis" style="margin-top:16px">
    <div class="kpi"><span class="k">${t('Changes')}</span><span class="v">${nf(tk.total)}</span></div>
    <div class="kpi"><span class="k">${t('Changes made')}</span><span class="v">${nf(doneN)}</span></div>
    <div class="kpi"><span class="k">${t('Failed')}</span><span class="v ${tk.failed ? 'lv bad' : ''}">${nf(tk.failed)}</span></div>
    <div class="kpi"><span class="k">${tk.state === 'planned' ? t('Size (estimate)') : t('Size')}</span><span class="v" style="font-size:18px">${fmtSize(tk.bytes_before)} → ${fmtSize(tk.bytes_after)}</span></div>
  </div>
  ${tk.total ? `<div class="toolbar"><div class="chips" role="group" aria-label="${t('Filter by status')}">${chipList.map(([k, l, n]) => `<button class="chip" data-act="task-filter" data-v="${k}" aria-pressed="${k === filter}">${esc(l)}<span class="c">${nf(n)}</span></button>`).join('')}</div>
    ${canTick ? `<div class="tools"><button class="btn small ghost" data-act="task-tick" data-v="1">${t('Tick all')}</button><button class="btn small ghost" data-act="task-tick" data-v="0">${t('Untick all')}</button></div>` : ''}</div>
  <div class="tablewrap" style="margin-top:12px"><table class="t acttable">
    <thead><tr>${canTick ? `<th style="width:44px"><span class="sr-only">${t('Include')}</span></th>` : ''}<th>${t('Action')}</th><th>${t('Before')}</th><th>${t('After')}</th><th style="text-align:right">${t('Size')}</th><th>${t('Status')}</th></tr></thead>
    <tbody>${d.actions.map(a => `<tr class="${a.state === 'excluded' ? 'off' : ''}">
      ${canTick ? `<td><input type="checkbox" data-chg="task-include" data-id="${a.id}" ${a.state === 'excluded' ? '' : 'checked'} aria-label="${t('Include this change')}"></td>` : ''}
      <td style="white-space:nowrap;font-size:13px">${esc(t(TASK_KIND[a.kind] || a.kind))}${Array.isArray(a.why) && a.media_id ? `<div class="row reviewbtns"><button class="btn small" data-act="qplay" data-id="${a.id}">${icon('play')}${t('Play')}</button></div>` : ''}${a.state === 'review' ? `<div class="row reviewbtns"><button class="btn small" data-act="review-play" data-id="${a.id}">${icon('play')}${t('Play')}</button><button class="btn small primary" data-act="review-one" data-v="approve" data-id="${a.id}" aria-label="${t('Approve')}">${icon('check')}<span class="lbl">${t('Approve')}</span></button><button class="btn small" data-act="review-one" data-v="reject" data-id="${a.id}" aria-label="${t('Reject')}">${icon('x')}<span class="lbl">${t('Reject')}</span></button></div>` : ''}</td>
      <td class="path">${esc(a.before)}</td>
      <td class="path" style="color:var(--text)">${esc(a.after)}${Array.isArray(a.why) ? qualityNote(a) : ''}</td>
      <td class="num">${a.size_before ? (a.size_after && a.size_after !== a.size_before ? `${fmtSize(a.size_before)} → ${fmtSize(a.size_after)}` : fmtSize(a.size_before)) : ''}</td>
      <td style="font-size:13px"><span class="astate ${a.state}">${esc(t(ACT_STATE[a.state] || a.state))}</span>${a.error ? `<div class="muted" style="font-size:12px;max-width:40ch">${esc(t(a.error))}</div>` : ''}
</td></tr>`).join('')}</tbody></table></div>
  ${pages > 1 ? `<nav class="pager"><span class="muted" style="font-size:13px">${t('{n} of {total}', { n: `${nf((page - 1) * d.size + 1)}–${nf(Math.min(d.count, page * d.size))}`, total: nf(d.count) })}</span>
    <div class="pages"><button class="pg" data-act="task-page" data-v="${page - 1}" ${page <= 1 ? 'disabled' : ''} aria-label="${t('Previous page')}">‹</button>
    <button class="pg" data-act="task-page" data-v="${page + 1}" ${page >= pages ? 'disabled' : ''} aria-label="${t('Next page')}">›</button></div></nav>` : ''}` : ''}`;
  clearTimeout(S.taskTimer);
  if (['planning', 'queued', 'running', 'undoing'].includes(tk.state)) {
    S.taskTimer = setTimeout(() => { if (route().parts[0] === 'task' && +route().parts[1] === id) viewTask(id).catch(() => {}); }, 2000);
  }
}

// Low-quality video finder: why a video was picked, and what was measured.
const QUALITY_WHY = { lowres: 'Low resolution', bits: 'Few bits for its size', blocky: 'Blocky', soft: 'Blurry or enlarged' };
function qualityNote(a) {
  const f = a.facts || {};
  const why = (a.why || []).map(k => `<span class="qtag">${esc(t(QUALITY_WHY[k] || k))}</span>`).join('');
  const facts = [
    f.w ? `${f.w}×${f.h}` : '',
    f.mbps ? `${String(f.mbps).replace('.', t('.'))} Mbps` : '',
    f.detail ? t('real detail ~{n}p', { n: f.detail }) : '',
    f.blocks ? t('blocks {n}', { n: String(f.blocks).replace('.', t('.')) }) : '',
    f.codec || ''].filter(Boolean).join(' · ');
  return `<div class="qwhy">${why}</div>${facts ? `<div class="muted qfacts">${esc(facts)}</div>` : ''}`;
}

// Joined videos waiting for approval: play, approve (replaces the parts) or reject (keeps them).
async function reviewDecide(aid, verb) {
  const id = S.task?.id; if (!id) return;
  if (aid === 0 && !await confirmBox(verb === 'approve' ? t('Approve all joined videos?') : t('Reject all joined videos?'),
    verb === 'approve' ? t('Each joined video takes the place of its parts; the parts go to the bin.') : t('The joined videos are thrown away; the parts stay as they are.'), verb === 'approve' ? t('Approve all') : t('Reject all'))) return;
  try {
    const r = await api(`/api/v1/admin/tasks/${id}/actions/${aid}/${verb}`, { method: 'POST' });
    if (r.failed?.length) toast(r.failed[0]);
    else toast(verb === 'approve' ? tn(r.done, '1 video joined', '{n} videos joined') + (r.convert ? ' · ' + t('converting for browsers in a new task') : '') : tn(r.done, 'Parts kept for 1 video', 'Parts kept for {n} videos'));
  } catch (er) { toast(er.message); }
  await viewTask(id);
}
function reviewPlay(aid) {
  const id = S.task?.id; const a = S.task?.d.actions.find(x => x.id === aid); if (!id || !a) return;
  return new Promise(resolve => {
    const bg = document.createElement('div');
    bg.className = 'modal-bg';
    bg.innerHTML = `<div class="modal reviewmodal" role="dialog" aria-modal="true">
      <h2>${esc(a.after)}</h2>
      <p class="muted mono" style="margin:0;font-size:12px;overflow-wrap:anywhere">${esc(a.before)}</p>
      <div class="reviewstage"></div>
      <p class="muted" style="margin:0;font-size:12px">${t('Files your browser can\'t play are converted while you watch (3 Mbps).')}</p>
      <div class="acts"><button class="btn" data-x="close">${t('Close')}</button>
        <button class="btn" data-x="reject">${icon('x')}${t('Reject')}</button>
        <button class="btn primary" data-x="approve">${icon('check')}${t('Approve')}</button></div></div>`;
    document.body.appendChild(bg);
    const v = {};
    mountPlayer($('.reviewstage', bg), { id: -aid, base: `/api/v1/admin/tasks/${id}/actions/${aid}`, direct_playable: true, duration: a.duration || 0 }, v);
    const close = async x => { try { v.cleanup?.(); } catch {} bg.remove(); if (x) await reviewDecide(aid, x); resolve(); };
    bg.addEventListener('click', e => {
      if (e.target === bg || e.target.closest('[data-x=close]')) return close();
      const x = e.target.closest('[data-x]'); if (x) close(x.dataset.x);
    });
  });
}

async function taskCommand(cmd) {
  const id = S.task?.id; if (!id) return;
  if (cmd === 'undo' && !await confirmBox(t('Undo this task?'), t('Every change it made is reversed: names and albums go back, and replaced originals come back from the bin.'), t('Undo'))) return;
  if (cmd === 'run' && /optimizer$/.test(S.task.d.task.plugin) && !await confirmBox(t('Run this task?'), t(S.task.d.task.plugin === 'photo-optimizer' ? 'Originals are moved to the bin, so you can undo until the bin is emptied.' : 'Originals are moved to the bin, so you can undo until the bin is emptied. Video re-encoding can take a long time; you can close this page.'), t('Run'))) return;
  await api(`/api/v1/admin/tasks/${id}/${cmd}`, { method: 'POST' });
  if (cmd === 'cancel' && S.task.d.task.state === 'planned') { go('#/tools'); return; }
  await viewTask(id);
}

// ---------------------------------------------------------------- language choice
function langOptions(cur) {
  return [['', t('Automatic ({lang})', { lang: LANGS[detectLang()].replace(/ \(.*\)$/, '') })], ...Object.entries(LANGS)]
    .map(([k, l]) => `<option value="${k}" ${k === cur ? 'selected' : ''}>${esc(l)}</option>`).join('');
}
async function saveLanguage(choice) {
  try { S.me = await api('/api/v1/me/prefs', { method: 'PUT', body: { lang: choice } }); }
  catch (er) { toast(er.message); return; }
  setPref('lang', choice);
  setLang(choice);
  S.shell = false;
  await render();
  toast(t('Language: {lang}', { lang: LANGS[LANG] }));
}
async function chooseLanguage() {
  const cur = S.me.lang || '';
  const opts = [['', t('Automatic'), t('Follows this browser: {lang}', { lang: LANGS[detectLang()] })], ['en-GB', LANGS['en-GB'], 'English'], ['pt-PT', LANGS['pt-PT'], 'Português']];
  const v = await modal(`<h2>${t('Language')}</h2><div class="list">
    ${opts.map(([k, l, d]) => `<button data-v="lang:${k}" aria-pressed="${k === cur}"><span>${esc(l)}<br><small class="muted">${esc(d)}</small></span>${k === cur ? icon('check') : ''}</button>`).join('')}
    </div><div class="acts"><button class="btn" data-v="">${t('Close')}</button></div>`);
  if (v && v.startsWith('lang:')) await saveLanguage(v.slice(5));
}

// ---------------------------------------------------------------- system
function fmtUptime(s) { const d = Math.floor(s / 86400), h = Math.floor((s % 86400) / 3600), m = Math.floor((s % 3600) / 60); return d ? `${d}d ${h}h` : h ? `${h}h ${m}m` : `${m}m`; }
function msClass(ms, good, ok) { return ms == null ? '' : ms <= good ? 'good' : ms <= ok ? 'warn' : 'bad'; }
function msCell(ms, good = 150, ok = 600) { return ms ? `<b class="lv ${msClass(ms, good, ok)}">${ms < 10 ? ms.toFixed(1) : Math.round(ms)} ms</b>` : '<span class="muted">—</span>'; }

async function viewSystem() {
  setCrumbs([{ name: t('Admin'), href: '#/admin' }, { name: t('System') }]);
  $('#content').innerHTML = `
  <div class="page-head"><div class="info"><span class="eyebrow">${t('Admin')}</span><h1>${t('System &amp; performance')}</h1>
    <span class="muted" style="font-size:13px">${t('Live numbers, refreshed every 5 seconds. Response times cover the last 15 minutes.')}</span></div>
    <div class="actions"><button class="btn" data-act="disktest">${icon('gauge')}${t('Test disk read speed')}</button></div></div>
  <div id="sysbody"><div class="skeleton" style="height:200px;border-radius:14px"></div></div>`;
  await refreshSystem();
  clearInterval(S.sysTimer);
  S.sysTimer = setInterval(() => { if (route().parts[0] === 'system' && !document.hidden) refreshSystem(); else if (route().parts[0] !== 'system') clearInterval(S.sysTimer); }, 5000);
}

async function refreshSystem() {
  let d;
  try { d = await api('/api/v1/admin/system'); } catch (e) { return; }
  const el = $('#sysbody'); if (!el) return;
  const rq = d.requests, db = d.database, sv = d.server, ix = d.index;
  const tile = (label, value, sub = '') => `<div class="kpi"><span class="k">${label}</span><span class="v">${value}</span>${sub ? `<span class="s">${sub}</span>` : ''}</div>`;
  const timingRow = (name, t, good, ok) => `<tr><td>${name}</td><td class="num">${msCell(t.avg_ms, good, ok)}</td><td class="num">${msCell(t.p50_ms, good, ok)}</td><td class="num">${msCell(t.p95_ms, good * 2, ok * 2)}</td><td class="num">${nf(t.per_minute)}</td><td class="num">${nf(t.window)}</td><td class="num ${t.errors ? 'lv bad' : ''}">${nf(t.errors)}</td></tr>`;
  const memLimit = sv.container_mem_limit ? ' ' + t('of {size}', { size: fmtSize(sv.container_mem_limit) }) : '';
  el.innerHTML = `
  <div class="kpis">
    ${tile(t('API response (avg)'), msCell(rq.api.avg_ms), `p95 ${rq.api.p95_ms ? Math.round(rq.api.p95_ms) + ' ms' : '—'} · ${nf(rq.api.per_minute)}/min`)}
    ${tile(t('Database ping'), msCell(db.ping_ms, 5, 25), `${t('avg')} ${db.ping.avg_ms ? db.ping.avg_ms + ' ms' : '—'} · 15 min`)}
    ${tile(t('Database size'), fmtSize(db.size), `${t('cache hit')} ${db.cache_hit_pct ?? '—'}%`)}
    ${tile(t('Thumbnails (avg)'), msCell(rq.thumbs.avg_ms, 40, 250), `${nf(rq.thumbs.per_minute)}/min`)}
    ${tile(t('Memory'), fmtSize(sv.container_mem || sv.go_sys), sv.container_mem ? `${t('container')}${memLimit}` : t('app process'))}
    ${tile(t('Load'), sv.load ? sv.load[0] : '—', `${sv.cpus} CPU · 1/5/15 min ${sv.load ? sv.load.join(' / ') : ''}`)}
    ${tile(t('Transcodes'), `${sv.transcodes} / ${sv.max_transcodes}`, esc(sv.hwaccel))}
    ${tile(t('Uptime'), fmtUptime(d.uptime_s), 'Phos ' + esc(d.version))}
  </div>
  <div class="cols">
    <section class="panel"><h2>${t('Response times')}</h2>
      <div class="tablewrap" style="border:0;background:none"><table class="t"><thead><tr><th></th><th style="text-align:right">${t('Avg')}</th><th style="text-align:right">${t('Median')}</th><th style="text-align:right">p95</th><th style="text-align:right">/min</th><th style="text-align:right">${t('Samples')}</th><th style="text-align:right">${t('Errors')}</th></tr></thead>
      <tbody>${timingRow(t('Pages &amp; API'), rq.api, 150, 600)}${timingRow(t('Thumbnails'), rq.thumbs, 40, 250)}${timingRow(t('DB ping'), db.ping, 5, 25)}</tbody></table></div>
      <p class="muted" style="margin:0;font-size:12px">${t('p95 = 95% of requests were faster than this. Green / amber / red mark fast / OK / slow. Thumbnails being created on the fly show up as slow ones.')}</p>
    </section>
    <section class="panel"><h2>${t('Database')} <span class="muted mono" style="font-size:12px">PostgreSQL ${esc(db.version || '')}</span></h2>
      <dl class="stats">
        <div><dt>${t('Size on disk')}</dt><dd>${fmtSize(db.size)}</dd></div>
        <div><dt>${t('Cache hit')}</dt><dd class="lv ${db.cache_hit_pct >= 99 ? 'good' : db.cache_hit_pct >= 95 ? 'warn' : 'bad'}">${db.cache_hit_pct ?? '—'}%</dd></div>
        <div><dt>${t('Connections')}</dt><dd>${db.connections} <span class="muted" style="font-size:12px">(${t('{n} busy', { n: db.pool_in_use })})</span></dd></div>
        <div><dt>${t('Waited for pool')}</dt><dd>${nf(db.pool_wait_count)}</dd></div>
      </dl>
      <table class="t" style="font-size:13px"><thead><tr><th>${t('Table')}</th><th style="text-align:right">${t('Rows')}</th><th style="text-align:right">${t('Size')}</th></tr></thead>
      <tbody>${db.tables.map(t => `<tr><td class="mono" style="font-size:12px">${esc(t.name)}</td><td class="num">${nf(t.rows)}</td><td class="num">${fmtSize(t.size)}</td></tr>`).join('')}</tbody></table>
    </section>
  </div>
  <div class="cols">
    <section class="panel"><h2>${t('Disks')}</h2>
      ${d.disks.map(k => `<div class="disk">
        <div class="row"><b>${esc(t(k.label))}</b><span class="mono muted" style="font-size:12px">${esc(k.path)}</span></div>
        ${k.ok ? `<div class="bar" style="height:8px"><div style="width:${k.used_pct}%;background:${k.used_pct > 90 ? 'var(--danger)' : k.used_pct > 75 ? 'var(--accent)' : 'var(--ok)'}"></div></div>
        <div class="row muted" style="font-size:12px"><span>${t('{size} used', { size: fmtSize(k.used) })} · ${k.used_pct}%</span><span>${t('{free} free of {total}', { free: fmtSize(k.free), total: fmtSize(k.total) })}</span></div>` : `<span class="lv bad">${t('not available')}</span>`}
      </div>`).join('')}
      <div class="disk"><div class="row"><b>${t('Thumbnail cache')}</b><span>${d.thumbnails.files ? `${tn(d.thumbnails.files, '1 file', '{n} files')} · ${fmtSize(d.thumbnails.bytes)}${d.thumbnails.files ? ` · ${t('avg')} ${fmtSize(d.thumbnails.bytes / d.thumbnails.files)}` : ''}` : `<span class="muted">${t('measuring…')}</span>`}</span></div>
        <div class="row muted" style="font-size:12px"><span>${t('New thumbnails: {fmt} {size} px, quality {q}', { fmt: esc((d.thumbnails.format || 'jpeg').toUpperCase()), size: d.thumbnails.size, q: d.thumbnails.quality })}</span>
        <button class="btn small" data-act="rebuildthumbs">${t('Rebuild all thumbnails')}</button></div></div>
      <div id="disktest" class="muted" style="font-size:13px"></div>
    </section>
    <section class="panel"><h2>${t('Index')}</h2>
      <dl class="stats">
        <div><dt>${t('Photos')}</dt><dd>${nf(ix.photos)}</dd></div>
        <div><dt>${t('Videos')}</dt><dd>${nf(ix.videos)}</dd></div>
        <div><dt>${t('Albums')}</dt><dd>${nf(ix.folders)}</dd></div>
        <div><dt>${t('Thumbnails waiting')}</dt><dd>${nf(ix.thumbs_pending)}</dd></div>
        <div><dt>${t('Damaged files')}</dt><dd class="${ix.thumbs_failed ? 'lv warn' : ''}">${nf(ix.thumbs_failed)}</dd></div>
        <div><dt>${t('App memory')}</dt><dd>${fmtSize(sv.go_heap)}</dd></div>
      </dl>
    </section>
  </div>`;
  if (S.lastDiskTest) $('#disktest').innerHTML = S.lastDiskTest;
}

// ---------------------------------------------------------------- trash
async function viewTrash() {
  setCrumbs([{ name: t('Admin') }, { name: t('Bin') }]);
  const rows = await api('/api/v1/trash');
  $('#content').innerHTML = `
  <div class="page-head"><div class="info"><span class="eyebrow">${t('Admin')}</span><h1>${t('Bin')}</h1>
    <span class="muted" style="font-size:13px">${t('Deleted files sit in each library\'s <span class="mono">.trash</span> folder and are removed for good after {days} days.', { days: S.me.trash_days })}</span></div>
    <div class="actions">${rows.length ? `<button class="btn danger" data-act="trash-empty">${icon('trash')}${t('Empty bin')}</button>` : ''}</div></div>
  <div id="trashbar"></div>
  ${rows.length ? `<div class="tablewrap"><table class="t" id="trash">
    <thead><tr><th style="width:44px"><input type="checkbox" data-chg="trash-all" aria-label="${t('Select all')}"></th><th></th><th>${t('Name')}</th><th>${t('Library / folder')}</th><th>${t('Deleted')}</th><th style="text-align:right">${t('Size')}</th><th>${t('Left')}</th></tr></thead>
    <tbody>${rows.map(r => `<tr data-id="${r.id}">
      <td><input type="checkbox" data-act="trash-toggle" aria-label="${t('Select {name}', { name: esc(r.name) })}"></td>
      <td style="width:64px">${r.thumb ? `<img src="/api/v1/trash/${r.id}/thumb" alt="" style="width:48px;height:48px;object-fit:cover;border-radius:6px;display:block">` : (r.kind === 'album' ? `<span class="binalbum">${icon('folder')}</span>` : '')}</td>
      <td class="mono" style="font-size:12px">${r.kind === 'album' ? `<b style="font-family:var(--font, inherit)">${icon('folder', 'style="width:14px;height:14px;vertical-align:-2px"')} ${esc(r.name)}</b><div class="muted">${t('Album')} · ${tn(r.items, '1 item', '{n} items')}</div>` : esc(r.name)}</td>
      <td><div>${esc(r.library)}</div><div class="muted mono" style="font-size:11px">${esc(r.path)}</div></td>
      <td class="muted">${timeAgo(r.deleted_at)} · ${esc(r.deleted_by)}</td>
      <td class="num">${fmtSize(r.size)}</td><td>${tn(r.days_left, '1 day', '{n} days')}</td></tr>`).join('')}</tbody></table></div>`
    : `<div class="empty-state">${t('The bin is empty.')}</div>`}`;
}
function selectedTrash() { return $$('#trash tbody tr.sel').map(tr => +tr.dataset.id); }
function updateTrashBar() {
  const n = selectedTrash().length; const el = $('#trashbar'); if (!el) return;
  el.innerHTML = n ? `<div class="selbar"><span class="n">${tn(n, '1 selected', '{n} selected')}</span><span class="spacer"></span>
    <button class="btn small" data-act="trash-restore">${icon('restore')}${t('Restore')}</button>
    <button class="btn danger small" data-act="trash-purge">${icon('trash')}${t('Delete forever')}</button></div>` : '';
}
async function trashAction(kind) {
  if (kind === 'restore') {
    const r = await api('/api/v1/trash/restore', { method: 'POST', body: { ids: selectedTrash() } });
    toast(r.failed?.length ? t('Restored {n}, {f} failed: {why}', { n: r.restored, f: r.failed.length, why: r.failed[0] }) : t('Restored {n}', { n: r.restored }));
  } else if (kind === 'purge') {
    const ids = selectedTrash();
    if (!await confirmBox(tn(ids.length, 'Delete 1 file forever?', 'Delete {n} files forever?'), t('These files are removed from disk. This cannot be undone.'), t('Delete forever'), true)) return;
    const r = await api('/api/v1/trash/empty', { method: 'POST', body: { ids } }); toast(t('Removed {n}', { n: r.removed }));
  } else {
    if (!await confirmBox(t('Empty the bin?'), t('Every file in the bin is removed from disk. This cannot be undone.'), t('Empty bin'), true)) return;
    const r = await api('/api/v1/trash/empty', { method: 'POST', body: { all: true } }); toast(t('Removed {n}', { n: r.removed }));
  }
  render();
}

// ---------------------------------------------------------------- boot
document.addEventListener('error', e => {
  const img = e.target;
  if (img.tagName === 'IMG' && img.src.includes('/thumb') && !img.dataset.failed) {
    img.dataset.failed = '1';
    img.style.visibility = 'hidden';
  }
}, true);
window.addEventListener('hashchange', render);
render().then(() => setTimeout(pollScan, 1500));
})();
