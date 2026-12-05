// Export: every sheet can be saved as a PNG or an MP4, at its own size or as a
// 1080×1920 story. Frames are drawn here, from the sheet's own SVG, by pausing its
// animation at each moment; nothing leaves the page until you press a button.
(() => {
  const FPS = 30, SECONDS = 5, SETTLED = 3.4; // the animations finish by 3.4s
  const page = document.querySelector("main").dataset;
  const fontCSS = document.getElementById("fonts").textContent;
  let size = "post";

  document.querySelectorAll("[data-size]").forEach(b => b.addEventListener("click", () => {
    size = b.dataset.size;
    document.querySelectorAll("[data-size]").forEach(x => x.setAttribute("aria-pressed", x === b));
  }));

  const canShare = !!navigator.canShare && navigator.canShare({ files: [new File([""], "x.png", { type: "image/png" })] });
  if (canShare) document.querySelectorAll('[data-act="share"]').forEach(b => b.hidden = false);

  document.querySelector("main").addEventListener("click", async e => {
    const btn = e.target.closest("button[data-act]");
    if (!btn || btn.disabled) return;
    const plate = btn.closest(".plate"), svg = plate.querySelector("svg");
    const at = size; // the size when pressed, even if it changes while this runs
    const name = plate.dataset.name + (at === "story" ? "-story" : "");
    const label = btn.textContent;
    btn.disabled = true;
    try {
      if (btn.dataset.act === "png") download(await png(svg, at), name + ".png");
      if (btn.dataset.act === "video") download(await video(svg, at, p => btn.textContent = `Drawing ${p}%`), name + ".mp4");
      if (btn.dataset.act === "share") {
        const file = new File([await png(svg, at)], name + ".png", { type: "image/png" });
        await navigator.share({ files: [file], text: page.post });
      }
      btn.textContent = label;
    } catch (err) {
      btn.textContent = err.message || "Could not save";
    }
    btn.disabled = false;
  });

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

  // canvas is sized for the export: the sheet's own size (rounded up to even, as
  // video needs), or a 1080×1920 story with the sheet centered.
  function canvas(svg, size) {
    const c = document.createElement("canvas");
    const w = svg.viewBox.baseVal.width, h = svg.viewBox.baseVal.height;
    [c.width, c.height] = size === "story" ? [1080, 1920] : [w + w % 2, h + h % 2];
    return c;
  }

  function paint(c, img, svg) {
    const ctx = c.getContext("2d");
    if (c.height !== 1920) return ctx.drawImage(img, 0, 0, c.width, c.height);
    const w = svg.viewBox.baseVal.width, h = svg.viewBox.baseVal.height;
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

  async function png(svg, size) {
    await document.fonts.ready;
    const c = canvas(svg, size);
    paint(c, await frame(source(svg), 10), svg);
    return new Promise(ok => c.toBlob(ok, "image/png"));
  }

  // video encodes SECONDS of the animation, holding the last frame, as H.264 in MP4.
  async function video(svg, size, progress) {
    if (!("VideoEncoder" in window)) throw new Error("Video needs a newer browser");
    await document.fonts.ready;
    const c = canvas(svg, size), src = source(svg);
    const config = await pick(c.width, c.height);
    const chunks = [];
    let avcC;
    const enc = new VideoEncoder({
      output(chunk, meta) {
        const d = meta?.decoderConfig?.description;
        if (d) avcC = new Uint8Array(d instanceof ArrayBuffer ? d : d.buffer.slice(d.byteOffset, d.byteOffset + d.byteLength));
        const data = new Uint8Array(chunk.byteLength);
        chunk.copyTo(data);
        chunks.push({ data, key: chunk.type === "key" });
      },
      error(e) { throw e; },
    });
    enc.configure(config);
    const n = FPS * SECONDS;
    for (let i = 0; i < n; i++) {
      const t = i / FPS;
      if (t <= SETTLED + 1 / FPS) paint(c, await frame(src, t), svg);
      const vf = new VideoFrame(c, { timestamp: Math.round(i * 1e6 / FPS), duration: Math.round(1e6 / FPS) });
      enc.encode(vf, { keyFrame: i % (2 * FPS) === 0 });
      vf.close();
      progress(Math.round(100 * i / n));
      while (enc.encodeQueueSize > 8) await new Promise(r => setTimeout(r, 5));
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

  // mp4 writes one H.264 track as a plain (unfragmented) MP4: ftyp, moov, mdat.
  // Realtime encoding emits no B-frames, so decode order is display order.
  function mp4(chunks, avcC, w, h, fps) {
    const ascii = s => new TextEncoder().encode(s);
    const u32 = n => [n >>> 24 & 255, n >>> 16 & 255, n >>> 8 & 255, n & 255];
    const u16 = n => [n >> 8 & 255, n & 255];
    const zeros = k => new Array(k).fill(0);
    const cat = parts => {
      const arrs = parts.map(p => p instanceof Uint8Array ? p : new Uint8Array(p));
      const out = new Uint8Array(arrs.reduce((n, a) => n + a.length, 0));
      arrs.reduce((o, a) => (out.set(a, o), o + a.length), 0);
      return out;
    };
    const box = (type, ...parts) => { const body = cat(parts); return cat([u32(body.length + 8), ascii(type), body]); };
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
          full("hdlr", 0, u32(0), ascii("vide"), zeros(12), ascii("VideoHandler\0")),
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
    const ftyp = box("ftyp", ascii("isom"), u32(512), ascii("isomiso2avc1mp41"));
    const data = chunks.map(c => c.data), size = data.reduce((s, d) => s + d.length, 0);
    const mdatStart = ftyp.length + moov(0).length + 8;
    return cat([ftyp, moov(mdatStart), u32(size + 8), ascii("mdat"), ...data]);
  }

  function download(blob, name) {
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = name;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 4000);
  }
})();
