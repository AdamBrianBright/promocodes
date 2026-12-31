import {call, on, $, $$, el, icon, glyph, button, timestamp, toast, report} from './shared.js';

let data, game = '', tab = 'active', order = 'expiry', reverse = false, expanded = '';
let request = 0, deadlineTimer;
const names = new Map(), sites = new Map();

async function load() {
  const id = ++request;
  try {
    const next = await call('Snapshot');
    if (request !== id) return;
    data = next;
    // Refresh on the actual deadline, even when the network is offline or
    // the next scheduled check is hours away. The Go clock owns expiry.
    clearTimeout(deadlineTimer);
    const now = Date.now();
    const until = data.codes.reduce((wait,c) => c.expiresAt && !c.expired
      ? Math.min(wait,Date.parse(c.expiresAt) - now + 50) : wait,60000);
    if (!document.hidden) deadlineTimer = setTimeout(load,Math.max(250,until));
    data.games.forEach(g => names.set(g.id, g.name));
    data.sites.forEach(s => sites.set(s.id, s));
    if (game && !data.settings.games[game]) selectGame('');
    render();
  } catch (err) {
    $('#warning').textContent = 'Could not load codes. ' + (err?.message || err);
    $('#warning').hidden = false;
  }
}

function selectGame(id) {
  game = id;
  $('#query').value = '';
  resetList();
}

function resetList() {
  expanded = '';
  $('#list').scrollTop = 0;
  render();
}

function setOrder(next, toggle) {
  reverse = toggle && next === order && !reverse;
  order = next;
  $('#order').value = order;
  resetList();
}

function compare(a, b) {
  let diff;
  if (order === 'expiry') {
    // Unknown dates always follow actual deadlines, even when reversed.
    if (!!a.expiresAt !== !!b.expiresAt) return a.expiresAt ? -1 : 1;
    diff = Date.parse(a.expiresAt) - Date.parse(b.expiresAt);
    if (tab === 'expired') diff *= -1;
  }
  if (order === 'code') diff = a.code.localeCompare(b.code);
  if (order === 'found') {
    diff = tab === 'used' ? Date.parse(b.usedAt) - Date.parse(a.usedAt) : Date.parse(b.found) - Date.parse(a.found);
  }
  if (diff) return reverse ? -diff : diff;
  if (tab === 'used') {
    const used = Date.parse(b.usedAt) - Date.parse(a.usedAt);
    if (used) return used;
  }
  return Date.parse(b.found) - Date.parse(a.found) || names.get(a.game).localeCompare(names.get(b.game)) || a.code.localeCompare(b.code);
}

function active(c) {
  return !c.usedAt && !c.expired;
}
function visible(c) {
  if (tab === 'used') return !!c.usedAt;
  if (tab === 'expired') return !!c.expired;
  return active(c);
}

function sidebar() {
  const counts = new Map();
  let total = 0;
  for (const c of data.codes.filter(visible)) {
    counts.set(c.game, (counts.get(c.game) || 0) + 1);
    total++;
  }
  $('#all').setAttribute('aria-pressed', !game);
  $('#all .count').textContent = total;
  const enabled = data.games.filter(g => data.settings.games[g.id]).sort((a,b) => a.name.localeCompare(b.name));
  const buttons = enabled.map(g => {
    const b = button('game-button', g.name, () => selectGame(g.id), glyph(g.id),
      el('span', 'game-name', g.name), el('span','count',counts.get(g.id) || 0));
    b.dataset.game = g.id;
    b.setAttribute('aria-pressed', game === g.id);
    return b;
  });
  $('#games').replaceChildren(...buttons);
}

function status() {
  const enabled = data.sites.filter(s => data.settings.sources[s.id] && s.games.some(g => data.settings.games[g]));
  const errors = enabled.filter(s => data.health[s.id]?.error);
  const minutes = Math.max(0, Math.floor((Date.now() - Date.parse(data.lastScan)) / 60000));
  let last = 'Waiting for first check';
  if (data.lastScan) last = 'Checked ' + (minutes < 1 ? 'just now' : minutes < 60 ? minutes + ' min ago' : Math.floor(minutes / 60) + ' h ago');
  if (errors.length) last = errors.length === enabled.length ? 'Checks failed · showing saved codes' : errors.length + (errors.length === 1 ? ' source failed' : ' sources failed');
  if (!enabled.length) last = 'Checks paused';
  if (data.scanning) last = 'Checking sources…';
  $('#last').textContent = last;
  $('#status').classList.toggle('issue', !!errors.length || !enabled.length);
  $('#status').title = 'View sources' + (data.lastScan ? ' · Last check ' + timestamp(data.lastScan) : '');
  $('#refresh').disabled = data.scanning || !enabled.length;
  $('#refresh').classList.toggle('busy', data.scanning);
  const warnings = [data.error, data.startupError && 'Login startup failed. ' + data.startupError,
    data.notificationError && 'Notifications unavailable. ' + data.notificationError];
  $('#warning').textContent = warnings.filter(Boolean).join(' ');
  $('#warning').hidden = !$('#warning').textContent;
}

