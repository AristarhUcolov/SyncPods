// Case-open card, shown in a small always-on-top window (like the iPhone
// sheet that appears when AirPods are opened nearby).

import * as art from './art.js';

const TOKEN = document.querySelector('meta[name="sp-token"]').content;
const AUTO_CLOSE_MS = 14000;
let meta = null;
let lang = 'en';
let info = null;
let state = null;
let closeTimer = 0;

async function api(path, body) {
  const opt = { headers: { 'X-SyncPods-Token': TOKEN } };
  if (body !== undefined) {
    opt.method = 'POST';
    opt.headers['Content-Type'] = 'application/json';
    opt.body = JSON.stringify(body);
  }
  return (await fetch(path, opt)).json();
}

function t(key, vars) {
  const d = meta?.i18n || {};
  let s = d[lang]?.[key] ?? d.en?.[key] ?? key;
  if (vars) for (const [k, v] of Object.entries(vars)) s = s.split('{' + k + '}').join(String(v));
  return s;
}

function h(tag, props, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k === 'text') el.textContent = v;
    else if (k === 'html') el.innerHTML = v;
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else el.setAttribute(k, v);
  }
  for (const kid of kids.flat()) if (kid != null && kid !== false) el.append(kid);
  return el;
}

function close() {
  if (typeof window.spClose === 'function') window.spClose();
  else window.close();
}

function armClose() {
  clearTimeout(closeTimer);
  closeTimer = setTimeout(close, AUTO_CLOSE_MS);
}

function applyTheme() {
  const setting = state?.settings?.theme || document.documentElement.dataset.theme;
  const dark = setting === 'dark' || (setting !== 'light' && matchMedia('(prefers-color-scheme: dark)').matches);
  document.documentElement.dataset.theme = dark ? 'dark' : 'light';
}

const C = 2 * Math.PI * 26;

function ring(part) {
  const el = h('div', { class: 'ring unknown', 'data-part': part });
  el.append(
    h('div', {
      class: 'ring-box',
      html: `<svg class="r" viewBox="0 0 64 64"><circle class="track" cx="32" cy="32" r="26" fill="none" stroke-width="5"/>` +
        `<circle class="bar" cx="32" cy="32" r="26" fill="none" stroke-width="5" stroke-dasharray="${C}" stroke-dashoffset="${C}"/></svg>` +
        `<div class="glyph">${art.partGlyph(part)}</div><div class="bolt">${art.icon('bolt')}</div>`,
    }),
    h('div', { class: 'pct', text: '—' }),
    h('div', { class: 'lbl', text: t('part.' + part) }));
  return el;
}

function setRing(el, p) {
  const known = !!(p && p.available && p.level >= 0);
  el.classList.toggle('unknown', !known);
  el.classList.toggle('charging', known && p.charging);
  el.classList.toggle('low', known && p.level <= 20 && p.level > 10);
  el.classList.toggle('crit', known && p.level <= 10);
  el.querySelector('.bar').style.strokeDashoffset = known ? C * (1 - p.level / 100) : C;
  el.querySelector('.pct').textContent = known ? p.level + '%' : '—';
}

function parts(m, b) {
  if (m.caps.singleBattery || (b.single?.available && !b.left?.available && !b.right?.available)) return ['single'];
  return ['left', 'right', 'case'];
}

// Live battery: prefer the active device when the popup is about it,
// otherwise the strongest nearby advertisement of the same model.
function liveBattery() {
  if (!state) return info;
  const d = state.device;
  if (info.mine && d && (d.battery.left.available || d.battery.right.available || d.battery.single.available)) return d.battery;
  const n = (state.nearby || []).filter((x) => x.model.productId === info.model.productId).sort((a, b) => b.rssi - a.rssi)[0];
  return n || info;
}

function render() {
  const sheet = document.getElementById('sheet');
  const b = liveBattery();
  const ps = parts(info.model, b);
  const rings = h('div', { class: 'rings', style: `--n:${ps.length}` }, ...ps.map(ring));
  ps.forEach((p, i) => setRing(rings.children[i], b[p]));

  const d = state?.device;
  const connected = info.mine && d && d.connected;
  let sub = connected ? t('popup.connected') : info.mine ? t('popup.notConnected') : t('popup.notYours');
  const actions = [];
  if (info.mine && d && !d.connected && state.caps.connectControl && d.address) {
    actions.push(h('button', { class: 'btn', type: 'button', text: t('devices.connect'), onclick: async () => {
      await api('/api/command', { cmd: 'connect', args: { address: d.address } });
    } }));
  }
  actions.push(h('button', { class: 'btn' + (actions.length ? ' gray' : ''), type: 'button', text: t('popup.open'), onclick: async () => {
    await api('/api/show', {});
    close();
  } }));

  sheet.replaceChildren(
    h('button', { class: 'x', type: 'button', title: t('popup.close'), html: art.icon('close'), onclick: close }),
    h('h2', { text: info.name || info.model.name }),
    h('div', { class: 'sub', text: sub }),
    h('div', { class: 'hero-art', html: art.device(info.model.image) }),
    rings,
    h('div', { class: 'actions' }, ...actions));
  fit();
}

// fit asks the window to take the height the card needs (Windows host).
function fit() {
  if (typeof window.spResize !== 'function') return;
  const sheet = document.getElementById('sheet');
  sheet.style.minHeight = '0';
  const height = sheet.offsetHeight;
  sheet.style.minHeight = '';
  window.spResize(height);
}

function updateRings() {
  const b = liveBattery();
  document.querySelectorAll('.sheet .ring').forEach((el) => setRing(el, b[el.dataset.part]));
}

async function init() {
  applyTheme();
  try {
    [meta, state, info] = await Promise.all([api('/api/meta'), api('/api/state'), api('/api/popup')]);
  } catch {
    close();
    return;
  }
  if (!info) { close(); return; }
  lang = state.language;
  document.documentElement.lang = lang;
  applyTheme();
  render();
  document.fonts?.ready.then(fit);
  armClose();
  document.body.addEventListener('pointerenter', () => clearTimeout(closeTimer));
  document.body.addEventListener('pointerleave', armClose);
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') close(); });

  const es = new EventSource('/api/events?t=' + encodeURIComponent(TOKEN));
  let connected = null;
  es.addEventListener('state', (e) => {
    state = JSON.parse(e.data);
    const now = !!(state.device && state.device.connected);
    if (connected !== null && now !== connected) render();
    else updateRings();
    connected = now;
  });
  // A newer popup replaces this one.
  window.spRefresh = async () => {
    info = await api('/api/popup');
    if (info) { render(); armClose(); }
  };
}

init();
