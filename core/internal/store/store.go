package store

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>
*/
import "C"

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"diskforge-core/internal/types"
)

type Store struct {
	mu sync.Mutex
	db *C.sqlite3
}

func DefaultDBPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "/tmp"
	}
	dir := filepath.Join(home, "Library", "Application Support", "DiskForge")
	_ = os.MkdirAll(dir, 0700)
	return filepath.Join(dir, "history.db")
}

func Open(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil {
		return nil, err
	}
	cPath := C.CString(dbPath)
	defer C.free(unsafe.Pointer(cPath))

	var db *C.sqlite3
	rc := C.sqlite3_open(cPath, &db)
	if rc != C.SQLITE_OK {
		msg := "unknown error"
		if db != nil {
			msg = C.GoString(C.sqlite3_errmsg(db))
			C.sqlite3_close(db)
		}
		return nil, fmt.Errorf("sqlite3_open: %s", msg)
	}

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		C.sqlite3_close(s.db)
		s.db = nil
	}
}

func (s *Store) exec(sql string) error {
	cSQL := C.CString(sql)
	defer C.free(unsafe.Pointer(cSQL))
	var errMsg *C.char
	rc := C.sqlite3_exec(s.db, cSQL, nil, nil, &errMsg)
	if rc != C.SQLITE_OK {
		msg := "sqlite error"
		if errMsg != nil {
			msg = C.GoString(errMsg)
			C.sqlite3_free(unsafe.Pointer(errMsg))
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func (s *Store) migrate() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	schema := `
PRAGMA journal_mode=WAL;
PRAGMA synchronous=NORMAL;
CREATE TABLE IF NOT EXISTS history (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	timestamp_unix INTEGER NOT NULL,
	module TEXT NOT NULL,
	title TEXT NOT NULL,
	path TEXT NOT NULL,
	action_type TEXT NOT NULL,
	reclaimed_bytes INTEGER NOT NULL,
	pre_free_bytes INTEGER NOT NULL,
	post_free_bytes INTEGER NOT NULL,
	risk_tier TEXT NOT NULL,
	restorable INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS daily_snapshots (
	date_str TEXT PRIMARY KEY,
	used_bytes INTEGER NOT NULL,
	free_bytes INTEGER NOT NULL,
	purgeable_bytes INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS cooldowns (
	rule_id TEXT PRIMARY KEY,
	last_fired_unix INTEGER NOT NULL,
	snoozed_until_unix INTEGER NOT NULL DEFAULT 0
);
`
	return s.exec(schema)
}

func (s *Store) RecordHistory(entry types.HistoryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}

	sql := `INSERT INTO history (timestamp_unix, module, title, path, action_type, reclaimed_bytes, pre_free_bytes, post_free_bytes, risk_tier, restorable) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`
	cSQL := C.CString(sql)
	defer C.free(unsafe.Pointer(cSQL))

	var stmt *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(s.db, cSQL, -1, &stmt, nil) != C.SQLITE_OK {
		return fmt.Errorf("prepare failed: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
	defer C.sqlite3_finalize(stmt)

	bindText := func(idx int, val string) {
		cs := C.CString(val)
		C.sqlite3_bind_text(stmt, C.int(idx), cs, -1, (*[0]byte)(C.free))
	}

	ts := entry.TimestampUnix
	if ts == 0 {
		ts = time.Now().Unix()
	}
	C.sqlite3_bind_int64(stmt, 1, C.sqlite3_int64(ts))
	bindText(2, entry.Module)
	bindText(3, entry.Title)
	bindText(4, entry.Path)
	bindText(5, entry.ActionType)
	C.sqlite3_bind_int64(stmt, 6, C.sqlite3_int64(entry.ReclaimedBytes))
	C.sqlite3_bind_int64(stmt, 7, C.sqlite3_int64(entry.PreFreeBytes))
	C.sqlite3_bind_int64(stmt, 8, C.sqlite3_int64(entry.PostFreeBytes))
	bindText(9, entry.RiskTier)
	restorable := 0
	if entry.Restorable {
		restorable = 1
	}
	C.sqlite3_bind_int(stmt, 10, C.int(restorable))

	if rc := C.sqlite3_step(stmt); rc != C.SQLITE_DONE {
		return fmt.Errorf("insert history failed: %s", C.GoString(C.sqlite3_errmsg(s.db)))
	}
	// Prune entries older than 30 days
	cutoff := time.Now().Add(-30 * 24 * time.Hour).Unix()
	_ = s.exec(fmt.Sprintf("DELETE FROM history WHERE timestamp_unix < %d;", cutoff))
	return nil
}

func (s *Store) ListHistory(limit int) ([]types.HistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries := make([]types.HistoryEntry, 0)
	if s.db == nil {
		return entries, nil
	}
	if limit <= 0 {
		limit = 200
	}

	sql := fmt.Sprintf(`SELECT id, timestamp_unix, module, title, path, action_type, reclaimed_bytes, pre_free_bytes, post_free_bytes, risk_tier, restorable FROM history ORDER BY id DESC LIMIT %d;`, limit)
	cSQL := C.CString(sql)
	defer C.free(unsafe.Pointer(cSQL))

	var stmt *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(s.db, cSQL, -1, &stmt, nil) != C.SQLITE_OK {
		return nil, fmt.Errorf("prepare list history failed")
	}
	defer C.sqlite3_finalize(stmt)

	for C.sqlite3_step(stmt) == C.SQLITE_ROW {
		colStr := func(idx int) string {
			p := C.sqlite3_column_text(stmt, C.int(idx))
			if p == nil {
				return ""
			}
			return C.GoString((*C.char)(unsafe.Pointer(p)))
		}
		entries = append(entries, types.HistoryEntry{
			ID:             int64(C.sqlite3_column_int64(stmt, 0)),
			TimestampUnix:  int64(C.sqlite3_column_int64(stmt, 1)),
			Module:         colStr(2),
			Title:          colStr(3),
			Path:           colStr(4),
			ActionType:     colStr(5),
			ReclaimedBytes: uint64(C.sqlite3_column_int64(stmt, 6)),
			PreFreeBytes:   uint64(C.sqlite3_column_int64(stmt, 7)),
			PostFreeBytes:  uint64(C.sqlite3_column_int64(stmt, 8)),
			RiskTier:       colStr(9),
			Restorable:     C.sqlite3_column_int(stmt, 10) != 0,
		})
	}
	return entries, nil
}

func (s *Store) UpsertDailySnapshot(m types.VolumeMetrics) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}

	dateStr := time.Now().Format("2006-01-02")
	sql := `INSERT INTO daily_snapshots (date_str, used_bytes, free_bytes, purgeable_bytes)
VALUES (?, ?, ?, ?)
ON CONFLICT(date_str) DO UPDATE SET
  used_bytes = excluded.used_bytes,
  free_bytes = excluded.free_bytes,
  purgeable_bytes = excluded.purgeable_bytes;`

	cSQL := C.CString(sql)
	defer C.free(unsafe.Pointer(cSQL))
	var stmt *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(s.db, cSQL, -1, &stmt, nil) != C.SQLITE_OK {
		return fmt.Errorf("prepare snapshot failed")
	}
	defer C.sqlite3_finalize(stmt)

	cs := C.CString(dateStr)
	C.sqlite3_bind_text(stmt, 1, cs, -1, (*[0]byte)(C.free))
	C.sqlite3_bind_int64(stmt, 2, C.sqlite3_int64(m.UsedBytes))
	C.sqlite3_bind_int64(stmt, 3, C.sqlite3_int64(m.PhysicallyFreeBytes))
	C.sqlite3_bind_int64(stmt, 4, C.sqlite3_int64(m.PurgeableBytes))

	if C.sqlite3_step(stmt) != C.SQLITE_DONE {
		return fmt.Errorf("upsert snapshot failed")
	}
	return nil
}

func (s *Store) ListDailySnapshots(limit int) ([]types.DailyGrowthPoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]types.DailyGrowthPoint, 0)
	if s.db == nil {
		return out, nil
	}
	if limit <= 0 {
		limit = 30
	}

	sql := fmt.Sprintf(`SELECT date_str, used_bytes, free_bytes, purgeable_bytes FROM daily_snapshots ORDER BY date_str ASC LIMIT %d;`, limit)
	cSQL := C.CString(sql)
	defer C.free(unsafe.Pointer(cSQL))
	var stmt *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(s.db, cSQL, -1, &stmt, nil) != C.SQLITE_OK {
		return nil, fmt.Errorf("prepare snapshots failed")
	}
	defer C.sqlite3_finalize(stmt)

	var prevUsed uint64
	for C.sqlite3_step(stmt) == C.SQLITE_ROW {
		p := C.sqlite3_column_text(stmt, 0)
		d := ""
		if p != nil {
			d = C.GoString((*C.char)(unsafe.Pointer(p)))
		}
		used := uint64(C.sqlite3_column_int64(stmt, 1))
		freeB := uint64(C.sqlite3_column_int64(stmt, 2))
		purg := uint64(C.sqlite3_column_int64(stmt, 3))
		var delta int64
		if len(out) > 0 {
			delta = int64(used) - int64(prevUsed)
		}
		prevUsed = used
		out = append(out, types.DailyGrowthPoint{
			DateStr:        d,
			UsedBytes:      used,
			FreeBytes:      freeB,
			PurgeableBytes: purg,
			DeltaBytes:     delta,
		})
	}
	return out, nil
}
