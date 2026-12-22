// SyncPods UI. Vanilla JS, no build step. State arrives over Server-Sent
// Events; every control registers an "updater" that refreshes it in place.

import * as art from './art.js';
import { FEATURES, GROUPS, STATUSES } from './features.js';
import { Sounds, SOUND_KINDS, LiveListen } from './sounds.js';

const TOKEN = document.querySelector('meta[name="sp-token"]').content;
const $ = (sel, root = document) => root.querySelector(sel);
const mq = matchMedia('(prefers-color-scheme: dark)');
const narrowMq = matchMedia('(max-width: 760px)');

const S = {
  state: null,
  meta: null,
  lang: 'en',
  page: 'overview',
  sig: '',
  updaters: [],
  busy: new Map(),
  featPlatform: null,
  sounds: new Sounds(),
  live: new LiveListen(),
  soundKind: 'balanced',
  appliedTheme: '',
};

// ---------------------------------------------------------------------------
// i18n

function t(key, vars) {
  const d = S.meta?.i18n || {};
  let s = d[S.lang]?.[key] ?? d.en?.[key] ?? key;
  if (vars) for (const [k, v] of Object.entries(vars)) s = s.split('{' + k + '}').join(String(v));
  return s;
}
const has = (key) => !!(S.meta?.i18n?.[S.lang]?.[key] ?? S.meta?.i18n?.en?.[key]);

function timeAgo(iso) {
  const d = new Date(iso);
  if (isNaN(d) || d.getFullYear() < 2000) return '—';
  const sec = Math.round((Date.now() - d.getTime()) / 1000);
  const rtf = new Intl.RelativeTimeFormat(S.lang, { numeric: 'auto' });
  if (sec < 45) return rtf.format(0, 'second');
  if (sec < 3600) return rtf.format(-Math.round(sec / 60), 'minute');
  if (sec < 86400) return rtf.format(-Math.round(sec / 3600), 'hour');
  return rtf.format(-Math.round(sec / 86400), 'day');
}

function dateTime(iso) {
  const d = new Date(iso);
  if (isNaN(d) || d.getFullYear() < 2000) return '—';
  return d.toLocaleString(S.lang, { dateStyle: 'medium', timeStyle: 'short' });
}

// asOf: the time of day for today, else the date and time.
function asOf(iso) {
  const d = new Date(iso);
  if (isNaN(d) || d.getFullYear() < 2000) return '—';
  if (d.toDateString() !== new Date().toDateString()) return dateTime(iso);
  return d.toLocaleTimeString(S.lang, { hour: 'numeric', minute: '2-digit' });
}

// ---------------------------------------------------------------------------
// DOM helpers

function h(tag, props, ...kids) {
  const el = document.createElement(tag);
  if (props) {
    for (const [k, v] of Object.entries(props)) {
      if (v == null || v === false) continue;
      if (k === 'class') el.className = v;
      else if (k === 'text') el.textContent = v;
      else if (k === 'html') el.innerHTML = v; // trusted, static markup only
      else if (k === 'style') el.setAttribute('style', v);
      else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
      else el.setAttribute(k, v === true ? '' : v);
    }
  }
  for (const kid of kids.flat()) {
    if (kid == null || kid === false) continue;
    el.append(kid instanceof Node ? kid : document.createTextNode(String(kid)));
  }
  return el;
}

const bind = (fn) => S.updaters.push(fn);
const isBusy = (key) => (S.busy.get(key) || 0) > Date.now();

function runUpdaters() {
  if (!S.state) return;
  for (const fn of S.updaters) {
    try { fn(S.state); } catch (e) { console.error(e); }
  }
}

// ---------------------------------------------------------------------------
// API

async function api(path, body) {
  const opt = { headers: { 'X-SyncPods-Token': TOKEN } };
  if (body !== undefined) {
    opt.method = 'POST';
    opt.headers['Content-Type'] = 'application/json';
    opt.body = JSON.stringify(body);
  }
  const r = await fetch(path, opt);
  return r.json();
}

async function cmd(name, args, opts = {}) {
  try {
    const r = await api('/api/command', { cmd: name, args: args || {} });
    if (!r.ok) {
      if (!opts.silent) toastError(r);
      return false;
    }
    return true;
  } catch (e) {
    if (!opts.silent) toastError({ code: 'offline', error: String(e) });
    return false;
  }
}

async function setSettings(patch) {
  try {
    const r = await api('/api/settings', patch);
    if (!r.ok) { toastError(r); return false; }
    S.state.settings = r.settings;
    applyTheme();
    runUpdaters();
    return true;
  } catch (e) {
    toastError({ code: 'offline', error: String(e) });
    return false;
  }
}

const open = (url) => cmd('openURL', { url });

// ---------------------------------------------------------------------------
// Toasts

function toast(title, body, err) {
  const el = h('div', { class: 'toast' + (err ? ' err' : '') }, h('b', { text: title }), body ? h('div', { text: body }) : null);
  $('#toasts').append(el);
  setTimeout(() => { el.classList.add('out'); setTimeout(() => el.remove(), 320); }, 4600);
}

function toastError(r) {
  const code = r.code || 'failed';
  const msg = has('err.' + code) ? t('err.' + code) : t('err.failed');
  toast(t('err.title'), code === 'failed' && r.error ? `${msg} (${r.error})` : msg, true);
}

// ---------------------------------------------------------------------------
// Theme

function applyTheme() {
  const setting = S.state?.settings?.theme || document.documentElement.dataset.theme || 'auto';
  const resolved = setting === 'dark' || (setting === 'auto' && mq.matches) ? 'dark' : 'light';
  document.documentElement.dataset.theme = resolved;
  if (S.appliedTheme !== resolved) {
    S.appliedTheme = resolved;
    if (typeof window.spSetTheme === 'function') window.spSetTheme(resolved);
    if (window.SyncPodsAndroid?.setTheme) window.SyncPodsAndroid.setTheme(resolved);
  }
}
mq.addEventListener('change', applyTheme);

// ---------------------------------------------------------------------------
// Components

function group(title, children, foot, opts = {}) {
  const g = h('section', { class: 'group' });
  if (title) g.append(h('h3', {}, title, opts.badge ? badge(opts.badge) : null));
  g.append(h('div', { class: 'card' + (opts.cardClass ? ' ' + opts.cardClass : '') }, ...children));
  if (typeof foot === 'function') {
    const f = h('p', { class: 'foot' });
    bind((s) => { f.textContent = foot(s); });
    g.append(f);
  } else if (foot) {
    g.append(h('p', { class: 'foot', text: foot }));
  }
  return g;
}

function badge(kind) {
  const labels = { exp: t('badge.exp'), new: t('badge.new'), root: t('badge.root') };
  return h('span', { class: 'badge' + (kind === 'new' ? ' blue' : ''), text: labels[kind] || kind });
}

function row({ icon, iconColor, title, sub, right, onClick, chevron, cls }) {
  const r = h('div', { class: 'row' + (icon ? ' has-ico' : '') + (onClick ? ' click' : '') + (cls ? ' ' + cls : '') });
  if (icon) r.append(h('div', { class: 'row-ico', style: `background:${iconColor || 'var(--accent)'}`, html: art.icon(icon) }));
  const main = h('div', { class: 'main' }, h('div', { class: 'title' }, title));
  if (sub) main.append(h('div', { class: 'sub' }, sub));
  r.append(main);
  if (right) {
    const els = [].concat(right).filter(Boolean);
    r.append(...els);
    els.forEach((el) => nameControls(el, title));
  }
  if (chevron) r.append(h('span', { html: art.icon(chevron === true ? 'chevron' : chevron, 'chev') }));
  if (onClick) {
    r.tabIndex = 0;
    r.addEventListener('click', onClick);
    r.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onClick(e); } });
  }
  return r;
}

// nameControls gives the switches, sliders, lists and choices inside el the
// row's title as their accessible name, so screen readers don't announce a
// bare "switch" or "slider". Controls that already have a name keep it.
function nameControls(el, title) {
  const name = typeof title === 'string' ? title : Array.isArray(title) && typeof title[0] === 'string' ? title[0] : '';
  if (!name || !(el instanceof Element)) return;
  const sel = 'input:not([type="radio"]), select, textarea, [role="radiogroup"]';
  for (const c of [el, ...el.querySelectorAll(sel)]) {
    if (c.matches(sel) && !c.hasAttribute('aria-label') && !c.hasAttribute('aria-labelledby')) c.setAttribute('aria-label', name);
  }
}

function value(fn, cls = '') {
  const el = h('span', { class: 'value ' + cls });
  bind((s) => { el.textContent = fn(s) ?? '—'; });
  return el;
}

function boundText(fn, tag = 'span', cls = '') {
  const el = h(tag, { class: cls });
  bind((s) => { el.textContent = fn(s) ?? ''; });
  return el;
}

function btn(label, onClick, cls = '', icon) {
  const b = h('button', { class: 'btn ' + cls, type: 'button' }, icon ? h('span', { html: art.icon(icon) }) : null, label);
  b.addEventListener('click', async (e) => {
    e.stopPropagation();
    b.classList.add('busy');
    try { await onClick(e); } finally { b.classList.remove('busy'); }
  });
  return b;
}

function toggle({ key, get, set, enabled }) {
  const input = h('input', { type: 'checkbox', role: 'switch' });
  const el = h('label', { class: 'switch' }, input, h('span', { class: 'knob' }));
  input.addEventListener('change', async () => {
    const v = input.checked;
    S.busy.set(key, Date.now() + 2500);
    const ok = await set(v);
    if (ok === false) {
      S.busy.delete(key);
      input.checked = !v;
    }
  });
  bind((s) => {
    input.disabled = enabled ? !enabled(s) : false;
    if (!isBusy(key)) input.checked = !!get(s);
  });
  return el;
}

function toggleRow(o) {
  return row({ icon: o.icon, iconColor: o.iconColor, title: o.badge ? [o.title, badge(o.badge)] : o.title, sub: o.sub, right: toggle(o) });
}

function settingToggle(name, title, sub, extra = {}) {
  return toggleRow({
    key: 'set.' + name, title, sub, ...extra,
    get: (s) => s.settings[name],
    set: (v) => setSettings({ [name]: v }),
  });
}

function controlToggle(control, title, sub, extra = {}) {
  return toggleRow({
    key: 'ctl.' + control, title, sub, ...extra,
    get: (s) => s.device?.controls?.[control],
    set: (v) => cmd('setControl', { control, value: v }),
    enabled: (s) => aapReady(s),
  });
}

function segmented({ key, options, get, set, enabled, full, label }) {
  const wrap = h('div', { class: 'seg' + (full ? ' full' : ''), role: 'radiogroup' });
  if (label) wrap.setAttribute('aria-label', label);
  const btns = options.map((o) => {
    const b = h('button', { type: 'button', text: o.label, role: 'radio' });
    b.addEventListener('click', async () => {
      if (b.classList.contains('on')) return;
      mark(o.value);
      S.busy.set(key, Date.now() + 2500);
      const ok = await set(o.value);
      if (ok === false) { S.busy.delete(key); runUpdaters(); }
    });
    wrap.append(b);
    return [o.value, b];
  });
  const mark = (v) => btns.forEach(([val, b]) => { b.classList.toggle('on', val === v); b.setAttribute('aria-checked', val === v); });
  bind((s) => {
    wrap.classList.toggle('disabled', enabled ? !enabled(s) : false);
    if (!isBusy(key)) mark(get(s));
  });
  return wrap;
}

function slider({ key, min, max, step = 1, get, set, enabled, format, left, right, live }) {
  const input = h('input', { type: 'range', min, max, step });
  const out = format ? h('span', { class: 'out' }) : null;
  let dragging = false;
  const paint = () => {
    const p = ((+input.value - min) / (max - min)) * 100;
    input.style.setProperty('--p', p + '%');
    if (out) out.textContent = format(+input.value);
  };
  input.addEventListener('pointerdown', () => { dragging = true; });
  input.addEventListener('pointerup', () => { dragging = false; });
  input.addEventListener('input', () => { paint(); if (live) live(+input.value); });
  input.addEventListener('change', async () => {
    dragging = false;
    S.busy.set(key, Date.now() + 2000);
    const ok = await set(+input.value);
    if (ok === false) { S.busy.delete(key); runUpdaters(); }
  });
  bind((s) => {
    input.disabled = enabled ? !enabled(s) : false;
    if (dragging || isBusy(key)) return;
    const v = get(s);
    if (v != null) { input.value = v; paint(); }
  });
  paint();
  return h('div', { class: 'range' },
    left ? h('span', { class: 'lbl', text: left }) : null, input,
    right ? h('span', { class: 'lbl', text: right }) : null, out);
}

// choiceRows: one row per option with a round check, like iPhone lists.
function choiceRows({ key, options, get, set, enabled }) {
  const items = options.map((o) => {
    const input = h('input', { type: 'radio', name: key, class: 'check', 'aria-label': o.label });
    const pick = async () => {
      if (input.disabled || input.checked && !isBusy(key) && get(S.state) === o.value) return;
      items.forEach((it) => { it.input.checked = it.value === o.value; });
      S.busy.set(key, Date.now() + 2500);
      const ok = await set(o.value);
      if (ok === false) { S.busy.delete(key); runUpdaters(); }
    };
    input.addEventListener('click', (e) => { e.stopPropagation(); pick(); });
    return { value: o.value, input, el: row({ title: o.label, sub: o.sub, right: input, onClick: pick }) };
  });
  bind((s) => {
    const off = enabled ? !enabled(s) : false;
    const cur = get(s);
    for (const it of items) {
      it.input.disabled = off;
      it.el.classList.toggle('disabled', off);
      if (!isBusy(key)) it.input.checked = it.value === cur;
    }
  });
  return items.map((it) => it.el);
}

// requestPermission asks Android for a runtime permission (elsewhere it
// opens the app's settings).
function requestPermission(kind) {
  if (window.SyncPodsAndroid?.requestPermission) {
    window.SyncPodsAndroid.requestPermission(kind);
    return true;
  }
  return open('settings:app');
}

function sliderRow(title, sl, sub) {
  nameControls(sl, title);
  return h('div', { class: 'row col' }, h('div', { class: 'main' }, h('div', { class: 'title' }, title), sub ? h('div', { class: 'sub', text: sub }) : null), sl);
}

function notice(kind, icon, title, desc, actions) {
  const n = h('div', { class: 'notice ' + kind },
    h('div', { class: 'ni', html: art.icon(icon) }),
    h('div', { class: 'main' }, h('div', { class: 'nt', text: title }), desc ? h('div', { class: 'nd', text: desc }) : null,
      actions?.length ? h('div', { class: 'na' }, ...actions) : null));
  n.dataset.key = kind + '|' + title + '|' + (desc || '');
  return n;
}

// ---------------------------------------------------------------------------
// Device helpers

