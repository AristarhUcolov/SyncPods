// Original, stylised illustrations and icons for SyncPods (no Apple artwork).

let uid = 0;
const id = (p) => `${p}${++uid}`;

const COLORS = {
  'white': ['#ffffff', '#e9e9ee'],
  'black': ['#3a3a3c', '#1c1c1e'],
  'space-gray': ['#5b5b60', '#3a3a3e'],
  'silver': ['#f1f1f3', '#cfd0d4'],
  'blue': ['#b8d4ea', '#7fa8cc'],
  'light-blue': ['#cfe3f2', '#9dc0dd'],
  'dark-blue': ['#4b6584', '#2f4560'],
  'pink': ['#f6d6d2', '#e3aaa3'],
  'red': ['#e2534a', '#b3261e'],
  'gold': ['#f3e2c3', '#d8bd8c'],
  'rose-gold': ['#f3d3c7', '#d9a593'],
  'gray': ['#a1a1a6', '#6e6e73'],
  'yellow': ['#f5e7a1', '#e0c65c'],
};

function shade(color, fallback) {
  return COLORS[color] || COLORS[fallback] || COLORS.white;
}

// ---------------------------------------------------------------------------
// Earbuds

function budPro(side) {
  const g = id('g'), t = id('t'), s = id('s');
  const flip = side === 'left' ? 'translate(120 0) scale(-1 1)' : '';
  return `<svg viewBox="0 0 120 170" class="art-bud" aria-hidden="true"><defs>
  <linearGradient id="${g}" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#ffffff"/><stop offset=".55" stop-color="#f2f2f5"/><stop offset="1" stop-color="#d4d4da"/></linearGradient>
  <linearGradient id="${t}" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#f4f4f6"/><stop offset="1" stop-color="#c9c9cf"/></linearGradient>
  <linearGradient id="${s}" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#ffffff"/><stop offset="1" stop-color="#dcdce1"/></linearGradient>
  </defs><g transform="${flip}">
  <ellipse cx="62" cy="162" rx="26" ry="4" class="art-shadow"/>
  <path d="M60 72 C62 70 82 70 84 74 L86 150 C86 158 80 160 75 160 C69 160 64 158 64 151 Z" fill="url(#${s})" stroke="rgba(0,0,0,.08)"/>
  <rect x="68" y="150" width="15" height="8" rx="4" fill="#c7c7cc"/>
  <path d="M24 50 C14 46 10 62 14 72 C18 82 30 84 38 78 L40 52 C36 48 30 48 24 50 Z" fill="url(#${t})" stroke="rgba(0,0,0,.07)"/>
  <path d="M36 46 C40 24 62 16 80 22 C98 28 104 50 96 66 C90 78 76 84 62 84 C46 84 32 72 36 46 Z" fill="url(#${g})" stroke="rgba(0,0,0,.08)"/>
  <ellipse cx="80" cy="38" rx="7" ry="3.6" fill="#2c2c2e" transform="rotate(-18 80 38)"/>
  <path d="M46 40 C50 30 60 26 70 27" stroke="#fff" stroke-width="4" stroke-linecap="round" opacity=".9" fill="none"/>
  </g></svg>`;
}

function budClassic(side, gen3) {
  const g = id('g'), s = id('s');
  const flip = side === 'left' ? 'translate(120 0) scale(-1 1)' : '';
  const stemEnd = gen3 ? 138 : 158;
  return `<svg viewBox="0 0 120 170" class="art-bud" aria-hidden="true"><defs>
  <linearGradient id="${g}" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#ffffff"/><stop offset=".6" stop-color="#f1f1f4"/><stop offset="1" stop-color="#d2d2d8"/></linearGradient>
  <linearGradient id="${s}" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#ffffff"/><stop offset="1" stop-color="#d9d9de"/></linearGradient>
  </defs><g transform="${flip}">
  <ellipse cx="62" cy="${stemEnd + 6}" rx="24" ry="4" class="art-shadow"/>
  <path d="M62 64 C64 62 78 62 80 66 L80 ${stemEnd - 6} C80 ${stemEnd} 76 ${stemEnd + 2} 71 ${stemEnd + 2} C66 ${stemEnd + 2} 62 ${stemEnd} 62 ${stemEnd - 6} Z" fill="url(#${s})" stroke="rgba(0,0,0,.08)"/>
  <rect x="65" y="${stemEnd - 8}" width="12" height="7" rx="3.5" fill="#c7c7cc"/>
  <path d="M30 44 C30 24 48 14 66 16 C86 18 96 34 92 52 C88 70 74 76 60 76 C42 76 30 64 30 44 Z" fill="url(#${g})" stroke="rgba(0,0,0,.08)"/>
  <ellipse cx="40" cy="44" rx="6" ry="11" fill="#3a3a3c" opacity=".85"/>
  <ellipse cx="78" cy="30" rx="6" ry="3" fill="#2c2c2e" transform="rotate(-20 78 30)"/>
  <path d="M46 26 C52 20 60 18 68 19" stroke="#fff" stroke-width="4" stroke-linecap="round" opacity=".9" fill="none"/>
  </g></svg>`;
}

