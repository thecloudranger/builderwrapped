// A read-only, Node-style file system over the File objects the person picked, for Go's
// js/wasm syscalls. It runs in the worker: reads use FileReaderSync on slices, so a 1 GB
// transcript is read a piece at a time and never loaded whole. Nothing can be written.
function makeFS(entries, onOut, onRead) {
  const files = new Map(), dirs = new Map();
  const addDir = (p) => {
    if (dirs.has(p)) return;
    dirs.set(p, new Set());
    const i = p.lastIndexOf('/');
    if (i > 0) { addDir(p.slice(0, i)); dirs.get(p.slice(0, i)).add(p.slice(i + 1)); }
  };
  addDir('/home');
  for (const { path, file } of entries) {
    files.set(path, file);
    const i = path.lastIndexOf('/');
    addDir(path.slice(0, i));
    dirs.get(path.slice(0, i)).add(path.slice(i + 1));
  }
  const reader = new FileReaderSync();
  const fds = new Map();
  let nextFd = 10, bytesRead = 0;
  const failed = new Set();
  const err = (code) => { const e = new Error(code); e.code = code; return e; };
  const norm = (p) => p.replace(/\/+$/, '') || '/';
  const base = { dev: 1, ino: 0, nlink: 1, uid: 0, gid: 0, rdev: 0, blksize: 4096, blocks: 0, atimeMs: 0, ctimeMs: 0 };
  const stat = (p) => {
    p = norm(p);
    const f = files.get(p);
    if (f) return { ...base, mode: 0o100644, size: f.size, mtimeMs: f.lastModified, isDirectory: () => false };
    if (dirs.has(p)) return { ...base, mode: 0o40755, size: 0, mtimeMs: 0, isDirectory: () => true };
    return null;
  };
  const dec = new TextDecoder();
  const fs = {
    constants: { O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_TRUNC: 512, O_APPEND: 1024, O_EXCL: 128, O_DIRECTORY: 65536 },
    writeSync(fd, buf) { onOut(dec.decode(buf)); return buf.length; },
    write(fd, buf, offset, length, position, cb) {
      if (fd === 1 || fd === 2) { onOut(dec.decode(buf.subarray(offset, offset + length))); cb(null, length); return; }
      cb(err('EBADF'));
    },
    open(path, flags, mode, cb) {
      if (flags & (1 | 2 | 64)) { cb(err('EROFS')); return; }
      if (!stat(path)) { cb(err('ENOENT')); return; }
      const fd = nextFd++;
      fds.set(fd, { path: norm(path), pos: 0 });
      cb(null, fd);
    },
    close(fd, cb) { fds.delete(fd); cb(null); },
    read(fd, buffer, offset, length, position, cb) {
      const h = fds.get(fd); if (!h) { cb(err('EBADF')); return; }
      const f = files.get(h.path); if (!f) { cb(err('EISDIR')); return; }
      const at = position == null ? h.pos : position;
      const end = Math.min(f.size, at + length);
      if (end <= at) { cb(null, 0); return; }
      let ab;
      // Safari refuses to read a file that changed after it was picked, such as the
      // transcript of a session still running. That file is skipped and counted.
      try { ab = reader.readAsArrayBuffer(f.slice(at, end)); } catch { failed.add(h.path); cb(err('EIO')); return; }
      buffer.set(new Uint8Array(ab), offset);
      if (position == null) h.pos = end;
      bytesRead += end - at;
      // The scan runs without yielding to this worker's event loop, so progress is
      // reported from here rather than from a timer.
      if (onRead) onRead(bytesRead);
      cb(null, end - at);
    },
    fstat(fd, cb) { const h = fds.get(fd); h ? cb(null, stat(h.path)) : cb(err('EBADF')); },
    stat(p, cb) { const s = stat(p); s ? cb(null, s) : cb(err('ENOENT')); },
    lstat(p, cb) { fs.stat(p, cb); },
    readdir(p, cb) { const d = dirs.get(norm(p)); d ? cb(null, [...d]) : cb(err('ENOTDIR')); },
    fsync(fd, cb) { cb(null); },
  };
  for (const n of ['chmod', 'chown', 'fchmod', 'fchown', 'ftruncate', 'lchown', 'link', 'mkdir', 'readlink', 'rename', 'rmdir', 'symlink', 'truncate', 'unlink', 'utimes'])
    fs[n] = (...a) => a[a.length - 1](err(n === 'readlink' ? 'EINVAL' : 'EROFS'));
  fs.bytesRead = () => bytesRead;
  fs.failed = () => failed.size;
  fs.failedNames = () => [...failed].map((p) => p.replace(/^\/home\//, '~/'));
  return fs;
}
