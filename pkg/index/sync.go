package index

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func syncFiles(tx *sql.Tx, fn convertFunc) (int, error) {
	n, partial, err := syncAvailable(tx, fn, nil)
	return n, errors.Join(partial, err)
}

// Commit healthy roots even when another drive is unavailable.
func syncAvailable(tx *sql.Tx, fn convertFunc, checkpoint func() (*sql.Tx, error)) (int, error, error) {
	roots, e := readSources(tx)
	if e != nil {
		return 0, nil, e
	}
	var now []*record
	var offline []string
	var partial error
	for _, root := range roots {
		batch, err := scan(root)
		if err != nil {
			offline = append(offline, root)
			partial = errors.Join(partial, fmt.Errorf("source %q skipped: %w", root, err))
			continue
		}
		now = append(now, batch...)
	}
	n, e := applyScan(tx, fn, now, offline, checkpoint)
	return n, partial, e
}

func applyScan(tx *sql.Tx, fn convertFunc, now []*record, offline []string, checkpoint func() (*sql.Tx, error)) (int, error) {
	rows, e := tx.Query("SELECT id,path,identity,digest FROM files WHERE state!='deleted'")
	if e != nil {
		return 0, e
	}
	var old []*record
	for rows.Next() {
		r := new(record)
		if e = rows.Scan(&r.id, &r.path, &r.key, &r.digest); e != nil {
			return 0, e
		}
		if !belongsToAny(offline, r.path) {
			old = append(old, r)
		}
	}
	if e = rows.Err(); e != nil {
		return 0, e
	}
	used := match(old, now)
	enabled := os.Getenv("KOMDIT_PADDLE_MODEL") != ""
	lines, err := minOCRLines()
	if enabled && err != nil {
		return 0, err
	}
	ready := enabled && paddleReady()
	checkedDetector, imagesReady := false, false
	deleted, failed, converted := 0, 0, 0
	for _, r := range old {
		if !used[r.id] {
			r.state = "deleted"
			deleted++
			now = append(now, r)
		}
	}
	for i, r := range now {
		if r.id == 0 {
			res, e := tx.Exec("INSERT INTO files DEFAULT VALUES")
			if e != nil {
				return 0, e
			}
			r.id, e = res.LastInsertId()
			if e != nil {
				return 0, e
			}
		}
		var body string
		var fresh bool
		if r.state != "deleted" {
			available := ready
			if ready && converter(r.path) == paddle && !strings.EqualFold(filepath.Ext(r.path), ".pdf") {
				if !checkedDetector {
					imagesReady = lines == 0 || detectorReady()
					checkedDetector = true
				}
				available = imagesReady
			}
			body, fresh, e = loadBody(tx, r, fn, available, lines)
			if e != nil {
				return 0, e
			}
			if fresh {
				converted++
			}
			r.state = "active"
			if body == "" && r.engine == paddle {
				r.state = "empty"
			}
			if r.reason != "" {
				r.state = "failed"
				failed++
				fmt.Fprintf(os.Stderr, "%q: %q\n", r.path, r.reason)
			}
		}
		if _, e = tx.Exec("UPDATE files SET path=?,identity=?,digest=?,state=?,reason=? WHERE id=?", r.path, r.key, r.digest, r.state, r.reason, r.id); e != nil {
			return 0, e
		}
		if e = publish(r, body); e != nil {
			return 0, e
		}
		if checkpoint != nil && ((i+1)%50 == 0 || (converter(r.path) == paddle && (fresh || r.reason != ""))) {
			tx, e = checkpoint()
			if e != nil {
				return 0, e
			}
			fmt.Printf("saved=%d/%d converted=%d failed=%d\n", i+1, len(now), converted, failed)
		}
	}
	fmt.Printf("active=%d converted=%d failed=%d deleted=%d\n", len(now)-deleted-failed, converted, failed, deleted)
	return failed, nil
}
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
func publish(r *record, body string) error {
	name := fmt.Sprintf("%06d.md", r.id)
	file := filepath.Join("docs", name)
	header := fmt.Sprintf("---\nkomdit_id: %d\n", r.id)
	old, e := os.ReadFile(file)
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	if e == nil && !strings.HasPrefix(string(old), header) {
		return fmt.Errorf("unmanaged file %s", file)
	}
	if r.state != "active" {
		if os.IsNotExist(e) {
			return nil
		}
		return os.Rename(file, filepath.Join(home, "inactive", name))
	}
	abs, e := filepath.Abs(r.path)
	if e != nil {
		return e
	}
	md := header + "converter: " + r.engine + "\n" + fmt.Sprintf("filename: %s\nsource: %s\nmodified: %s\nsha256: %s\n---\n\n%s\n", quote(filepath.Base(abs)), quote(abs), quote(r.modified), quote(r.digest), body)
	if md == string(old) {
		return nil
	}
	f, e := os.CreateTemp(home, "pending-")
	if e != nil {
		return e
	}
	_, err := f.WriteString(md)
	if e = f.Close(); e != nil {
		return e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), file)
}

type convertFunc func(string, string) (string, error)

func loadBody(tx *sql.Tx, r *record, fn convertFunc, ready bool, lines int) (string, bool, error) {
	primary := converter(r.path)
	engines := []string{primary}
	if primary == paddle && strings.EqualFold(filepath.Ext(r.path), ".pdf") {
		engines = append(engines, "markitdown", "go-fast")
	} else if primary == "markitdown" {
		engines = append(engines, "go-fast")
	}
	key := strings.ToLower(filepath.Ext(r.path)) + ":" + r.digest
	var failures []error
	for _, engine := range engines {
		r.engine = engine
		cacheKey := key
		// Existing cache keys identify the original default converter.
		if engine == "go-fast" && primary != "go-fast" || engine == paddle {
			cacheKey = engine + ":" + key
			if engine == paddle {
				if len(engines) == 1 {
					if lines == 3 {
						cacheKey = "scan1:" + cacheKey
					} else {
						cacheKey = fmt.Sprintf("scan1:min%d:%s", lines, cacheKey)
					}
				} else {
					cacheKey = "kv1:" + cacheKey
				}
			}
		}
		var body string
		err := tx.QueryRow("SELECT body FROM cache WHERE key=?", cacheKey).Scan(&body)
		if err == nil {
			return body, false, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", false, err
		}
		if engine == paddle && !ready {
			if len(engines) == 1 {
				return "", false, nil
			}
			continue
		}
		body, err = fn(r.path, engine)
		if err == nil && engine != paddle && strings.TrimSpace(body) == "" {
			err = errors.New("empty conversion")
		}
		if err != nil {
			if engine == paddle {
				fmt.Fprintf(os.Stderr, "WARN: %s failed for %q: %v\n", paddle, r.path, err)
			}
			failures = append(failures, err)
			continue
		}
		after, err := inspect(r.path)
		if err != nil || after.digest != r.digest {
			return "", false, fmt.Errorf("changed during conversion: %s", r.path)
		}
		_, err = tx.Exec("INSERT INTO cache VALUES (?,?)", cacheKey, body)
		return body, true, err
	}
	r.reason = errors.Join(failures...).Error()
	return "", false, nil
}
