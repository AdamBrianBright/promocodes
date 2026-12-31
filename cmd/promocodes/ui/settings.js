import {call, on, $, $$, el, icon, glyph, button, timestamp, toast, report} from './shared.js';

let data, prefs, page, loading = 0;
const close = () => call('HideSettings').catch(report);

function navigate(target) {
  page = ['general','games','sources'].includes(target) ? target : 'general';
  for (const b of $$('[data-page]')) b.setAttribute('aria-pressed', b.dataset.page === page);
  for (const section of $$('section')) section.hidden = section.id !== page;
  $('main').scrollTop = 0;
  if (page === 'games' && data) drawGames();
  if (page === 'sources' && data) drawSources();
}

function option(key, target, title, caption, badge, onChange) {
  const label = el('label','option');
  const text = el('span','option-text',title);
  const input = el('input','switch');
  input.type = 'checkbox';
  input.checked = !!target[key];
  input.setAttribute('role','switch');
  input.setAttribute('aria-label',title);
  input.onchange = () => {
    target[key] = input.checked;
    onChange?.();
  };
  if (caption) text.append(el('small','',caption));
  if (badge) label.append(badge);
  label.append(text,input);
  return label;
}

function general() {
  $('#minutes').value = prefs.minutes;
  const dev = data.version === 'dev';
  const startup = option('startAtLogin',prefs,'Start at login',
    dev ? 'Available in packaged builds.' : 'Open Promocodes when you sign in.',icon('power'));
  startup.querySelector('input').disabled = dev;
  $('#startup').replaceChildren(startup);
  $('#tray').replaceChildren(option('closeToTray',prefs,'Keep running when closed',
    'Hide in the system tray or menu bar and continue checking.', icon('tray')));
  $('#alerts').replaceChildren(option('notifications',prefs,'New code alerts',
    'Show a system notification when new codes are found.',icon('bell'),syncReminders));
  $('#reminders').replaceChildren(option('reminders',prefs,'Expiry reminders',
    'Remind me within 24 hours of a known deadline.',icon('calendar')));
  syncReminders();
}

function syncReminders() {
  $('#reminders input').disabled = !prefs.notifications;
  $('#test').disabled = !prefs.notifications;
}

function bulk(id, entries, redraw) {
  const header = el('div','bulk');
  const selected = entries.filter(e => prefs[id][e.id]).length;
  header.append(el('strong','',selected + ' of ' + entries.length + ' enabled'));
  for (const [label, enabled] of [['Enable all',true],['Disable all',false]]) {
    header.append(button('link', label + ' ' + id, () => {
      entries.forEach(e => { prefs[id][e.id] = enabled; });
      redraw();
    },label));
  }
  return header;
}

function drawGames() {
  const games = [...data.games].sort((a,b) => a.name.localeCompare(b.name));
  const top = bulk('games', games, drawGames);
  $('#games').replaceChildren(top, ...games.map(g => {
    const active = data.sites.filter(s => prefs.sources[s.id] && s.games.includes(g.id)).length;
    const label = option(g.id, prefs.games, g.name, '', glyph(g.id), () => {
      top.firstChild.textContent = games.filter(g => prefs.games[g.id]).length + ' of ' + games.length + ' enabled';
    });
    label.lastChild.before(el('small',active ? '' : 'problem', active + (active === 1 ? ' source' : ' sources')));
    return label;
  }));
}

function drawSources() {
  const names = new Map(data.games.map(g => [g.id,g.name]));
  const sites = [...data.sites].sort((a,b) => a.name.localeCompare(b.name) || names.get(a.games[0]).localeCompare(names.get(b.games[0])));
  const top = bulk('sources',sites,drawSources);
  const rows = sites.map(s => {
    const h = data.health[s.id];
    const games = s.games.map(id => names.get(id)).join(', ');
    const title = s.name + ' · ' + games;
    const row = el('div','site');
    const label = option(s.id,prefs.sources,title,'',null,() => {
      top.firstChild.textContent = sites.filter(s => prefs.sources[s.id]).length + ' of ' + sites.length + ' enabled';
      status();
    });
    const text = label.firstChild;
    const head = el('span','site-name',s.name);
    head.append(el('span','kind',s.kind));
    if (s.optional) head.append(el('span','kind','Extra'));
    const info = el('small');
    text.replaceChildren(head,el('small','scope',games),info);
    function status() {
      const paused = !s.games.some(id => prefs.games[id]);
      const success = h?.success ? 'Last success ' + timestamp(h.success) : '';
      info.classList.toggle('problem', !!h?.error && prefs.sources[s.id] && !paused);
      if (!prefs.sources[s.id]) info.textContent = 'Disabled';
      else if (paused) info.textContent = 'Paused while games are disabled';
      else if (h?.error) info.textContent = [h.error,success].filter(Boolean).join(' · ');
      else if (success) info.textContent = success + ' · ' + h.count + (h.count === 1 ? ' code' : ' codes');
      else info.textContent = data.scanning ? 'Checking…' : 'Waiting for first check';
    }
    status();
    const open = button('source-link', 'Open ' + title, () => call('OpenSource',s.id).catch(report), icon('external'));
    open.title = s.url;
    row.append(label,open);
    return row;
  });
  const note = el('p','source-note','Extra lists can include older codes. Disabling a source stops requests and keeps your saved history.');
  $('#sources').replaceChildren(top,note,...rows);
}

async function start() {
  const id = ++loading;
  try {
    const next = await call('Snapshot');
    if (id !== loading) return;
    data = next;
    prefs = data.settings;
    $('#error').hidden = true;
    $('#version').textContent = 'Promocodes · ' + data.version;
    general();
    navigate(data.page);
    $('#save').disabled = false;
  } catch (err) { failure(err); }
}

function failure(err) {
  $('#error').hidden = false;
  $('#error').textContent = err?.message || String(err);
}

async function save() {
  const input = $('#minutes');
  if (!input.checkValidity()) {
    navigate('general');
    failure('Choose a whole number between 15 and 1440 minutes.');
    input.focus();
    return;
  }
  prefs.minutes = input.valueAsNumber;
  $('#save').disabled = true;
  try {
    await call('SaveSettings',prefs);
    await close();
  } catch (err) {
    failure(err);
  } finally { $('#save').disabled = false; }
}

$('#test').onclick = async () => {
  $('#test').disabled = true;
  try {
    await call('TestNotification');
    $('#error').hidden = true;
    toast('Test notification sent');
  } catch (err) { failure(err); }
  finally { syncReminders(); }
};
$('#minutes').oninput = () => { if ($('#minutes').checkValidity()) $('#error').hidden = true; };
$('#cancel').onclick = close;
$('#save').onclick = save;
for (const b of $$('[data-page]')) b.onclick = () => navigate(b.dataset.page);
document.addEventListener('keydown', e => {
  if (e.key === 'Escape') close();
  if ((e.ctrlKey || e.metaKey) && e.key === 's') { e.preventDefault(); $('#save').click(); }
});
on('settings:open',start);
on('library:changed',async () => {
  if (document.hidden || page !== 'sources') return;
  try {
    const next = await call('Snapshot');
    data.health = next.health;
    data.scanning = next.scanning;
    drawSources();
  } catch (err) { report(err); }
});
start();
