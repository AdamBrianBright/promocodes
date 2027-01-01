// Exercise the embedded UI without an OS login entry, network or clipboard.
// Only test code supplies fixture data. The shipped frontend requires Wails.
import assert from 'node:assert/strict';
import {mkdir} from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {chromium, webkit} from 'playwright';

const ui = new URL('../cmd/promocodes/ui/', import.meta.url);
const output = new URL('screenshots/', import.meta.url);
await mkdir(output, {recursive:true});

function fixture() {
  const games = Object.entries({
    hi3:'Honkai Impact 3rd',starrail:'Honkai: Star Rail',genshin:'Genshin Impact',zenless:'Zenless Zone Zero',
    endfield:'Arknights: Endfield',nte:'Neverness to Everness',gfl2:"Girls' Frontline 2: Exilium",silver:'Silver Palace',
    wuwa:'Wuthering Waves',blue:'Blue Archive',reverse:'Reverse: 1999',miner:'Idle Obelisk Miner',
  }).map(([id,name]) => ({id,name}));
  const time = minutes => new Date(Date.now()+minutes*60000).toISOString();
  const sites = [
    {id:'tooltip',kind:'Website',name:'Tooltip.GG',games:['genshin','starrail','zenless','wuwa','silver']},
    {id:'ennead',kind:'API',name:'Open Gacha Codes',games:['genshin']},
    {id:'news',kind:'RSS',name:'Steam News',games:['wuwa']},
    {id:'backup',kind:'Website',name:'Beebom',games:['blue'],optional:true},
  ];
  const codes = [
    ['genshin','WINTERGIFT','60 Primogems, 5 Adventurer’s Experience',120],
    ['starrail','STELLARNIGHT','100 Stellar Jade, 50,000 Credits',682],
    ['zenless','NEWHOLLOW','300 Polychromes, 2 Senior Investigator Logs, 30,000 Dennies',3600],
    ['wuwa','WAVEBREAK','50 Astrite, 2 Medium Revival Inhalers, 10,000 Shell Credits',5800],
    ['blue','TEAPARTY','600 Pyroxenes, 5 Beautiful Bouquets',10800],
    ['endfield','FIELDNOTES','10,000 T-Creds, 2 Arms INSP Kits',14700],
    ['silver','SilverSky','2 Gold Bookmarks, 20,000 Ounces',25000],
    ['genshin','STARPATH','30 Primogems, 20,000 Mora'],
    ['miner','VERYLONGALPHABETICCODEFORTESTINGPURPOSES','20 gifts'],
    ['reverse','LostTime','<b>200</b> Dust & candy'],
    ['gfl2','NEWYEAR02',''],
    ['nte','DISTRICT','50 Annulith'],
    ['hi3','EARLYBIRD','60 Crystals'],
    ['genshin','OLDEXPIRED','10 Mora',-600],
    ['hi3','USEDBEFORE','Stamina Potion'],
  ].map(([game,code,rewards,left], i) => ({
    id:game+':'+code.toUpperCase(),game,code,rewards,found:time(-i*30),
    expiresAt:left?time(left):undefined,expired:left<0?'Deadline passed':'',
    usedAt:code==='USEDBEFORE'?time(-15):undefined,sources:['tooltip'],
  }));
  return {
    games,sites,codes,page:'general',version:'0.1.0',lastScan:time(-4),
    health:{tooltip:{count:12,success:time(-4)},ennead:{count:7,success:time(-4)}},
    update:{state:'up-to-date',checkedAt:time(-4)},
    settings:{minutes:60,startAtLogin:true,closeToTray:true,notifications:true,reminders:true,checkUpdates:true,autoUpdate:false,
      games:Object.fromEntries(games.map(g => [g.id,true])), sources:{tooltip:true,ennead:true,news:true,backup:false}},
  };
}

const bridge = `
export const Events={On:(name,fn)=>window.addEventListener(name,fn)};
export const Call={ByName:async(method,...args)=>{
  if(!method.startsWith("main.Desktop.")) throw Error(method);
  const name=method.split(".").pop();
  window.calls.push([name,...args]);
  if(name==="Snapshot"){
    const snapshot=JSON.parse(JSON.stringify(window.model));
    for (const code of snapshot.codes) {
      if (Date.parse(code.expiresAt)<=Date.now()) code.expired="Deadline passed";
    }
    return snapshot;
  }
  if(name==="SetUsed")window.model.codes.find(c=>c.id===args[0]).usedAt=args[1]?new Date().toISOString():undefined;
  if(name==="SaveSettings")window.model.settings=args[0];
  if(name==="UpdateStatus")return {...window.model.update};
  if(name==="CheckForUpdates"||name==="InstallUpdate"){
    window.model.update={state:name==="CheckForUpdates"?"available":"downloading",version:"0.2.0",checkedAt:new Date().toISOString()};
    window.dispatchEvent(new Event('update:changed'));
  }
}};
`;

