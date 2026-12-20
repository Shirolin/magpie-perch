//go:build windows

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

// Minimal read-only SQLite access through the winsqlite3.dll that ships with
// Windows, for the local agent-state stores codenotch reads (Cursor, Codex).
var (
	tbSQLite3               = syscall.NewLazyDLL("winsqlite3.dll")
	tbProcSQLiteOpenV2      = tbSQLite3.NewProc("sqlite3_open_v2")
	tbProcSQLiteCloseV2     = tbSQLite3.NewProc("sqlite3_close_v2")
	tbProcSQLiteExec        = tbSQLite3.NewProc("sqlite3_exec")
	tbProcSQLitePrepareV2   = tbSQLite3.NewProc("sqlite3_prepare_v2")
	tbProcSQLiteStep        = tbSQLite3.NewProc("sqlite3_step")
	tbProcSQLiteFinalize    = tbSQLite3.NewProc("sqlite3_finalize")
	tbProcSQLiteColumnCount = tbSQLite3.NewProc("sqlite3_column_count")
	tbProcSQLiteColumnType  = tbSQLite3.NewProc("sqlite3_column_type")
	tbProcSQLiteColumnText  = tbSQLite3.NewProc("sqlite3_column_text")
	tbProcSQLiteColumnBytes = tbSQLite3.NewProc("sqlite3_column_bytes")
	tbProcRtlMoveMemory     = tbKernel32.NewProc("RtlMoveMemory")
)

const (
	tbSQLiteOpenReadWrite = 0x00000002
	tbSQLiteOpenCreate    = 0x00000004
	tbSQLiteOpenReadOnly  = 0x00000001
	tbSQLiteOpenNoMutex   = 0x00008000

	tbSQLiteRow  = 100
	tbSQLiteDone = 101
	tbSQLiteNull = 5
)

type tbSQLiteDB struct {
	db uintptr
}

func tbSQLiteOpen(path string, readOnly bool) (*tbSQLiteDB, error) {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return nil, err
	}
	flags := uintptr(tbSQLiteOpenReadWrite | tbSQLiteOpenCreate | tbSQLiteOpenNoMutex)
	if readOnly {
		flags = tbSQLiteOpenReadOnly | tbSQLiteOpenNoMutex
	}
	var db uintptr
	rc, _, _ := tbProcSQLiteOpenV2.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&db)), flags, 0)
	if rc != 0 || db == 0 {
		if db != 0 {
			_, _, _ = tbProcSQLiteCloseV2.Call(db)
		}
		return nil, fmt.Errorf("sqlite open failed (rc=%d)", rc)
	}
	return &tbSQLiteDB{db: db}, nil
}

func (d *tbSQLiteDB) close() {
	if d != nil && d.db != 0 {
		_, _, _ = tbProcSQLiteCloseV2.Call(d.db)
		d.db = 0
	}
}

// exec is used by tests to build fixture databases.
func (d *tbSQLiteDB) exec(sql string) error {
	p, err := syscall.BytePtrFromString(sql)
	if err != nil {
		return err
	}
	rc, _, _ := tbProcSQLiteExec.Call(d.db, uintptr(unsafe.Pointer(p)), 0, 0, 0)
	if rc != 0 {
		return fmt.Errorf("sqlite exec failed (rc=%d)", rc)
	}
	return nil
}

func (d *tbSQLiteDB) query(sql string) ([][]string, error) {
	p, err := syscall.BytePtrFromString(sql)
	if err != nil {
		return nil, err
	}
	var stmt uintptr
	rc, _, _ := tbProcSQLitePrepareV2.Call(d.db, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&stmt)), 0)
	if rc != 0 || stmt == 0 {
		return nil, fmt.Errorf("sqlite prepare failed (rc=%d)", rc)
	}
	defer func() { _, _, _ = tbProcSQLiteFinalize.Call(stmt) }()
	colCount, _, _ := tbProcSQLiteColumnCount.Call(stmt)
	ncols := int(colCount)
	var rows [][]string
	for {
		rc, _, _ = tbProcSQLiteStep.Call(stmt)
		if rc == tbSQLiteDone {
			break
		}
		if rc != tbSQLiteRow {
			return nil, fmt.Errorf("sqlite step failed (rc=%d)", rc)
		}
		row := make([]string, ncols)
		for i := 0; i < ncols; i++ {
			typ, _, _ := tbProcSQLiteColumnType.Call(stmt, uintptr(i))
			if int(typ) == tbSQLiteNull {
				continue
			}
			ptr, _, _ := tbProcSQLiteColumnText.Call(stmt, uintptr(i))
			if ptr == 0 {
				continue
			}
			n, _, _ := tbProcSQLiteColumnBytes.Call(stmt, uintptr(i))
			if n > 0 {
				buf := make([]byte, int(n))
				_, _, _ = tbProcRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), ptr, n)
				row[i] = string(buf)
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func tbSQLiteQuery(path, sql string) ([][]string, error) {
	db, err := tbSQLiteOpen(path, true)
	if err != nil {
		return nil, err
	}
	defer db.close()
	return db.query(sql)
}
