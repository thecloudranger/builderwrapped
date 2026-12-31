// builderwrapped in the browser: pick the folders, plot while the worker reads them,
// then turn through the sheets and save them. Files are read in this tab only.
(() => {
  const $ = (s, el = document) => el.querySelector(s);
  const $$ = (s, el = document) => [...el.querySelectorAll(s)];
  const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const fmtGB = (b) => (b / 1e9).toFixed(2);
  const fmtSize = (b) => b >= 1e9 ? `${(b / 1e9).toFixed(1)} GB` : b >= 1e6 ? `${Math.round(b / 1e6)} MB` : `${Math.max(1, Math.round(b / 1e3))} KB`;
  const n = (x) => x.toLocaleString('en-US');

  // ---------- what the scan reads, as paths under the home folder ----------
  // These are the only files ever opened. Anything else in a dropped folder is skipped
  // without being read or even listed.
  const KEEP = [
    ['claude', /^\.claude\/(history\.jsonl|stats-cache\.json|projects\/[^/]+\/[^/]+\.jsonl|projects\/[^/]+\/[^/]+\/[^/]+\.jsonl)$/],
    ['codex', /^\.codex\/(history\.jsonl|sessions\/[^/]+\/[^/]+\/[^/]+\/[^/]+\.jsonl)$/],
    ['opencode', /^\.local\/share\/opencode\/opencode\.db(-wal)?$/],
    ['cursor', /^Library\/Application Support\/Cursor\/User\/globalStorage\/state\.vscdb(-wal)?$/],
    ['antigravity', /^\.gemini\/antigravity-cli\/(history\.jsonl|conversations\/[^/]+\.db(-wal)?)$/],
    ['shell', /^(\.zsh_history|\.bash_history|\.local\/share\/fish\/fish_history)$/],
  ];
  const CURSOR = 'Library/Application Support/Cursor/User/globalStorage';
  const sourceOf = (home) => (KEEP.find(([, re]) => re.test(home)) || [])[0];
  // Cursor lives elsewhere on Linux and Windows; the scan looks for it at the Mac path.
  const normal = (home) => home.replace(/^(\.config|AppData\/Roaming)\/Cursor\/User\/globalStorage\//, CURSOR + '/');

  // A folder dropped or chosen on its own is placed where it lives in the home folder,
  // recognised by what's inside it.
  function prefixFor(name, has) {
    const named = { '.claude': '.claude/', 'claude': '.claude/', '.codex': '.codex/', 'codex': '.codex/', 'opencode': '.local/share/opencode/', 'globalStorage': CURSOR + '/', '.gemini': '.gemini/', 'antigravity-cli': '.gemini/antigravity-cli/' }[name];
    if (named) return named;
    // a home folder can have its own "projects" folder, so it's recognised first
    if (['.claude', '.codex', '.gemini', '.local', 'Library', '.zsh_history', 'AppData'].some(has)) return '';
    if (has('projects') || has('stats-cache.json')) return '.claude/';
    if (has('antigravity-cli')) return '.gemini/';
    if (has('jetski_state.pbtxt') || (has('conversations') && has('brain'))) return '.gemini/antigravity-cli/';
    if (has('sessions')) return '.codex/';
    if (has('opencode.db')) return '.local/share/opencode/';
    if (has('state.vscdb')) return CURSOR + '/';
    return ''; // the home folder itself
  }
  const SINGLE = { '.zsh_history': '.zsh_history', 'zsh_history': '.zsh_history', '.bash_history': '.bash_history', 'bash_history': '.bash_history',
    'fish_history': '.local/share/fish/fish_history', 'opencode.db': '.local/share/opencode/opencode.db', 'opencode.db-wal': '.local/share/opencode/opencode.db-wal',
    'state.vscdb': CURSOR + '/state.vscdb', 'state.vscdb-wal': CURSOR + '/state.vscdb-wal' };

  const picked = new Map(); // home path -> File

  // Files an agent keeps writing to (the prompt log gets a line per prompt) change after
  // they're picked, and browsers then refuse to read them. Small ones are copied into
  // memory as soon as they're found, so later writes don't matter.
  const LIVE = /(^|\/)(history\.jsonl|stats-cache\.json|\.zsh_history|\.bash_history|fish_history|opencode\.db-wal|state\.vscdb-wal|antigravity-cli\/conversations\/[^/]+\.db(-wal)?)$/;
  async function keep(home, file) {
    home = normal(home);
    if (!sourceOf(home)) return;
    if (file.size <= 64e6 && LIVE.test(home)) {
      try { file = new File([await file.arrayBuffer()], file.name, { lastModified: file.lastModified }); } catch { /* counted if unreadable later */ }
    }
    picked.set(home, file);
  }

  // ---------- dropped folders: look up the known paths, never list the whole folder ----------
  const entryFile = (e) => new Promise((res, rej) => e.file(res, rej));
  const childOf = (dir, name) => new Promise((res) => dir.getDirectory(name, {}, res, () => dir.getFile(name, {}, res, () => res(null))));
  async function at(dir, path) {
    let e = dir;
    for (const part of path.split('/')) { if (!e || !e.isDirectory) return null; e = await childOf(e, part); }
    return e;
  }
  const listDir = (dir) => new Promise((res) => {
    const r = dir.createReader(), out = [];
    const next = () => r.readEntries((b) => { if (!b.length) return res(out); out.push(...b); next(); }, () => res(out));
    next();
  });
  // jsonl files `depth` folders below dir (depth 1: dir/*/x.jsonl)
  async function jsonlBelow(dir, depth, base, out) {
    for (const e of await listDir(dir)) {
      if (e.isDirectory && depth > 0) await jsonlBelow(e, depth - 1, `${base}${e.name}/`, out);
      else if (e.isFile && e.name.endsWith('.jsonl')) out.push([base + e.name, e]);
    }
  }
  // SQLite files directly in dir, with their write-ahead logs
  async function dbsIn(dir, base, out) {
    for (const e of await listDir(dir)) if (e.isFile && /\.db(-wal)?$/.test(e.name)) out.push([base + e.name, e]);
  }
  // dir is the folder that sits at `prefix` in the home folder ('' for home itself).
  async function fromHome(dir, prefix) {
    const found = [];
    const inside = (home) => (home.startsWith(prefix) ? home.slice(prefix.length) : null);
    const file = async (home) => {
      const r = inside(home);
      const e = r ? await at(dir, r) : null;
      if (e && e.isFile) found.push([home, e]);
    };
    const jsonl = async (home, depth) => {
      const r = inside(home);
      if (r === null) return;
      const d = r ? await at(dir, r) : dir;
      if (!d || !d.isDirectory) return;
      const out = [];
      await jsonlBelow(d, depth, '', out);
      for (const [x, e] of out) found.push([`${home}/${x}`, e]);
    };
    await file('.claude/history.jsonl'); await file('.claude/stats-cache.json'); await jsonl('.claude/projects', 2);
    await file('.codex/history.jsonl'); await jsonl('.codex/sessions', 3);
    await file('.local/share/opencode/opencode.db'); await file('.local/share/opencode/opencode.db-wal');
    for (const d of [CURSOR, '.config/Cursor/User/globalStorage', 'AppData/Roaming/Cursor/User/globalStorage']) {
      await file(d + '/state.vscdb'); await file(d + '/state.vscdb-wal');
    }
    await file('.gemini/antigravity-cli/history.jsonl');
    { const home = '.gemini/antigravity-cli/conversations', r = inside(home), d = r ? await at(dir, r) : r === '' ? dir : null;
      if (d && d.isDirectory) { const out = []; await dbsIn(d, '', out); for (const [x, e] of out) found.push([`${home}/${x}`, e]); } }
    for (const p of ['.zsh_history', '.bash_history', '.local/share/fish/fish_history']) await file(p);
    return found;
  }

  async function addEntry(entry) {
    if (entry.isFile) {
      const home = SINGLE[entry.name];
      if (home) await keep(home, await entryFile(entry));
      return;
    }
    const names = new Set((await listDir(entry)).map((e) => e.name));
    const prefix = prefixFor(entry.name, (n) => names.has(n));
    for (const [home, e] of await fromHome(entry, prefix)) {
      try { await keep(home, await entryFile(e)); } catch { /* unreadable entry */ }
    }
  }

  // ---------- chosen with the picker: a File list with paths relative to the chosen folder ----------
  async function addChosen(files) {
    if (!files.length) return;
    if (!files[0].webkitRelativePath) { for (const f of files) if (SINGLE[f.name]) await keep(SINGLE[f.name], f); return; }
    const rels = files.map((f) => f.webkitRelativePath.split('/').slice(1).join('/'));
    const tops = new Set(rels.map((r) => r.split('/')[0]));
    const prefix = prefixFor(files[0].webkitRelativePath.split('/')[0], (n) => tops.has(n));
    for (let i = 0; i < files.length; i++) await keep(prefix + rels[i], files[i]);
  }

  // ---------- 1. choose ----------
  const os = /Win/.test(navigator.platform) ? 'win' : /Linux|X11/.test(navigator.platform) ? 'linux' : 'mac';
  $$('#guide [data-os]').forEach((li) => { li.hidden = li.dataset.os !== os; });
  if (os !== 'mac') $$('.loc[data-' + os + ']').forEach((td) => { td.textContent = td.dataset[os]; });
  if (os === 'win') $$('.loc').forEach((td) => { td.textContent = td.textContent.replace(/~\//g, '%USERPROFILE%\\').replace(/\//g, '\\'); });
  if (matchMedia('(pointer: coarse)').matches && !matchMedia('(hover: hover)').matches) $('#phone').hidden = false;

  const copy = async (text, el) => {
    try { await navigator.clipboard.writeText(text); } catch { return; }
    el.classList.add('copied');
    setTimeout(() => el.classList.remove('copied'), 1400);
  };
  $$('[data-copy]').forEach((b) => b.addEventListener('click', () => copy(b.dataset.copy, b)));
  $$('[data-copy-from]').forEach((b) => b.addEventListener('click', () => copy($('#' + b.dataset.copyFrom).value, b)));

  function refresh() {
    const by = {};
    for (const [home, f] of picked) { const s = sourceOf(home); (by[s] ||= { files: 0, bytes: 0 }); by[s].files++; by[s].bytes += f.size; }
    for (const row of $$('.schedule tr[data-src]')) {
      const got = $('.got', row), b = by[row.dataset.src];
      if (!b) continue;
      if (!row.classList.contains('done')) { got.innerHTML = '<span class="ok"></span>'; row.classList.add('done'); }
      got.firstChild.textContent = `${n(b.files)} ${b.files === 1 ? 'file' : 'files'}, ${fmtSize(b.bytes)}`;
    }
    $('#draw').disabled = !picked.size;
    if (picked.size) $('#draw-note').textContent = 'Drop or choose more if something is missing, or draw now. A big year takes about half a minute.';
  }
  async function busy(task) {
    const sub = $('#drop-sub'), was = sub.textContent, before = picked.size;
    $('#drop').classList.add('busy');
    sub.textContent = 'Looking for your agents\u2019 logs\u2026';
    try { await task(); } catch (e) { console.error(e); }
    $('#drop').classList.remove('busy');
    sub.textContent = picked.size > before ? was : 'Nothing builderwrapped reads was in that. Try your home folder, or a folder like .claude.';
    refresh();
  }

  const drop = $('#drop');
  for (const t of ['dragenter', 'dragover']) document.addEventListener(t, (e) => { if ($('#choose').hidden) return; e.preventDefault(); drop.classList.add('over'); });
  document.addEventListener('dragleave', (e) => { if (!e.relatedTarget) drop.classList.remove('over'); });
  document.addEventListener('drop', (e) => {
    if ($('#choose').hidden) return;
    e.preventDefault();
    drop.classList.remove('over');
    const entries = [...e.dataTransfer.items].map((i) => i.webkitGetAsEntry && i.webkitGetAsEntry()).filter(Boolean);
    busy(async () => { for (const en of entries) await addEntry(en); });
  });
  $('#pick-folder').addEventListener('change', (e) => busy(() => addChosen([...e.target.files])));
  $('#pick-file').addEventListener('change', (e) => busy(() => addChosen([...e.target.files])));
  $('#draw').addEventListener('click', start);
  $('#retry').addEventListener('click', () => location.reload());
  $('#again').addEventListener('click', () => location.reload());

  const show = (id) => {
    for (const s of $$('.stage')) s.hidden = s.id !== id;
    window.scrollTo(0, 0);
  };

  // ---------- 2. plot ----------
  // The drawing is the cover's linework: frame, registration ticks, a dimension line,
  // the month baseline and the title strip. The pen draws it in proportion to the bytes
  // read, so the drawing is the progress bar.
  const svgNS = 'http://www.w3.org/2000/svg';
  const LINES = [
    'M24 24H1176V651H24Z',
    'M8 24H40M24 8V40M1160 24H1192M1176 8V40M8 651H40M24 635V667M1160 651H1192M1176 635V667',
    'M96 84H1104M96 74V94M1104 74V94M108 78L96 84L108 90M1092 78L1104 84L1092 90',
    'M96 470H1104' + Array.from({ length: 13 }, (_, i) => `M${96 + i * 84} 470V482`).join(''),
    'M24 556H1176M420 556V651M700 556V651M940 556V651M1060 556V651',
  ];
  let segs = [], totalLen = 0, shownP = 0, targetP = 0, raf = 0;
  function buildDrawing() {
    const g = $('#drawing .lines');
    g.textContent = ''; segs = []; totalLen = 0;
    for (const d of LINES) {
      const p = document.createElementNS(svgNS, 'path');
      p.setAttribute('d', d);
      g.appendChild(p);
      const len = p.getTotalLength();
      segs.push({ p, len, from: totalLen });
      totalLen += len;
      p.style.strokeDasharray = `${len}`;
      p.style.strokeDashoffset = `${len}`;
    }
    const label = document.createElementNS(svgNS, 'text');
    label.setAttribute('x', 600); label.setAttribute('y', 66); label.setAttribute('text-anchor', 'middle');
    label.setAttribute('class', 'label'); label.textContent = '1 : 1 year';
    $('#drawing').appendChild(label);
  }
  function plotTo(p) {
    const at = p * totalLen;
    let pen = null;
    for (const s of segs) {
      const drawn = Math.max(0, Math.min(s.len, at - s.from));
      s.p.style.strokeDashoffset = `${s.len - drawn}`;
      if (drawn > 0 && drawn < s.len) pen = s.p.getPointAtLength(drawn);
    }
    const c = $('#drawing .pen');
    if (pen) { c.setAttribute('cx', pen.x); c.setAttribute('cy', pen.y); c.style.opacity = 1; } else c.style.opacity = p >= 1 ? 0 : 1;
  }
  // The linework never waits on the first bytes: it draws at least a slow steady share
  // with time (up to a third), and the bytes take over as soon as they lead.
  let plotStart = 0;
  function animate() {
    if (plotStart && targetP < 1) targetP = Math.max(targetP, Math.min(0.33, (performance.now() - plotStart) / 12000));
    shownP += (targetP - shownP) * (reduce ? 1 : 0.12);
    if (Math.abs(targetP - shownP) < 0.0005) shownP = targetP;
    plotTo(shownP);
    raf = shownP < 1 ? requestAnimationFrame(animate) : 0;
  }

  function sourceRow(name) {
    let row = $$('#sources tr').find((r) => r.dataset.name === name);
    if (!row) {
      row = document.createElement('tr');
      row.dataset.name = name;
      row.innerHTML = '<td></td><td></td>';
      row.cells[0].textContent = name;
      $('#sources').appendChild(row);
    }
    return row;
  }

  let t0 = 0, totalBytes = 0, clock = 0;
  function start() {
    const entries = [...picked].map(([home, file]) => ({ path: '/home/' + home, file }));
    totalBytes = entries.reduce((a, e) => a + e.file.size, 0);
    show('plot');
    buildDrawing();
    $('#gb-total').textContent = fmtGB(totalBytes);
    t0 = performance.now();
    clock = setInterval(() => { $('#secs').textContent = Math.round((performance.now() - t0) / 1000); }, 250);
    plotStart = performance.now();
    raf = requestAnimationFrame(animate);
    startAmbient();

    const w = new Worker('worker.js');
    w.onmessage = ({ data: m }) => {
      if (m.kind === 'bytes') {
        $('#gb').textContent = fmtGB(m.bytes);
        targetP = Math.min(0.97, totalBytes ? m.bytes / totalBytes : 0);
        if (!raf) raf = requestAnimationFrame(animate);
      } else if (m.kind === 'start') {
        $('#now').textContent = `Reading ${m.name}`;
      } else if (m.kind === 'done') {
        if (m.name === 'Git repos') return;
        const row = sourceRow(m.name);
        row.className = m.found ? '' : 'none';
        row.cells[1].textContent = m.found ? n(m.items) : 'not picked';
      } else if (m.kind === 'result') {
        settled = true;
        clearInterval(clock);
        w.terminate();
        const r = JSON.parse(m.result);
        if (r.error) return fail(r.error);
        if (!r.sheets || r.sheets.length < 2) return fail('No prompts were found for this year in what you picked. Check that you picked the .claude folder in your home folder, not one inside it.');
        $('#gb').textContent = fmtGB(m.bytes);
        const total = Math.max(1, Math.round((performance.now() - t0) / 1000));
        $('#secs').textContent = total;
        $('#now').textContent = `Read everything in ${total} seconds`;
        // One empty request so the site can count finished wraps (day and country only).
        fetch('/c/wrap', { method: 'POST', keepalive: true }).catch(() => {});
        finishPlot(r, () => openSet(r, m));
      } else if (m.kind === 'error') {
        clearInterval(clock);
        stopAmbient();
        fail(`${m.message}. If the tab ran out of memory, try again with fewer sources picked.`);
      }
    };
    let settled = false;
    w.onerror = (e) => {
      if (settled || /already exited/.test(e.message || '')) { e.preventDefault(); return; }
      clearInterval(clock);
      fail(e.message || 'The scan could not start in this browser.');
    };
    w.postMessage({ entries, tz: Intl.DateTimeFormat().resolvedOptions().timeZone, year: new Date().getFullYear() });
  }

  // While the files are read, a draughtsman works the sheet: registration marks,
  // compass arcs, dimension lines and hatching appear at random and fade. They mean
  // nothing; they keep the table busy while the real linework is drawn by bytes.
  let ambient = 0;
  function startAmbient() {
    if (reduce) return;
    const g = document.createElementNS(svgNS, 'g');
    g.setAttribute('class', 'ambient');
    $('#drawing').insertBefore(g, $('#drawing .lines'));
    const rnd = (a, b) => a + Math.random() * (b - a);
    const make = (d, cls) => { const p = document.createElementNS(svgNS, 'path'); p.setAttribute('d', d); p.setAttribute('class', cls || ''); g.appendChild(p); return p; };
    const kinds = [
      () => { const x = rnd(80, 1120), y = rnd(110, 520), r = rnd(8, 16); return make(`M${x - r} ${y}H${x + r}M${x} ${y - r}V${y + r}`); },
      () => { const x = rnd(140, 1060), y = rnd(140, 500), r = rnd(30, 110), a = rnd(0, 6.28), b = a + rnd(1, 2.6);
        return make(`M${x + r * Math.cos(a)} ${y + r * Math.sin(a)}A${r} ${r} 0 0 1 ${x + r * Math.cos(b)} ${y + r * Math.sin(b)}`, 'arc'); },
      () => { const x = rnd(90, 900), y = rnd(120, 530), w = rnd(80, 260);
        return make(`M${x} ${y}H${x + w}M${x} ${y - 8}V${y + 8}M${x + w} ${y - 8}V${y + 8}`); },
      () => { const x = rnd(100, 1000), y = rnd(130, 440), w = rnd(50, 120); let d = '';
        for (let i = 0; i <= w; i += 12) d += `M${x + i} ${y + 60}L${x + i + 30} ${y + 30}`;
        return make(d, 'hatch'); },
      () => { const x = rnd(120, 1080), y = rnd(120, 520); return make(`M${x - 4} ${y}a4 4 0 1 0 8 0a4 4 0 1 0 -8 0`, 'dot'); },
    ];
    const spawn = () => {
      const p = kinds[Math.floor(Math.random() * kinds.length)]();
      const len = p.getTotalLength ? p.getTotalLength() : 100;
      p.style.strokeDasharray = len; p.style.strokeDashoffset = len;
      p.animate([{ strokeDashoffset: len, opacity: 1 }, { strokeDashoffset: 0, opacity: 1, offset: .45 }, { strokeDashoffset: 0, opacity: 0 }],
        { duration: rnd(1600, 2600), easing: 'ease-out', fill: 'forwards' }).onfinish = () => p.remove();
    };
    for (let i = 0; i < 4; i++) setTimeout(spawn, i * 120);
    ambient = setInterval(spawn, 260);
  }
  function stopAmbient() { clearInterval(ambient); ambient = 0; }

  // The plot finishes, then the year's real months rise from the baseline.
  function finishPlot(r, then) {
    stopAmbient();
    targetP = 1;
    if (!raf) raf = requestAnimationFrame(animate);
    const g = $('#drawing .bars'), max = Math.max(1, ...r.months);
    r.months.forEach((v, i) => {
      const h = Math.round((v / max) * 340);
      const rect = document.createElementNS(svgNS, 'rect');
      rect.setAttribute('x', 96 + i * 84 + 14); rect.setAttribute('width', 56);
      rect.setAttribute('y', 470); rect.setAttribute('height', 0);
      g.appendChild(rect);
      const label = document.createElementNS(svgNS, 'text');
      label.setAttribute('x', 96 + i * 84 + 42); label.setAttribute('y', 508); label.setAttribute('text-anchor', 'middle');
      label.setAttribute('class', 'label'); label.textContent = 'JFMAMJJASOND'[i];
      g.appendChild(label);
      const grow = () => { rect.setAttribute('y', 470 - h); rect.setAttribute('height', h); };
      if (reduce) grow(); else setTimeout(() => rect.animate([{ height: '0px', y: '470px' }, { height: h + 'px', y: 470 - h + 'px' }],
        { duration: 600, easing: 'cubic-bezier(.2,.8,.2,1)', fill: 'forwards' }).onfinish = grow, 500 + i * 60);
    });
    setTimeout(then, reduce ? 300 : 2300);
  }

  function fail(msg) {
    $('#failed-msg').textContent = msg;
    show('failed');
  }

  // ---------- 3. the set ----------
  let sheets = [], cur = 0, offscreen = null;
  function openSet(r, m) {
    const fonts = document.createElement('style');
    fonts.textContent = r.fonts;
    document.head.appendChild(fonts);

    const table = $('#table');
    const tpl = document.createElement('template');
    sheets = r.sheets.map((s) => {
      tpl.innerHTML = s.svg.trim();
      const el = tpl.content.firstElementChild;
      el.classList.add('wait'); // the linework draws in when the sheet is turned to
      const vb = el.viewBox.baseVal;
      if (vb && vb.width > vb.height) el.classList.add('landscape');
      el.setAttribute('role', 'img');
      el.setAttribute('aria-label', s.title);
      table.appendChild(el);
      return { el, title: s.id === 'cover' ? `Your ${r.year}` : s.title, id: s.id };
    });
    show('set');
    cur = 0;
    if (!reduce && sheets.length > 2) {
      table.classList.add('dealing');
      sheets.forEach((s, i) => {
        s.el.style.zIndex = sheets.length - i;
        s.el.classList.toggle('away', i > 2);
        s.el.classList.toggle('fan1', i === 1);
        s.el.classList.toggle('fan2', i === 2);
      });
      requestAnimationFrame(() => sheets[0].el.classList.remove('wait'));
      setTimeout(() => {
        table.classList.remove('dealing');
        sheets.forEach((s) => s.el.classList.remove('fan1', 'fan2'));
        turn(0);
      }, 1400);
    } else turn(0);

    const secs = Math.max(1, Math.round(r.seconds));
    $('#receipt').textContent = `Read ${fmtGB(m.bytes)} GB in ${secs} seconds, in this tab: ${n(r.prompts)} prompts over ${n(r.active_days)} days. Nothing was uploaded.`;
    $('#post').value = r.post;
    $('#post').style.height = 'auto'; $('#post').style.height = $('#post').scrollHeight + 4 + 'px';
    if (m.skipped) {
      $('#skipped').hidden = false;
      $('#skipped').textContent = `${m.skipped === 1 ? '1 file' : `${m.skipped} files`} changed while ${m.skipped === 1 ? 'it was' : 'they were'} being read and ${m.skipped === 1 ? 'was' : 'were'} skipped, usually the transcript of a session that is still running: ${m.skippedNames.join(', ')}. Pick the folder again and draw straight away to include ${m.skipped === 1 ? 'it' : 'them'}.`;
    }
    $('#stamp-date').textContent = new Date().toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' });
    $('#issue').hidden = false;

    // the story page does the saving: it runs offscreen and these buttons drive it
    offscreen = document.createElement('iframe');
    offscreen.className = 'offscreen';
    offscreen.setAttribute('aria-hidden', 'true');
    offscreen.tabIndex = -1;
    offscreen.srcdoc = r.story;
    document.body.appendChild(offscreen);
    $('#open-story').onclick = () => {
      const f = $('#story-frame');
      if (!f.srcdoc) f.srcdoc = r.story;
      $('#story').hidden = false;
      $('#close-story').focus();
    };
    $('#viewer').focus({ preventScroll: true });
  }

  function turn(i) {
    cur = Math.max(0, Math.min(sheets.length - 1, i));
    sheets.forEach((s, j) => {
      s.el.style.zIndex = j === cur ? 5 : 1;
      s.el.classList.toggle('out-left', j < cur);
      s.el.classList.toggle('out-right', j > cur);
      s.el.classList.toggle('away', Math.abs(j - cur) > 1);
    });
    const s = sheets[cur];
    requestAnimationFrame(() => s.el.classList.remove('wait'));
    $('#sheet-n').textContent = cur === 0 ? 'Cover' : `${cur} of ${sheets.length - 1}`;
    $('#sheet-title').textContent = s.title;
    $('#prev').disabled = cur === 0;
    $('#next').disabled = cur === sheets.length - 1;
    if (cur === sheets.length - 1) $('#issue').classList.add('landed');
  }
  $('#prev').addEventListener('click', () => turn(cur - 1));
  $('#next').addEventListener('click', () => turn(cur + 1));
  document.addEventListener('keydown', (e) => {
    if ($('#set').hidden || !$('#story').hidden || (e.target instanceof Element && e.target.closest('textarea, input'))) return;
    if (e.key === 'ArrowRight' || e.key === 'PageDown') { turn(cur + 1); e.preventDefault(); }
    if (e.key === 'ArrowLeft' || e.key === 'PageUp') { turn(cur - 1); e.preventDefault(); }
  });
  let sx = null;
  $('#table').addEventListener('pointerdown', (e) => { sx = e.clientX; });
  $('#table').addEventListener('pointerup', (e) => {
    if (sx === null) return;
    const dx = e.clientX - sx; sx = null;
    if (Math.abs(dx) > 50) turn(cur + (dx < 0 ? 1 : -1));
  });

  $('#close-story').addEventListener('click', () => { $('#story').hidden = true; $('#open-story').focus(); });
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && !$('#story').hidden) $('#close-story').click(); });

  // Each save button presses the matching button on the offscreen story page, and
  // mirrors its progress ("Drawing 40%") here.
  $$('[data-export]').forEach((b) => b.addEventListener('click', () => {
    const doc = offscreen && offscreen.contentDocument;
    const target = doc && doc.querySelector(`[data-act="${b.dataset.export}"]`);
    const status = $('#export-status');
    if (!target) { status.textContent = 'The save tools are still loading. Try again in a second.'; return; }
    if (target.disabled) return;
    const label = target.textContent;
    const obs = new MutationObserver(() => {
      if (target.disabled) status.textContent = target.textContent === label ? 'Working on it.' : target.textContent;
      else { status.textContent = target.textContent === label ? 'Saved. Check your downloads.' : target.textContent; obs.disconnect(); }
    });
    obs.observe(target, { childList: true, characterData: true, subtree: true, attributes: true });
    target.click();
  }));
})();