function budBeats(side, color) {
  const [c1, c2] = shade(color, 'black');
  const g = id('g');
  const flip = side === 'left' ? 'translate(120 0) scale(-1 1)' : '';
  return `<svg viewBox="0 0 120 170" class="art-bud" aria-hidden="true"><defs>
  <radialGradient id="${g}" cx=".35" cy=".3" r=".8"><stop offset="0" stop-color="${c1}"/><stop offset="1" stop-color="${c2}"/></radialGradient>
  </defs><g transform="${flip}">
  <ellipse cx="60" cy="140" rx="30" ry="5" class="art-shadow"/>
  <path d="M28 70 C26 48 44 34 64 36 C86 38 98 56 94 78 C90 100 72 112 54 108 C38 104 30 90 28 70 Z" fill="url(#${g})" stroke="rgba(0,0,0,.15)"/>
  <path d="M30 66 C20 62 14 74 18 84 C22 92 32 92 36 86 Z" fill="${c2}" opacity=".9"/>
  <circle cx="64" cy="72" r="14" fill="none" stroke="rgba(255,255,255,.35)" stroke-width="3"/>
  <path d="M44 48 C52 42 60 40 70 41" stroke="rgba(255,255,255,.55)" stroke-width="4" stroke-linecap="round" fill="none"/>
  </g></svg>`;
}

// ---------------------------------------------------------------------------
// Charging cases

function caseArt(image) {
  const g = id('g'), l = id('l');
  let body;
  if (image === 'airpods-pro') {
    body = { x: 14, y: 24, w: 132, h: 98, rx: 32, lid: 56 };
  } else if (image === 'airpods3') {
    body = { x: 18, y: 18, w: 124, h: 106, rx: 40, lid: 52 };
  } else if (image === 'beats-buds') {
    body = { x: 16, y: 30, w: 128, h: 86, rx: 43, lid: 62 };
  } else {
    body = { x: 32, y: 10, w: 96, h: 118, rx: 28, lid: 46 };
  }
  const dark = image === 'beats-buds';
  const stops = dark ? ['#4a4a4e', '#1f1f22'] : ['#ffffff', '#dcdce2'];
  const { x, y, w, h, rx, lid } = body;
  return `<svg viewBox="0 0 160 140" class="art-case" aria-hidden="true"><defs>
  <linearGradient id="${g}" x1="0" y1="0" x2=".4" y2="1"><stop offset="0" stop-color="${stops[0]}"/><stop offset="1" stop-color="${stops[1]}"/></linearGradient>
  <radialGradient id="${l}"><stop offset="0" stop-color="#7dff9a"/><stop offset=".4" stop-color="#34c759"/><stop offset="1" stop-color="#34c759" stop-opacity="0"/></radialGradient>
  </defs>
  <ellipse cx="80" cy="${y + h + 7}" rx="${w / 2 - 6}" ry="5" class="art-shadow"/>
  <rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${rx}" fill="url(#${g})" stroke="rgba(0,0,0,.09)"/>
  <path d="M${x + 3} ${lid} H${x + w - 3}" stroke="${dark ? 'rgba(255,255,255,.12)' : 'rgba(0,0,0,.10)'}" stroke-width="1.5"/>
  <path d="M${x + 18} ${y + 10} C${x + 40} ${y + 4} ${x + w - 40} ${y + 4} ${x + w - 18} ${y + 10}" stroke="#fff" stroke-opacity="${dark ? '.15' : '.9'}" stroke-width="3" fill="none" stroke-linecap="round"/>
  <circle cx="80" cy="${lid + 20}" r="7" fill="url(#${l})" class="art-led"/>
  <circle cx="80" cy="${lid + 20}" r="2.2" fill="#34c759"/>
  </svg>`;
}

