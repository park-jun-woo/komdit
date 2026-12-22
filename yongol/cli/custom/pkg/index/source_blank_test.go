package index

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"golang.org/x/text/encoding/korean"
	"os"
	"strings"
	"testing"
)

func TestSourceSkipReasons(t *testing.T) {
	t.Chdir(t.TempDir())
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(run("init"))
	db, e := sql.Open("sqlite", home+"/index.db")
	must(e)
	defer db.Close()
	name := "가나다라마"
	ansi, e := korean.EUCKR.NewEncoder().String(name)
	must(e)
	b := append([]byte{10}, bytes.Repeat([]byte(" "), 54)...)
	copy(b[1:], ansi)
	b = append(b, 5, 0)
	b = append(b, bytes.Repeat([]byte{' ', 0}, 54)...)
	for i, r := range []rune(name) {
		binary.LittleEndian.PutUint16(b[57+2*i:], uint16(r))
	}
	must(os.WriteFile("owner.xlsx", b, 0600))
	must(os.WriteFile("zero.txt", nil, 0600))
	must(os.WriteFile("fill.txt", bytes.Repeat([]byte(" \n\x00"), 12000), 0600))
	b[57]++
	must(os.WriteFile("~$real.xlsx", b, 0600))
	calls := 0
	sync := func() {
		tx, e := db.Begin()
		must(e)
		defer tx.Rollback()
		n, e := syncFiles(tx, func(p, _ string) (string, error) { calls++; return "valid", nil })
		must(e)
		must(tx.Commit())
		if n != 0 {
			t.Fatal(n)
		}
	}
	sync()
	if calls != 1 {
		t.Fatal(calls)
	}
	for p, want := range map[string]string{"owner.xlsx": "잠금", "fill.txt": "NUL", "zero.txt": "빈 파일"} {
		var reason string
		must(db.QueryRow("SELECT reason FROM files WHERE path=? AND state='skipped'", p).Scan(&reason))
		if !strings.Contains(reason, want) || strings.Contains(reason, name) {
			t.Fatal("unexpected reason")
		}
	}
	must(run("status"))
	must(os.WriteFile("owner.xlsx", []byte("valid source"), 0600))
	sync()
	var reason string
	must(db.QueryRow("SELECT reason FROM files WHERE path='owner.xlsx' AND state='active'").Scan(&reason))
	if calls != 2 || reason != "" {
		t.Fatal(calls, reason)
	}
}
