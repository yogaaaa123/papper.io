// Drive headless Chrome over CDP: load the game, join, move, and screenshot.
import { spawn } from 'node:child_process';
import fs from 'node:fs';

{
  const PORT = 9223;
  const chrome = spawn('google-chrome-stable', [
    '--headless=new', '--disable-gpu', '--no-sandbox',
    `--remote-debugging-port=${PORT}`,
    '--window-size=1200,800',
    'about:blank',
  ], { stdio: 'ignore' });

  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  let target;
  for (let i = 0; i < 40; i++) {
    try {
      const res = await fetch(`http://127.0.0.1:${PORT}/json`);
      const list = await res.json();
      target = list.find((t) => t.type === 'page');
      if (target) break;
    } catch {}
    await sleep(250);
  }
  if (!target) { console.error('no target'); chrome.kill(); process.exit(1); }

  const ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((r) => (ws.onopen = r));
  let id = 0;
  const pending = new Map();
  ws.onmessage = (ev) => {
    const m = JSON.parse(ev.data);
    if (m.id && pending.has(m.id)) {
      const { resolve, reject } = pending.get(m.id);
      pending.delete(m.id);
      m.error ? reject(new Error(JSON.stringify(m.error))) : resolve(m.result);
    }
  };
  const send = (method, params = {}) => new Promise((resolve, reject) => {
    const mid = ++id;
    pending.set(mid, { resolve, reject });
    ws.send(JSON.stringify({ id: mid, method, params }));
  });
  const evalJS = async (expression) => {
    const r = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
    if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails));
    return r.result.value;
  };

  await send('Page.enable');
  await send('Runtime.enable');
  await send('Page.navigate', { url: 'http://localhost:8099/' });
  await sleep(1500);

  // wait for WS connect (button enabled)
  for (let i = 0; i < 20; i++) {
    const en = await evalJS("document.getElementById('play').disabled");
    if (en === false) break;
    await sleep(200);
  }
  console.log('play disabled:', await evalJS("document.getElementById('play').disabled"));

  await evalJS("document.getElementById('name').value='tester'; document.getElementById('play').click(); 'ok'");
  await sleep(1200);
  console.log('overlay hidden:', await evalJS("document.getElementById('overlay').classList.contains('hidden')"));
  console.log('status:', await evalJS("document.getElementById('status').textContent"));
  console.log('board:', await evalJS("[...document.querySelectorAll('#board li')].map(li=>li.textContent).join(' | ')"));

  const shot1 = await send('Page.captureScreenshot', { format: 'png' });
  fs.writeFileSync('/home/satria/Development/game/screenshot1.png', Buffer.from(shot1.data, 'base64'));

  // send movement keys
  await send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'ArrowRight', code: 'ArrowRight' });
  await send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'ArrowRight', code: 'ArrowRight' });
  await sleep(500);
  await send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'ArrowDown', code: 'ArrowDown' });
  await send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'ArrowDown', code: 'ArrowDown' });
  await sleep(500);
  await send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'ArrowLeft', code: 'ArrowLeft' });
  await send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'ArrowLeft', code: 'ArrowLeft' });
  await sleep(500);
  await send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'ArrowUp', code: 'ArrowUp' });
  await send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'ArrowUp', code: 'ArrowUp' });
  await sleep(700);
  console.log('status after moves:', await evalJS("document.getElementById('status').textContent"));
  console.log('board after moves:', await evalJS("[...document.querySelectorAll('#board li')].map(li=>li.textContent).join(' | ')"));

  const shot2 = await send('Page.captureScreenshot', { format: 'png' });
  fs.writeFileSync('/home/satria/Development/game/screenshot2.png', Buffer.from(shot2.data, 'base64'));

  ws.close();
  chrome.kill();
  console.log('OK');
  process.exit(0);
}