// ---------------------------------------------------------------------------
// Headphones

function headphones(image, color) {
  const max = image === 'airpods-max';
  const [c1, c2] = shade(color, max ? 'space-gray' : 'black');
  const g = id('g'), b = id('b');
  const cup = max
    ? (cx) => `<rect x="${cx - 30}" y="92" width="60" height="78" rx="26" fill="url(#${g})" stroke="rgba(0,0,0,.18)"/>
       <rect x="${cx - 22}" y="100" width="44" height="62" rx="20" fill="rgba(0,0,0,.18)"/>`
    : (cx) => `<circle cx="${cx}" cy="132" r="38" fill="url(#${g})" stroke="rgba(0,0,0,.2)"/>
       <circle cx="${cx}" cy="132" r="25" fill="rgba(255,255,255,.08)" stroke="rgba(255,255,255,.18)" stroke-width="2"/>`;
  return `<svg viewBox="0 0 240 200" class="art-headphones" aria-hidden="true"><defs>
  <linearGradient id="${g}" x1="0" y1="0" x2=".5" y2="1"><stop offset="0" stop-color="${c1}"/><stop offset="1" stop-color="${c2}"/></linearGradient>
  <linearGradient id="${b}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="${max ? '#e5e5ea' : c1}"/><stop offset="1" stop-color="${max ? '#c7c7cc' : c2}"/></linearGradient>
  </defs>
  <ellipse cx="120" cy="190" rx="88" ry="6" class="art-shadow"/>
  <path d="M52 112 C48 40 86 18 120 18 C154 18 192 40 188 112" fill="none" stroke="url(#${b})" stroke-width="${max ? 16 : 14}" stroke-linecap="round"/>
  ${max ? '<path d="M60 104 C58 50 88 30 120 30 C152 30 182 50 180 104" fill="none" stroke="rgba(0,0,0,.08)" stroke-width="2" stroke-dasharray="2 3"/>' : ''}
  ${cup(56)}${cup(184)}
  ${max ? '<rect x="198" y="102" width="9" height="16" rx="4" fill="#d1d1d6" stroke="rgba(0,0,0,.2)"/>' : ''}
  </svg>`;
}

// ---------------------------------------------------------------------------
// Public API

export function isHeadphones(image) {
  return image === 'airpods-max' || image === 'beats-headphones';
}

/** Single earbud illustration. */
export function bud(image, side, color) {
  switch (image) {
    case 'airpods-pro': return budPro(side);
    case 'airpods3': return budClassic(side, true);
    case 'beats-buds': return budBeats(side, color);
    case 'airpods': return budClassic(side, false);
    default: return budPro(side);
  }
}

export function chargingCase(image) {
  return caseArt(image);
}

export function headset(image, color) {
  return headphones(image, color);
}

/** Composite hero illustration: both buds (+ case) or headphones. */
export function device(image, color) {
  if (isHeadphones(image)) return `<div class="art-hp">${headset(image, color)}</div>`;
  return `<div class="art-pair"><div class="art-l">${bud(image, 'left', color)}</div>` +
    `<div class="art-c">${chargingCase(image)}</div>` +
    `<div class="art-r">${bud(image, 'right', color)}</div></div>`;
}

// ---------------------------------------------------------------------------
// Glyphs (24x24, drawn with currentColor)