for (const engine of [chromium,webkit]) {
  const browser = await engine.launch();
  try {
    const page = await browser.newPage({viewport:{width:1160,height:790},locale:'en-US',timezoneId:'UTC'});
    page.setDefaultTimeout(4000);
    const errors = [];
    page.on('pageerror',err => errors.push(err.message));
    page.on('console',msg => {if(msg.type()==='error')errors.push(msg.text());});
    await page.route('**/*',route => {
      const url = new URL(route.request().url());
      if (url.hostname !== 'promocodes.test') return route.abort();
      if (url.pathname === '/wails/runtime.js') return route.fulfill({contentType:'text/javascript',body:bridge});
      return route.fulfill({path:fileURLToPath(new URL(url.pathname.slice(1),ui))});
    });
    await page.addInitScript(data => {window.model=data;window.calls=[];},fixture());
    // Playwright's WebKit screenshot helper injects inline CSS, which the
    // app's CSP forbids. Check layout in both engines, capture in Chromium.
    const shot = name => engine === chromium && page.screenshot({caret:'initial',path:fileURLToPath(new URL(engine.name()+'-'+name+'.png',output))});
    const callWasMade = async (name,...args) => {
      assert(await page.evaluate(expected => window.calls.some(c=>JSON.stringify(c)===JSON.stringify(expected)),[name,...args]),name);
    };
    const fits = async () => {
      assert.deepEqual(await page.evaluate(()=>[...document.querySelectorAll('body,main,.columns,.code-row,.cell,.tools,.option,footer')]
        .filter(el=>el.scrollWidth>el.clientWidth+1).map(el=>el.className || el.tagName)),[]);
    };
    await page.goto('https://promocodes.test/index.html');
    await page.waitForSelector('.token');
    await fits();
    await shot('library');
    assert.equal(await page.locator('.token').count(),13);
    assert.equal(await page.locator('.expired').count(),0);
    assert.match(await page.locator('.entry').filter({hasText:'NEWHOLLOW'}).locator('.expiry strong').textContent(),/^2d 1[12]h left$/);
    await page.getByLabel('Copy WINTERGIFT').click();
    await callWasMade('CopyCode','genshin:WINTERGIFT');
    await page.getByLabel('Mark WINTERGIFT as used').click();
    await page.waitForSelector('#toast .undo');
    assert.equal(await page.locator('.token').count(),12);
    await page.click('#toast .undo');
    await page.waitForSelector('[aria-label="Copy WINTERGIFT"]');
    await page.click('[data-tab="used"]');
    assert.equal(await page.locator('#order option:checked').textContent(),'Recently used');
    assert.equal(await page.locator('.token').textContent(),'USEDBEFORE');
    await page.click('.use');
    await page.waitForSelector('#empty');
    await page.click('[data-tab="expired"]');
    assert.equal(await page.locator('.token').textContent(),'OLDEXPIRED');
    await page.click('[data-tab="active"]');
    await page.click('[data-game="genshin"]');
    assert.equal(await page.locator('.token').count(),2);
    await page.click('#all');
    await page.fill('#query','dust');
    assert.equal(await page.locator('.reward b').count(),0);
    await page.click('.reward');
    await page.click('.details .link');
    await callWasMade('OpenSource','tooltip');
    await page.fill('#query','does not exist');
    await page.waitForSelector('#empty');
    await page.click('#empty button');
    await page.click('#refresh');
    await callWasMade('Refresh');
    await page.click('#settings');
    await callWasMade('OpenSettings','general');
    assert.equal(await page.isVisible('#update-link'),false);
    await page.evaluate(()=>{
      window.model.update={state:'available',version:'0.2.0'};
      window.dispatchEvent(new Event('update:changed'));
    });
    await page.click('#update-link');
    await callWasMade('OpenSettings','updates');
    await page.setViewportSize({width:860,height:540});
    await page.emulateMedia({colorScheme:'dark',reducedMotion:'reduce'});
    await page.evaluate(()=>{window.model.health.news={error:'Timed out'};window.dispatchEvent(new Event('library:changed'));});
    await page.waitForSelector('#status.issue');
    await fits();
    await shot('small');
    await page.fill('#query','verylong');
    await fits();
    // Let a deadline elapse offline. Only the local Snapshot may be polled.
    await page.evaluate(()=>{
      window.calls=[];
      window.model.codes.find(c=>c.game==='miner').expiresAt=new Date(Date.now()+650).toISOString();
      for (const site of window.model.sites) window.model.health[site.id]={error:'Timed out'};
      window.dispatchEvent(new Event('library:changed'));
    });
    await page.waitForSelector('.expiry .soon');
    await page.waitForSelector('#empty');
    assert.equal(await page.evaluate(()=>window.calls.some(([name])=>name==='Refresh')),false);
    await page.click('[data-tab="expired"]');
    assert.equal(await page.locator('.token').count(),2);
    await fits();
    await page.setViewportSize({width:680,height:660});
    await page.emulateMedia({colorScheme:'light'});
    await page.goto('https://promocodes.test/settings.html');
    await page.waitForSelector('#alerts input');
    await fits();
    await shot('general');
    await page.click('[data-page=updates]');
    await page.waitForSelector('#check-updates input');
    assert.match(await page.textContent('#update-status'),/up to date/);
    await page.click('#update-action');
    await callWasMade('CheckForUpdates');
    await page.getByText('Update & restart',{exact:true}).waitFor();
    await page.click('#releases');
    await callWasMade('OpenReleases');
    await shot('updates');
    await page.click('#update-action');
    await callWasMade('InstallUpdate','0.2.0');
    await page.waitForSelector('#update-progress');
    assert.equal(await page.isDisabled('#update-action'),true);
    await page.evaluate(()=>window.dispatchEvent(new MessageEvent('wails:updater:download-progress',{data:{written:35,total:50}})));
    assert.equal(await page.locator('#update-progress').evaluate(n=>n.value),70);
    await page.evaluate(()=>{
      window.model.update={state:'error',error:'The update digest did not match.'};
      window.dispatchEvent(new Event('update:changed'));
    });
    await page.getByText('Try again',{exact:true}).waitFor();
    await page.click('#update-action');
    await page.getByText('Update & restart',{exact:true}).waitFor();
    await page.click('#check-updates input');
    assert.equal(await page.isDisabled('#auto-update input'),true);
    await page.click('#check-updates input');
    await page.click('#auto-update input');
    await page.click('#update-action');
    await page.waitForSelector('#error');
    assert.match(await page.textContent('#error'),/Save or cancel/);
    assert.equal(await page.evaluate(()=>window.calls.filter(([name])=>name==='InstallUpdate').length),1);
    await page.setViewportSize({width:550,height:475});
    await fits();
    await page.setViewportSize({width:680,height:660});
    await page.click('[data-page=general]');
    await page.click('#test');
    await callWasMade('TestNotification');
    await page.click('#alerts input');
    assert.equal(await page.isDisabled('#reminders input'),true);
    await page.fill('#minutes','0');
    await page.click('#save');
    await page.waitForSelector('#error');
    await page.fill('#minutes','90');
    await page.click('[data-page=games]');
    await page.click('#games .option:first-of-type input');
    await page.click('[data-page=sources]');
    await page.waitForSelector('.site');
    await page.setViewportSize({width:550,height:475});
    await fits();
    await shot('sources');
    await page.fill('#source-filter','genshin');
    assert.equal(await page.locator('.site').count(),2);
    await page.getByLabel('Disable shown sources').click();
    assert.equal(await page.locator('.site input:checked').count(),0);
    await page.fill('#source-filter','Steam');
    assert.equal(await page.locator('.site input:checked').count(),1);
    await page.fill('#source-filter','no matching endpoint');
    assert.equal(await page.locator('.site').count(),0);
    assert.equal(await page.locator('#source-actions button').count(),0);
    await page.keyboard.press('Escape');
    assert.equal(await page.locator('.site').count(),4);
    assert.equal(await page.locator('.site input:checked').count(),1);
    await page.getByLabel('Disable all sources').click();
    await page.click('[data-page=games]');
    assert.equal(await page.locator('#games .option small.problem').count(),12);
    await page.click('[data-page=sources]');
    await page.getByLabel('Enable all sources').click();
    await page.getByRole('switch',{name:/Tooltip\.GG/}).click();
    await page.click('#save');
    await callWasMade('HideSettings');
    const p = await page.evaluate(()=>window.model.settings);
    assert.equal(p.minutes,90);
    assert.equal(p.notifications,false);
    assert.equal(p.checkUpdates,true);
    assert.equal(p.autoUpdate,true);
    assert.equal(p.games.endfield,false);
    assert.equal(p.sources.backup,true);
    assert.equal(p.sources.tooltip,false);
    assert.deepEqual(errors,[]);
    console.log(engine.name(), 'library, archives, search, settings, updates and layout passed');
  } finally { await browser.close(); }
}