const aapReady = (s) => !!(s.device && s.device.connected && s.device.aap === 'connected');

function earSummary(ear) {
  if (!ear || !ear.known) return t('ear.unknown');
  if (ear.sided) {
    const L = ear.left, R = ear.right;
    if (L === 'ear' && R === 'ear') return t('ear.both');
    if (L === 'case' && R === 'case') return t('ear.inCase');
    if (L === 'ear') return t('ear.leftOnly');
    if (R === 'ear') return t('ear.rightOnly');
    return t('ear.none');
  }
  if (ear.count === 2) return t('ear.both');
  if (ear.count === 1) return t('ear.one');
  if (ear.left === 'case' && ear.right === 'case') return t('ear.inCase');
  return t('ear.none');
}

function noiseModes(s) {
  const c = s.device.model.caps;
  const modes = ['off'];
  if (c.transparency) modes.push('transparency');
  if (c.adaptive) modes.push('adaptive');
  if (c.anc) modes.push('anc');
  return modes;
}

function chip(kind, text) {
  return h('span', { class: 'chip ' + kind }, h('span', { class: 'dot' }), text);
}

function statusChips(s) {
  const d = s.device;
  const out = [];
  if (d.connected) out.push(chip('ok', t('status.connected')));
  else if (d.nearby) out.push(chip('warn', t('status.nearby')));
  else out.push(chip('', t('status.notConnected')));
  if (d.connected && s.caps.aap) {
    const m = {
      connected: ['ok', 'status.aapOn'],
      connecting: ['busy', 'status.aapConnecting'],
      error: ['err', 'status.aapError'],
      unavailable: ['', 'status.aapOff'],
    }[d.aap] || ['', 'status.aapOff'];
    out.push(chip(m[0], t(m[1])));
  }
  if ((d.connected || d.nearby) && d.ear.known && d.model.caps.earDetection) out.push(chip('', earSummary(d.ear)));
  if (d.speaking) out.push(chip('busy', t('status.speaking')));
  if (!d.connected && !d.nearby) out.push(chip('', t('status.lastSeen', { time: timeAgo(d.lastSeen) })));
  return out;
}

function ring(part, label) {
  const C = 2 * Math.PI * 26;
  const el = h('div', { class: 'ring unknown' });
  const box = h('div', {
    class: 'ring-box',
    html: `<svg class="r" viewBox="0 0 64 64"><circle class="track" cx="32" cy="32" r="26" fill="none" stroke-width="5"/>` +
      `<circle class="bar" cx="32" cy="32" r="26" fill="none" stroke-width="5" stroke-dasharray="${C}" stroke-dashoffset="${C}"/></svg>` +
      `<div class="glyph">${art.partGlyph(part)}</div><div class="bolt">${art.icon('bolt')}</div>`,
  });
  const pct = h('div', { class: 'pct', text: '—' });
  const tl = h('div', { class: 'tl', hidden: true, title: t('timeLeft.hint') });
  // The last level a part reported (the case, while both AirPods are out).
  const last = h('div', { class: 'tl', hidden: true, text: t('battery.lastKnown.short') });
  el.append(box, pct, h('div', { class: 'lbl', text: label }), tl, last);
  const bar = box.querySelector('.bar');
  // Time left at the usual pace (big rings only), in minutes.
  el.setTimeLeft = (min) => {
    tl.hidden = !min;
    tl.textContent = min ? '≈ ' + fmtMinutes(min) : '';
  };
  el.update = (p) => {
    const live = !!(p && p.available && p.level >= 0);
    const stale = !live && !!(p && p.lastKnown && p.level >= 0);
    const known = live || stale;
    el.classList.toggle('unknown', !known);
    el.classList.toggle('stale', stale);
    el.classList.toggle('charging', live && p.charging);
    el.classList.toggle('low', live && p.level <= 20 && p.level > 10);
    el.classList.toggle('crit', live && p.level <= 10);
    bar.style.strokeDashoffset = known ? C * (1 - p.level / 100) : C;
    pct.textContent = known ? p.level + '%' : '—';
    last.hidden = !stale;
    if (stale) el.title = t('battery.lastKnown', { time: asOf(p.seen) });
    else el.removeAttribute('title');
  };
  return el;
}

function batteryParts(d) {
  const b = d.battery;
  if (d.model.caps.singleBattery || (b.single.available && !b.left.available && !b.right.available)) return ['single'];
  return d.model.caps.case || b.case.available ? ['left', 'right', 'case'] : ['left', 'right'];
}

function batteryRings(big, getBattery) {
  const wrap = h('div', { class: 'rings' + (big ? ' big' : '') });
  let sig = '';
  bind((s) => {
    const d = s.device;
    if (!d) return;
    const parts = batteryParts(d);
    if (parts.join() !== sig) {
      sig = parts.join();
      wrap.style.setProperty('--n', parts.length);
      wrap.replaceChildren(...parts.map((p) => {
        const r = ring(p, t('part.' + p));
        r.dataset.part = p;
        return r;
      }));
    }
    const b = getBattery ? getBattery(s) : d.battery;
    wrap.querySelectorAll('.ring').forEach((r) => {
      r.update(b[r.dataset.part]);
      if (big) r.setTimeLeft(d.timeLeft?.[r.dataset.part]);
    });
  });
  return wrap;
}

function hero() {
  const el = h('section', { class: 'hero' });
  const artBox = h('div', { class: 'hero-art' });
  const name = h('h1');
  const model = h('div', { class: 'model' });
  const chips = h('div', { class: 'chips' });
  el.append(artBox, name, model, chips, batteryRings(false));
  let artSig = '';
  bind((s) => {
    const d = s.device;
    const sig = d.model.image + '|' + (d.color || '');
    if (sig !== artSig) { artSig = sig; artBox.innerHTML = art.device(d.model.image, d.color); }
    el.classList.toggle('faded', !d.connected && !d.nearby);
    name.textContent = d.name || d.model.name;
    model.textContent = d.model.name + (d.modelSource === 'override' ? ' · ' + t('model.override') : '');
    chips.replaceChildren(...statusChips(s));
  });
  return el;
}

function noiseSelector() {
  const wrap = h('div', { class: 'modes', role: 'radiogroup', 'aria-label': t('noise.title') });
  const buttons = {};
  let sig = '';
  async function setMode(m) {
    Object.entries(buttons).forEach(([k, b]) => b.classList.toggle('on', k === m));
    S.busy.set('mode', Date.now() + 2500);
    const ok = await cmd('setListeningMode', { mode: m });
    if (!ok) { S.busy.delete('mode'); runUpdaters(); }
  }
  bind((s) => {
    const d = s.device;
    const modes = noiseModes(s);
    if (modes.join() !== sig) {
      sig = modes.join();
      wrap.replaceChildren();
      wrap.style.setProperty('--n', modes.length);
      for (const m of modes) {
        const b = h('button', { class: 'mode', type: 'button', role: 'radio', title: t('mode.' + m + '.d') },
          h('div', { class: 'bubble', html: art.modeIcon(m) }), h('div', { class: 'name', text: t('mode.' + m) }));
        b.addEventListener('click', () => setMode(m));
        buttons[m] = b;
        wrap.append(b);
      }
    }
    wrap.classList.toggle('disabled', !aapReady(s));
    if (!isBusy('mode')) for (const m of modes) buttons[m]?.classList.toggle('on', d.controls.listeningMode === m);
  });
  return wrap;
}

// The Windows driver guide, opened at the reader's language.
const driverGuideURL = () => `${S.meta.links.repo}/blob/main/docs/DRIVER.md` + (S.lang === 'ru' ? '#' + encodeURIComponent('русский') : '');

// Explains why device controls are unavailable.
function aapNotice() {
  const holder = h('div');
  bind((s) => {
    const d = s.device;
    let n = null;
    // Also after a failed attempt: Android only knows when it tries.
    if (d && (!s.caps.aap || (d.aap === 'unavailable' && d.aapError))) {
      const note = s.caps.aapNote || s.platform;
      const actions = [btn(t('aap.learnMore'), () => go('features'), 'gray small')];
      if (note.startsWith('windows')) {
        actions.unshift(s.driver ? btn(t('aap.driverSetup'), () => go('driver'), 'small') : btn(t('aap.driverGuide'), () => open(driverGuideURL()), 'gray small'));
      }
      n = notice('gray', 'info', t('aap.unsupported.t'), has('aap.unsupported.' + note) ? t('aap.unsupported.' + note) : t('aap.unsupported.generic'), actions);
    } else if (d && !d.connected) {
      n = notice('gray', 'bluetooth', t('aap.notConnected.t'), t('aap.notConnected.d'));
    } else if (d && d.aap === 'connecting') {
      n = notice('blue', 'link', t('aap.connecting.t'), t('aap.connecting.d'));
    } else if (d && d.aap === 'error') {
      n = notice('red', 'warning', t('aap.error.t'), t('aap.error.d') + (d.aapError ? ` (${d.aapError})` : ''),
        [btn(t('aap.retry'), () => cmd('reconnectAAP'), 'small')]);
    }
    const key = n ? n.dataset.key : '';
    if (holder.dataset.key !== key) {
      holder.dataset.key = key;
      holder.replaceChildren(...(n ? [h('section', { class: 'group' }, h('div', { class: 'card' }, n))] : []));
    }
  });
  return holder;
}

function adapterNotice() {
  const holder = h('div');
  bind((s) => {
    const a = s.adapter;
    let n = null;
    if (a.known && !a.present) n = notice('red', 'bluetooth', t('adapter.none.t'), a.error || t('adapter.none.d'));
    else if (a.known && !a.powered) n = notice('orange', 'bluetooth', t('adapter.off.t'), t('adapter.off.d'), [btn(t('common.openBluetooth'), () => open('settings:bluetooth'), 'small')]);
    else if (a.error) n = notice('red', 'warning', t('adapter.error.t'), a.error);
    else if (s.scan?.locationOff) n = notice('orange', 'location', t('scan.location.t'), t('scan.location.d'), [btn(t('scan.location.open'), () => open('settings:location'), 'small')]);
    else if (s.scan?.state === 'failed') n = notice('orange', 'warning', t('scan.failed.t'), t('scan.failed.d', { code: s.scan.error }));
    const key = n ? n.dataset.key : '';
    if (holder.dataset.key !== key) {
      holder.dataset.key = key;
      holder.replaceChildren(...(n ? [h('section', { class: 'group' }, h('div', { class: 'card' }, n))] : []));
    }
  });
  return holder;
}

// The model is only a guess from the name: the AirPods haven't told it (no
// Device ID record, no broadcast). Shown after a while, as the model usually
// arrives within seconds of connecting.
const MODEL_GUESS_WAIT = 10000;

function modelGuessed(s) {
  const d = s.device;
  const guessed = !!(d && d.connected && (d.modelSource === 'name' || d.modelSource === 'unknown'));
  if (!guessed) S.modelGuess = null;
  else if (S.modelGuess?.address !== d.address) {
    S.modelGuess = { address: d.address, at: Date.now() };
    setTimeout(runUpdaters, MODEL_GUESS_WAIT + 100);
  }
  return guessed && Date.now() - S.modelGuess.at >= MODEL_GUESS_WAIT;
}

function pickModel() {
  go('devices');
  setTimeout(() => $('#model-group')?.scrollIntoView({ behavior: 'smooth', block: 'center' }), 350);
}

function modelNotice() {
  const holder = h('div');
  bind((s) => {
    const show = modelGuessed(s);
    const key = show ? s.device.model.name : '';
    if (holder.dataset.key === key) return;
    holder.dataset.key = key;
    holder.replaceChildren(...(show ? [h('section', { class: 'group' }, h('div', { class: 'card' },
      notice('orange', 'airpods', t('modelGuess.t'), t('modelGuess.d', { model: s.device.model.name }), [btn(t('modelGuess.pick'), pickModel, 'small')])))] : []));
  });
  return holder;
}

// While a call rings and SyncPods listens for head gestures.
function callNotice() {
  const holder = h('div');
  bind((s) => {
    const g = s.gestures;
    const key = g && !g.test ? 'ring|' + (g.call || '') : '';
    if (holder.dataset.key === key) return;
    holder.dataset.key = key;
    holder.replaceChildren(...(key ? [h('section', { class: 'group' }, h('div', { class: 'card' },
      notice('blue', 'head', t('gest.ringing', { name: g.call || t('announce.unknownCaller') }))))] : []));
  });
  return holder;
}

function noDevice() {
  return h('section', { class: 'card empty' },
    h('div', { class: 'hero-art', html: art.device('airpods-pro') }),
    h('h2', { text: t('empty.title') }),
    h('p', { text: t('empty.text') }),
    h('div', { class: 'na' },
      btn(t('common.openBluetooth'), () => open('settings:bluetooth'), '', 'bluetooth'),
      btn(t('empty.devices'), () => go('devices'), 'gray')));
}

function demoGroup() {
  const actions = ['remove-left', 'insert-left', 'remove-both', 'insert-both', 'case-both', 'low-battery', 'charge', 'conversation', 'toggle-playback',
    'incoming-message', 'incoming-call', 'end-call', 'nod', 'shake'];
  const wrap = h('div', { class: 'demo-actions' },
    ...actions.map((a) => btn(t('demo.' + a), () => cmd('demo', { action: a }), 'gray small')),
    btn(t('demo.popup'), () => cmd('testPopup'), 'gray small'));
  return group(t('demo.title'), [wrap], t('demo.foot'), { badge: 'new' });
}

// ---------------------------------------------------------------------------
// Pages

function pageOverview(p) {
  const s = S.state;
  p.append(adapterNotice());
  if (!s.device) {
    p.append(noDevice());
    const ld = seenDevice(s);
    if (ld) {
      p.append(h('div', { style: 'height:24px' }));
      p.append(group(t('devices.lastSeen'), [row({ icon: 'location', iconColor: 'var(--green)', title: ld.name, sub: t('lastSeen.sub', { time: dateTime(ld.seen) }) })]));
    }
    if (s.platform === 'demo') p.append(demoGroup());
    return;
  }
  const d = s.device;
  const c = d.model.caps;
  p.append(hero());
  p.append(callNotice());
  p.append(modelNotice());
  p.append(aapNotice());
  if (c.anc || c.transparency) p.append(group(t('noise.title'), [noiseSelector()], t('noise.holdHint')));

  const quick = [];
  if (s.caps.aap && c.conversationAwareness) quick.push(controlToggle('conversationAwareness', t('ca.title'), t('ca.sub'), { icon: 'sound', iconColor: 'var(--indigo)' }));
  if (s.caps.aap && c.personalizedVolume) quick.push(controlToggle('personalizedVolume', t('pv.title'), t('pv.sub'), { icon: 'wave', iconColor: '#ff2d55' }));
  if (c.earDetection) quick.push(settingToggle('autoPause', t('ear.autoPause'), t('ear.autoPause.sub'), { icon: 'head', iconColor: 'var(--green)' }));
  if (quick.length) p.append(group(t('overview.quick'), quick));

  p.append(group(t('overview.status'), [
    row({ icon: 'head', iconColor: '#34c759', title: t('overview.ear'), right: value((s) => (s.device.model.caps.earDetection ? earSummary(s.device.ear) : t('common.na'))) }),
    row({ icon: 'battery', iconColor: '#30d158', title: t('overview.batterySource'), right: value((s) => t('battery.source.' + (s.device.battery.source || 'none'))) }),
    row({ icon: 'info', iconColor: '#8e8e93', title: t('about.title'), chevron: true, onClick: () => go('about') }),
  ]));

  if (s.platform === 'demo') p.append(demoGroup());
  p.append(group('', [row({ icon: 'heart', iconColor: '#ff2d55', title: t('support.row'), sub: t('support.rowSub'), chevron: true, onClick: () => go('support') })]));
}

