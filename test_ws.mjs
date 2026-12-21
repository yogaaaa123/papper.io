const URL = 'ws://localhost:8099/ws';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function connect(name) {
  return new Promise((resolve, reject) => {
    const ws = new WebSocket(URL);
    const state = { ws, name, init: null, players: new Map(), cells: new Map(), ticks: 0 };
    ws.onopen = () => ws.send(JSON.stringify({ type: 'join', name }));
    ws.onerror = (e) => reject(new Error('ws error ' + name));
    ws.onmessage = (ev) => {
      const m = JSON.parse(ev.data);
      if (m.type === 'init') {
        state.init = m;
        state.players = new Map(m.players.map((p) => [p.id, p]));
        const bin = Buffer.from(m.grid, 'base64');
        for (let y = 0; y < m.h; y++) for (let x = 0; x < m.w; x++) {
          const v = bin[y * m.w + x];
          if (v) state.cells.set(`${x},${y}`, v);
        }
        resolve(state);
      } else if (m.type === 'state') {
        state.ticks++;
        for (const p of m.players) state.players.set(p.id, p);
        if (m.cells) for (const c of m.cells) {
          if (c.v === 0) state.cells.delete(`${c.x},${c.y}`);
          else state.cells.set(`${c.x},${c.y}`, c.v);
        }
      }
    };
  });
}

function sendDir(st, dir) { st.ws.send(JSON.stringify({ type: 'dir', dir })); }
function me(st) { return st.players.get(st.init.id); }
function territoryOf(st, slot) {
  let n = 0;
  for (const v of st.cells.values()) if (v === slot) n++;
  return n;
}

(async () => {
  const a = await connect('alice');
  const b = await connect('bob');
  await sleep(150);
  console.log('init A id', a.init.id, 'slot', a.init.slot, 'grid', a.init.w, 'x', a.init.h);
  console.log('players seen by A:', [...a.players.values()].map((p) => `${p.name}#${p.slot}@${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' | '));
  const a0 = me(a), b0 = me(b);
  console.log('A start', a0.x.toFixed(1), a0.y.toFixed(1), 'territory', a0.score);
  console.log('B start', b0.x.toFixed(1), b0.y.toFixed(1), 'territory', b0.score);

  // A moves: pick a direction where there is free space; just go right then down then left (loop)
  sendDir(a, 0); // right
  await sleep(400);
  const a1 = me(a);
  console.log('A after right', a1.x.toFixed(1), a1.y.toFixed(1), 'alive', a1.alive, 'score', a1.score);
  sendDir(a, 1); // down
  await sleep(400);
  const a2 = me(a);
  console.log('A after down', a2.x.toFixed(1), a2.y.toFixed(1), 'alive', a2.alive, 'score', a2.score);
  sendDir(a, 2); // left
  await sleep(400);
  const a3 = me(a);
  console.log('A after left', a3.x.toFixed(1), a3.y.toFixed(1), 'alive', a3.alive, 'score', a3.score);
  sendDir(a, 3); // up -> should close loop into own territory
  await sleep(500);
  const a4 = me(a);
  console.log('A after up', a4.x.toFixed(1), a4.y.toFixed(1), 'alive', a4.alive, 'score', a4.score);
  console.log('A tick count', a.ticks, 'B tick count', b.ticks);
  console.log('B sees A score', b.players.get(a.init.id).score);

  // Test kill: move B into A's trail? Instead verify leaving frees cells
  const before = a.cells.size;
  b.ws.close();
  await sleep(200);
  const after = a.cells.size;
  console.log('cells before/after B leave:', before, after);

  // Test wall death: drive A left until dead
  for (let i = 0; i < 60 && me(a).alive; i++) {
    sendDir(a, 2);
    await sleep(100);
  }
  console.log('A after driving left: alive', me(a).alive, 'pos', me(a).x.toFixed(1), me(a).y.toFixed(1));
  await sleep(2500);
  console.log('A after respawn wait: alive', me(a).alive);
  a.ws.close();
  await sleep(100);
  console.log('DONE');
  process.exit(0);
})().catch((e) => { console.error('FAIL', e); process.exit(1); });