const GLYPHS = {
  airpods: '<path d="M7.5 4.5a3.5 3.5 0 0 0-3.4 4.3c.4 1.6 1.7 2.6 3.2 2.6V18a1.3 1.3 0 0 0 2.6 0V8.1A3.6 3.6 0 0 0 7.5 4.5Zm9 0a3.6 3.6 0 0 0-2.4 3.6V18a1.3 1.3 0 0 0 2.6 0v-6.6c1.5 0 2.8-1 3.2-2.6a3.5 3.5 0 0 0-3.4-4.3Z" fill="currentColor"/>',
  noise: '<circle cx="12" cy="12" r="8.2" fill="none" stroke="currentColor" stroke-width="1.8"/><circle cx="12" cy="12" r="4.4" fill="currentColor"/>',
  hand: '<rect x="9.6" y="3.5" width="4.8" height="12" rx="2.4" fill="currentColor"/><path d="M6 12.5a6 6 0 0 0 12 0" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/><path d="M12 18.5V21" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/>',
  wave: '<path d="M4 9.5h3l4-3.5v12l-4-3.5H4z" fill="currentColor"/><path d="M14.5 9a4 4 0 0 1 0 6M17 6.5a7.5 7.5 0 0 1 0 11" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/>',
  battery: '<rect x="2.8" y="7" width="16" height="10" rx="2.6" fill="none" stroke="currentColor" stroke-width="1.8"/><rect x="5" y="9.2" width="8.5" height="5.6" rx="1.2" fill="currentColor"/><path d="M20.6 10.3v3.4" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>',
  link: '<path d="M12 20.5a1.6 1.6 0 1 0 0-3.2 1.6 1.6 0 0 0 0 3.2Z" fill="currentColor"/><path d="M8.4 14.6a5.1 5.1 0 0 1 7.2 0M5.6 11.8a9.1 9.1 0 0 1 12.8 0M2.9 9a13 13 0 0 1 18.2 0" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/>',
  info: '<circle cx="12" cy="12" r="8.6" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M12 11v5.5" stroke="currentColor" stroke-width="2" stroke-linecap="round"/><circle cx="12" cy="7.8" r="1.2" fill="currentColor"/>',
  checklist: '<path d="m3.8 6.5 1.6 1.6 3-3M3.8 12.5l1.6 1.6 3-3M3.8 18.5l1.6 1.6 3-3" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/><path d="M11.5 6.8H20M11.5 12.8H20M11.5 18.8H20" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/>',
  gear: '<path d="M12 8.8a3.2 3.2 0 1 0 0 6.4 3.2 3.2 0 0 0 0-6.4Z" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M12 2.8v2.4M12 18.8v2.4M21.2 12h-2.4M5.2 12H2.8M18.5 5.5l-1.7 1.7M7.2 16.8l-1.7 1.7M18.5 18.5l-1.7-1.7M7.2 7.2 5.5 5.5" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/>',
  heart: '<path d="M12 20.3s-7.6-4.6-7.6-10.2A4.3 4.3 0 0 1 12 7.5a4.3 4.3 0 0 1 7.6 2.6c0 5.6-7.6 10.2-7.6 10.2Z" fill="currentColor"/>',
  bolt: '<path d="M13.2 2.5 5.5 13.2h5.6l-1.3 8.3 7.7-10.7h-5.6z" fill="currentColor"/>',
  chip: '<rect x="6.5" y="6.5" width="11" height="11" rx="2.2" fill="none" stroke="currentColor" stroke-width="1.8"/><rect x="9.7" y="9.7" width="4.6" height="4.6" rx="0.9" fill="currentColor"/><path d="M9.6 3.4v2.3M14.4 3.4v2.3M9.6 18.3v2.3M14.4 18.3v2.3M3.4 9.6h2.3M3.4 14.4h2.3M18.3 9.6h2.3M18.3 14.4h2.3" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/>',
  play: '<path d="M8 5.5v13l10.5-6.5z" fill="currentColor"/>',
  pause: '<rect x="6.5" y="5.5" width="4" height="13" rx="1.2" fill="currentColor"/><rect x="13.5" y="5.5" width="4" height="13" rx="1.2" fill="currentColor"/>',
  next: '<path d="M5 6v12l8.5-6zM13.5 6v12L22 12z" fill="currentColor"/>',
  prev: '<path d="M19 6v12l-8.5-6zM10.5 6v12L2 12z" fill="currentColor"/>',
  playpause: '<path d="M3.5 6v12l8-6zM14 6.5h2.6v11H14zM18.4 6.5H21v11h-2.6z" fill="currentColor"/>',
  chevron: '<path d="m9 5.5 6.5 6.5L9 18.5" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>',
  back: '<path d="M15 5.5 8.5 12l6.5 6.5" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>',
  external: '<path d="M14 4.5h5.5V10M19.5 4.5 11 13M17.5 14v4.2c0 .7-.6 1.3-1.3 1.3H5.8c-.7 0-1.3-.6-1.3-1.3V7.8c0-.7.6-1.3 1.3-1.3H10" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>',
  warning: '<path d="M10.6 4.2a1.6 1.6 0 0 1 2.8 0l7.6 13.5A1.6 1.6 0 0 1 19.6 20H4.4A1.6 1.6 0 0 1 3 17.7z" fill="currentColor"/><path d="M12 9.5v4.5" stroke="#fff" stroke-width="2" stroke-linecap="round"/><circle cx="12" cy="16.8" r="1.1" fill="#fff"/>',
  bluetooth: '<path d="m7 7.5 10 9-5 4.5v-18l5 4.5-10 9" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>',
  cup: '<path d="M4.5 8.5h12v5.2a5 5 0 0 1-5 5h-2a5 5 0 0 1-5-5z" fill="currentColor"/><path d="M16.5 10h1.3a2.4 2.4 0 0 1 0 4.8h-1.6" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M8 3.5c-.8 1 .8 1.7 0 2.8M12 3.5c-.8 1 .8 1.7 0 2.8" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" fill="none"/>',
  gift: '<rect x="4" y="9.5" width="16" height="11" rx="1.6" fill="currentColor"/><rect x="3" y="7" width="18" height="4" rx="1.2" fill="currentColor"/><path d="M12 7v13.5" stroke="#fff" stroke-opacity=".7" stroke-width="1.6"/><path d="M12 7c-1.5-3.6-5.5-3.6-5-.9.3 1.3 3 .9 5 .9Zm0 0c1.5-3.6 5.5-3.6 5-.9-.3 1.3-3 .9-5 .9Z" fill="none" stroke="currentColor" stroke-width="1.5"/>',
  star: '<path d="m12 3.6 2.6 5.3 5.8.8-4.2 4.1 1 5.8L12 16.9l-5.2 2.7 1-5.8-4.2-4.1 5.8-.8z" fill="currentColor"/>',
  bug: '<rect x="7.5" y="7.5" width="9" height="12" rx="4.5" fill="currentColor"/><path d="M9 7a3 3 0 0 1 6 0M4 11h3.5M16.5 11H20M4 16h3.5M16.5 16H20M6 6l2 2M18 6l-2 2" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" fill="none"/>',
  globe: '<circle cx="12" cy="12" r="8.6" fill="none" stroke="currentColor" stroke-width="1.7"/><path d="M3.4 12h17.2M12 3.4c2.4 2.4 3.6 5.3 3.6 8.6s-1.2 6.2-3.6 8.6c-2.4-2.4-3.6-5.3-3.6-8.6S9.6 5.8 12 3.4Z" fill="none" stroke="currentColor" stroke-width="1.5"/>',
  head: '<circle cx="12" cy="9" r="4.2" fill="currentColor"/><path d="M4.5 20.5c.8-4 3.8-6 7.5-6s6.7 2 7.5 6" fill="currentColor"/>',
  sound: '<path d="M3 12h2M6.5 8v8M10 5v14M13.5 9v6M17 6.5v11M20.5 10.5v3" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"/>',
  location: '<path d="M12 21s-6.5-5.6-6.5-11a6.5 6.5 0 0 1 13 0c0 5.4-6.5 11-6.5 11Z" fill="currentColor"/><circle cx="12" cy="10" r="2.4" fill="#fff"/>',
  check: '<path d="m5 12.5 4.5 4.5L19 7.5" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>',
  close: '<path d="m6.5 6.5 11 11M17.5 6.5l-11 11" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"/>',
};