function pageNoise(p) {
  const s = S.state;
  p.append(h('p', { class: 'page-sub', text: t('noise.sub') }));
  if (!s.device) { p.append(noDevice()); return; }
  const c = s.device.model.caps;
  p.append(aapNotice());
  if (!(c.anc || c.transparency)) {
    const d = s.device;
    p.append(d.modelSource === 'name' || d.modelSource === 'unknown'
      ? group('', [notice('orange', 'airpods', t('modelGuess.t'), t('noise.guess.d', { model: d.model.name }), [btn(t('modelGuess.pick'), pickModel, 'small')])])
      : group('', [notice('gray', 'info', t('noise.none.t'), t('noise.none.d'))]));
    return;
  }
  p.append(group(t('noise.title'), [noiseSelector()], t('noise.holdHint')));

  if (s.caps.aap) p.append(cycleGroup(noiseModes(s)));

  // Also where the AirPods report the setting (AirPods 4 with ANC do).
  if (s.caps.aap && (c.oneBudAnc || s.device.controls.oneBudAnc != null)) {
    p.append(group('', [controlToggle('oneBudAnc', t('noise.oneBud'), t('noise.oneBud.sub'))]));
  }

  if (s.caps.aap && c.adaptive) {
    p.append(group(t('noise.adaptive'), [sliderRow(t('noise.adaptive.level'), slider({
      key: 'adaptive', min: 0, max: 100, step: 5,
      // The AirPods count cancellation strength: 100 lets the least noise in.
      get: (s) => 100 - (s.device.controls.adaptiveStrength ?? 50),
      set: (v) => cmd('setControl', { control: 'adaptiveStrength', value: 100 - v }),
      enabled: aapReady, left: t('noise.lessNoise'), right: t('noise.moreNoise'),
    }))], t('noise.adaptive.foot'), { badge: 'exp' }));
  }

  if (c.conversationAwareness && s.caps.aap) {
    const rows = [controlToggle('conversationAwareness', t('ca.title'), t('ca.sub'))];
    if (s.caps.volume) {
      rows.push(settingToggle('caDucking', t('ca.duck'), t('ca.duck.sub')));
      rows.push(sliderRow(t('ca.level'), slider({
        key: 'caDuckLevel', min: 5, max: 90, step: 5,
        get: (s) => s.settings.caDuckLevel, set: (v) => setSettings({ caDuckLevel: v }),
        enabled: (s) => s.settings.caDucking, format: (v) => v + '%',
      })));
    }
    p.append(group(t('ca.group'), rows, t('ca.foot')));
  }

  if (s.caps.aap && s.settings.experimental) {
    p.append(group(t('noise.advanced'), [controlToggle('allowOff', t('noise.allowOff'), t('noise.allowOff.sub'))], null, { badge: 'exp' }));
  }
  if (s.device.transparency) p.append(transparencyGroup());
  if (s.device.loudSoundReduction != null) {
    p.append(group(t('noise.lsr'), [toggleRow({
      key: 'lsr', title: t('noise.lsr.toggle'), sub: t('noise.lsr.d'),
      get: (s) => s.device?.loudSoundReduction, set: (v) => cmd('setLoudSoundReduction', { on: v }), enabled: aapReady,
    })], null, { badge: 'exp' }));
  } else if (c.loudSoundReduction) {
    p.append(group(t('noise.lsr'), [row({ icon: 'warning', iconColor: 'var(--orange)', title: t('noise.lsr.t'), sub: t('noise.lsr.d') })]));
  }
  if (s.caps.att && s.caps.attSetup === 'device-id' && c.transparency && s.settings.experimental) p.append(deviceIdGroup());
}

// cycleGroup: the modes "press and hold" switches between. The AirPods take
// two or more. Some (AirPods 4) never say which ones they use, so a first
// pick waits here for a second one; like an iPhone, the last two stay.
function cycleGroup(modes) {
  const reported = (s) => s.device?.controls?.listeningCycle || [];
  let draft = null; // fewer than two picks, not sent yet
  const foot = (s) => {
    if (draft) return t('noise.cycleMore');
    return t(reported(s).length ? 'noise.cycleFoot' : 'noise.cycleUnknown');
  };
  const nudge = () => {
    const f = g.querySelector('.foot');
    if (!f) return;
    f.textContent = t('noise.cycleFoot');
    f.classList.remove('nudge');
    void f.offsetWidth;
    f.classList.add('nudge');
  };
  const rows = modes.map((m) => {
    const check = h('input', { type: 'checkbox', class: 'check' });
    check.addEventListener('change', async () => {
      const cur = new Set(draft || reported(S.state));
      if (check.checked) cur.add(m); else cur.delete(m);
      const next = modes.filter((x) => cur.has(x));
      if (next.length >= 2) {
        draft = null;
        S.busy.set('cycle', Date.now() + 2500);
        const ok = await cmd('setListeningCycle', { modes: next });
        if (!ok) S.busy.delete('cycle');
        runUpdaters();
        return;
      }
      if (!draft && reported(S.state).length >= 2) {
        check.checked = true;
        nudge();
        return;
      }
      draft = next.length ? new Set(next) : null;
      runUpdaters();
    });
    bind((s) => {
      check.disabled = !aapReady(s);
      if (draft) check.checked = draft.has(m);
      else if (!isBusy('cycle')) check.checked = reported(s).includes(m);
    });
    return row({ title: t('mode.' + m), sub: t('mode.' + m + '.d'), right: check });
  });
  const g = group(t('noise.cycle'), rows, foot);
  return g;
}

// adjustmentRows: Apple's sliders for Transparency and the hearing aid.
// view(s) returns the current values; send(patch) writes them.
function adjustmentRows(key, view, send, enabled) {
  const pct = (v) => (v > 0.005 ? '+' : '') + Math.round(v * 100);
  const sl = (k, min, label, ends, format) => sliderRow(label, slider({
    key: key + '.' + k, min, max: 1, step: 0.05, get: (s) => view(s)?.[k], set: (v) => send({ [k]: v }), enabled,
    left: ends?.[0], right: ends?.[1], format,
  }));
  return [
    sl('amplification', -1, t('adj.amp'), null, pct),
    sl('balance', -1, t('adj.balance'), [t('short.left'), t('short.right')]),
    sl('tone', -1, t('adj.tone'), [t('adj.darker'), t('adj.brighter')]),
    sl('noiseReduction', 0, t('adj.anr'), [t('adj.less'), t('adj.more')]),
    toggleRow({ key: key + '.boost', title: t('adj.boost'), sub: t('adj.boost.sub'), get: (s) => view(s)?.conversationBoost, set: (v) => send({ conversationBoost: v }), enabled }),
  ];
}

// transparencyGroup: Transparency customization, kept in the AirPods (ATT).
function transparencyGroup() {
  const view = (s) => s.device?.transparency;
  const send = (patch) => cmd('setTransparency', { ...view(S.state), ...patch });
  const on = (s) => aapReady(s) && !!view(s)?.enabled;
  return group(t('tr.title'), [
    toggleRow({ key: 'tr.enabled', title: t('tr.custom'), sub: t('tr.custom.sub'), get: (s) => view(s)?.enabled, set: (v) => send({ enabled: v }), enabled: aapReady }),
    ...adjustmentRows('tr', view, send, on),
  ], t('tr.foot'), { badge: 'exp' });
}

// deviceIdGroup explains the one-time BlueZ change that lets AirPods answer
// on the ATT channel.
function deviceIdGroup() {
  const conf = h('div', { class: 'row' }, h('code', { class: 'mono', text: 'DeviceID = bluetooth:004C:0000:0000' }));
  return group(t('devid.title'), [notice('blue', 'info', t('devid.t'), t('devid.d')), conf], t('devid.foot'), { badge: 'exp' });
}

// hearingAidGroup: the hearing aid's switch, audiogram and adjustments.
// It's no medical device: the audiogram comes from a professional test.
function hearingAidGroup() {
  const view = (s) => s.device?.hearingAidSettings;
  const send = (patch) => cmd('setHearingAidSettings', { ...view(S.state), ...patch });
  const isOn = (s) => !!s.device?.controls?.hearingAid && s.device?.controls?.hearingAssist !== false;
  const rows = [toggleRow({ key: 'ha.on', title: t('ha.toggle'), sub: t('ha.toggle.sub'), get: isOn, set: (v) => cmd('setHearingAid', { on: v }), enabled: aapReady })];

  // Audiogram: hearing loss in dB HL per frequency and ear.
  const freqs = ['250', '500', '1k', '2k', '3k', '4k', '6k', '8k'];
  const inputs = { left: [], right: [] };
  const grid = h('div', { class: 'audiogram' }, h('span'), ...freqs.map((f) => h('span', { class: 'hz', text: f })));
  for (const side of ['left', 'right']) {
    grid.append(h('span', { class: 'ear', text: t('short.' + side) }));
    freqs.forEach((f, i) => {
      const inp = h('input', { class: 'input', type: 'number', min: -10, max: 120, step: 5, inputmode: 'numeric', 'aria-label': `${t('short.' + side)} ${f} Hz` });
      inputs[side].push(inp);
      grid.append(inp);
    });
  }
  bind((s) => {
    const v = view(s);
    if (!v || grid.contains(document.activeElement)) return;
    for (const side of ['left', 'right']) inputs[side].forEach((inp, i) => { inp.value = Math.round(v[side][i]); });
  });
  const save = btn(t('ha.save'), async () => {
    const read = (side) => inputs[side].map((inp) => Math.max(-10, Math.min(120, Math.round(+inp.value || 0))));
    if (await send({ left: read('left'), right: read('right') })) toast(t('ha.title'), t('ha.saved'));
  }, 'small');
  bind((s) => save.toggleAttribute('disabled', !aapReady(s)));
  rows.push(h('div', { class: 'row col' },
    h('div', { class: 'main' }, h('div', { class: 'title', text: t('ha.audiogram') }), h('div', { class: 'sub', text: t('ha.audiogram.sub') })),
    grid, h('div', { class: 'row-actions' }, save)));
  rows.push(...adjustmentRows('ha', view, send, (s) => aapReady(s) && isOn(s)));
  if (S.state.device.controls.amplificationSwipe != null) rows.push(controlToggle('amplificationSwipe', t('ha.swipe'), t('ha.swipe.sub')));
  return group(t('ha.title'), rows, t('ha.foot'), { badge: 'exp' });
}

function pressHelp(m) {
  const c = m.caps;
  const items = [];
  if (c.digitalCrown) {
    items.push(['crown.press', 'crown.press.d'], ['crown.turn', 'crown.turn.d'], ['crown.button', 'crown.button.d']);
  } else if (c.doubleTap) {
    items.push(['press.doubleTap', 'press.doubleTap.d']);
  } else {
    items.push(['press.once', 'press.once.d'], ['press.twice', 'press.twice.d'], ['press.thrice', 'press.thrice.d'],
      ['press.hold', c.anc || c.transparency ? 'press.hold.noise' : 'press.hold.assistant']);
    if (c.volumeSwipe) items.push(['press.swipe', 'press.swipe.d']);
  }
  return items.map(([k, d]) => row({ title: t(k), sub: t(d) }));
}

function pageControls(p) {
  const s = S.state;
  p.append(h('p', { class: 'page-sub', text: t('controls.sub') }));
  if (!s.device) { p.append(noDevice()); return; }
  const c = s.device.model.caps;
  if (c.earDetection) {
    const rows = [
      settingToggle('autoPause', t('ear.autoPause'), t('ear.autoPause.sub')),
      settingToggle('autoResume', t('ear.autoResume'), t('ear.autoResume.sub'), { enabled: (s) => s.settings.autoPause }),
      settingToggle('pauseOnOne', t('ear.pauseOnOne'), t('ear.pauseOnOne.sub'), { enabled: (s) => s.settings.autoPause }),
    ];
    if (s.caps.aap && s.settings.experimental) rows.push(controlToggle('earDetection', t('ear.device'), t('ear.device.sub'), { badge: 'exp' }));
    p.append(group(t('ear.title'), rows, s.caps.media ? t('ear.foot') : t('ear.noMedia')));
  }
  p.append(group(t('press.title'), pressHelp(s.device.model), t('press.foot')));

  // Settings stored in the AirPods (less tested: experimental).
  const exp = s.caps.aap && s.settings.experimental;
  const levelSeg = (control, k) => segmented({
    key: control, full: true, options: [0, 1, 2].map((v) => ({ value: v, label: t(k + '.' + v) })),
    get: (s) => s.device.controls[control] ?? 0, set: (v) => cmd('setControl', { control, value: v }), enabled: aapReady,
  });
  const acc = [];
  if (exp && c.pressControls) {
    acc.push(sliderRowSeg(t('press.speed'), levelSeg('pressSpeed', 'press.speed')));
    acc.push(sliderRowSeg(t('press.holdDur'), levelSeg('holdDuration', 'press.holdDur')));
  }
  if (exp && c.volumeSwipe) acc.push(sliderRowSeg(t('press.swipeDur'), levelSeg('swipeDuration', 'press.swipeDur')));
  if (exp && (c.pressControls || c.digitalCrown)) {
    acc.push(sliderRow(t('press.toneVolume'), slider({
      key: 'toneVolume', min: 0, max: 100, step: 5,
      get: (s) => s.device.controls.toneVolume, set: (v) => cmd('setControl', { control: 'toneVolume', value: v }),
      enabled: aapReady, format: (v) => v + '%',
    }), t('press.toneVolume.sub')));
  }
  if (acc.length) p.append(group(t('press.access'), acc, t('press.access.foot'), { badge: 'exp' }));
  if (s.caps.aap && c.volumeSwipe) {
    p.append(group(t('swipe.title'), [controlToggle('volumeSwipe', t('swipe.toggle'), t('swipe.sub'))]));
  }
  if (exp && c.case && !c.singleBattery) {
    p.append(group(t('mic.title'), choiceRows({
      key: 'micMode', options: [0, 2, 1].map((v) => ({ value: v, label: t('mic.' + v) })),
      get: (s) => s.device.controls.micMode ?? 0, set: (v) => cmd('setControl', { control: 'micMode', value: v }), enabled: aapReady,
    }), t('mic.foot'), { badge: 'exp' }));
  }
  const ctl = s.device.controls;
  if (exp && (c.pressControls || ctl.hangUpOnce != null)) {
    p.append(group(t('callctl.title'), [
      row({ title: t('callctl.answer'), right: h('span', { class: 'value', text: t('callctl.answer.v') }) }),
      ...choiceRows({
        key: 'hangUpOnce', options: [false, true].map((v) => ({ value: v, label: t(v ? 'callctl.hangUp' : 'callctl.mute'), sub: t(v ? 'callctl.hangUp.d' : 'callctl.mute.d') })),
        get: (s) => s.device.controls.hangUpOnce ?? false, set: (v) => cmd('setControl', { control: 'hangUpOnce', value: v }), enabled: aapReady,
      }),
    ], t('callctl.foot'), { badge: 'exp' }));
  }
  if (exp && (c.sleepDetection || ctl.sleepDetection != null)) {
    p.append(group(t('sleep.title'), [controlToggle('sleepDetection', t('sleep.t'), t('sleep.sub'))], t('sleep.foot'), { badge: 'exp' }));
  }
  if (exp && c.headTracking && s.caps.callControl) p.append(gesturesGroup(s));
  if (exp && c.caseSpeaker) {
    p.append(group(t('case.title'), [controlToggle('caseSounds', t('case.sounds'), t('case.sounds.sub'))], null, { badge: 'exp' }));
  }
  if (s.caps.media) {
    // Icon-only buttons: the label names them for tooltips and screen readers.
    const media = (action, cls, icon, label) => {
      const b = btn('', () => cmd('media', { action }), cls, icon);
      b.setAttribute('aria-label', label);
      b.title = label;
      return b;
    };
    const remote = h('div', { class: 'row-actions', style: 'justify-content:center;padding:12px' },
      media('previous', 'gray', 'prev', t('remote.previous')),
      media('playpause', '', 'playpause', t('remote.playPause')),
      media('next', 'gray', 'next', t('remote.next')));
    p.append(group(t('remote.title'), [remote], t('remote.foot')));
  }
}

