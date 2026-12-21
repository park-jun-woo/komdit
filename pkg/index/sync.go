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
	n, partial, err := batchMode{}.syncAvailable(tx, fn, nil)
	return n, errors.Join(partial, err)
}

// Commit healthy roots even when another drive is unavailable.
func (mode batchMode) syncAvailable(tx *sql.Tx, fn convertFunc, checkpoint func() (*sql.Tx, error)) (int, error, error) {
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
	n, e := mode.applyScan(tx, fn, now, offline, checkpoint)
	return n, partial, e
}

// Defer unchanged failures and PDFs that previously needed a fallback.
// Keep cache hits in the first pass so progress includes saved files.
func deferRetries(tx *sql.Tx, old, now []*record, ready bool) (int, error) {
	previous := make(map[int64]*record, len(old))
	for _, r := range old {
		previous[r.id] = r
	}
	first := now[:0]
	var retries []*record
	for _, r := range now {
		prior := previous[r.id]
		retry := false
		if prior != nil && prior.digest == r.digest {
			retry = prior.state == "failed"
			if !retry && ready && strings.EqualFold(filepath.Ext(r.path), ".pdf") {
				var hit int
				err := tx.QueryRow("SELECT 1 FROM cache WHERE key=?", ocrKey(r, 3)).Scan(&hit)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					return 0, err
				}
				retry = errors.Is(err, sql.ErrNoRows)
			}
		}
		if retry {
			retries = append(retries, r)
		} else {
			first = append(first, r)
		}
	}
	copy(now[len(first):], retries)
	return len(first), nil
}

