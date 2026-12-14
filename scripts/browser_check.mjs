// Optional real-browser smoke check. Requires Chromium with WebGL/SwiftShader
// and a CDP endpoint; not used by `make verify` on minimal Go-only machines.
const cdpBase = process.env.CDP_BASE || 'http://127.0.0.1:9223';
const fileURL = process.argv[2] || 'file://' + process.cwd() + '/docs/index.html';

const created = await fetch(cdpBase + '/json/new?' + encodeURIComponent(fileURL), { method: 'PUT' }).then(r => r.json());
const ws = new WebSocket(created.webSocketDebuggerUrl);
let nextID = 1;
const pending = new Map();
ws.onmessage = ev => {
  const msg = JSON.parse(ev.data);
  if (msg.id && pending.has(msg.id)) {
    const { resolve, reject } = pending.get(msg.id);
    pending.delete(msg.id);
    msg.error ? reject(new Error(JSON.stringify(msg.error))) : resolve(msg.result);
  }
};
await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject; });
const send = (method, params = {}) => new Promise((resolve, reject) => {
  const id = nextID++;
  pending.set(id, { resolve, reject });
  ws.send(JSON.stringify({ id, method, params }));
});
await send('Runtime.enable');
await new Promise(r => setTimeout(r, 3500));
const expression = `(async () => {
  const out = {};
  out.initial = {
    banner: document.getElementById('offlineBanner').className,
    hdr: document.getElementById('hdrStructMeta').textContent,
    alRmsd: document.getElementById('alRmsd').textContent,
    drScore: document.getElementById('drScore').textContent,
    qcRama: document.getElementById('qcRama').textContent,
    bpMW: document.getElementById('bpMW').textContent,
    mDDG: document.getElementById('mDDG').textContent
  };
  out.webglCanvas = !!document.querySelector('#viewport canvas');
  await ensureDecisionSnapshot();
  await evalMutation('D110E');
  out.mutation = { code: mCode.textContent, ddg: mDDG.textContent, fold: mFold.textContent };
  showProvenance('mDDG');
  out.provenance = document.getElementById('provTable').innerText;
  btnLoadOfflineSnapshot.click();
  out.offlineSnapshot = { rama: qcRama.textContent, drug: drScore.textContent, mw: bpMW.textContent };
  await run5DXLAlignment();
  out.alignment = { rmsd: alRmsd.textContent, tm: alTM.textContent, gdt: alGDT.textContent, info: alignInfo.textContent };
  S.color = 'plddt';
  buildScene();
  let colored = 0;
  if (typeof rootGroup !== 'undefined') rootGroup.traverse(o => { if (o.geometry?.attributes?.color) colored++; });
  out.plddtColoredGeometry = colored;
  out.sources = {};
  for (const id of ['mDDG','alRmsd','drScore','qcRama','bpMW']) {
    showProvenance(id);
    out.sources[id] = document.getElementById('provTable').innerText;
  }
  out.version = BUILD_VERSION;
  out.httpsAttributes = [...document.querySelectorAll('*')].flatMap(el => [...el.attributes].filter(a => a.value.includes('https://')).map(a => el.tagName + '[' + a.name + ']=' + a.value.slice(0,160))).slice(0,10);
  out.httpsScripts = [...document.querySelectorAll('script[src]')].map(s => s.src);
  return out;
})()`;
const result = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
if (result.exceptionDetails) throw new Error(JSON.stringify(result.exceptionDetails));
console.log(JSON.stringify(result.result.value, null, 2));
ws.close();
await fetch(cdpBase + '/json/close/' + created.id).catch(() => {});
