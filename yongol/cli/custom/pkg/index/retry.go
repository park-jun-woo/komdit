package index

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Preserve existing IDs. A partial selection must never run deletion matching.
func (mode batchMode) retryOnly(tx *sql.Tx, fn convertFunc, checkpoint func() (*sql.Tx, error)) (int, error, error) {
	roots, err := readSources(tx)
	if err != nil {
		return 0, nil, err
	}
	rules, err := workspaceRules()
	if err != nil {
		return 0, nil, err
	}
	rows, err := tx.Query("SELECT id,path,digest,state,reason FROM files WHERE state IN ('failed','partial') OR (state='active' AND reason!='') ORDER BY id")
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	var targets []*record
	for rows.Next() {
		r := new(record)
		if err = rows.Scan(&r.id, &r.path, &r.digest, &r.state, &r.reason); err != nil {
			return 0, nil, err
		}
		if !excludedPath(roots, r.path, rules) {
			targets = append(targets, r)
		}
	}
	if err = rows.Err(); err != nil {
		return 0, nil, err
	}
	fmt.Printf("retry-only=%d\n", len(targets))
	if len(targets) == 0 {
		return 0, nil, nil
	}
	enabled := setting("OCR_MODEL") != ""
	lines, err := minOCRLines()
	if enabled && err != nil {
		return 0, nil, err
	}
	ready := enabled && paddleReady(mode.context())
	var now []*record
	var partial error
	for _, old := range targets {
		if err = mode.stopped(); err != nil {
			return 0, nil, err
		}
		r, e := retrySource(old, roots, ready)
		if e != nil {
			partial = errors.Join(partial, fmt.Errorf("WARN: skipped id=%d: %w", old.id, e))
			continue
		}
		now = append(now, r)
	}
	n, err := mode.processFiles(tx, fn, now, checkpoint, ready, lines, len(now), 0)
	return n, partial, err
}

func retrySource(old *record, roots []string, ready bool) (*record, error) {
	if !belongsToAny(roots, old.path) {
		return nil, errors.New("outside current sources; run mdman sync")
	}
	engine := converter(old.path)
	if strings.Contains(old.reason, "WARN: image description") && setting("IMAGE_MODEL") == "" {
		return nil, errors.New("restore MDMAN_IMAGE_MODEL before retrying")
	}
	if engine == "" || verdict(unavailableRetryGraph, "ready", ready, "required", engine == paddle || strings.HasPrefix(old.reason, "WARN: OCR") || strings.HasPrefix(old.reason, "OCR:")) {
		return nil, errors.New("restore OCR settings before retrying")
	}
	info, err := os.Lstat(old.path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	real, err := filepath.EvalSymlinks(old.path)
	if err != nil {
		return nil, err
	}
	if filepath.Clean(old.path) != real {
		return nil, errors.New("source path changed; run mdman sync")
	}
	r, err := inspect(old.path)
	if err != nil {
		return nil, err
	}
	if r.digest != old.digest {
		return nil, errors.New("source changed; run mdman sync")
	}
	r.id, r.state, r.retried = old.id, old.state, true
	r.skip = verdict(skipPermanentGraph, "permanent", strings.HasPrefix(old.reason, "PERMANENT: "), "changed", false, "moved", false, "manual", true)
	return r, nil
}