// Head gestures: answer calls with a nod, decline with a shake.
function gesturesGroup(s) {
  const rows = [];
  if (s.caps.callSetup === 'notification-access') {
    // Ringing calls are seen through their notifications.
    rows.push(notice('orange', 'warning', t('announce.access.t'), t('gest.access.d'), [btn(t('common.openSettings'), () => open('settings:notification-access'), 'small')]));
  } else if (s.caps.callSetup) {
    rows.push(notice('orange', 'warning', t('gest.perm.t'), t('gest.perm.d'), [btn(t('common.allow'), () => requestPermission('calls'), 'small')]));
  }
  rows.push(settingToggle('headGestures', t('gest.toggle'), t('gest.toggle.sub'), { icon: 'head', iconColor: '#30b0c7', enabled: (s) => !s.caps.callSetup }));
  const status = h('span');
  const tryBtn = btn(t('common.start'), () => cmd('gestureTest', { on: !S.state.gestures?.test }), 'small');
  bind((s) => {
    const on = !!s.gestures?.test;
    tryBtn.lastChild.textContent = on ? t('common.stop') : t('common.start');
    tryBtn.classList.toggle('gray', on);
    tryBtn.toggleAttribute('disabled', !aapReady(s) || !!(s.gestures && !s.gestures.test));
    const recent = S.lastGesture && Date.now() - S.lastGesture.at < 4000;
    if (!recent) {
      status.textContent = on ? t('gest.listening') : t('gest.try.sub');
      status.classList.remove('flash');
    }
  });
  S.gestureStatus = status;
  rows.push(row({ title: t('gest.try'), sub: status, right: tryBtn }));
  return group(t('gest.title'), rows, t('gest.foot'), { badge: 'exp' });
}

function onGesture(m) {
  const label = t(m.gesture === 'nod' ? 'gest.nod' : 'gest.shake');
  if (!m.test) {
    toast(t('gest.title'), t(m.gesture === 'nod' ? 'gest.answered' : 'gest.declined'));
    return;
  }
  S.lastGesture = { at: Date.now(), gesture: m.gesture };
  const st = S.gestureStatus;
  if (st?.isConnected) {
    st.textContent = '✓ ' + label;
    st.classList.remove('flash');
    void st.offsetWidth;
    st.classList.add('flash');
    setTimeout(runUpdaters, 4100);
  } else {
    toast(t('gest.title'), label);
  }
}

// eqGroup: the three-band equalizer stored in the AirPods (newer firmware).
// Bands run 0..100 with 50 flat; the UI shows them around zero.
function eqGroup() {
  const eq = (s) => s.device?.controls?.eq;
  const send = (patch) => cmd('setEQ', { ...eq(S.state), ...patch });
  const custom = (s) => aapReady(s) && !!eq(s)?.on;
  const band = (k) => sliderRow(t('eq.' + k), slider({
    key: 'eq.' + k, min: 0, max: 100, step: 1,
    get: (s) => eq(s)?.[k], set: (v) => send({ [k]: v }), enabled: custom,
    format: (v) => (v > 50 ? '+' : '') + (v - 50),
  }));
  const reset = btn(t('eq.reset'), () => send({ low: 50, mid: 50, high: 50 }), 'gray small');
  bind((s) => reset.toggleAttribute('disabled', !custom(s)));
  return group(t('eq.title'), [
    h('div', { class: 'row col' }, segmented({
      key: 'eq.on', full: true, label: t('eq.title'), options: [{ value: false, label: t('eq.default') }, { value: true, label: t('eq.custom') }],
      get: (s) => !!eq(s)?.on, set: (v) => send({ on: v }), enabled: aapReady,
    })),
    band('low'), band('mid'), band('high'),
    h('div', { class: 'row' }, h('div', { class: 'row-actions', style: 'flex:1;justify-content:flex-end' }, reset)),
  ], t('eq.foot'), { badge: 'exp' });
}

function sliderRowSeg(title, seg) {
  nameControls(seg, title);
  return h('div', { class: 'row col' }, h('div', { class: 'title' }, title), seg);
}

function pageAudio(p) {
  const s = S.state;
  p.append(h('p', { class: 'page-sub', text: t('audio.sub') }));
  if (s.caps.volume && s.audio) {
    p.append(group(t('audio.volume'), [sliderRow(t('audio.output'), slider({
      key: 'volume', min: 0, max: 1, step: 0.01,
      get: (s) => s.audio?.volume, set: (v) => cmd('setVolume', { value: v }),
      format: (v) => Math.round(v * 100) + '%',
    }))]));
  }
  if (s.caps.balance && s.audio) {
    p.append(group(t('audio.balance'), [sliderRow(t('audio.balance.t'), slider({
      key: 'balance', min: -1, max: 1, step: 0.05,
      get: (s) => s.audio?.balance, set: (v) => cmd('setBalance', { value: v }),
      left: t('short.left'), right: t('short.right'),
      format: (v) => (Math.abs(v) < 0.025 ? t('audio.center') : (v < 0 ? t('short.left') : t('short.right')) + ' ' + Math.round(Math.abs(v) * 100) + '%'),
    }))], t('audio.balance.foot')));
  }
  // Sound quality: SyncPods can't pick the codec, but can say how to get AAC.
  const qKey = 'quality.' + (['windows', 'linux', 'android'].includes(s.platform) ? s.platform : 'generic');
  p.append(group(t('quality.title'), [notice('blue', 'wave', t('quality.aac'), t(qKey))], t('quality.foot')));
  const d = s.device;
  if (s.caps.audioShare) p.append(shareGroup());
  if (d && s.caps.aap && d.model.caps.personalizedVolume) {
    p.append(group(t('pv.title'), [controlToggle('personalizedVolume', t('pv.title'), t('pv.sub'))], t('pv.foot')));
  }
  if (d && s.caps.aap && d.controls.eq) p.append(eqGroup());
  if (d && d.hearingAidSettings && d.model.caps.hearingHealth) p.append(hearingAidGroup());

  // Spatial audio & head tracking
  const spatial = [row({ icon: 'globe', iconColor: 'var(--indigo)', title: t('spatial.t'), sub: t('spatial.d'), right: h('span', { class: 'st no', text: t('st.no') }) })];
  if (d && s.caps.aap && d.model.caps.headTracking) {
    spatial.push(row({
      icon: 'head', iconColor: '#30b0c7', title: [t('head.t'), badge('exp')], sub: t('head.d'),
      right: btn(d.headTracking ? t('head.stop') : t('head.start'), () => cmd('headTracking', { on: !S.state.device.headTracking }), d.headTracking ? 'gray small' : 'small'),
    }));
  }
  p.append(group(t('spatial.group'), spatial));
  if (d && d.headTracking) p.append(headView());

  // Background sounds
  const kinds = SOUND_KINDS.map((k) => ({ value: k, label: t('sound.' + k) }));
  // On phones the button shows only its icon, leaving the list room for
  // long names; its label stays available to screen readers.
  const playBtn = btn('', async () => {
    if (S.sounds.playing) S.sounds.stop(); else await S.sounds.play(S.soundKind);
    showPlaying();
  }, 'small icon-narrow', 'play');
  const showPlaying = () => {
    const label = S.sounds.playing ? t('sound.stop') : t('sound.play');
    playBtn.lastChild.textContent = label;
    playBtn.firstChild.innerHTML = art.icon(S.sounds.playing ? 'pause' : 'play');
    playBtn.setAttribute('aria-label', label);
    playBtn.title = label;
  };
  showPlaying();
  // The list is the row's title: a separate "Sound" label left too little
  // room for long names on phones.
  const kindSel = h('select', { class: 'input', style: 'width:100%;max-width:340px', 'aria-label': t('sound.kind') },
    ...kinds.map((k) => h('option', { value: k.value, text: k.label })));
  kindSel.value = S.soundKind;
  kindSel.addEventListener('change', async () => { S.soundKind = kindSel.value; if (S.sounds.playing) await S.sounds.play(S.soundKind); });
  const vol = slider({ key: 'soundVol', min: 0, max: 1, step: 0.01, get: () => S.sounds.volume, set: (v) => { S.sounds.setVolume(v); return true; }, live: (v) => S.sounds.setVolume(v) });
  p.append(group(t('sound.title'), [
    row({ icon: 'sound', iconColor: '#30b0c7', title: kindSel, right: playBtn }),
    sliderRow(t('sound.volume'), vol),
  ], t('sound.foot')));

  // Live Listen
  const liveBtn = btn(S.live.active ? t('live.stop') : t('live.start'), async () => {
    if (S.live.active) S.live.stop();
    else {
      try { await S.live.start(); } catch (e) { toast(t('err.title'), t('live.denied'), true); }
    }
    liveBtn.lastChild.textContent = S.live.active ? t('live.stop') : t('live.start');
    liveBtn.classList.toggle('gray', S.live.active);
  }, S.live.active ? 'small gray' : 'small', 'sound');
  const liveVol = slider({ key: 'liveVol', min: 0, max: 2, step: 0.05, get: () => S.live.volume, set: (v) => { S.live.setVolume(v); return true; }, live: (v) => S.live.setVolume(v), format: (v) => Math.round(v * 100) + '%' });
  p.append(group(t('live.title'), [
    row({ icon: 'head', iconColor: '#ff9500', title: [t('live.t'), badge('exp')], sub: t('live.d'), right: liveBtn }),
    sliderRow(t('live.gain'), liveVol),
  ], t('live.foot')));

  p.append(group(t('access.title'), [
    row({ icon: 'head', iconColor: '#007aff', title: t('access.mono'), sub: t('access.mono.d'), chevron: 'external', onClick: () => open('settings:accessibility') }),
    row({ icon: 'wave', iconColor: '#ff2d55', title: t('access.sound'), sub: t('access.sound.d'), chevron: 'external', onClick: () => open('settings:sound') }),
  ]));
}

// Share Audio: the same sound on the AirPods and a second output.
function shareGroup() {
  const card = h('div');
  bind((s) => {
    const sh = s.share;
    const sig = JSON.stringify([s.language, !!s.device?.connected, sh]);
    if (card.dataset.sig === sig) return;
    card.dataset.sig = sig;
    const rows = [];
    if (!s.device?.connected) {
      rows.push(row({ title: t('share.connect') }));
    } else if (!sh) {
      rows.push(row({ title: t('share.searching') }));
    } else if (!sh.airpods) {
      rows.push(row({ title: t('share.noPods'), right: btn(t('access.sound'), () => open('settings:sound'), 'gray small') }));
    } else if (sh.active?.length) {
      const names = sh.active.filter((id) => id !== sh.airpods).map((id) => sh.outputs.find((o) => o.id === id)?.name || id);
      rows.push(row({ icon: 'wave', iconColor: '#ff2d55', title: t('share.active', { name: names.join(', ') }), right: btn(t('share.stop'), () => cmd('stopSharing'), 'gray small') }));
    } else {
      const others = sh.outputs.filter((o) => o.id !== sh.airpods);
      for (const o of others) {
        rows.push(row({
          icon: o.bluetooth ? 'bluetooth' : 'sound', iconColor: o.bluetooth ? 'var(--accent)' : '#8e8e93',
          title: o.name, sub: o.bluetooth ? t('share.bt') : t('share.output'),
          right: btn(t('share.start'), () => cmd('shareAudio', { with: o.id }), 'small'),
        }));
      }
      if (!others.length) rows.push(row({ title: t('share.none'), sub: t('share.none.d'), right: btn(t('common.openBluetooth'), () => open('settings:bluetooth'), 'gray small') }));
    }
    card.replaceChildren(...rows);
  });
  return group(t('share.title'), [card], t('share.foot'), { badge: 'exp' });
}

function headView() {
  const head = h('div', { class: 'head3d' }, h('div', { class: 'skull' }), h('div', { class: 'eye l' }), h('div', { class: 'eye r' }),
    h('div', { class: 'nose' }), h('div', { class: 'pod l' }), h('div', { class: 'pod r' }));
  const vals = h('div', { class: 'head-values' });
  S.headView = { head, vals };
  S.headCal = null;
  const recenter = btn(t('head.recenter'), () => { S.headCal = null; }, 'gray small');
  return group(t('head.live'), [h('div', { class: 'head-stage' }, head), vals,
    h('div', { class: 'row-actions', style: 'justify-content:center;padding:0 0 14px' }, recenter)], t('head.foot'), { badge: 'exp' });
}

