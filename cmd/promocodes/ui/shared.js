import {Call, Events} from '/wails/runtime.js';

export const call = (method, ...args) => Call.ByName('main.Desktop.' + method, ...args);
export const on = (name, handler) => Events.On(name, handler);
export const $ = sel => document.querySelector(sel);
export const $$ = sel => [...document.querySelectorAll(sel)];

// Only build nodes with textContent for catalog and remote data.
export function el(tag, cls, text) {
  const node = document.createElement(tag);
  if (cls) node.className = cls;
  if (text != null) node.textContent = text;
  return node;
}

const paths = {
  download: 'M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4',
  grid: 'M3 4a1 1 0 0 1 1-1h5v6H3z M15 3h5a1 1 0 0 1 1 1v5h-6z M3 15h6v6H4a1 1 0 0 1-1-1z M15 15h6v5a1 1 0 0 1-1 1h-5z',
  search: 'M18 10.5A7.5 7.5 0 1 1 3 10.5a7.5 7.5 0 1 1 15 0Zm-2 5.5 5 5',
  sliders: 'M3 7h3m5 0h10M3 17h10m5 0h3M11 7a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0Zm7 10a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0Z',
  settings: 'M9.5 3 10 2h4l1 3 2 1 3-.3 2 3.5-2 2.1v2l2 2.2-2 3.4-3-.6-2 1-1 2.7h-4l-1-2.7-2-1-3 .6-2-3.4 2-2.2v-2L2 9.2l2-3.5L7 6l2-1z M15.5 12a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0Z',
  refresh: 'M20 5v5h-5M4 19v-5h5m-5-4A8.3 8.3 0 0 1 20 9M4 15a8.3 8.3 0 0 0 16-1',
  clock: 'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0ZM12 7v5l3 2',
  check: 'm4.5 12.5 5 5 10-11',
  copy: 'M9 10a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-8a2 2 0 0 1-2-2z M5 16a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2',
  undo: 'M9 4 3 10l6 6M4 10h10q7 0 7 6v3',
  sort: 'm7 9 5-5 5 5M7 15l5 5 5-5',
  down: 'M12 4v16m-6-6 6 6 6-6',
  external: 'M14 4h6v6m0-6L10 14 M10 5H5a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5',
  box: 'M3 8v11h18V8L18 4H6L3 8Zm0 1h18M10 13h4',
  bell: 'M5 10a7 7 0 1 1 14 0v3l2 4H3l2-4z M10 20q2 3 4 0',
  calendar: 'M5 5h14q2 0 2 2v12q0 2-2 2H5q-2 0-2-2V7q0-2 2-2Zm2-3v6m10-6v6M3 11h18',
  games: 'M8 6h8c4 0 5 4 6 11 0 3-2 4-4 2l-3-3H9l-3 3c-2 2-4 1-4-2 1-7 2-11 6-11Zm-2 5h4M8 9v4m7-1h.1m2.8-2h.1',
  rss: 'M4 4c9 0 16 7 16 16M4 10a10 10 0 0 1 10 10M7 18.5a1.5 1.5 0 1 1-3 0 1.5 1.5 0 1 1 3 0Z',
  tray: 'M4 4h16v16H4z M4 15h16m-8-8v5l-3-3m3 3 3-3',
  power: 'M12 2v10m-5-7a9 9 0 1 0 10 0',
  // Original geometric identifiers for each game.
  hi3: 'M12 10Q6 2 2 4q0 8 7 9l-4 5 3 2 4-5 4 5 3-2-4-5q7-1 7-9-4-2-10 6Zm0-3v9',
  starrail: 'M19 11a7 7 0 1 1-14 2 7 7 0 1 1 14-2ZM5 11Q-2 18 5 17 20 14 22 8q0-2-4-1M19 2v3m-1.5-1.5h3',
  genshin: 'M12 1q2 9 11 11-9 2-11 11-2-9-11-11 9-2 11-11Zm0 7 2 4-2 4-2-4zM4 3v3M2.5 4.5h3',
  zenless: 'M13 2 4 14h7l-1 8 10-13h-8z',
  endfield: 'M12 2 22 8 12 14 2 8zM2 12l10 6 10-6M2 16l10 6 10-6M12 2v12',
  nte: 'M3 18V6l6 6-6 6Zm18-12v12l-6-6zM9 4l6 16',
  gfl2: 'M20 12a8 8 0 1 1-16 0 8 8 0 1 1 16 0ZM12 1v6m0 10v6M1 12h6m10 0h6M10 12h4',
  silver: 'M19 16A9 9 0 0 1 9 3a9 9 0 1 0 10 13ZM17 3q.7 4.3 5 5-4.3.7-5 5-.7-4.3-5-5 4.3-.7 5-5Z',
  wuwa: 'M2 10v4m4-8v12m4-16v20m4-14v8m4-11v14m4-9v4',
  blue: 'M22 5c0 3-20 3-20 0s20-3 20 0ZM5 10l7 11 7-11-7 4z',
  reverse: 'M5 3h14M5 21h14M7 3v3q0 3 5 6 5-3 5-6V3M7 21v-3q0-3 5-6 5 3 5 6v3m-7-3h4',
  miner: 'M2 9 7 4h10l5 5-10 12L2 9Zm0 0h20M12 4 8 9l4 12 4-12z',
};

export function icon(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('aria-hidden', 'true');
  const path = document.createElementNS(svg.namespaceURI, 'path');
  path.setAttribute('d', paths[name] || paths.box);
  svg.append(path);
  return svg;
}

export function glyph(id) {
  const tile = el('span', 'glyph ' + id);
  tile.append(icon(id));
  return tile;
}

export function button(cls, title, action, ...children) {
  const b = el('button', cls);
  b.title = title;
  b.setAttribute('aria-label', title);
  b.addEventListener('click', action);
  b.append(...children);
  return b;
}

export function timestamp(iso) {
  return new Date(iso).toLocaleString(undefined, {
    month:'short', day:'numeric', year:'numeric', hour:'numeric', minute:'2-digit',
  });
}

let dismiss;
export function toast(message, undo) {
  const node = $('#toast');
  node.replaceChildren(el('span', '', message));
  if (undo) node.append(button('undo', 'Undo', () => { node.hidden = true; undo(); }, 'Undo'));
  node.hidden = false;
  clearTimeout(dismiss);
  dismiss = setTimeout(() => { node.hidden = true; }, undo ? 5500 : 2800);
}

export const report = err => toast(err?.message || String(err));
$$('[data-icon]').forEach(node => node.replaceWith(icon(node.dataset.icon)));
