package index

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tangine/tangast/go/pkg/ignore"
	"github.com/tangine/tangstd/go/pkg/atomicfile"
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
	rules, e := workspaceRules()
	if e != nil {
		return 0, nil, e
	}
	var now []*record
	var offline []string
	var partial error
	for _, root := range roots {
		batch, err := scan(mode.context(), root, rules)
		if errors.Is(err, errStopped) {
			return 0, nil, err
		}
		if err != nil {
			offline = append(offline, root)
			skipped := fmt.Errorf("source %q skipped: %w", root, err)
			mode.notes.add(skipped)
			partial = errors.Join(partial, skipped)
			continue
		}
		now = append(now, batch...)
	}
	n, unclear, e := mode.applyScan(tx, fn, now, offline, roots, rules, checkpoint)
	return n, errors.Join(partial, unclear), e
}

func liveRecords(q sourceReader) ([]*record, error) {
	rows, e := q.Query("SELECT id,path,identity,digest,state,coalesce(reason,'') FROM files WHERE state!='deleted' ORDER BY id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var list []*record
	for rows.Next() {
		r := new(record)
		if e = rows.Scan(&r.id, &r.path, &r.key, &r.digest, &r.state, &r.reason); e != nil {
			return nil, e
		}
		list = append(list, r)
	}
	return list, rows.Err()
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
		if prior != nil {
			changed := prior.digest != r.digest
			r.skip = verdict(skipPermanentGraph, "permanent", strings.HasPrefix(prior.reason, "PERMANENT: ") && prior.reason != "PERMANENT: 빈 파일 (0 bytes)", "changed", changed, "moved", prior.path != r.path, "manual", false)
			if r.skip {
				r.reason = prior.reason
				r.unchanged = true
				r.state = "failed"
				first = append(first, r)
				continue
			}
			retry = verdict(requeueGraph, "failed", verdict(retryErrorGraph, "state", prior.state), "changed", changed)
			r.retried = retry || prior.state == "recovered" && !changed
			if !retry && ready && strings.EqualFold(filepath.Ext(r.path), ".pdf") {
				var hit int
				err := tx.QueryRow("SELECT 1 FROM cache WHERE key=?", ocrKey(r, 3)).Scan(&hit)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					return 0, err
				}
				retry = verdict(deferPDFGraph, "cached", err == nil, "changed", changed, "ext", ".pdf", "ocr", ready)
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

func (mode batchMode) applyScan(tx *sql.Tx, fn convertFunc, now []*record, offline, roots []string, rules *ignore.Matcher, checkpoint func() (*sql.Tx, error)) (int, error, error) {
	all, e := liveRecords(tx)
	if e != nil {
		return 0, nil, e
	}
	var old []*record
	for _, r := range all {
		if !belongsToAny(offline, r.path) {
			old = append(old, r)
		}
	}
	// Keep excluded IDs available for restoration, but never match them to duplicates.
	candidates := old[:0]
	for _, prior := range old {
		if !excludedPath(roots, prior.path, rules) {
			candidates = append(candidates, prior)
			continue
		}
		if prior.state == "excluded" {
			continue
		}
		prior.state = "excluded"
		if e = publish(prior, ""); e != nil {
			return 0, nil, e
		}
		if _, e = tx.Exec("UPDATE files SET state='excluded',reason='' WHERE id=?", prior.id); e != nil {
			return 0, nil, e
		}
	}
	old = candidates
	used := match(old, now)
	enabled := setting("OCR_MODEL") != ""
	lines, err := minOCRLines()
	if enabled && err != nil {
		return 0, nil, err
	}
	ready := enabled && paddleReady(mode.context())
	if err = mode.stopped(); err != nil {
		return 0, nil, err
	}
	retryAt, err := deferRetries(tx, old, now, ready)
	if err != nil {
		return 0, nil, err
	}
	if retryAt < len(now) {
		fmt.Printf("deferred=%d\n", len(now)-retryAt)
	}
	deleted, unclear, err := settleAbsent(tx, old, now, used, roots)
	mode.notes.add(unclear)
	if err != nil {
		return 0, unclear, err
	}
	n, err := mode.processFiles(tx, fn, now, checkpoint, ready, lines, retryAt, deleted)
	return n, unclear, err
}
func (mode batchMode) processFiles(tx *sql.Tx, fn convertFunc, now []*record, checkpoint func() (*sql.Tx, error), ready bool, lines, retryAt, deleted int) (int, error) {
	var e error
	started := time.Now()
	for _, r := range now {
		if e = mode.stopped(); e != nil {
			return 0, e
		}
		if !r.skip {
			r.reason = sourceIssue(r.path)
			r.skip = r.reason != "" && !strings.HasPrefix(r.reason, "WARN: ")
		}
	}
	var captions map[string]captionResult
	if root := setting("IMAGE_MODEL"); root != "" {
		parallel, err := imageParallel()
		if err != nil {
			return 0, err
		}
		c := captioner{root: root, parallel: parallel, worker: ocrWorker{mode: batchMode{ctx: mode.ctx}}}
		captions, tx, e = c.prepare(tx, now, checkpoint)
		if e != nil {
			return 0, e
		}
	}
	failed, converted, partial, skipped := 0, 0, 0, 0
	if mode.converted != nil {
		defer func() {
			*mode.converted = converted
		}()
	}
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
		if e = mode.stopped(); e != nil {
			return 0, e
		}
		fmt.Fprintf(os.Stderr, "file=%d/%d elapsed=%s %q\n", i+1, len(now), time.Since(started).Round(time.Millisecond), r.path)
		worker.recovered = false
		added := r.id == 0
		if added {
			res, e := tx.Exec("INSERT INTO files DEFAULT VALUES")
			if e != nil {
				return 0, e
			}
			r.id, e = res.LastInsertId()
			if e != nil {
				return 0, e
			}
		}
		if r.skip && strings.HasPrefix(r.reason, "SKIP: ") {
			skipped++
			r.state = "skipped"
			fmt.Fprintf(os.Stderr, "skipped id=%d %s\n", r.id, r.reason)
		} else if r.skip {
			failed++
			if r.unchanged {
				fmt.Fprintf(os.Stderr, "skipped id=%d %s\n", r.id, r.reason)
				continue
			}
			r.state = "failed"
			fmt.Fprintf(os.Stderr, "failed id=%d %s\n", r.id, r.reason)
		}
		var body string
		var fresh bool
		if !r.skip {
			available := ready
			if ready && converter(r.path) == paddle && !strings.EqualFold(filepath.Ext(r.path), ".pdf") {
				if !checkedDetector {
					imagesReady = lines == 0 || detectorReady(mode.context())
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
			preflight := r.reason
			body, fresh, e = loadBody(tx, r, failedConversions.wrap(r, lines, convertOne), available, lines)
			// A converter ended by the cancellation says nothing about its file.
			if stop := mode.stopped(); stop != nil && (e != nil || r.reason != "") {
				if added {
					if _, e = tx.Exec("DELETE FROM files WHERE id=?", r.id); e != nil {
						return 0, e
					}
				}
				return 0, stop
			}
			if errors.Is(e, errParallelOOM) && checkpoint != nil {
				reason := "WARN: OCR OutOfMemoryError (VRAM 부족): " + e.Error()
				_, saveErr := tx.Exec("UPDATE files SET path=?,identity=?,digest=?,state='failed',reason=? WHERE id=?", r.path, r.key, r.digest, reason, r.id)
				if saveErr == nil {
					saveErr = publish(&record{id: r.id, state: "failed"}, "")
				}
				if saveErr == nil {
					_, saveErr = checkpoint()
				}
				return 0, errors.Join(e, saveErr)
			}
			if e != nil {
				return 0, e
			}
			if preflight != "" {
				r.reason = strings.TrimSpace(preflight + " " + r.reason)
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
			facts := []any{"chars", int64(len(body)), "warning", r.reason != "", "retried", r.retried || worker.recovered}
			switch {
			case verdict(discardBlankGraph, facts...):
				r.state = "empty"
				r.reason = "SKIP: 선별 제외 또는 변환 결과 본문 없음"
			case verdict(partialResultGraph, facts...):
				r.state = "partial"
				partial++
				fmt.Fprintf(os.Stderr, "partial id=%d %s\n", r.id, r.reason)
			case verdict(recoveredResultGraph, facts...):
				r.state = "recovered"
				fmt.Fprintf(os.Stderr, "recovered id=%d\n", r.id)
			case verdict(failedResultGraph, facts...):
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
	fmt.Printf("active=%d converted=%d failed=%d partial=%d deleted=%d skipped=%d elapsed=%s\n", len(now)-failed-partial-skipped, converted, failed, partial, deleted, skipped, time.Since(started).Round(time.Millisecond))
	return failed + partial, nil
}
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// Copies carry the ID key of the index that owns them, so an index in
// legacyHome keeps its existing copies byte for byte.
func copyHeader(dir string, id int64) string {
	key := "mdman_id"
	if dir == legacyHome {
		key = "komdit_id"
	}
	return fmt.Sprintf("---\n%s: %d\n", key, id)
}

func copyName(id int64) string { return fmt.Sprintf("%06d.md", id) }

func publish(r *record, body string) error {
	dir, e := indexHome()
	if e != nil {
		return e
	}
	name := copyName(r.id)
	file := filepath.Join("docs", name)
	header := copyHeader(dir, r.id)
	old, e := managedCopy(file, r.id)
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	if r.state != "active" && r.state != "partial" && r.state != "recovered" {
		if os.IsNotExist(e) {
			return nil
		}
		return os.Rename(file, filepath.Join(dir, "inactive", name))
	}
	abs, e := filepath.Abs(r.path)
	if e != nil {
		return e
	}
	md := header + "converter: " + r.engine + "\n" + fmt.Sprintf("filename: %s\nsource: %s\nmodified: %s\nsha256: %s\n---\n\n%s\n", quote(filepath.Base(abs)), quote(abs), quote(r.modified), quote(r.digest), body)
	if md == old {
		return nil
	}
	return atomicfile.WriteFile(file, []byte(md), 0o600)
}

type convertFunc func(string, string) (string, error)

func ocrKey(r *record, lines int) string {
	ext := strings.ToLower(filepath.Ext(r.path))
	key := paddle + ":" + ext + ":" + r.digest
	if ext == ".pdf" {
		return "kv2:" + key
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
		if len(paths) >= mode.size() || r.skip || converter(r.path) != paddle || pdf != strings.EqualFold(filepath.Ext(r.path), ".pdf") {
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
	if verdict(fallbackPDFGraph, "engine", primary, "ext", strings.ToLower(filepath.Ext(r.path))) {
		engines = append(engines, "markitdown", "go-fast")
	} else if verdict(fallbackOfficeGraph, "engine", primary) {
		engines = append(engines, "go-fast")
	}
	key := strings.ToLower(filepath.Ext(r.path)) + ":" + r.digest
	var failures []error
	for _, engine := range engines {
		r.engine = engine
		r.retried = r.retried || len(failures) > 0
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
			if verdict(rejectPlaceholderGraph, "links", imageReferencesOnly(engine, body)) {
				failures = append(failures, errOnlyImages)
				continue
			}
			return body, false, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", false, err
		}
		if verdict(skipUnavailableGraph, "engine", engine, "ready", ready) {
			if len(engines) == 1 {
				if converter(r.path) != qwen {
					r.reason = "WARN: OCR unavailable"
				}
				return "", false, nil
			}
			r.reason = "WARN: OCR unavailable; fallback text may be incomplete"
			continue
		}
		body, err = fn(r.path, engine)
		if errors.Is(err, errParallelOOM) {
			return "", false, err
		}
		if errors.Is(err, errPDFPassword) {
			r.reason = sourceReason("encrypted", "암호가 필요한 PDF")
			return "", false, nil
		}
		err = conversionError(engine, body, err)
		if err != nil && engine == "go-fast" && strings.EqualFold(filepath.Ext(r.path), ".docx") && verdict(blankDocumentGraph, "blank", blankDOCX(r.path)) {
			body, err = "", nil
		}
		if err != nil {
			if engine == paddle {
				r.reason = fmt.Sprintf("WARN: OCR unavailable (%v); fallback text may be incomplete", err)
				fmt.Fprintf(os.Stderr, "WARN: %s failed for %q: %v\n", paddle, r.path, err)
			}
			if verdict(partialResultGraph, "warning", true, "chars", int64(len(body))) && engine == paddle {
				after, e := inspect(r.path)
				if e != nil || after.digest != r.digest {
					return "", false, fmt.Errorf("changed during conversion: %s", r.path)
				}
				return body, false, nil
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
	r.reason = strings.TrimSpace(r.reason + " " + errors.Join(failures...).Error())
	return "", false, nil
}