// updateHead decodes orientation the way community tools do: the first
// samples give the neutral position; then pitch is the mean of o2 and o3 and
// yaw half their difference (32000 = 180°).
function updateHead(sample) {
  const v = S.headView;
  if (!v || !v.head.isConnected) return;
  const [o1, o2, o3] = sample.orientation;
  if (!o1 && !o2 && !o3) return; // the first samples come before the sensors settle
  let c = S.headCal;
  if (!c || c.n < 10) {
    c = S.headCal = c || { n: 0, o2: 0, o3: 0 };
    c.o2 += o2; c.o3 += o3; c.n++;
    if (c.n < 10) return;
    c.o2 /= 10; c.o3 /= 10;
  }
  const n2 = o2 - c.o2, n3 = o3 - c.o3;
  const pitch = ((n2 + n3) / 2 / 32000) * 180;
  const yaw = ((n2 - n3) / 2 / 32000) * 180;
  v.head.style.transform = `rotateY(${yaw.toFixed(1)}deg) rotateX(${(-pitch).toFixed(1)}deg)`;
  v.vals.textContent = `${t('head.yaw')} ${Math.round(yaw)}°   ${t('head.pitch')} ${Math.round(pitch)}°   h ${sample.horizontalAccel}   v ${sample.verticalAccel}`;
}

function pageBattery(p) {
  const s = S.state;
  p.append(h('p', { class: 'page-sub', text: t('battery.sub') }));
  if (!s.device) { p.append(noDevice()); return; }
  p.append(group('', [h('div', { style: 'padding:22px 10px 20px' }, batteryRings(true))], (s) => {
    if (!s.device) return '';
    const b = s.device.battery;
    const held = [b.left, b.right, b.case, b.single].some((x) => x && x.optimized);
    const caseLast = b.case && !b.case.available && b.case.lastKnown;
    return t('battery.source.' + (b.source || 'none') + '.d') + (held ? ' ' + t('battery.optimizedNow') : '') +
      (caseLast ? ' ' + t('battery.lastKnown', { time: asOf(b.case.seen) }) : '');
  }));
  p.append(historyGroup());
  const dc = s.device.model.caps;
  if (s.caps.aap && s.settings.experimental && (dc.case || dc.singleBattery || s.device.controls.chargeLimit != null)) {
    p.append(group(t('battery.care'), [controlToggle('chargeLimit', t('battery.limit'), t('battery.limit.sub'))], null, { badge: 'exp' }));
  }
  p.append(group(t('battery.notify'), [
    settingToggle('lowBattery', t('battery.low'), t('battery.low.sub')),
    sliderRow(t('battery.threshold'), slider({
      key: 'lowLevel', min: 5, max: 50, step: 5,
      get: (s) => s.settings.lowBatteryLevel, set: (v) => setSettings({ lowBatteryLevel: v }),
      enabled: (s) => s.settings.lowBattery, format: (v) => v + '%',
    })),
    row({ title: t('battery.test'), right: btn(t('common.test'), () => cmd('testNotification'), 'gray small') }),
  ]));
  p.append(group(t('battery.tips'), [
    row({ icon: 'bolt', iconColor: 'var(--green)', title: t('battery.tip1.t'), sub: t('battery.tip1.d') }),
    row({ icon: 'info', iconColor: '#8e8e93', title: t('battery.tip2.t'), sub: t('battery.tip2.d') }),
  ]));
}

// ---------------------------------------------------------------------------
// Battery history

// History samples are [time, left, right, case, single, flags]; levels are
// -1 when unknown and flag bit (idx - 1) means that part was charging. The
// colors are categorical slots checked for color vision deficiency on both
// themes' cards (see app.css).
const HIST_SERIES = [
  { idx: 1, part: 'left', color: 'var(--series-1)' },
  { idx: 2, part: 'right', color: 'var(--series-2)' },
  { idx: 3, part: 'case', color: 'var(--series-3)' },
  { idx: 4, part: 'single', color: 'var(--series-1)' },
];

function fmtMinutes(min) {
  const hh = Math.floor(min / 60);
  const mm = min % 60;
  if (!hh) return t('time.m', { m: mm });
  return mm ? t('time.hm', { h: hh, m: mm }) : t('time.h', { h: hh });
}

function fmtHistTime(sec, range) {
  const d = new Date(sec * 1000);
  return range === 'week'
    ? d.toLocaleString(S.lang, { weekday: 'short', hour: 'numeric', minute: '2-digit' })
    : d.toLocaleTimeString(S.lang, { hour: 'numeric', minute: '2-digit' });
}

// histTicks: every six hours for a day, the middle of each day for a week.
function histTicks(t0, t1, range) {
  const out = [];
  const d = new Date(t0 * 1000);
  if (range === 'week') {
    d.setHours(12, 0, 0, 0);
    if (d.getTime() / 1000 < t0) d.setDate(d.getDate() + 1);
    for (; d.getTime() / 1000 <= t1; d.setDate(d.getDate() + 1)) {
      out.push({ t: d.getTime() / 1000, label: d.toLocaleDateString(S.lang, { weekday: 'short' }) });
    }
  } else {
    d.setMinutes(0, 0, 0);
    while (d.getTime() / 1000 < t0 || d.getHours() % 6) d.setHours(d.getHours() + 1);
    for (; d.getTime() / 1000 <= t1; d.setHours(d.getHours() + 6)) {
      out.push({ t: d.getTime() / 1000, label: d.toLocaleTimeString(S.lang, { hour: 'numeric', minute: '2-digit' }) });
    }
  }
  return out;
}

const escXML = (v) => String(v).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
const charged = (s, se) => (s[5] & (1 << (se.idx - 1))) !== 0;
function histValue(s, se) {
  if (s[se.idx] < 0) return h('span', { text: '—', 'aria-label': t('history.unknown') });
  return h('span', {}, s[se.idx] + '%', charged(s, se) ? h('span', { class: 'chg', title: t('history.charging') }, h('span', { 'aria-hidden': 'true', text: ' ⚡\uFE0E' }), h('span', { class: 'sr', text: ' ' + t('history.charging') })) : null);
}

// historyGroup charts each AirPod's battery (and the case's) over the last
// day or week. Lines break where SyncPods didn't see the AirPods. Pointer,
// touch or the arrow keys show every value at a moment; the table view lists
// the same values for screen readers and anyone who prefers numbers.
function historyGroup() {
  let data = null;
  let range = S.histRange || 'day';
  let showTable = false;
  let model = null; // the drawn chart, for the pointer
  let focus = -1; // sample under the crosshair

  const plot = h('div', { class: 'hist-plot', tabindex: '0', role: 'group', 'aria-label': t('history.aria') });
  const tip = h('div', { class: 'hist-tip', hidden: true, 'aria-live': 'polite' });
  const wrap = h('div', { class: 'hist-wrap' }, plot, tip);
  const legend = h('div', { class: 'hist-legend' });
  const table = h('div', { class: 'hist-table', hidden: true });
  const empty = h('p', { class: 'hist-empty', text: t('history.empty'), hidden: true });
  const tableBtn = btn(t('history.table'), () => { showTable = !showTable; draw(); }, 'gray small');
  const seg = segmented({
    key: 'histRange', label: t('history.title'),
    options: [{ value: 'day', label: t('history.day') }, { value: 'week', label: t('history.week') }],
    get: () => range,
    set: (v) => { range = S.histRange = v; focus = -1; draw(); return true; },
  });
  const body = h('div', { class: 'hist' }, h('div', { class: 'hist-bar' }, seg, tableBtn), legend, wrap, table, empty);

  async function load() {
    try { data = await api('/api/history'); } catch { return; }
    draw();
  }

  function draw() {
    if (!data) return;
    const span = range === 'week' ? 7 * 86400 : 86400;
    const t1 = Math.floor(Date.now() / 1000);
    const t0 = t1 - span;
    const gap = data.gap || 900;
    const pts = data.samples.filter((s) => s[0] >= t0 && s[0] <= t1);
    const single = pts.some((s) => s[4] >= 0) && !pts.some((s) => s[1] >= 0 || s[2] >= 0);
    const series = HIST_SERIES.filter((se) => (se.part === 'single') === single && pts.some((s) => s[se.idx] >= 0));
    const any = series.length > 0;
    empty.hidden = any;
    tableBtn.hidden = !any;
    legend.hidden = !any || series.length < 2;
    wrap.hidden = !any || showTable;
    table.hidden = !any || !showTable;
    tableBtn.lastChild.textContent = showTable ? t('history.chart') : t('history.table');
    model = null;
    if (!any) return;
    legend.replaceChildren(...series.map((se) => h('span', { class: 'key' }, h('i', { style: 'background:' + se.color }), t('part.' + se.part))));
    if (showTable) { drawTable(pts, series); return; }

    const W = Math.max(260, Math.round(plot.clientWidth || 600));
    const H = 196;
    const L = 42, R = 14, T = 12, B = 26;
    const x = (tt) => L + ((tt - t0) / span) * (W - L - R);
    const y = (v) => T + ((100 - v) / 100) * (H - T - B);
    let svg = `<svg viewBox="0 0 ${W} ${H}" width="${W}" height="${H}" aria-hidden="true">`;
    for (const v of [0, 50, 100]) {
      svg += `<line class="grid" x1="${L}" x2="${W - R}" y1="${y(v)}" y2="${y(v)}"/><text class="ytick" x="${L - 8}" y="${y(v) + 4}">${v}%</text>`;
    }
    for (const tk of histTicks(t0, t1, range)) {
      const tx = x(tk.t);
      if (tx > L + 16 && tx < W - R - 16) svg += `<text class="xtick" x="${tx.toFixed(1)}" y="${H - 6}">${escXML(tk.label)}</text>`;
    }
    for (const se of series) {
      const segs = [];
      let cur = [];
      pts.forEach((s, i) => {
        if (s[se.idx] < 0 || (i > 0 && s[0] - pts[i - 1][0] > gap)) { if (cur.length) segs.push(cur); cur = []; }
        if (s[se.idx] >= 0) cur.push(x(s[0]).toFixed(1) + ' ' + y(s[se.idx]).toFixed(1));
      });
      if (cur.length) segs.push(cur);
      for (const sg of segs) {
        if (sg.length > 1) svg += `<path class="line" d="M${sg.join('L')}" style="stroke:${se.color}"/>`;
      }
      // Lone samples (a glance at the open case) and the latest value are dots.
      for (const sg of segs) {
        if (sg.length === 1) { const [cx, cy] = sg[0].split(' '); svg += `<circle class="dot" cx="${cx}" cy="${cy}" r="4" style="fill:${se.color}"/>`; }
      }
      let last = null;
      for (let i = pts.length - 1; i >= 0 && !last; i--) if (pts[i][se.idx] >= 0) last = pts[i];
      if (last && t1 - last[0] <= gap) svg += `<circle class="dot" cx="${x(last[0]).toFixed(1)}" cy="${y(last[se.idx]).toFixed(1)}" r="4" style="fill:${se.color}"/>`;
    }
    svg += `<line class="cross" x1="0" x2="0" y1="${T}" y2="${H - B}" visibility="hidden"/></svg>`;
    plot.innerHTML = svg;
    model = { pts, series, x, W, L, R, t0, span, gap };
    if (focus >= pts.length) focus = -1;
    showFocus();
  }

  function drawTable(pts, series) {
    // The last sample of every hour (day) or six hours (week), newest first.
    const bucket = range === 'week' ? 6 * 3600 : 3600;
    const rows = new Map();
    for (const s of pts) rows.set(Math.floor(s[0] / bucket), s);
    const head = h('tr', {}, h('th', { text: t('history.time') }), ...series.map((se) => h('th', { text: t('part.' + se.part) })));
    const trs = [...rows.values()].reverse().map((s) => h('tr', {}, h('td', { text: fmtHistTime(s[0], range) }), ...series.map((se) => h('td', {}, histValue(s, se)))));
    table.replaceChildren(h('table', {}, h('thead', {}, head), h('tbody', {}, ...trs)));
  }

  function nearest(clientX) {
    const r = plot.getBoundingClientRect();
    const px = ((clientX - r.left) * model.W) / r.width;
    const tt = model.t0 + ((px - model.L) / (model.W - model.L - model.R)) * model.span;
    const p = model.pts;
    let lo = 0, hi = p.length - 1;
    while (lo < hi) { const mid = (lo + hi) >> 1; if (p[mid][0] < tt) lo = mid + 1; else hi = mid; }
    if (lo > 0 && Math.abs(p[lo - 1][0] - tt) < Math.abs(p[lo][0] - tt)) lo--;
    // Snap to the nearest sample, but not across a long stretch without any.
    return Math.abs(p[lo][0] - tt) <= Math.max(model.gap, model.span * 0.04) ? lo : -1;
  }

  function showFocus() {
    const line = plot.querySelector('.cross');
    if (!model || focus < 0 || !line) {
      tip.hidden = true;
      if (line) line.setAttribute('visibility', 'hidden');
      return;
    }
    const s = model.pts[focus];
    const cx = model.x(s[0]);
    line.setAttribute('x1', cx);
    line.setAttribute('x2', cx);
    line.setAttribute('visibility', 'visible');
    tip.replaceChildren(h('div', { class: 'when', text: fmtHistTime(s[0], range) }),
      ...model.series.map((se) => h('div', { class: 'v' }, h('i', { style: 'background:' + se.color }), h('b', {}, histValue(s, se)), h('span', { text: t('part.' + se.part) }))));
    tip.hidden = false;
    const w = plot.getBoundingClientRect().width;
    const at = (cx * w) / model.W;
    const tw = tip.offsetWidth;
    tip.style.left = Math.max(0, Math.min(at + 12 + tw > w ? at - tw - 12 : at + 12, w - tw)) + 'px';
  }

  const point = (e) => { if (model && model.pts.length) { focus = nearest(e.clientX); showFocus(); } };
  plot.addEventListener('pointermove', point);
  plot.addEventListener('pointerdown', point);
  plot.addEventListener('pointerleave', () => { focus = -1; showFocus(); });
  plot.addEventListener('focus', () => { if (model && focus < 0 && model.pts.length) { focus = model.pts.length - 1; showFocus(); } });
  plot.addEventListener('blur', () => { focus = -1; showFocus(); });
  plot.addEventListener('keydown', (e) => {
    if (!model || !model.pts.length) return;
    const n = model.pts.length;
    if (e.key === 'ArrowLeft') focus = focus < 0 ? n - 1 : Math.max(0, focus - 1);
    else if (e.key === 'ArrowRight') focus = focus < 0 ? n - 1 : Math.min(n - 1, focus + 1);
    else if (e.key === 'Home') focus = 0;
    else if (e.key === 'End') focus = n - 1;
    else if (e.key === 'Escape') focus = -1;
    else return;
    e.preventDefault();
    showFocus();
  });

  let pending = 0;
  const ro = new ResizeObserver(() => {
    cancelAnimationFrame(pending);
    pending = requestAnimationFrame(() => { if (body.isConnected && !showTable) draw(); });
  });
  ro.observe(wrap);
  const timer = setInterval(() => {
    if (!body.isConnected) { clearInterval(timer); ro.disconnect(); return; }
    load();
  }, 60000);
  load();
  return group(t('history.title'), [body], t('history.foot'));
}