export function icon(name, cls = '') {
  return `<svg viewBox="0 0 24 24" class="ico ${cls}" aria-hidden="true">${GLYPHS[name] || GLYPHS.info}</svg>`;
}

// Noise control mode glyphs (person + effect).
export function modeIcon(mode) {
  const person = '<circle cx="14" cy="11" r="3.6" fill="currentColor"/><path d="M7.6 21.2c.6-3.6 3.2-5.4 6.4-5.4s5.8 1.8 6.4 5.4" fill="currentColor"/>';
  switch (mode) {
    case 'anc':
      return `<svg viewBox="0 0 28 28" class="mode-ico" aria-hidden="true"><circle cx="14" cy="14" r="12" fill="currentColor"/>
        <g fill="var(--mode-knock, #fff)"><circle cx="14" cy="11" r="3.6"/><path d="M7.6 21.2c.6-3.6 3.2-5.4 6.4-5.4s5.8 1.8 6.4 5.4"/></g></svg>`;
    case 'transparency':
      return `<svg viewBox="0 0 28 28" class="mode-ico" aria-hidden="true">${person}
        <circle cx="14" cy="14" r="12" fill="none" stroke="currentColor" stroke-width="1.6" stroke-dasharray="1.5 3" stroke-linecap="round"/></svg>`;
    case 'adaptive':
      return `<svg viewBox="0 0 28 28" class="mode-ico" aria-hidden="true">${person}
        <path d="M14 2.5a11.5 11.5 0 0 1 0 23" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/>
        <path d="M14 2.5a11.5 11.5 0 0 0 0 23" fill="none" stroke="currentColor" stroke-width="1.6" stroke-dasharray="1.5 3" stroke-linecap="round"/>
        <path d="m23 4 .7 1.7 1.7.7-1.7.7L23 8.8l-.7-1.7-1.7-.7 1.7-.7z" fill="currentColor"/></svg>`;
    default:
      return `<svg viewBox="0 0 28 28" class="mode-ico" aria-hidden="true">${person}</svg>`;
  }
}

