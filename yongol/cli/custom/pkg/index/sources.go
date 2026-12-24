package index

import (
	"database/sql"
	"errors"
	"fmt"
	tm "github.com/tangine/tangine/go/pkg/tangine"
	"os"
	"path/filepath"
	"strings"
)

func containsPath(parent, child string) bool {
	if foreignPath(parent) {
		return containsForeign(parent, child)
	}
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func belongsToAny(roots []string, path string) bool {
	for _, root := range roots {
		if containsPath(root, path) {
			return true
		}
	}
	return false
}

func sourcePath(input string, required bool) (string, error) {
	if input == "" {
		return "", errors.New("source is empty")
	}
	abs, e := filepath.Abs(input)
	if e != nil {
		return "", e
	}
	wd, e := os.Getwd()
	if e != nil {
		return "", e
	}
	wd, e = filepath.EvalSymlinks(wd)
	if e != nil {
		return "", e
	}
	root, e := filepath.EvalSymlinks(abs)
	if e != nil {
		if required {
			return "", e
		}
		root = abs // Allow unregistering an offline drive.
	}
	if rel, e := filepath.Rel(wd, root); e == nil && rel == "." {
		return ".", nil
	}
	if required {
		info, e := os.Stat(root)
		if e != nil {
			return "", e
		}
		if !info.IsDir() {
			return "", errors.New("source must be a directory")
		}
		if containsPath(root, wd) || containsPath(filepath.Join(wd, home), root) || containsPath(filepath.Join(wd, legacyHome), root) || containsPath(filepath.Join(wd, "docs"), root) {
			return "", errors.New("source overlaps workspace or generated files")
		}
	}
	return root, nil
}

func validateSource(input string, roots []string) (string, error) {
	root, e := sourcePath(input, true)
	if e != nil {
		return "", e
	}
	abs, e := filepath.Abs(root)
	if e != nil {
		return "", e
	}
	for _, other := range roots {
		p, e := filepath.Abs(other)
		if e != nil {
			return "", e
		}
		ctx := tm.NewContext()
		ctx.Set("nested", containsPath(p, abs))
		ctx.Set("reverse", containsPath(abs, p))
		if v, _ := CheckingIndependentRoot(ctx, nil); v <= 0 {
			return "", fmt.Errorf("source overlaps %q", other)
		}
	}
	return root, nil
}

type sourceReader interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

func readSources(tx sourceReader) ([]string, error) {
	var n int
	if e := tx.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='source'").Scan(&n); e != nil {
		return nil, e
	}
	if n == 0 {
		return []string{"."}, nil
	}
	rows, e := tx.Query("SELECT root FROM source ORDER BY rowid")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var roots []string
	for rows.Next() {
		var root string
		if e = rows.Scan(&root); e != nil {
			return nil, e
		}
		roots = append(roots, root)
	}
	return roots, rows.Err()
}

func manageSources(db *sql.DB, op, input string) error {
	if op == "list" {
		roots, err := readSources(db)
		if err != nil {
			return err
		}
		for _, root := range roots {
			fmt.Println(root)
		}
		return nil
	}
	tx, e := db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	roots, e := readSources(tx)
	if e != nil {
		return e
	}
	switch op {
	case "add":
		root, e := validateSource(input, roots)
		if e != nil {
			return e
		}
		roots = append(roots, root)
	case "remove":
		root, e := sourcePath(input, false)
		if e != nil {
			return e
		}
		found := false
		for i, p := range roots {
			if rel, err := filepath.Rel(p, root); err == nil && rel == "." {
				if e = retireSource(tx, p); e != nil {
					return e
				}
				roots = append(roots[:i], roots[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("source not registered: %s", input)
		}
	}
	if _, e = tx.Exec("CREATE TABLE IF NOT EXISTS source(root TEXT NOT NULL); DELETE FROM source"); e != nil {
		return e
	}
	for _, r := range roots {
		if _, e = tx.Exec("INSERT INTO source VALUES (?)", r); e != nil {
			return e
		}
	}
	return tx.Commit()
}

func retireSource(tx *sql.Tx, root string) error {
	rows, e := tx.Query("SELECT id,path FROM files WHERE state!='deleted'")
	if e != nil {
		return e
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		var path string
		if e = rows.Scan(&id, &path); e != nil {
			return e
		}
		if containsPath(root, path) {
			ids = append(ids, id)
		}
	}
	if e = rows.Err(); e != nil {
		return e
	}
	for _, id := range ids {
		if e = publish(&record{id: id, state: "deleted"}, ""); e != nil {
			return e
		}
		if _, e = tx.Exec("UPDATE files SET state='deleted' WHERE id=?", id); e != nil {
			return e
		}
	}
	return nil
}