function expiry(c) {
  const cell = el('div', 'expiry');
  if (c.expired) {
    cell.append(el('span','expired',c.expired));
  } else if (c.expiresAt) {
    const ms = Date.parse(c.expiresAt) - Date.now();
    const label = el('strong');
    const minutes = Math.max(1, Math.ceil(ms / 60000));
    const hours = Math.floor(minutes / 60);
    const days = Math.floor(hours / 24);
    if (ms <= 86400000) {
      label.className = 'soon';
      label.append(icon('clock'), minutes < 60 ? minutes + ' min left' : hours + 'h ' + minutes % 60 + 'm left');
    } else if (days < 7) {
      label.textContent = days + 'd ' + hours % 24 + 'h left';
    } else {
      label.textContent = days + ' days left';
    }
    cell.append(label);
  } else {
    cell.append(el('span','muted','Unknown'));
  }
  if (c.expiresAt) {
    cell.title = timestamp(c.expiresAt);
    cell.append(el('span', 'secondary', new Date(c.expiresAt).toLocaleString(undefined, {
      month:'short', day:'numeric', hour:'numeric', minute:'2-digit',
    })));
  }
  return cell;
}

async function copy(c, control) {
  try {
    await call('CopyCode', c.id);
    control.classList.add('copied');
    control.lastChild.replaceWith(icon('check'));
    toast('Copied ' + c.code);
    setTimeout(() => {
      control.classList.remove('copied');
      control.lastChild.replaceWith(icon('copy'));
    }, 1400);
  } catch (err) { report(err); }
}

async function mark(c, used) {
  try {
    await call('SetUsed', c.id, used);
    await load();
    toast(used ? 'Marked ' + c.code + ' as used' : 'Marked ' + c.code + ' as unused',
      () => mark(c, !used));
  } catch (err) { report(err); }
}

function row(c) {
  const group = el('div','entry');
  const line = el('div','code-row');
  line.setAttribute('role','row');
  const who = el('div','who');
  const name = el('div','label');
  const token = button('token', 'Copy ' + c.code, e => copy(c,e.currentTarget), el('span','',c.code), icon('copy'));
  const detail = button('secondary detail', 'View details for ' + c.code, toggle, names.get(c.game));
  name.append(token,detail);
  who.append(glyph(c.game), name);

  const reward = button('reward', 'Show rewards and sources for ' + c.code, toggle,
    el('span',c.rewards ? '' : 'muted',c.rewards || 'Rewards not listed'));
  reward.title = c.rewards || 'View sources';
  const actions = el('div','row-actions');
  if (c.usedAt) {
    actions.append(button('use','Mark ' + c.code + ' unused',() => mark(c,false),icon('undo'),'Restore'));
  } else if (!c.expired) {
    actions.append(button('use','Mark ' + c.code + ' as used',() => mark(c,true),icon('check'),'Mark used'));
  } else {
    actions.append(button('use','View sources for ' + c.code,toggle,'Details'));
  }
  for (const item of [who,reward,expiry(c),actions]) {
    const cell = el('div','cell');
    cell.setAttribute('role','cell');
    cell.append(item);
    line.append(cell);
  }
  group.append(line);
  function toggle() {
    expanded = expanded === c.id ? '' : c.id;
    render();
    if (expanded) $('.entry.expanded').scrollIntoView({block:'nearest'});
  }
  detail.setAttribute('aria-expanded', expanded === c.id);
  reward.setAttribute('aria-expanded', expanded === c.id);
  if (expanded === c.id) {
    group.classList.add('expanded');
    const info = el('div','details');
    info.append(el('span','', 'Found ' + timestamp(c.found)));
    if (c.usedAt) info.append(el('span','', 'Used ' + timestamp(c.usedAt)));
    if (c.expiresAt) info.append(el('span','', 'Deadline ' + timestamp(c.expiresAt)));
    for (const id of c.sources) {
      const site = sites.get(id);
      if (site) info.append(button('link', 'Open ' + site.name, () => call('OpenSource',id).catch(report), site.name, icon('external')));
    }
    group.append(info);
  }
  return group;
}