// Small glyph shown inside battery rings.
export function partGlyph(part, image) {
  if (part === 'case') {
    return '<svg viewBox="0 0 24 24" class="part-ico" aria-hidden="true"><rect x="4" y="6.5" width="16" height="12" rx="4.5" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M4.5 10.5h15" stroke="currentColor" stroke-width="1.4"/></svg>';
  }
  if (part === 'single') {
    return '<svg viewBox="0 0 24 24" class="part-ico" aria-hidden="true"><path d="M5 14V12a7 7 0 0 1 14 0v2" fill="none" stroke="currentColor" stroke-width="1.8"/><rect x="3.5" y="13" width="4.5" height="7" rx="2" fill="currentColor"/><rect x="16" y="13" width="4.5" height="7" rx="2" fill="currentColor"/></svg>';
  }
  const flip = part === 'left' ? 'transform="translate(24 0) scale(-1 1)"' : '';
  return `<svg viewBox="0 0 24 24" class="part-ico" aria-hidden="true"><g ${flip}><path d="M7.4 6.8a4.2 4.2 0 0 1 8.2-1.3c.6 2-.3 4.1-2.3 4.9l.2 9.2a1.4 1.4 0 0 1-2.8 0L10.3 11A4.2 4.2 0 0 1 7.4 6.8Z" fill="currentColor"/></g></svg>`;
}

export const LOGO = `<svg viewBox="0 0 64 64" class="logo" aria-hidden="true"><defs>
<linearGradient id="lg-bg" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#6e8bff"/><stop offset=".5" stop-color="#3b5bfd"/><stop offset="1" stop-color="#7a3cf0"/></linearGradient></defs>
<rect width="64" height="64" rx="15" fill="url(#lg-bg)"/>
<path d="M22.5 15a8 8 0 0 0-7.7 9.8c.8 3.4 3.8 5.8 7.2 5.8V46a3 3 0 0 0 6 0V23.5a8.2 8.2 0 0 0-5.5-8.5Zm19 0a8.2 8.2 0 0 0-5.5 8.5V46a3 3 0 0 0 6 0V30.6c3.4 0 6.4-2.4 7.2-5.8A8 8 0 0 0 41.5 15Z" fill="#fff"/>
<path d="M27.5 51.5c2.8 1.5 6.2 1.5 9 0" stroke="#fff" stroke-opacity=".75" stroke-width="2.4" stroke-linecap="round" fill="none"/>
</svg>`;