func (mode batchMode) applyScan(tx *sql.Tx, fn convertFunc, now []*record, offline []string, checkpoint func() (*sql.Tx, error)) (int, error) {
	rows, e := tx.Query("SELECT id,path,identity,digest,state FROM files WHERE state!='deleted'")
	if e != nil {
		return 0, e
	}
	var old []*record
	for rows.Next() {
		r := new(record)
		if e = rows.Scan(&r.id, &r.path, &r.key, &r.digest, &r.state); e != nil {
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
	enabled := os.Getenv("KOMDIT_OCR_MODEL") != ""
	lines, err := minOCRLines()
	if enabled && err != nil {
		return 0, err
	}
	ready := enabled && paddleReady()
	retryAt, err := deferRetries(tx, old, now, ready)
	if err != nil {
		return 0, err
	}
	if retryAt < len(now) {
		fmt.Printf("deferred=%d\n", len(now)-retryAt)
	}
	deleted := 0
	for _, r := range old {
		if !used[r.id] {
			r.state = "deleted"
			deleted++
			now = append(now, r)
		}
	}
	return mode.processFiles(tx, fn, now, checkpoint, ready, lines, retryAt, deleted)
}
func (mode batchMode) processFiles(tx *sql.Tx, fn convertFunc, now []*record, checkpoint func() (*sql.Tx, error), ready bool, lines, retryAt, deleted int) (int, error) {
	var e error
	var captions map[string]captionResult
	if root := os.Getenv("KOMDIT_IMAGE_MODEL"); root != "" {
		parallel, err := imageParallel()
		if err != nil {
			return 0, err
		}
		c := captioner{root: root, parallel: parallel}
		captions, tx, e = c.prepare(tx, now, checkpoint)
		if e != nil {
			return 0, e
		}
	}
	failed, converted := 0, 0
	checkedDetector, imagesReady := false, false
	worker := ocrWorker{mode: mode}
	failedConversions := make(syncFailures)
	var pdfDB *sql.DB
	defer func() {
		if pdfDB != nil {
			pdfDB.Close()
		}
	}()
	defer worker.stop()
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
				if !imagesReady && r.state == "failed" && captions == nil {
					failed++
					fmt.Fprintf(os.Stderr, "WARN: preserving failed image id=%d until image OCR is available\n", r.id)
					continue
				}
				available = imagesReady
			}
			convertOne := func(path, engine string) (string, error) {
				if engine != paddle {
					return fn(path, engine)
				}
				if strings.EqualFold(filepath.Ext(path), ".pdf") {
					if pdfDB == nil {
						var err error
						pdfDB, err = openPDFPages()
						if err != nil {
							return "", err
						}
					}
					return worker.pdf(pdfDB, r)
				}
				if len(worker.pending) == 0 {
					window := now[i:]
					if i < retryAt {
						window = now[i:retryAt]
					}
					window = window[:min(len(window), mode.size())]
					return worker.request(mode.ocrWindow(tx, failedConversions.window(window, lines), lines))
				}
				return worker.next(path)
			}
			body, fresh, e = loadBody(tx, r, failedConversions.wrap(r, lines, convertOne), available, lines)
			if e != nil {
				return 0, e
			}
			if captions != nil && imageFile(r.path) {
				description := captions[r.digest]
				body = addCaption(r, body, description)
				fresh = fresh || description.fresh
				description.fresh = false
				captions[r.digest] = description
			}
			if fresh {
				converted++
			}
			r.state = "active"
			if body == "" && r.reason == "" {
				r.state = "empty"
			}
			if r.reason != "" && body == "" {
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
		if checkpoint != nil && (fresh || r.reason != "") {
			tx, e = checkpoint()
			if e != nil {
				return 0, e
			}
			if pdfDB != nil && r.engine == paddle && r.reason == "" && strings.EqualFold(filepath.Ext(r.path), ".pdf") {
				if _, e = pdfDB.Exec("DELETE FROM pages WHERE key=?", ocrKey(r, lines)); e != nil {
					return 0, e
				}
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

func ocrKey(r *record, lines int) string {
	ext := strings.ToLower(filepath.Ext(r.path))
	key := paddle + ":" + ext + ":" + r.digest
	if ext == ".pdf" {
		return "kv1:" + key
	}
	if lines == 3 {
		return "scan1:" + key
	}
	return fmt.Sprintf("scan1:min%d:%s", lines, key)
}

// Only prefetch contiguous cache misses with the same detector requirements.
// Results still pass through loadBody's digest check and per-file commit.
func (mode batchMode) ocrWindow(tx *sql.Tx, records []*record, lines int) []string {
	paths := []string{records[0].path}
	seen := map[string]bool{ocrKey(records[0], lines): true}
	pdf := strings.EqualFold(filepath.Ext(paths[0]), ".pdf")
	for _, r := range records[1:] {
		if len(paths) >= mode.size() || r.state == "deleted" || converter(r.path) != paddle || pdf != strings.EqualFold(filepath.Ext(r.path), ".pdf") {
			break
		}
		key := ocrKey(r, lines)
		var found int
		if seen[key] || !errors.Is(tx.QueryRow("SELECT 1 FROM cache WHERE key=?", key).Scan(&found), sql.ErrNoRows) {
			break
		}
		paths = append(paths, r.path)
		seen[key] = true
	}
	return paths
}

func loadBody(tx *sql.Tx, r *record, fn convertFunc, ready bool, lines int) (string, bool, error) {
	r.reason = ""
	primary := converter(r.path)
	// Reuse any matching OCR text even in description-only mode.
	if primary == qwen {
		primary = paddle
		ready = false
	}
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
				cacheKey = ocrKey(r, lines)
			}
		}
		var body string
		err := tx.QueryRow("SELECT body FROM cache WHERE key=?", cacheKey).Scan(&body)
		if err == nil {
			if imageReferencesOnly(engine, body) {
				failures = append(failures, errOnlyImages)
				continue
			}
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
		if errors.Is(err, errParallelOOM) {
			return "", false, err
		}
		err = conversionError(engine, body, err)
		if err != nil && engine == "go-fast" && strings.EqualFold(filepath.Ext(r.path), ".docx") && blankDOCX(r.path) {
			body, err = "", nil
		}
		if err != nil {
			if engine == paddle {
				r.reason = fmt.Sprintf("WARN: OCR unavailable (%v); fallback text may be incomplete", err)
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