function emptyState(search) {
  const box = $('#empty');
  const settings = data.settings;
  const games = Object.keys(settings.games).filter(id => settings.games[id] && (!game || game === id));
  const any = data.sites.some(s => settings.sources[s.id] && s.games.some(g => games.includes(g)));
  let title = 'No active codes', hint = 'New codes will appear here after the next check.', action;
  if (tab === 'used') {
    title = 'No used codes';
    hint = 'Codes you mark as used will appear here.';
  } else if (tab === 'expired') {
    title = 'No expired codes';
    hint = 'Past deadlines and expired listings will appear here.';
  } else if (!games.length || !any) {
    title = games.length ? 'No sources enabled' : 'Choose your games';
    hint = 'Select games and sources in Settings to start checking for codes.';
    action = button('primary', 'Open Settings', () => openSettings(games.length ? 'sources' : 'games'), 'Open Settings');
  } else if (data.scanning) {
    title = 'Checking for codes…';
    hint = 'Looking through your enabled sources.';
  }
  if (search) {
    title = 'No matches';
    hint = 'Try a different code, game, or reward.';
    action = button('subtle','Clear search', () => {$('#query').value = ''; resetList();},'Clear search');
  }
  box.replaceChildren(icon(search ? 'search' : 'box'), el('h2','',title), el('p','',hint));
  if (action) box.append(action);
}

function render() {
  if (!data) return;
  const focus = document.activeElement;
  const restore = focus.closest('#list,#games') && focus.getAttribute('aria-label');
  const scroll = $('#list').scrollTop;
  const search = $('#query').value.trim().toLowerCase();
  $('#shortcut').hidden = !!search;
  $('#title').textContent = names.get(game) || 'All codes';
  sidebar();
  status();
  for (const b of $$('[data-tab]')) b.setAttribute('aria-pressed', tab === b.dataset.tab);
  for (const b of $$('[data-sort]')) {
    const sorted = order === b.dataset.sort;
    b.classList.toggle('selected', sorted);
    b.classList.toggle('up', sorted && (reverse !== (tab !== 'expired' && order === 'expiry')));
    b.lastElementChild.replaceWith(icon(sorted ? 'down' : 'sort'));
  }
  $('.sort-menu label').title = $('#order').selectedOptions[0].textContent;
  const scoped = data.codes.filter(c => !game || c.game === game);
  $('#active-count').textContent = scoped.filter(active).length;
  const matches = scoped.filter(c => visible(c) && (!search || [c.code,c.rewards,names.get(c.game)].some(s => s?.toLowerCase().includes(search))));
  $('#table').hidden = !matches.length;
  $('#empty').hidden = matches.length > 0;
  if (!matches.length) emptyState(search);
  $('#list').replaceChildren(...matches.sort(compare).map(row));
  $('#list').scrollTop = scroll;
  if (restore) $$('[aria-label]').find(n => n.getAttribute('aria-label') === restore)?.focus({preventScroll:true});
}

const openSettings = page => call('OpenSettings',page).catch(report);
let updateRequest = 0;
async function updateLink() {
  const request = ++updateRequest;
  try {
    const s = await call('UpdateStatus');
    if (request !== updateRequest) return;
    const label = {
      available: 'Update available', downloading: 'Downloading update…',
      ready: 'Restart to update', restarting: 'Restarting…',
      error: s.version ? 'Update failed' : '',
    }[s.state];
    $('#update-link').hidden = !label;
    $('#update-link span').textContent = label || '';
  } catch (err) { report(err); }
}
$('#update-link').onclick = () => openSettings('updates');
on('update:changed',updateLink);
window.addEventListener('focus',updateLink);
updateLink();
$('#all').onclick = () => selectGame('');
$('#edit').onclick = () => openSettings('games');
$('#settings').onclick = () => openSettings('general');
$('#status').onclick = () => openSettings('sources');
$('#refresh').onclick = () => call('Refresh').catch(report);
$('#query').oninput = resetList;
$('#order').onchange = e => setOrder(e.target.value,false);
for (const b of $$('[data-sort]')) b.onclick = () => setOrder(b.dataset.sort,true);
for (const b of $$('[data-tab]')) b.onclick = () => {
  tab = b.dataset.tab;
  $('#order option[value=found]').textContent = tab === 'used' ? 'Recently used' : 'Newest first';
  $('#order option[value=expiry]').textContent = tab === 'expired' ? 'Latest expiry' : 'Expiring first';
  $('#query').value = '';
  setOrder(tab === 'used' ? 'found' : 'expiry',false);
};
document.addEventListener('keydown', e => {
  if ((e.key === '/' && e.target !== $('#query')) || ((e.metaKey || e.ctrlKey) && e.key === 'f')) {
    e.preventDefault();
    $('#query').focus();
    $('#query').select();
  }
  if (e.key === 'Escape') {
    $('#query').value = '';
    expanded = '';
    render();
  }
});
on('library:changed', () => { if (!document.hidden) load(); });
document.addEventListener('visibilitychange', () => {
  if (document.hidden) clearTimeout(deadlineTimer);
  else load();
});
window.addEventListener('focus',load);
load();
