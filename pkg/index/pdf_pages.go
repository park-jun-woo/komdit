package index

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The main transaction may be rolled back while this file is in flight.
// Commit individual successful pages independently, including blank pages.
func openPDFPages() (*sql.DB, error) {
	db, err := sql.Open("sqlite", home+"/pdf-pages.db")
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS pages(key TEXT NOT NULL,number INTEGER NOT NULL,body TEXT NOT NULL,PRIMARY KEY(key,number))`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

type pdfProgress struct {
	active            int
	path, key, digest string
	count             int
	pages             map[int]string
	failed            map[int]string
}

func resumePDF(db *sql.DB, r *record) (*pdfProgress, error) {
	path, err := filepath.Abs(r.path)
	if err != nil {
		return nil, err
	}
	p := &pdfProgress{path: path, key: ocrKey(r, 3), digest: r.digest, pages: map[int]string{}, failed: map[int]string{}}
	rows, err := db.Query("SELECT number,body FROM pages WHERE key=?", p.key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var n int
		var body string
		if err = rows.Scan(&n, &body); err != nil {
			return nil, err
		}
		p.pages[n] = body
	}
	return p, rows.Err()
}

func (w *ocrWorker) pdf(db *sql.DB, r *record, timeout time.Duration) (string, error) {
	return w.pdfWithStart(db, r, timeout, w.start)
}
func (w *ocrWorker) pdfWithStart(db *sql.DB, r *record, timeout time.Duration, start func() error) (string, error) {
	p, err := resumePDF(db, r)
	if err != nil {
		return "", err
	}
	batch := w.mode.size()

	deadline := time.Now().Add(15 * time.Minute)
	for {
		if w.cmd == nil {
			if err = start(); err != nil {
				return "", err
			}
		}
		err = w.pdfPass(db, p, batch, timeout, deadline)
		if err == nil {
			break
		}
		w.stop()
		if !errors.Is(err, context.DeadlineExceeded) || time.Now().After(deadline) {
			return "", err
		}
		if batch == 1 {
			if p.active == 0 {
				return "", err
			}
			p.failed[p.active] = "timeout"
			fmt.Fprintf(os.Stderr, "WARN: OCR page %d timed out; continuing with later pages\n", p.active)
			p.active = 0
			if len(p.pages)+len(p.failed) == p.count {
				break
			}
			continue
		}
		fmt.Fprintln(os.Stderr, "WARN: OCR timeout; retrying outstanding PDF pages individually")
		batch = 1
	}
	if len(p.failed) > 0 {
		return "", fmt.Errorf("OCR failed pages: %v", p.failed)
	}
	var b strings.Builder
	for n := 1; n <= p.count; n++ {
		text, ok := p.pages[n]
		if !ok {
			return "", fmt.Errorf("missing PDF page %d", n)
		}
		b.WriteString(text)
	}
	if b.Len() == 0 {
		return "", nil
	}
	return cleanBody(paddle, b.String())
}

func (w *ocrWorker) pdfPass(db *sql.DB, p *pdfProgress, batch int, timeout time.Duration, deadline time.Time) error {
	if len(w.pending) != 0 {
		return errors.New("pending OCR replies before PDF")
	}
	skip := make([]int, 0, len(p.pages)+len(p.failed))
	for n := range p.pages {
		skip = append(skip, n)
	}
	for n := range p.failed {
		skip = append(skip, n)
	}
	err := json.NewEncoder(w.input).Encode(map[string]any{"path": p.path, "digest": p.digest, "batch": batch, "skip": skip})
	if err != nil {
		return err
	}
	announced := false
	for {
		result, err := w.read(min(timeout, time.Until(deadline)))
		if err != nil {
			return fmt.Errorf("OCR PDF (%d/%d saved): %w", len(p.pages), p.count, err)
		}
		if result.Error == "OutOfMemoryError" && w.mode.strict {
			return fmt.Errorf("--parallel %d: %w; lower N or use --serial", w.mode.size(), errParallelOOM)
		}
		if result.Error != "" {
			return fmt.Errorf("OCR PDF: %s", result.Error)
		}
		if !announced {
			if result.Count < 1 || p.count > 0 && result.Count != p.count {
				return errors.New("invalid PDF page count")
			}
			p.count = result.Count
			announced = true
			continue
		}
		if result.Retry {
			fmt.Fprintln(os.Stderr, "WARN: OCR retry with page split, smaller batch or reduced resolution")
			continue
		}
		if result.Done {
			return nil
		}
		n := result.Number
		_, exists := p.pages[n]
		if n < 1 || n > p.count || exists || p.failed[n] != "" {
			return fmt.Errorf("unexpected PDF page %d", n)
		}
		if result.Started && batch == 1 {
			p.active = n
			continue
		}
		p.active = 0
		if result.Failed != "" {
			p.failed[n] = result.Failed
			continue
		}
		if result.Page == nil || strings.ContainsRune(*result.Page, 0) {
			return fmt.Errorf("invalid PDF page %d", n)
		}
		if _, err = db.Exec("INSERT OR REPLACE INTO pages VALUES (?,?,?)", p.key, n, *result.Page); err != nil {
			return err
		}
		p.pages[n] = *result.Page
	}
}
