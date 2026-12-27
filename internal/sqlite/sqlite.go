// Package sqlite reads tables out of a SQLite database file without SQLite: it walks the
// file's table b-trees and decodes their records. It only reads, it understands the
// write-ahead log (the -wal file next to the database), and it needs no cgo, so the same
// code runs in the CLI and in the browser build.
//
// It covers what builderwrapped needs: listing a table's rows with their columns named.
// Indexes, views and SQL are out of scope.
package sqlite

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
)

// DB is an open database file and the pages its write-ahead log replaces.
type DB struct {
	f        io.ReaderAt
	closers  []io.Closer
	pageSize int
	usable   int              // page size minus the bytes reserved at the end of each page
	wal      map[uint32]int64 // page number -> offset of its newest committed copy in the WAL
	walFile  io.ReaderAt
	tables   map[string]table
}

type table struct {
	root    uint32
	columns []string
	rowidAt int // index of the INTEGER PRIMARY KEY column, which is stored as the rowid; -1 if none
}

// Row is one table row: values by column name. Integers come back as int64, reals as
// float64, text as string, blobs as []byte and NULL as nil.
type Row map[string]any

var errFormat = errors.New("sqlite: not a database file this reader understands")

// Open opens the database at path, and its -wal file when there is one.
func Open(path string) (*DB, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	db := &DB{f: f, closers: []io.Closer{f}}
	if err := db.readHeader(); err != nil {
		f.Close()
		return nil, err
	}
	if w, err := os.Open(path + "-wal"); err == nil {
		db.closers = append(db.closers, w)
		db.readWAL(w) // a WAL that can't be read leaves the database as last checkpointed
	}
	if err := db.readSchema(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Close closes the database and WAL files.
func (db *DB) Close() error {
	for _, c := range db.closers {
		c.Close()
	}
	return nil
}

// HasTable reports whether the database has a table by that name.
func (db *DB) HasTable(name string) bool { _, ok := db.tables[name]; return ok }

// Rows calls fn for every row of the table, in rowid order, until fn returns false.
func (db *DB) Rows(name string, fn func(Row) bool) error {
	t, ok := db.tables[name]
	if !ok {
		return fmt.Errorf("sqlite: no table %q", name)
	}
	err := db.walk(t.root, func(rowid int64, rec []any) bool {
		r := make(Row, len(t.columns))
		for i, c := range t.columns {
			switch {
			case i == t.rowidAt:
				r[c] = rowid
			case i < len(rec):
				r[c] = rec[i]
			default:
				r[c] = nil // a column added later by ALTER TABLE, absent from old rows
			}
		}
		return fn(r)
	}, 0)
	if err == errStop {
		return nil
	}
	return err
}

func (db *DB) readHeader() error {
	h := make([]byte, 100)
	if _, err := db.f.ReadAt(h, 0); err != nil {
		return err
	}
	if string(h[:16]) != "SQLite format 3\x00" {
		return errFormat
	}
	db.pageSize = int(binary.BigEndian.Uint16(h[16:]))
	if db.pageSize == 1 {
		db.pageSize = 65536
	}
	db.usable = db.pageSize - int(h[20])
	if enc := binary.BigEndian.Uint32(h[56:]); enc > 1 {
		return fmt.Errorf("sqlite: text encoding %d (only UTF-8 is read)", enc)
	}
	return nil
}

// readWAL indexes the frames of every committed transaction in the WAL. A frame belongs
// to the current WAL when its salts match the header and the running checksum holds;
// the first frame that fails ends the log, and frames after the last commit are ignored.
func (db *DB) readWAL(w io.ReaderAt) {
	h := make([]byte, 32)
	if _, err := w.ReadAt(h, 0); err != nil {
		return
	}
	magic := binary.BigEndian.Uint32(h)
	if magic&^1 != 0x377f0682 || int(binary.BigEndian.Uint32(h[8:])) != db.pageSize {
		return
	}
	var order binary.ByteOrder = binary.LittleEndian
	if magic&1 == 1 {
		order = binary.BigEndian
	}
	s1, s2 := walChecksum(order, h[:24], 0, 0)
	if s1 != binary.BigEndian.Uint32(h[24:]) || s2 != binary.BigEndian.Uint32(h[28:]) {
		return
	}
	salt := h[16:24]
	committed, pending := map[uint32]int64{}, map[uint32]int64{}
	frame := make([]byte, 24+db.pageSize)
	for off := int64(32); ; off += int64(len(frame)) {
		if _, err := w.ReadAt(frame, off); err != nil {
			break
		}
		if string(frame[8:16]) != string(salt) {
			break
		}
		s1, s2 = walChecksum(order, frame[:8], s1, s2)
		s1, s2 = walChecksum(order, frame[24:], s1, s2)
		if s1 != binary.BigEndian.Uint32(frame[16:]) || s2 != binary.BigEndian.Uint32(frame[20:]) {
			break
		}
		pending[binary.BigEndian.Uint32(frame)] = off + 24
		if binary.BigEndian.Uint32(frame[4:]) != 0 { // a commit frame
			for p, o := range pending {
				committed[p] = o
			}
			clear(pending)
		}
	}
	if len(committed) > 0 {
		db.wal, db.walFile = committed, w
	}
}

func walChecksum(order binary.ByteOrder, b []byte, s1, s2 uint32) (uint32, uint32) {
	for i := 0; i+8 <= len(b); i += 8 {
		s1 += order.Uint32(b[i:]) + s2
		s2 += order.Uint32(b[i+4:]) + s1
	}
	return s1, s2
}

// page returns page n (numbered from 1), from the WAL when it holds a newer copy.
func (db *DB) page(n uint32) ([]byte, error) {
	if n == 0 {
		return nil, errFormat
	}
	b := make([]byte, db.pageSize)
	src, off := db.f, int64(n-1)*int64(db.pageSize)
	if o, ok := db.wal[n]; ok {
		src, off = db.walFile, o
	}
	if _, err := src.ReadAt(b, off); err != nil {
		return nil, fmt.Errorf("sqlite: page %d: %w", n, err)
	}
	return b, nil
}

// walk visits every row of the table b-tree rooted at page n.
func (db *DB) walk(n uint32, fn func(rowid int64, rec []any) bool, depth int) error {
	if depth > 64 {
		return errFormat // a loop in a damaged file
	}
	p, err := db.page(n)
	if err != nil {
		return err
	}
	hdr := 0
	if n == 1 {
		hdr = 100 // page 1 starts with the file header
	}
	kind := p[hdr]
	cells := int(binary.BigEndian.Uint16(p[hdr+3:]))
	switch kind {
	case 0x05: // interior table page: child pointers, then the right-most child
		ptrs := hdr + 12
		for i := 0; i < cells; i++ {
			c := int(binary.BigEndian.Uint16(p[ptrs+2*i:]))
			if err := db.walk(binary.BigEndian.Uint32(p[c:]), fn, depth+1); err != nil {
				return err
			}
		}
		return db.walk(binary.BigEndian.Uint32(p[hdr+8:]), fn, depth+1)
	case 0x0d: // leaf table page: rows
		ptrs := hdr + 8
		for i := 0; i < cells; i++ {
			c := int(binary.BigEndian.Uint16(p[ptrs+2*i:]))
			size, k := varint(p[c:])
			c += k
			rowid, k := varint(p[c:])
			c += k
			payload, err := db.payload(p, c, int(size))
			if err != nil {
				return err
			}
			rec, err := record(payload)
			if err != nil {
				return err
			}
			if !fn(int64(rowid), rec) {
				return errStop
			}
		}
		return nil
	}
	return fmt.Errorf("sqlite: page %d has type %#x, not a table page", n, kind)
}

var errStop = errors.New("stop")

// payload returns a cell's full payload, following overflow pages when it doesn't fit.
func (db *DB) payload(p []byte, at, size int) ([]byte, error) {
	u := db.usable
	maxLocal := u - 35
	if size <= maxLocal {
		return p[at : at+size], nil
	}
	minLocal := (u-12)*32/255 - 23
	local := minLocal + (size-minLocal)%(u-4)
	if local > maxLocal {
		local = minLocal
	}
	out := make([]byte, 0, size)
	out = append(out, p[at:at+local]...)
	next := binary.BigEndian.Uint32(p[at+local:])
	for len(out) < size {
		o, err := db.page(next)
		if err != nil {
			return nil, err
		}
		next = binary.BigEndian.Uint32(o)
		out = append(out, o[4:min(u, 4+size-len(out))]...)
	}
	return out, nil
}

// record decodes a record: a header of serial types, then the values.
func record(b []byte) ([]any, error) {
	hsize, k := varint(b)
	if int(hsize) > len(b) {
		return nil, errFormat
	}
	var types []uint64
	for i := k; i < int(hsize); {
		t, n := varint(b[i:])
		types = append(types, t)
		i += n
	}
	vals := make([]any, len(types))
	at := int(hsize)
	for i, t := range types {
		n := serialSize(t)
		if at+n > len(b) {
			return nil, errFormat
		}
		v := b[at : at+n]
		switch {
		case t == 0:
			vals[i] = nil
		case t <= 6:
			vals[i] = signed(v)
		case t == 7:
			vals[i] = math.Float64frombits(binary.BigEndian.Uint64(v))
		case t == 8:
			vals[i] = int64(0)
		case t == 9:
			vals[i] = int64(1)
		case t >= 12 && t%2 == 0:
			vals[i] = append([]byte(nil), v...)
		case t >= 13:
			vals[i] = string(v)
		default:
			return nil, errFormat
		}
		at += n
	}
	return vals, nil
}

func serialSize(t uint64) int {
	switch {
	case t <= 4:
		return []int{0, 1, 2, 3, 4}[t]
	case t == 5:
		return 6
	case t == 6 || t == 7:
		return 8
	case t < 12:
		return 0
	}
	return int(t-12) / 2
}

// signed reads a big-endian two's-complement integer of 1 to 8 bytes.
func signed(b []byte) int64 {
	var v int64
	if len(b) > 0 && b[0]&0x80 != 0 {
		v = -1
	}
	for _, c := range b {
		v = v<<8 | int64(c)
	}
	return v
}

// varint reads SQLite's big-endian variable-length integer: up to 8 bytes of 7 bits, and
// a 9th byte of 8.
func varint(b []byte) (uint64, int) {
	var v uint64
	for i := 0; i < 9 && i < len(b); i++ {
		if i == 8 {
			return v<<8 | uint64(b[i]), 9
		}
		v = v<<7 | uint64(b[i]&0x7f)
		if b[i]&0x80 == 0 {
			return v, i + 1
		}
	}
	return v, len(b)
}

// readSchema reads sqlite_schema (page 1) for each table's root page and column names.
func (db *DB) readSchema() error {
	db.tables = map[string]table{}
	err := db.walk(1, func(_ int64, rec []any) bool {
		if len(rec) < 5 {
			return true
		}
		kind, _ := rec[0].(string)
		name, _ := rec[1].(string)
		root, _ := rec[3].(int64)
		sql, _ := rec[4].(string)
		if kind == "table" && root > 0 && !strings.Contains(strings.ToUpper(sql), "WITHOUT ROWID") {
			cols, rowidAt := columns(sql)
			db.tables[name] = table{root: uint32(root), columns: cols, rowidAt: rowidAt}
		}
		return true
	}, 0)
	return err
}

// columns pulls the column names out of a CREATE TABLE statement, in order, and finds an
// INTEGER PRIMARY KEY column (stored as the rowid, so NULL in the record).
func columns(sql string) (cols []string, rowidAt int) {
	rowidAt = -1
	open, end := strings.IndexByte(sql, '('), strings.LastIndexByte(sql, ')')
	if open < 0 || end <= open {
		return nil, -1
	}
	for _, def := range splitTop(sql[open+1 : end]) {
		def = strings.TrimSpace(def)
		word := strings.ToUpper(strings.Fields(def + " ")[0])
		switch word {
		case "CONSTRAINT", "PRIMARY", "UNIQUE", "CHECK", "FOREIGN":
			continue // a table constraint, not a column
		}
		name := strings.Trim(strings.Fields(def)[0], "`\"[]")
		up := strings.ToUpper(def)
		if strings.Contains(up, "INTEGER") && strings.Contains(up, "PRIMARY KEY") && !strings.Contains(up, "DESC") {
			rowidAt = len(cols)
		}
		cols = append(cols, name)
	}
	return cols, rowidAt
}

// splitTop splits on commas outside parentheses and quotes.
func splitTop(s string) []string {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ',' && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}
