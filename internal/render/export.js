// Export: each sheet, or the whole set, saved as PNG, MP4 or a PDF carousel, at the
// sheet's own size or as a 1080×1920 story. Frames are drawn here from the sheets'
// own SVG by pausing each animation at a moment; nothing leaves the page until you
// press a button, and nothing posts by itself.
(() => {
  const FPS = 30, SETTLED = 3.4;   // every sheet's animation is done by 3.4 s
  const ALONE = 5, IN_SET = 4;     // seconds per sheet: on its own, and in the set video
  const POST = [1080, 1350], STORY = [1080, 1920];
  const page = document.querySelector("main").dataset;
  const fontCSS = document.getElementById("fonts").textContent;
  // The set is the plates ticked "In the set", each showing one sheet.
  const plates = () => [...document.querySelectorAll("main .plate")];
  const shown = plate => plate.querySelector("svg.sheet:not([hidden])");
  const sheets = () => plates().filter(p => p.querySelector("[data-in-set]").checked).map(shown);

  // Number the sheets in the set 1 to N (the cover is 0), in every copy of each sheet,
  // so what is saved always says how many sheets were posted. Left-out sheets show a dash.
  const saved = JSON.parse(localStorage.getItem(`bw-${page.year}-set`) || "{}");
  function renumber() {
    const set = plates().filter(p => p.querySelector("[data-in-set]").checked && p.dataset.id !== "cover");
    for (const p of plates()) {
      const inSet = p.querySelector("[data-in-set]").checked;
      p.classList.toggle("out", !inSet);
      const n = p.dataset.id === "cover" ? 0 : set.indexOf(p) + 1;
      p.querySelectorAll("[data-sheet-of]").forEach(t => {
        t.textContent = inSet ? t.dataset.sheetOf.replace("{n}", n).replace("{of}", set.length) : "–";
      });
    }
  }
  for (const p of plates()) {
    const box = p.querySelector("[data-in-set]");
    if (saved[p.dataset.id] === false) box.checked = false;
    box.addEventListener("change", () => {
      saved[p.dataset.id] = box.checked;
      localStorage.setItem(`bw-${page.year}-set`, JSON.stringify(saved));
      renumber();
    });
    const names = p.querySelector("[data-names-toggle]");
    names?.addEventListener("change", () => {
      p.querySelectorAll("svg.sheet").forEach(s => s.toggleAttribute("hidden", s.hasAttribute("data-names") !== names.checked));
    });
  }
  renumber();
  let size = "post";

  document.querySelectorAll("[data-size]").forEach(b => b.addEventListener("click", () => {
    size = b.dataset.size;
    document.querySelectorAll("[data-size]").forEach(x => x.setAttribute("aria-pressed", x === b));
  }));

  const canShare = !!navigator.canShare && navigator.canShare({ files: [new File([""], "x.png", { type: "image/png" })] });
  if (canShare) document.querySelectorAll('[data-act="share"]').forEach(b => b.hidden = false);

  // Each action gets the size chosen when it was pressed and a way to report progress.
  const actions = {
    async png(svg, at) { download(await png(svg, dims(svg, at)), name(svg, at) + ".png"); },
    async video(svg, at, progress) { download(await video([svg], dims(svg, at), ALONE, progress), name(svg, at) + ".mp4"); },
    async share(svg, at) {
      const file = new File([await png(svg, dims(svg, at))], name(svg, at) + ".png", { type: "image/png" });
      await navigator.share({ files: [file], text: page.post });
    },
    async "set-video"(_, at, progress) {
      download(await video(sheets(), at === "story" ? STORY : POST, IN_SET, progress), `builderwrapped-${page.year}${at === "story" ? "-story" : ""}.mp4`);
    },
    async "set-pdf"(_, __, progress) {
      const pages = [];
      for (const [i, svg] of sheets().entries()) {
        progress(Math.round(100 * i / sheets().length));
        pages.push(await jpeg(svg, POST));
      }
      download(new Blob([pdf(pages, POST)], { type: "application/pdf" }), `builderwrapped-${page.year}-carousel.pdf`);
    },
    async "set-x"() {
      // X takes four images: the cover and the sheets that say the most, from the set.
      const pick = ["cover", "vibes", "bom", "exploded"];
      const set = sheets();
      const chosen = [...set.filter(s => pick.some(id => s.classList.contains("sheet-" + id))), ...set].filter((s, i, a) => a.indexOf(s) === i).slice(0, 4);
      for (const [i, svg] of chosen.entries()) download(await png(svg, dims(svg, "post")), `builderwrapped-${page.year}-x-${i + 1}.png`);
    },
  };

  document.addEventListener("click", async e => {
    const btn = e.target.closest("button[data-act]");
    if (!btn || btn.disabled) return;
    const plate = btn.closest(".plate"), svg = plate && shown(plate);
    const label = btn.textContent, at = size;
    btn.disabled = true;
    try {
      await actions[btn.dataset.act](svg, at, p => btn.textContent = `Drawing ${p}%`);
      btn.textContent = label;
    } catch (err) {
      btn.textContent = err.message || "Could not save";
    }
    btn.disabled = false;
  });

  const box = svg => [svg.viewBox.baseVal.width, svg.viewBox.baseVal.height];
  const id = svg => [...svg.classList].find(c => c.startsWith("sheet-")).slice(6);
  const name = (svg, at) => `builderwrapped-${page.year}-${id(svg)}${at === "story" ? "-story" : ""}`;

  // dims is a single sheet's export size: its own (rounded up to even, as video
  // needs) or the story size.
  function dims(svg, at) {
    if (at === "story") return STORY;
    const [w, h] = box(svg);
    return [w + w % 2, h + h % 2];
  }

  // source is the sheet as a standalone SVG: animation running, fonts embedded.
  function source(svg) {
    const clone = svg.cloneNode(true);
    clone.classList.remove("wait");
    const style = document.createElementNS(svg.namespaceURI, "style");
    style.textContent = fontCSS;
    clone.prepend(style);
    return new XMLSerializer().serializeToString(clone);
  }

  // frame renders the sheet as it looks t seconds into its animation.
  async function frame(src, t) {
    const at = src.replace("<svg ", `<svg style="--t:${t}s;--play:paused" `);
    const url = URL.createObjectURL(new Blob([at], { type: "image/svg+xml" }));
    const img = new Image();
    img.src = url;
    try { await img.decode(); } finally { URL.revokeObjectURL(url); }
    return img;
  }

  function canvas([w, h]) {
    const c = document.createElement("canvas");
    [c.width, c.height] = [w, h];
    return c;
  }

  // paint draws a sheet to fill the canvas. When the shapes differ (a portrait sheet
  // in a story, the wide cover in a portrait post) it is centered on navy, with the
  // title above and the site below.
  function paint(c, img, svg) {
    const ctx = c.getContext("2d");
    const [w, h] = box(svg);
    if (Math.abs(w / h - c.width / c.height) < .01) return ctx.drawImage(img, 0, 0, c.width, c.height);
    const dh = Math.round(h * c.width / w), y = Math.round((c.height - dh) / 2);
    ctx.fillStyle = page.paper;
    ctx.fillRect(0, 0, c.width, c.height);
    ctx.drawImage(img, 0, y, c.width, dh);
    ctx.fillStyle = page.ink;
    ctx.textAlign = "center";
    ctx.font = '700 64px "Big Shoulders Display"';
    ctx.fillText(`Builder wrapped ${page.year}`, c.width / 2, y / 2 + 22);
    ctx.font = '400 34px "Instrument Sans"';
    ctx.globalAlpha = .8;
    ctx.fillText(page.site, c.width / 2, c.height - y / 2 + 12);
    ctx.globalAlpha = 1;
  }

  async function still(svg, size) {
    await document.fonts.ready;
    const c = canvas(size);
    paint(c, await frame(source(svg), 10), svg);
    return c;
  }
  const png = async (svg, size) => { const c = await still(svg, size); return new Promise(ok => c.toBlob(ok, "image/png")); };
  const jpeg = async (svg, size) => {
    const c = await still(svg, size);
    return new Uint8Array(await (await new Promise(ok => c.toBlob(ok, "image/jpeg", .92))).arrayBuffer());
  };

  // video encodes each sheet in turn for `seconds`, its animation and then a hold on
  // the finished sheet, as H.264 in an MP4. Each sheet starts on a keyframe.
  async function video(svgs, size, seconds, progress) {
    if (!("VideoEncoder" in window)) throw new Error("Video needs a newer browser");
    await document.fonts.ready;
    const c = canvas(size);
    const config = await pick(c.width, c.height);
    const chunks = [];
    let avcC, failed;
    const enc = new VideoEncoder({
      output(chunk, meta) {
        const d = meta?.decoderConfig?.description;
        if (d) avcC = new Uint8Array(d instanceof ArrayBuffer ? d : d.buffer.slice(d.byteOffset, d.byteOffset + d.byteLength));
        const data = new Uint8Array(chunk.byteLength);
        chunk.copyTo(data);
        chunks.push({ data, key: chunk.type === "key" });
      },
      error(e) { failed = e; },
    });
    enc.configure(config);
    const per = FPS * seconds, total = per * svgs.length;
    let i = 0;
    for (const svg of svgs) {
      const src = source(svg);
      for (let f = 0; f < per; f++, i++) {
        const t = f / FPS;
        if (t <= SETTLED + 1 / FPS) paint(c, await frame(src, t), svg);
        const vf = new VideoFrame(c, { timestamp: Math.round(i * 1e6 / FPS), duration: Math.round(1e6 / FPS) });
        enc.encode(vf, { keyFrame: f === 0 || f % (2 * FPS) === 0 });
        vf.close();
        if (failed) throw failed;
        progress(Math.round(100 * i / total));
        while (enc.encodeQueueSize > 8) await new Promise(r => setTimeout(r, 5));
      }
    }
    await enc.flush();
    enc.close();
    return new Blob([mp4(chunks, avcC, c.width, c.height, FPS)], { type: "video/mp4" });
  }

  async function pick(width, height) {
    for (const codec of ["avc1.640028", "avc1.4d0028", "avc1.42e028"]) {
      const config = { codec, width, height, bitrate: 8e6, framerate: FPS, latencyMode: "realtime", avc: { format: "avc" } };
      if ((await VideoEncoder.isConfigSupported(config)).supported) return config;
    }
    throw new Error("This browser cannot encode H.264");
  }

  // Bytes: big-endian integers, ASCII, and joining.
  const ascii = s => new TextEncoder().encode(s);
  const u32 = n => [n >>> 24 & 255, n >>> 16 & 255, n >>> 8 & 255, n & 255];
  const u16 = n => [n >> 8 & 255, n & 255];
  const zeros = k => new Array(k).fill(0);
  const cat = parts => {
    const arrs = parts.map(p => p instanceof Uint8Array ? p : typeof p === "string" ? ascii(p) : new Uint8Array(p));
    const out = new Uint8Array(arrs.reduce((n, a) => n + a.length, 0));
    arrs.reduce((o, a) => (out.set(a, o), o + a.length), 0);
    return out;
  };

  // mp4 writes one H.264 track as a plain (unfragmented) MP4: ftyp, moov, mdat.
  // Realtime encoding emits no B-frames, so decode order is display order.
  function mp4(chunks, avcC, w, h, fps) {
    const box = (type, ...parts) => { const body = cat(parts); return cat([u32(body.length + 8), type, body]); };
    const full = (type, flags, ...parts) => box(type, u32(flags), ...parts);
    const n = chunks.length, ms = Math.round(n * 1000 / fps);
    const keys = chunks.flatMap((c, i) => c.key ? [i + 1] : []);
    const matrix = [0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000].flatMap(u32);
    const moov = offset => box("moov",
      full("mvhd", 0, u32(0), u32(0), u32(1000), u32(ms), u32(0x10000), u16(0x100), zeros(10), matrix, zeros(24), u32(2)),
      box("trak",
        full("tkhd", 3, u32(0), u32(0), u32(1), u32(0), u32(ms), zeros(8), zeros(8), matrix, u32(w * 65536), u32(h * 65536)),
        box("mdia",
          full("mdhd", 0, u32(0), u32(0), u32(fps), u32(n), u16(0x55c4), u16(0)),
          full("hdlr", 0, u32(0), "vide", zeros(12), "VideoHandler\0"),
          box("minf",
            full("vmhd", 1, zeros(8)),
            box("dinf", full("dref", 0, u32(1), full("url ", 1))),
            box("stbl",
              full("stsd", 0, u32(1), box("avc1", zeros(6), u16(1), zeros(16), u16(w), u16(h),
                u32(0x480000), u32(0x480000), u32(0), u16(1), zeros(32), u16(0x18), u16(0xffff), box("avcC", avcC))),
              full("stts", 0, u32(1), u32(n), u32(1)),
              full("stss", 0, u32(keys.length), keys.flatMap(u32)),
              full("stsc", 0, u32(1), u32(1), u32(n), u32(1)),
              full("stsz", 0, u32(0), u32(n), chunks.flatMap(c => u32(c.data.length))),
              full("stco", 0, u32(1), u32(offset)))))));
    const ftyp = box("ftyp", "isom", u32(512), "isomiso2avc1mp41");
    const data = chunks.map(c => c.data), size = data.reduce((s, d) => s + d.length, 0);
    const mdatStart = ftyp.length + moov(0).length + 8;
    return cat([ftyp, moov(mdatStart), u32(size + 8), "mdat", ...data]);
  }

  // pdf writes one JPEG per page, each filling a page the size of the image: the
  // carousel LinkedIn shows from an uploaded document.
  function pdf(jpegs, [w, h]) {
    const objs = []; // objs[n-1] is object n
    const kids = jpegs.map((jpg, i) => {
      const pageN = 3 + i * 3, contentN = pageN + 1, imageN = pageN + 2;
      const draw = `q ${w} 0 0 ${h} 0 0 cm /Im Do Q`;
      objs[pageN - 1] = [`<</Type/Page/Parent 2 0 R/MediaBox[0 0 ${w} ${h}]/Resources<</XObject<</Im ${imageN} 0 R>>>>/Contents ${contentN} 0 R>>`];
      objs[contentN - 1] = [`<</Length ${draw.length}>>stream\n${draw}\nendstream`];
      objs[imageN - 1] = [`<</Type/XObject/Subtype/Image/Width ${w}/Height ${h}/ColorSpace/DeviceRGB/BitsPerComponent 8/Filter/DCTDecode/Length ${jpg.length}>>stream\n`, jpg, "\nendstream"];
      return `${pageN} 0 R`;
    });
    objs[0] = ["<</Type/Catalog/Pages 2 0 R>>"];
    objs[1] = [`<</Type/Pages/Kids[${kids.join(" ")}]/Count ${jpegs.length}>>`];
    const parts = ["%PDF-1.4\n%\xE2\xE3\xCF\xD3\n"];
    const offsets = [];
    let at = cat(parts).length;
    objs.forEach((body, i) => {
      const obj = cat([`${i + 1} 0 obj\n`, ...body, "\nendobj\n"]);
      offsets.push(at);
      at += obj.length;
      parts.push(obj);
    });
    const xref = `xref\n0 ${objs.length + 1}\n0000000000 65535 f \n` + offsets.map(o => String(o).padStart(10, "0") + " 00000 n \n").join("");
    parts.push(xref, `trailer\n<</Size ${objs.length + 1}/Root 1 0 R>>\nstartxref\n${at}\n%%EOF\n`);
    return cat(parts);
  }

  function download(blob, file) {
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = file;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 4000);
  }
})();
