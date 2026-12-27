// Runs the scan off the main thread. Gets the picked files, mounts them under /home as a
// read-only file system, runs bw.wasm and posts progress and the result back.
importScripts('fsshim.js');

// Once the program has exited, a timer it left behind can still fire and throw "Go
// program has already exited". The result is already posted by then, so it's ignored.
let finished = false;
self.addEventListener('error', (e) => { if (finished || /already exited/.test(e.message)) e.preventDefault(); });

onmessage = async (e) => {
  const { entries, tz, year } = e.data;
  let log = '';
  let lastPost = 0;
  const fs = makeFS(entries, (s) => { log += s; }, (bytes) => {
    const now = performance.now();
    if (now - lastPost > 120) { lastPost = now; postMessage({ kind: 'bytes', bytes }); }
  });
  globalThis.fs = fs; // wasm_exec.js uses globalThis.fs when it exists
  importScripts('wasm_exec.js');

  globalThis.bwProgress = (kind, name, found, items) => postMessage({ kind, name, found, items });
  let result = null;
  globalThis.bwResult = (json) => { result = json; };

  const tick = setInterval(() => postMessage({ kind: 'bytes', bytes: fs.bytesRead() }), 200);
  try {
    const go = new Go();
    go.argv = ['builderwrapped', '/home', tz, String(year), ''];
    go.env = { HOME: '/home' };
    const { instance } = await WebAssembly.instantiateStreaming(fetch('bw.wasm'), go.importObject);
    await go.run(instance);
    finished = true;
    postMessage({ kind: 'result', result, bytes: fs.bytesRead(), skipped: fs.failed(), skippedNames: fs.failedNames().slice(0, 5), log });
  } catch (err) {
    postMessage({ kind: 'error', message: String(err && err.message || err), log });
  } finally {
    clearInterval(tick);
  }
};
