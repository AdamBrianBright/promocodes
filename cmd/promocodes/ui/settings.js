import {call, on, $, $$, el, icon, glyph, button, timestamp, toast, report} from './shared.js';

let data, prefs, page, savedPrefs, loading = 0, updateRequest = 0;
const close = () => call('HideSettings').catch(report);

function navigate(target) {
  page = ['general','games','sources','updates'].includes(target) ? target : 'general';
  for (const b of $$('[data-page]')) b.setAttribute('aria-pressed', b.dataset.page === page);
  for (const section of $$('section')) section.hidden = section.id !== page;
  $('main').scrollTop = 0;
  if (page === 'games' && data) drawGames();
  if (page === 'sources' && data) drawSources();
  if (page === 'updates' && data) drawUpdates();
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

async function drawUpdates() {
  const request = ++updateRequest;
  try {
    const s = await call('UpdateStatus');
    if (request !== updateRequest || page !== 'updates') return;
    const unavailable = s.state === 'unconfigured';
    const install = s.state === 'available' || s.state === 'ready';
    const busy = ['checking','downloading','restarting'].includes(s.state);
    const progress = $('#update-progress');
    progress.hidden = s.state !== 'downloading';
    if (progress.hidden) progress.removeAttribute('value');
    $('#update-title').textContent = 'Promocodes · ' + data.version;
    $('#update-status').classList.toggle('problem', !!s.error);
    $('#update-status').textContent = s.error || ({
      unconfigured:'Updates are available in packaged builds.',
      idle:'Check for a newer stable release.',
      checking:'Looking for updates…',
      'up-to-date':'You’re up to date.',
      available:'Version ' + s.version + ' is available.',
      downloading:'Downloading and verifying ' + s.version + '…',
      ready:'Version ' + s.version + ' is ready to install.',
      restarting:'Restarting Promocodes…',
    }[s.state] || '');
    $('#update-time').textContent = s.checkedAt ? 'Last check ' + timestamp(s.checkedAt) : '';
    const action = $('#update-action');
    action.textContent = install ? (s.state === 'ready' ? 'Restart to update' : 'Update & restart') :
      busy ? (s.state === 'checking' ? 'Checking…' : 'Updating…') : s.state === 'error' ? 'Try again' : 'Check now';
    action.disabled = unavailable || busy;
    action.onclick = async () => {
      if (install && (JSON.stringify(prefs) !== savedPrefs || $('#minutes').valueAsNumber !== prefs.minutes)) {
        failure('Save or cancel your changes before restarting.');
        return;
      }
      action.disabled = true;
      $('#error').hidden = true;
      try {
        if (install) await call('InstallUpdate',s.version);
        else await call('CheckForUpdates');
      } catch (err) { failure(err); action.disabled = false; }
    };

    function syncAuto() {
      const auto = $('#auto-update input');
      auto.disabled = unavailable || !prefs.checkUpdates || !prefs.closeToTray;
      auto.checked = !auto.disabled && prefs.autoUpdate;
      $('#auto-update small').textContent = auto.disabled && !unavailable ?
        'Enable update checks and Keep running when closed to use this option.' :
        'Download and restart automatically when both windows are closed to the tray or menu bar.';
    }
    $('#check-updates').replaceChildren(option('checkUpdates',prefs,'Check for updates automatically',
      'Check for stable releases at launch and every 24 hours.',icon('refresh'),syncAuto));
    $('#check-updates input').disabled = unavailable;
    $('#auto-update').replaceChildren(option('autoUpdate',prefs,'Install updates in the background',
      'Install in the background.',icon('download')));
    syncAuto();
  } catch (err) { failure(err); }
}

$('#releases').onclick = () => call('OpenReleases').catch(failure);
on('update:changed', () => { if (page === 'updates') drawUpdates(); });
on('wails:updater:download-progress', event => {
  const p = event.data;
  if (p?.total > 0) $('#update-progress').value = 100 * p.written / p.total;
});

function bulk(id, entries, redraw, filtered = false) {
  const header = el('div','bulk');
  const count = el('strong');
  count.setAttribute('aria-live','polite');
  const sync = () => {
    const selected = entries.filter(e => prefs[id][e.id]).length;
    count.textContent = entries.length ? selected + ' of ' + entries.length + ' enabled' : 'No matching sources';
  };
  sync();
  header.append(count);
  if (!entries.length) return {header, sync};
  for (const enabled of [true,false]) {
    const label = (enabled ? 'Enable ' : 'Disable ') + (filtered ? 'shown' : 'all');
    header.append(button('link', label + ' ' + id, () => {
      entries.forEach(e => { prefs[id][e.id] = enabled; });
      redraw();
    },label));
  }
  return {header, sync};
}

function drawGames() {
  const games = [...data.games].sort((a,b) => a.name.localeCompare(b.name));
  const {header, sync} = bulk('games', games, drawGames);
  $('#games').replaceChildren(header, ...games.map(g => {
    const active = data.sites.filter(s => prefs.sources[s.id] && s.games.includes(g.id)).length;
    const label = option(g.id, prefs.games, g.name, '', glyph(g.id), sync);
    label.lastChild.before(el('small',active ? '' : 'problem', active + (active === 1 ? ' source' : ' sources')));
    return label;
  }));
}

function drawSources() {
  const names = new Map(data.games.map(g => [g.id,g.name]));
  const query = $('#source-filter').value.trim().toLowerCase();
  const sites = data.sites.filter(s => [s.name, s.kind, ...s.games.map(id => names.get(id))]
    .some(value => value.toLowerCase().includes(query)))
    .sort((a,b) => a.name.localeCompare(b.name) || names.get(a.games[0]).localeCompare(names.get(b.games[0])));
  const {header, sync} = bulk('sources',sites,drawSources,!!query);
  const rows = sites.map(s => {
    const h = data.health[s.id];
    const games = s.games.map(id => names.get(id)).join(', ');
    const title = s.name + ' · ' + games;
    const row = el('div','site');
    const label = option(s.id,prefs.sources,title,'',null,() => {
      sync();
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
  $('#source-actions').replaceChildren(header);
  $('#source-list').replaceChildren(...rows);
}

async function start() {
  const id = ++loading;
  try {
    const next = await call('Snapshot');
    if (id !== loading) return;
    data = next;
    prefs = data.settings;
    savedPrefs = JSON.stringify(prefs);
    $('#source-filter').value = '';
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
function filterSources() {
  $('main').scrollTop = 0;
  if (data) drawSources();
}
$('#source-filter').oninput = filterSources;
$('#cancel').onclick = close;
$('#save').onclick = save;
for (const b of $$('[data-page]')) b.onclick = () => navigate(b.dataset.page);
document.addEventListener('keydown', e => {
  if (e.key === 'Escape') {
    if (page === 'sources' && $('#source-filter').value) {
      e.preventDefault();
      $('#source-filter').value = '';
      filterSources();
    } else close();
  }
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