function signalBars(rssi) {
  const level = rssi >= -55 ? 4 : rssi >= -67 ? 3 : rssi >= -78 ? 2 : 1;
  return h('span', { class: 'signal', title: rssi + ' dBm' }, ...[1, 2, 3, 4].map((i) => h('i', { class: i <= level ? 'on' : '' })));
}

function miniBattery(n) {
  const f = (p, k) => (p && p.available ? `${t('short.' + k)} ${p.level}%${p.charging ? '⚡' : ''}` : null);
  const parts = n.model.caps.singleBattery ? [f(n.single, 'single')] : [f(n.left, 'left'), f(n.right, 'right'), f(n.case, 'case')];
  return parts.filter(Boolean).join(' · ') || t('battery.unknown');
}

function pageDevices(p) {
  const s = S.state;
  p.append(h('p', { class: 'page-sub', text: t('devices.sub') }));
  p.append(adapterNotice());
  const d = s.device;
  if (d) {
    const rows = [
      row({ icon: 'airpods', iconColor: 'var(--accent)', title: boundText((s) => s.device?.name), sub: boundText((s) => s.device ? `${s.device.model.name}${s.device.address ? ' · ' + s.device.address : ''}` : '') }),
      row({ title: t('devices.status'), right: value((s) => (s.device?.connected ? t('status.connected') : s.device?.nearby ? t('status.nearby') : t('status.notConnected'))) }),
    ];
    if (s.caps.aap) rows.push(row({ title: t('devices.aap'), right: value((s) => t('aapState.' + (s.device?.aap || 'unavailable'))) }));
    const actions = [];
    if (s.caps.connectControl && d.address) {
      actions.push(d.connected
        ? btn(t('devices.disconnect'), () => cmd('disconnect', { address: d.address }), 'gray small')
        : btn(t('devices.connect'), () => cmd('connect', { address: d.address }), 'small'));
    }
    if (s.caps.aap && d.connected) actions.push(btn(t('devices.reconnectAap'), () => cmd('reconnectAAP'), 'gray small'));
    if (actions.length) rows.push(h('div', { class: 'row' }, h('div', { class: 'row-actions', style: 'flex:1' }, ...actions)));
    p.append(group(t('devices.current'), rows));
  }

  // Classic devices list (rebuilt by an updater).
  const classicCard = h('div');
  bind((s) => {
    const sig = JSON.stringify(s.classic);
    if (classicCard.dataset.sig === sig) return;
    classicCard.dataset.sig = sig;
    const rows = s.classic.map((c) => {
      const actions = [];
      if (!c.active && c.connected) actions.push(btn(t('devices.use'), () => cmd('selectDevice', { address: c.address }), 'gray small'));
      if (s.caps.connectControl) {
        actions.push(c.connected
          ? btn(t('devices.disconnect'), () => cmd('disconnect', { address: c.address }), 'gray small')
          : btn(t('devices.connect'), () => cmd('connect', { address: c.address }), 'small'));
      }
      const subParts = [c.connected ? t('status.connected') : c.paired ? t('devices.paired') : t('status.notConnected')];
      if (c.apple) subParts.push(t('devices.apple'));
      if (c.active) subParts.push(t('devices.active'));
      return row({ icon: c.apple ? 'airpods' : 'bluetooth', iconColor: c.connected ? 'var(--accent)' : '#8e8e93', title: c.name || c.address, sub: subParts.join(' · '), right: h('div', { class: 'row-actions' }, ...actions) });
    });
    if (!rows.length) rows.push(row({ title: t('devices.noneClassic'), sub: t('devices.noneClassic.d'), right: btn(t('common.openBluetooth'), () => open('settings:bluetooth'), 'gray small') }));
    classicCard.replaceChildren(...rows);
  });
  p.append(group(t('devices.bluetooth'), [classicCard], t('devices.bluetooth.foot')));

  const nearbyCard = h('div');
  bind((s) => {
    const sig = JSON.stringify([s.device?.aap, s.settings.bleScan, !!s.scan?.unfiltered, s.nearby.map((n) => [n.address, n.mine, Math.round(n.rssi / 6), miniBattery(n)])]);
    if (nearbyCard.dataset.sig === sig) return;
    nearbyCard.dataset.sig = sig;
    const rows = s.nearby.map((n) => row({
      icon: 'airpods', iconColor: n.mine ? 'var(--green)' : '#8e8e93',
      title: [n.model.name, n.mine ? h('span', { class: 'badge green', text: t('devices.yours') }) : null],
      sub: miniBattery(n), right: signalBars(n.rssi),
    }));
    if (!rows.length) {
      if (s.settings.bleScan && s.device?.aap === 'connected') rows.push(row({ title: t('devices.scanPaused'), sub: t('devices.scanPaused.d') }));
      else rows.push(row({ title: s.settings.bleScan ? t('devices.noneNearby') : t('devices.scanOff'), sub: t('devices.noneNearby.d') }));
    }
    if (s.scan?.unfiltered) rows.push(row({ icon: 'info', iconColor: '#8e8e93', title: t('scan.unfiltered.t'), sub: t('scan.unfiltered.d') }));
    nearbyCard.replaceChildren(...rows);
  });
  if (s.caps.ble) p.append(group(t('devices.nearby'), [nearbyCard], t('devices.nearby.foot')));

  const det = [];
  if (s.caps.ble) {
    det.push(settingToggle('bleScan', t('devices.scan'), t('devices.scan.sub')));
    det.push(settingToggle('popup', t('devices.popup'), s.popupSupported ? t('devices.popup.sub') : t('devices.popup.subNotify')));
    det.push(sliderRow(t('devices.range'), slider({
      key: 'rssi', min: -95, max: -40, step: 1,
      get: (s) => s.settings.rssiThreshold, set: (v) => setSettings({ rssiThreshold: v }),
      left: t('devices.far'), right: t('devices.near'), format: (v) => v + ' dBm',
    }), t('devices.range.sub')));
    det.push(row({ title: t('devices.testPopup'), right: btn(t('common.show'), () => cmd('testPopup'), 'gray small') }));
    p.append(group(t('devices.detection'), det));
  }

  const sel = h('select', { class: 'input' }, h('option', { value: '0', text: t('devices.modelAuto') }),
    ...(S.meta.models || []).map((m) => h('option', { value: String(m.productId), text: m.name + (m.verified ? '' : ' *') })));
  sel.addEventListener('change', () => setSettings({ modelOverride: +sel.value }));
  bind((s) => { if (document.activeElement !== sel) sel.value = String(s.settings.modelOverride || 0); });
  const modelGroup = group(t('devices.model'), [row({ title: t('devices.modelPick'), right: sel })], t('devices.model.foot'));
  modelGroup.id = 'model-group';
  p.append(modelGroup);
  p.append(keysGroup(s));

  const ld = seenDevice(s);
  if (ld) {
    const lb = ld.battery ? miniBattery({ model: { caps: {} }, ...ld.battery }) : '';
    p.append(group(t('devices.lastSeen'), [row({ icon: 'location', iconColor: 'var(--green)', title: ld.name, sub: t('lastSeen.sub', { time: dateTime(ld.seen) }) + (lb ? ' · ' + lb : '') })], t('lastSeen.foot')));
  }
}

// seenDevice: the remembered AirPods, when SyncPods has really seen them
// (keys imported from another install come without a name or date).
function seenDevice(s) {
  const ld = s.settings.lastDevice;
  return ld && ld.name && ld.seen > '2000' ? ld : null;
}

// keysGroup moves the AirPods' broadcast keys between SyncPods installs:
// where the control channel works (Linux, Android) SyncPods reads them from
// the AirPods; elsewhere (Windows) they give exact battery from broadcasts.
function keysGroup(s) {
  const rows = [];
  const field = (attrs) => h('input', { class: 'input mono', spellcheck: 'false', autocomplete: 'off', style: 'flex:1;min-width:0', ...attrs });
  const line = (title, sub, ...right) => h('div', { class: 'row col' },
    h('div', { class: 'main' }, h('div', { class: 'title', text: title }), h('div', { class: 'sub', text: sub })),
    h('div', { class: 'row-actions', style: 'flex-wrap:nowrap;align-items:flex-start' }, ...right));
  if (s.keyCode) {
    // Shown whole, wrapped, so it can also be typed on the other device.
    const code = h('code', { class: 'mono keycode', 'aria-label': t('keys.export') });
    bind((s) => { code.textContent = s.keyCode || ''; });
    rows.push(line(t('keys.export'), t('keys.export.sub'), code, btn(t('keys.copy'), async () => {
      try {
        await navigator.clipboard.writeText(code.textContent);
        toast(t('keys.title'), t('keys.copied'));
      } catch (e) {
        // Android WebView often has no Clipboard API: copy the selection instead,
        // and if even that is refused, leave the code selected for a long press.
        const range = document.createRange();
        range.selectNodeContents(code);
        const sel = getSelection();
        sel.removeAllRanges();
        sel.addRange(range);
        let copied = false;
        try { copied = document.execCommand('copy'); } catch (e2) { /* not supported */ }
        if (copied) toast(t('keys.title'), t('keys.copied'));
      }
    }, 'small')));
  }
  const input = field({ placeholder: 'SPK1-…', 'aria-label': t('keys.import') });
  rows.push(line(t('keys.import'), t('keys.import.sub'), input, btn(t('keys.importBtn'), async () => {
    if (await cmd('importKeys', { code: input.value })) {
      input.value = '';
      toast(t('keys.title'), t('keys.imported'));
    }
  }, 'small')));
  return group(t('keys.title'), rows, t('keys.foot'), { badge: 'exp' });
}

function pageAbout(p) {
  const s = S.state;
  p.append(h('p', { class: 'page-sub', text: t('about.sub') }));
  if (!s.device) { p.append(noDevice()); return; }
  p.append(aapNotice());

  const input = h('input', { class: 'input', maxlength: 32, style: 'flex:1', placeholder: t('about.name.ph') });
  const save = btn(t('common.save'), async () => {
    const ok = await cmd('rename', { name: input.value });
    if (ok) toast(t('about.renamed'), input.value);
  }, 'small');
  bind((s) => {
    const ready = aapReady(s);
    input.disabled = !ready;
    save.toggleAttribute('disabled', !ready);
    if (document.activeElement !== input) input.value = s.device?.name || '';
  });
  input.addEventListener('keydown', (e) => { if (e.key === 'Enter') save.click(); });
  p.append(group(t('about.name'), [h('div', { class: 'row' }, input, save)], s.caps.aap ? t('about.name.foot') : t('about.name.unsupported')));

  const info = (k, fn, mono) => row({ title: t(k), right: value((s) => fn(s.device) || '—', mono ? 'mono' : '') });
  p.append(group(t('about.info'), [
    info('about.model', (d) => d.model.name),
    info('about.modelNumber', (d) => d.info?.modelNumber),
    info('about.serial', (d) => d.info?.serial, true),
    info('about.serialLeft', (d) => d.info?.serialLeft, true),
    info('about.serialRight', (d) => d.info?.serialRight, true),
    info('about.firmware', (d) => d.info?.firmware, true),
    info('about.hardware', (d) => d.info?.hardware, true),
    info('about.manufacturer', (d) => d.info?.manufacturer),
    info('about.color', (d) => (d.color ? (has('color.' + d.color) ? t('color.' + d.color) : d.color) : null)),
    info('about.address', (d) => d.address, true),
    info('about.productId', (d) => (d.model.productId ? '0x' + d.model.productId.toString(16).toUpperCase().padStart(4, '0') : null), true),
    info('about.modelSource', (d) => t('modelSource.' + d.modelSource)),
  ]));
  p.append(group(t('about.firmware.t'), [notice('blue', 'info', t('about.fw.t'), t('about.fw.d'))]));
  const steps = [1, 2, 3, 4, 5].map((i) => h('li', { text: t('reset.' + i) }));
  p.append(group(t('reset.title'), [h('ol', { class: 'steps' }, ...steps)], t('reset.foot')));
}

function pageFeatures(p) {
  const s = S.state;
  const plat = ['windows', 'linux', 'android'].includes(s.platform) ? s.platform : 'windows';
  if (!S.featPlatform) S.featPlatform = plat;
  p.append(h('p', { class: 'page-sub', text: t('features.sub') }));
  // Only the statuses some feature has: no "Planned" when nothing is planned.
  const used = new Set(FEATURES.flatMap((f) => [f.windows, f.linux, f.android]));
  p.append(h('div', { class: 'legend' }, ...STATUSES.filter((st) => used.has(st)).map((st) => h('span', { class: 'st ' + st, text: t('st.' + st) }))));
  const list = h('div');
  const pick = h('div', { class: 'platform-pick' }, segmented({
    key: 'featPlat', full: true, label: t('nav.features'),
    options: ['windows', 'linux', 'android'].map((x) => ({ value: x, label: t('platform.' + x) + (x === s.platform ? ' •' : '') })),
    get: () => S.featPlatform,
    set: (v) => { S.featPlatform = v; draw(); return true; },
  }));
  p.append(pick, list);
  function draw() {
    const counts = {};
    for (const f of FEATURES) counts[f[S.featPlatform]] = (counts[f[S.featPlatform]] || 0) + 1;
    const total = FEATURES.length;
    const works = (counts.yes || 0) + (counts.native || 0) + (counts.exp || 0);
    const summary = t('features.summary', { works, total, platform: t('platform.' + S.featPlatform) }) +
      (counts.driver ? ' ' + t('features.driverMore', { n: counts.driver }) : '');
    const top = [h('p', { class: 'page-sub', style: 'margin-top:-6px', text: summary })];
    // On Windows, what the driver adds and where to get it.
    if (counts.driver) {
      top.push(group('', [notice('blue', 'info', t('features.driver.t'), t('features.driver.d'),
        [s.driver ? btn(t('aap.driverSetup'), () => go('driver'), 'small') : btn(t('aap.driverGuide'), () => open(driverGuideURL()), 'gray small')])]));
    }
    list.replaceChildren(...top,
      ...GROUPS.map((g) => group(t('fg.' + g), FEATURES.filter((f) => f.group === g).map((f) =>
        row({ title: t('f.' + f.id), sub: has('f.' + f.id + '.n') ? t('f.' + f.id + '.n') : null, right: h('span', { class: 'st ' + f[S.featPlatform], text: t('st.' + f[S.featPlatform]) }) })))));
  }
  draw();
  p.append(h('p', { class: 'disclaimer', text: t('legal.trademarks') }));
}

// ---------------------------------------------------------------------------
// The SyncPods driver (Windows): what it adds, and its setup. Until Microsoft
// signs the driver, Windows loads it only in test mode with Secure Boot off.
// The steps that change Windows ask for administrator rights (core/driver.go).

const recoveryKeyURL = 'https://account.microsoft.com/devices/recoverykey';

// driverSummary is one line about the driver, for Settings.
function driverSummary(s) {
  const d = s.driver;
  if (!d) return '';
  if (d.busy) return t('driver.state.busy');
  if (d.restart) return t('driver.state.restart');
  if (s.caps.aap) return d.update ? t('driver.state.update') : t('driver.state.ready');
  return d.installed ? t('driver.state.problem') : t('driver.state.none');
}

// The steps that restart the computer or remove the driver ask first, next
// to their button.
const DRIVER_CONFIRM = {
  firmware: ['driver.confirm.firmware', 'driver.saveWork', 'driver.restartNow'],
  restart: ['driver.confirm.restart', 'driver.saveWork', 'driver.restartNow'],
  remove: ['driver.confirm.remove', 'driver.confirm.remove.d', 'driver.remove.go'],
};

function driverAcked() {
  try { return localStorage.getItem('driverAck') === '1'; } catch { return !!S.driverAck; }
}

// driverAckSwitch: "I understand" turns the setup steps on. The page draws
// itself again on a change, so the switch needs no updater of its own.
function driverAckSwitch(on) {
  const input = h('input', { type: 'checkbox', role: 'switch' });
  input.checked = on;
  input.addEventListener('change', () => {
    S.driverAck = input.checked;
    try { localStorage.setItem('driverAck', input.checked ? '1' : '0'); } catch { /* storage off */ }
    runUpdaters();
  });
  return h('label', { class: 'switch' }, input, h('span', { class: 'knob' }));
}

function driverStepBtn(step, label, cls, place, disabled) {
  const b = btn(label, () => {
    if (DRIVER_CONFIRM[step]) { S.driverConfirm = step + ':' + place; runUpdaters(); return; }
    return cmd('driver', { step });
  }, cls);
  if (disabled || S.state.driver.busy) b.setAttribute('disabled', '');
  return b;
}

function driverConfirm(step, place) {
  if (S.driverConfirm !== step + ':' + place) return null;
  const [title, desc, go] = DRIVER_CONFIRM[step];
  const d = S.state.driver || {};
  // Removing the driver while test mode is off already changes nothing else.
  const text = step === 'remove' && !d.testMode && d.restart !== 'testmode-on' ? t('driver.confirm.remove.off') : t(desc);
  const n = notice('orange', 'warning', t(title), text, [
    btn(t(go), () => { S.driverConfirm = null; return cmd('driver', { step }); }, 'small'),
    btn(t('common.cancel'), () => { S.driverConfirm = null; runUpdaters(); }, 'gray small'),
  ]);
  n.classList.add('confirm');
  return n;
}

function driverStepRow(n, state, title, sub, action) {
  const num = h('div', { class: 'step-num ' + state, html: state === 'done' ? art.icon('check') : null }, state === 'done' ? null : String(n));
  return h('div', { class: 'row step ' + state }, num,
    h('div', { class: 'main' }, h('div', { class: 'title', text: title }), sub ? h('div', { class: 'sub', text: sub }) : null),
    action);
}

function driverContent(s) {
  const d = s.driver;
  const works = s.caps.aap;
  const out = [];
  const val = (text) => h('span', { class: 'value', text });
  const driverText = works ? (d.update ? t('driver.state.update') : t('driver.state.ready'))
    : d.installed ? (d.problem ? t('driver.problem', { code: d.problem }) : t('driver.state.problem')) : t('driver.state.none');
  const sbText = { on: t('driver.on'), off: t('driver.off') }[d.secureBoot] || t('driver.none');
  const tmText = { 'testmode-on': t('driver.afterRestart.on'), 'testmode-off': t('driver.afterRestart.off') }[d.restart] || (d.testMode ? t('driver.on') : t('driver.off'));
  out.push(group(t('driver.status'), [
    row({ title: t('driver.row.driver'), right: chip(works ? 'ok' : d.installed ? 'warn' : '', driverText) }),
    row({ title: 'Secure Boot', right: val(sbText) }),
    row({ title: t('driver.row.testMode'), right: val(tmText) }),
  ]));

  if (d.busy) {
    out.push(group('', [d.busy === 'restart' ? notice('blue', 'info', t('driver.busy.restart'), null)
      : notice('blue', 'info', t('driver.busy.t'), t('driver.busy.d'))]));
  } else if (d.error) {
    const cancelled = d.error === 'cancelled';
    const msg = has('driver.err.' + d.error) ? t('driver.err.' + d.error) : t('driver.err.failed');
    const detail = (d.error === 'failed' || d.error === 'bitlocker') && d.detail ? ` (${d.detail})` : '';
    out.push(group('', [notice(cancelled ? 'gray' : 'red', cancelled ? 'info' : 'warning',
      t(cancelled ? 'driver.err.cancelled.t' : 'driver.err.t'), msg + detail,
      cancelled ? null : [btn(t('driver.guide'), () => open(driverGuideURL()), 'gray small')])]));
  }
  if (!d.bundled && !works) {
    out.push(group('', [notice('orange', 'warning', t('driver.missing.t'), t('driver.missing.d'), [
      btn(t('driver.releases'), () => open(S.meta.links.repo + '/releases/latest'), 'small'),
      btn(t('driver.guide'), () => open(driverGuideURL()), 'gray small')])]));
  }
  if (d.other) out.push(group('', [notice('orange', 'warning', t('driver.other.t'), t('driver.other.d', { name: d.other }))]));
  if (!d.paired && !works) out.push(group('', [notice('gray', 'bluetooth', t('driver.unpaired.t'), t('driver.unpaired.d'), [btn(t('common.openBluetooth'), () => open('settings:bluetooth'), 'gray small')])]));

  if (works) {
    const rows = [d.update
      ? notice('blue', 'info', t('driver.update.t'), t('driver.update.d'), [driverStepBtn('install', t('driver.update'), 'small', 'update', !d.bundled)])
      : notice('green', 'check', t('driver.ready.t'), t('driver.ready.d'))];
    if (!d.update) rows.push(row({ title: t('driver.reinstall'), sub: t('driver.reinstall.sub'), right: driverStepBtn('install', t('driver.reinstall.go'), 'gray small', 'again', !d.bundled) }));
    rows.push(row({ title: t('driver.remove'), sub: t('driver.remove.sub'), right: driverStepBtn('remove', t('driver.remove.go'), 'danger small', 'working') }), driverConfirm('remove', 'working'));
    out.push(group(t('driver.installed'), rows));
    return out;
  }

  if (d.restart === 'testmode-off') {
    out.push(group(t('driver.finish'), [
      notice('blue', 'info', t('driver.finish.t'), t('driver.finish.d'), [
        driverStepBtn('firmware', t('driver.step1.go'), 'small', 'finish'),
        driverStepBtn('restart', t('driver.restartNow'), 'gray small', 'finish')]),
      driverConfirm('firmware', 'finish'), driverConfirm('restart', 'finish')]));
    return out;
  }

  // Setup: Secure Boot off, test mode on, then the driver.
  const sbDone = d.secureBoot !== 'on';
  const tmSet = d.restart === 'testmode-on';
  const acked = driverAcked();
  if (!d.testMode) {
    const items = [1, 2, 3, 4, 5, 6].map((i) => h('li', { text: t('driver.warn.' + i) }));
    out.push(group(t('driver.warn.title'), [
      h('ul', { class: 'warn-list' }, ...items),
      row({ title: t('driver.recoveryKey'), sub: t('driver.recoveryKey.sub'), right: btn(t('driver.recoveryKey.open'), () => open(recoveryKeyURL), 'gray small') }),
      row({ title: t('driver.ack'), sub: t('driver.ack.sub'), right: driverAckSwitch(acked) }),
    ]));
  }
  const step1 = driverStepRow(1, sbDone ? 'done' : 'now', t('driver.step1.t'),
    sbDone ? t(d.secureBoot === 'none' ? 'driver.step1.none' : 'driver.step1.done') : t('driver.step1.d'),
    sbDone ? null : driverStepBtn('firmware', t('driver.step1.go'), 'small', 'step', !acked));
  const step2 = driverStepRow(2, d.testMode ? 'done' : sbDone ? 'now' : 'later', t('driver.step2.t'),
    d.testMode ? t('driver.step2.done') : tmSet ? t('driver.step2.restart.d') : t('driver.step2.d'),
    d.testMode || !sbDone ? null : tmSet ? driverStepBtn('restart', t('driver.restartNow'), 'small', 'step')
      : driverStepBtn('testmode', t('driver.step2.go'), 'small', 'step', !acked));
  const step3 = driverStepRow(3, d.testMode ? 'now' : 'later', t('driver.step3.t'),
    d.testMode && d.installed && d.problem ? t('driver.problem.d', { code: d.problem }) : t('driver.step3.d'),
    d.testMode ? driverStepBtn('install', t(d.installed ? 'driver.reinstall.go' : 'driver.step3.go'), 'small', 'step', !d.bundled) : null);
  out.push(group(t('driver.steps'), [step1, driverConfirm('firmware', 'step'), step2, driverConfirm('restart', 'step'), step3]));

  // The way back, before the driver works.
  const undo = [];
  if (d.testMode || tmSet) {
    undo.push(row({ title: t('driver.leave.testMode'), sub: t('driver.leave.testMode.sub'), right: driverStepBtn('remove', t('driver.leave.go'), 'gray small', 'undo') }), driverConfirm('remove', 'undo'));
  } else {
    if (d.installed) undo.push(row({ title: t('driver.remove'), sub: t('driver.leave.driver.sub'), right: driverStepBtn('remove', t('driver.remove.go'), 'gray small', 'undo') }), driverConfirm('remove', 'undo'));
    if (d.secureBoot === 'off') undo.push(row({ title: t('driver.leave.secureBoot'), sub: t('driver.leave.secureBoot.sub'), right: driverStepBtn('firmware', t('driver.step1.go'), 'gray small', 'undo') }), driverConfirm('firmware', 'undo'));
  }
  if (undo.length) out.push(group(t('driver.leave'), undo));
  return out;
}

function pageDriver(p) {
  const s = S.state;
  p.append(h('p', { class: 'page-sub', text: t('driver.sub') }));
  if (!s.driver) {
    p.append(group('', [notice('gray', 'info', t('driver.unavailable.t'), t('driver.unavailable.d'), [btn(t('driver.guide'), () => open(driverGuideURL()), 'gray small')])]));
    return;
  }
  cmd('driverStatus', {}, { silent: true });
  const holder = h('div');
  p.append(holder);
  bind((s) => {
    if (!s.driver) return;
    const key = JSON.stringify([s.driver, s.caps.aap, S.driverConfirm || '', driverAcked(), S.lang]);
    if (holder.dataset.key === key) return;
    holder.dataset.key = key;
    holder.replaceChildren(...driverContent(s).filter(Boolean));
  });
  p.append(group(t('driver.sign.t'), [notice('blue', 'heart', t('driver.sign.h'), t('driver.sign.d'), [btn(t('driver.sign.support'), () => go('support'), 'small')])]));
  p.append(group(t('driver.more'), [
    row({ icon: 'info', iconColor: '#007aff', title: t('driver.guide'), sub: t('driver.guide.sub'), chevron: 'external', onClick: () => open(driverGuideURL()) }),
    row({ icon: 'globe', iconColor: '#1d1d1f', title: t('driver.source'), sub: 'SyncPods/driver/windows', chevron: 'external', onClick: () => open(S.meta.links.repo + '/tree/main/driver/windows') }),
  ], t('driver.foot')));
}

function pageSettings(p) {
  const s = S.state;
  const langLabel = { auto: t('settings.auto'), en: 'English', ru: 'Русский' };
  p.append(h('p', { class: 'page-sub', text: t('settings.sub') }));
  p.append(group(t('settings.appearance'), [
    h('div', { class: 'row' }, h('div', { class: 'main' }, h('div', { class: 'title', text: t('settings.language') }),
      boundText((s) => (s.settings.language === 'auto' ? t('settings.systemLang', { lang: s.systemLanguage || '—' }) : ''), 'div', 'sub')),
    segmented({ key: 'lang', label: t('settings.language'), options: ['auto', 'en', 'ru'].map((v) => ({ value: v, label: langLabel[v] })), get: (s) => s.settings.language, set: (v) => setSettings({ language: v }) })),
    h('div', { class: 'row' }, h('div', { class: 'main' }, h('div', { class: 'title', text: t('settings.theme') })),
      segmented({ key: 'theme', label: t('settings.theme'), options: ['auto', 'light', 'dark'].map((v) => ({ value: v, label: t('settings.theme.' + v) })), get: (s) => s.settings.theme, set: (v) => setSettings({ theme: v }) })),
  ]));

  const startup = [];
  if (s.caps.autostart) {
    startup.push(toggleRow({ key: 'autostart', title: t('settings.autostart'), sub: t('settings.autostart.sub'), get: (s) => s.autostart, set: (v) => cmd('setAutostart', { on: v }) }));
    startup.push(settingToggle('startMinimized', t('settings.minimized'), t('settings.minimized.sub')));
  }
  if (startup.length) p.append(group(t('settings.startup'), startup));

  if (s.driver) {
    p.append(group(t('settings.driver'), [row({ icon: 'chip', iconColor: '#5856d6', title: t('nav.driver'),
      sub: boundText(driverSummary), chevron: true, onClick: () => go('driver') })], t('settings.driver.foot')));
  }

  p.append(group(t('settings.notifications'), [
    settingToggle('connectNotify', t('settings.connectNotify'), t('settings.connectNotify.sub')),
    row({ title: t('battery.low'), sub: t('settings.lowBatteryLink'), chevron: true, onClick: () => go('battery') }),
    row({ title: t('battery.test'), right: btn(t('common.test'), () => cmd('testNotification'), 'gray small') }),
  ]));

  // Announce: read messages and callers aloud while the AirPods are worn.
  if (s.caps.announce) {
    const rows = [];
    if (s.caps.announceSetup === 'notification-access') {
      rows.push(notice('orange', 'warning', t('announce.access.t'), t('announce.access.d'), [btn(t('common.openSettings'), () => open('settings:notification-access'), 'small')]));
    } else if (s.caps.announceSetup === 'tts') {
      rows.push(notice('orange', 'warning', t('announce.tts.t'), t('announce.tts.d')));
    }
    rows.push(settingToggle('announceMessages', t('announce.messages'), t('announce.messages.sub'), { icon: 'sound', iconColor: '#ff2d55' }));
    if (s.caps.announceCalls) rows.push(settingToggle('announceCalls', t('announce.calls'), t('announce.calls.sub'), { icon: 'head', iconColor: 'var(--green)' }));
    rows.push(row({ title: t('announce.example'), right: btn(t('common.test'), () => cmd('testAnnounce'), 'gray small') }));
    p.append(group(t('announce.title'), rows, t('announce.foot'), { badge: 'new' }));
  }

  const adv = [settingToggle('experimental', t('settings.experimental'), t('settings.experimental.sub'))];
  if (s.settings.experimental && s.caps.aap) {
    const flags = h('input', { class: 'input', style: 'width:90px;text-align:center', maxlength: 4 });
    bind((s) => { if (document.activeElement !== flags) flags.value = '0x' + s.settings.featureFlags.toString(16).toUpperCase().padStart(2, '0'); });
    flags.addEventListener('change', () => {
      const v = parseInt(flags.value, flags.value.toLowerCase().startsWith('0x') ? 16 : 10);
      if (!isNaN(v) && v >= 0 && v <= 255) setSettings({ featureFlags: v });
    });
    adv.push(row({ title: t('settings.flags'), sub: t('settings.flags.sub'), right: flags }));
  }
  p.append(group(t('settings.advanced'), adv));

  const tipKey = 'settings.tip.' + s.platform;
  if (has(tipKey + '.t')) p.append(group(t('settings.platform'), [notice('blue', 'info', t(tipKey + '.t'), t(tipKey + '.d'))]));

  p.append(group(t('settings.about'), [
    row({ icon: 'airpods', iconColor: '#3b5bfd', title: 'SyncPods', sub: t('settings.version', { v: s.version, p: t('platform.' + s.platform) }) }),
    updateRow(),
    row({ icon: 'globe', iconColor: '#1d1d1f', title: t('settings.source'), sub: 'github.com/AristarhUcolov/SyncPods', chevron: 'external', onClick: () => open(S.meta.links.repo) }),
    row({ icon: 'star', iconColor: '#ff9f0a', title: t('settings.credits'), sub: t('settings.credits.d'), chevron: 'external', onClick: () => open('https://github.com/kavishdevar/librepods') }),
    row({ icon: 'info', iconColor: '#8e8e93', title: t('settings.license'), sub: 'GNU GPL v3.0' }),
  ], t('legal.trademarks')));

  p.append(group('', [row({ title: h('span', { style: 'color:var(--red)', text: t('settings.quit') }), sub: t('settings.quit.sub'), onClick: () => cmd('quit') })]));
}

// updateRow asks GitHub for a newer release, only when the button is pressed,
// and then offers its download page.
function updateRow() {
  const sub = h('span', { text: t('update.sub') });
  let url = '';
  const b = btn(t('update.check'), async () => {
    if (url) { await open(url); return; }
    let r;
    try { r = await api('/api/update'); } catch { r = { ok: false }; }
    if (!r.ok) { sub.textContent = t('update.failed'); return; }
    if (!r.newer) { sub.textContent = t('update.latest', { v: r.current }); return; }
    url = r.url;
    sub.textContent = t('update.available', { v: r.latest });
    b.lastChild.textContent = t('update.download');
    b.classList.remove('gray');
  }, 'gray small');
  return row({ icon: 'check', iconColor: '#34c759', title: t('update.title'), sub, right: b });
}

function pageSupport(p) {
  const links = S.meta.links;
  p.append(h('div', { class: 'love' },
    h('div', { class: 'heart', html: art.icon('heart') }),
    h('h2', { text: t('support.title') }),
    h('p', { text: t('support.text') })));
  const card = (cls, icon, title, desc, url) => {
    const c = h('button', { class: 'donate-card ' + cls, type: 'button' },
      h('div', { class: 'dc-ico', html: art.icon(icon) }), h('h4', { text: title }), h('p', { text: desc }),
      h('span', { class: 'dc-go' }, t('support.open'), h('span', { html: art.icon('external') })));
    c.addEventListener('click', () => open(url));
    return c;
  };
  p.append(h('div', { class: 'donate' },
    card('kofi', 'cup', 'Ko-fi', t('support.kofi'), links.kofi),
    card('bmc', 'cup', 'Buy Me a Coffee', t('support.bmc'), links.buymeacoffee),
    card('da', 'gift', 'DonationAlerts', t('support.da'), links.donationalerts)));
  p.append(group(t('support.other'), [
    row({ icon: 'star', iconColor: '#ff9f0a', title: t('support.star'), sub: t('support.star.d'), chevron: 'external', onClick: () => open(links.repo) }),
    row({ icon: 'bug', iconColor: '#ff3b30', title: t('support.bug'), sub: t('support.bug.d'), chevron: 'external', onClick: () => open(issueURL()) }),
    row({ icon: 'globe', iconColor: '#007aff', title: t('support.translate'), sub: t('support.translate.d'), chevron: 'external', onClick: () => open(links.repo) }),
  ], t('support.thanks')));
}

// issueURL opens a new GitHub issue with a short outline and diagnostics that
// help find the cause. It leaves out device names, Bluetooth addresses, serial
// numbers and the key code; the user sees the whole text before sending it.
function issueURL() {
  const s = S.state;
  const d = s.device;
  const yn = (v) => (v ? 'yes' : 'no');
  const ua = navigator.userAgent;
  const os = ((ua.match(/\(([^)]*)\)/) || [])[1] || '?').replace(/;\s*Build\/[^;]*/, '');
  const web = (ua.match(/(?:Edg|Chrome|Firefox)\/\d+/) || [''])[0];
  const caps = Object.keys(s.caps).filter((k) => s.caps[k] === true).join(' ');
  const notes = ['aapNote', 'announceSetup', 'callSetup', 'attSetup'].filter((k) => s.caps[k]).map((k) => `${k}=${s.caps[k]}`).join(' ');
  const lines = [
    `SyncPods ${s.version} · ${s.platform} · ${s.language}`,
    `System: ${os}${web ? ' · ' + web : ''}`,
    `Bluetooth: present ${yn(s.adapter.present)}, on ${yn(s.adapter.powered)}${s.adapter.error ? ', error: ' + s.adapter.error : ''}`,
    `Features: ${caps}${notes ? ' · ' + notes : ''}`,
  ];
  if (d) {
    const m = d.model || {};
    const pid = m.productId ? '0x' + m.productId.toString(16).toUpperCase().padStart(4, '0') : '?';
    const info = d.info || {};
    lines.push(`Headphones: ${m.name || '?'} (${pid}, ${d.modelSource || '?'})${info.modelNumber ? ' · ' + info.modelNumber : ''}${info.firmware ? ' · firmware ' + info.firmware : ''}`);
    lines.push(`Connection: ${d.connected ? 'connected' : 'not connected'} · AAP ${d.aap}${d.aapError ? ' (' + d.aapError + ')' : ''} · battery: ${(d.battery && d.battery.source) || '?'}`);
  } else {
    lines.push('Headphones: none chosen');
  }
  if (s.settings.experimental) lines.push('Experimental features: on');
  const body = [
    `### ${t('issue.what')}`, '', '',
    `### ${t('issue.expected')}`, '', '',
    `### ${t('issue.steps')}`, '1. ', '',
    `### ${t('issue.diag')}`, '```', ...lines, '```',
  ].join('\n').replace(/(?<![0-9a-f])([0-9a-f]{2}[:_-]){5}[0-9a-f]{2}(?![0-9a-f])/gi, 'XX:XX:XX:XX:XX:XX');
  return `${S.meta.links.repo}/issues/new?body=${encodeURIComponent(body)}`;
}

// ---------------------------------------------------------------------------
// Navigation & rendering

const PAGES = {
  overview: { icon: 'airpods', c: ['#5ac8fa', '#007aff'], render: pageOverview },
  noise: { icon: 'noise', c: ['#bf5af2', '#5e5ce6'], render: pageNoise },
  controls: { icon: 'hand', c: ['#ffb340', '#ff9500'], render: pageControls },
  audio: { icon: 'wave', c: ['#ff6482', '#ff2d55'], render: pageAudio },
  battery: { icon: 'battery', c: ['#4cd964', '#28a745'], render: pageBattery },
  devices: { icon: 'link', c: ['#64d2ff', '#0a84ff'], render: pageDevices },
  about: { icon: 'info', c: ['#a1a1a6', '#6e6e73'], render: pageAbout },
  features: { icon: 'checklist', c: ['#7d7aff', '#5856d6'], render: pageFeatures },
  settings: { icon: 'gear', c: ['#a1a1a6', '#636366'], render: pageSettings },
  driver: { icon: 'chip', c: ['#7d7aff', '#5856d6'], render: pageDriver }, // from Settings
  support: { icon: 'heart', c: ['#ff7a95', '#ff2d55'], render: pageSupport },
};
const NAV = ['overview', 'noise', 'controls', 'audio', 'battery', 'devices', 'about', '-', 'features', 'settings', 'support'];

function go(page) {
  if (location.hash !== '#/' + page) location.hash = '#/' + page;
  else route();
}

function renderNav() {
  const nav = $('#nav');
  nav.replaceChildren(...NAV.map((id) => {
    if (id === '-') return h('div', { class: 'nav-sep' });
    const pg = PAGES[id];
    const here = S.page === id || (S.page === 'driver' && id === 'settings');
    const b = h('button', { class: 'nav-item' + (here ? ' active' : ''), type: 'button' },
      h('span', { class: 'nav-ico', style: `background:linear-gradient(180deg,${pg.c[0]},${pg.c[1]})`, html: art.icon(pg.icon) }),
      h('span', { class: 'nav-label', text: t('nav.' + id) }),
      h('span', { class: 'nav-chev', html: art.icon('chevron') }));
    b.addEventListener('click', () => go(id));
    return b;
  }));
  $('#brand-name').textContent = 'SyncPods';
  $('#back-label').textContent = 'SyncPods';
  $('#foot').textContent = t('foot.made');
  updateSidebar();
}

function updateSidebar() {
  const s = S.state;
  const d = s?.device;
  let sub = t('brand.noDevice');
  if (d) {
    const b = d.battery;
    const lv = [b.left, b.right, b.single].filter((x) => x.available).map((x) => x.level);
    sub = d.name + (lv.length ? ` · ${Math.min(...lv)}%` : '');
  }
  $('#brand-sub').textContent = sub;
}

// Settings shown only once the AirPods report them (newer firmware).
const REPORTED = ['eq', 'hangUpOnce', 'sleepDetection', 'chargeLimit', 'hearingAid', 'oneBudAnc', 'amplificationSwipe'];

function structureSig(s) {
  const d = s.device;
  return JSON.stringify([s.language, s.platform, s.caps, s.popupSupported, s.settings.experimental, !!s.audio, !!s.driver,
    s.adapter.present, s.adapter.powered, s.adapter.known, !!s.settings.lastDevice, !!s.keyCode,
    d && [d.address, d.model.productId, d.model.image, d.connected, d.aap === 'connected', d.headTracking, d.nearby,
      REPORTED.map((k) => d.controls?.[k] != null), !!d.transparency, !!d.hearingAidSettings, d.loudSoundReduction != null]]);
}

function renderPage(animate) {
  S.updaters = [];
  S.headView = null;
  const page = $('#page');
  page.replaceChildren();
  $('#mobile-title').textContent = S.page === 'menu' ? '' : t('nav.' + S.page);
  if (!S.state || S.page === 'menu') return;
  if (S.page !== 'overview' && S.page !== 'support') page.append(h('h1', { class: 'page-title', text: t('nav.' + S.page) }));
  PAGES[S.page].render(page);
  runUpdaters();
  if (animate) {
    page.classList.remove('enter');
    void page.offsetWidth;
    page.classList.add('enter');
    $('#content').scrollTop = 0;
  }
}

function route() {
  const prev = S.page;
  const hash = location.hash.replace(/^#\/?/, '');
  if (PAGES[hash]) S.page = hash;
  else if (hash === 'menu' && narrowMq.matches) S.page = 'menu';
  else S.page = 'overview';
  $('#app').classList.toggle('menu', S.page === 'menu');
  if (prev === 'audio' && S.page !== 'audio' && S.state?.device?.headTracking && !S.state.gestures) cmd('headTracking', { on: false }, { silent: true });
  renderNav();
  renderPage(prev !== S.page);
}

function onState() {
  const s = S.state;
  let structural = false;
  if (s.language !== S.lang) {
    S.lang = s.language;
    document.documentElement.lang = s.language;
    structural = true;
  }
  applyTheme();
  const sig = structureSig(s);
  if (sig !== S.sig) { S.sig = sig; structural = true; }
  if (structural) { renderNav(); renderPage(false); } else { runUpdaters(); updateSidebar(); }
}

// onAnnounce shows what was read aloud; the demo also speaks it with the
// browser's voice (real systems speak through the AirPods themselves).
function onAnnounce(m) {
  toast(t('announce.toast'), m.text);
  if (S.state?.platform === 'demo' && window.speechSynthesis && window.SpeechSynthesisUtterance) {
    const u = new SpeechSynthesisUtterance(m.text);
    u.lang = S.lang === 'ru' ? 'ru-RU' : 'en-US';
    speechSynthesis.speak(u);
  }
}

function setOffline(off) {
  let el = $('#offline');
  if (off && !el) document.body.append(h('div', { id: 'offline', class: 'offline', text: t('err.offline') }));
  else if (!off && el) el.remove();
}

function connectEvents() {
  const es = new EventSource('/api/events?t=' + encodeURIComponent(TOKEN));
  es.addEventListener('state', (e) => { S.state = JSON.parse(e.data); setOffline(false); onState(); });
  es.addEventListener('toast', (e) => { const m = JSON.parse(e.data); toast(m.title, m.body); });
  es.addEventListener('head', (e) => updateHead(JSON.parse(e.data)));
  es.addEventListener('gesture', (e) => onGesture(JSON.parse(e.data)));
  es.addEventListener('announce', (e) => onAnnounce(JSON.parse(e.data)));
  es.onerror = () => setOffline(true);
}

async function init() {
  // Opened with a single-use launch code: keep a reloadable URL instead.
  if (new URLSearchParams(location.search).has('c')) {
    history.replaceState(null, '', location.pathname + '?t=' + encodeURIComponent(TOKEN) + location.hash);
  }
  applyTheme();
  try {
    S.meta = await api('/api/meta');
    S.state = await api('/api/state');
  } catch (e) {
    document.body.textContent = 'SyncPods is not running.';
    return;
  }
  S.lang = S.state.language;
  document.documentElement.lang = S.lang;
  S.sig = structureSig(S.state);
  window.addEventListener('hashchange', route);
  narrowMq.addEventListener('change', () => { if (S.page === 'menu') route(); });
  $('#back-icon').innerHTML = art.icon('back');
  $('#back').addEventListener('click', () => go('menu'));
  route();
  connectEvents();
  setInterval(() => { if (S.state) runUpdaters(); }, 30000); // refresh relative times
}

init();
