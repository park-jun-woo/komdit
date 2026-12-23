package index

import (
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
	dir, err := indexHome()
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dir+"/pdf-pages.db")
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

var errPDFPassword = errors.New("PDF password required")

type pdfProgress struct {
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

func (w *ocrWorker) pdf(db *sql.DB, r *record) (string, error) {
	return w.pdfWithStart(db, r, w.start)
}
func (w *ocrWorker) pdfWithStart(db *sql.DB, r *record, start func() error) (string, error) {
	p, err := resumePDF(db, r)
	if err != nil {
		return "", err
	}
	if w.cmd == nil {
		if err = start(); err != nil {
			return "", err
		}
	}
	w.recovered = len(p.pages) > 0
	if err = w.pdfPass(db, p); err != nil {
		w.stop()
		return "", err
	}
	var b strings.Builder
	for n := 1; n <= p.count; n++ {
		text, ok := p.pages[n]
		if !ok && p.failed[n] == "" {
			return "", fmt.Errorf("missing PDF page %d", n)
		}
		b.WriteString(text)
	}
	if len(p.failed) > 0 {
		return b.String(), fmt.Errorf("OCR failed pages: %v", p.failed)
	}
	if b.Len() == 0 {
		return "", nil
	}
	return cleanBody(paddle, b.String())
}

func (w *ocrWorker) pdfPass(db *sql.DB, p *pdfProgress) error {
	if len(w.pending) != 0 {
		return errors.New("pending OCR replies before PDF")
	}
	skip := make([]int, 0, len(p.pages))
	for n := range p.pages {
		skip = append(skip, n)
	}
	err := json.NewEncoder(w.input).Encode(map[string]any{"path": p.path, "digest": p.digest, "batch": w.mode.size(), "skip": skip})
	if err != nil {
		return err
	}
	started := time.Now()
	progress := func() {
		fmt.Fprintf(os.Stderr, "PDF %q pages=%d/%d failed=%d elapsed=%s\n", p.path, len(p.pages), p.count, len(p.failed), time.Since(started).Round(time.Millisecond))
	}
	announced := false
	for {
		result, err := w.read()
		if err != nil {
			return fmt.Errorf("OCR PDF (%d/%d saved): %w", len(p.pages), p.count, err)
		}
		if verdict(stopOCRGraph, "cause", result.Error, "strict", w.mode.strict) {
			return fmt.Errorf("--parallel %d: %w; lower N or use --serial", w.mode.size(), errParallelOOM)
		}
		if verdict(unreadablePDFGraph, "code", int64(result.Code)) {
			return errPDFPassword
		}
		if result.Error != "" {
			return fmt.Errorf("OCR PDF: %s", result.Error)
		}
		if !announced {
			if result.Count < 1 {
				return errors.New("invalid PDF page count")
			}
			p.count = result.Count
			announced = true
			progress()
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
		if result.Failed != "" {
			p.failed[n] = ocrIssue(result.Failed)
			if result.Native != "" {
				p.pages[n] = fmt.Sprintf("## %d쪽 (부분)\n\n%s\n\n", n, result.Native)
			}
			progress()
			continue
		}
		if verdict(missingOutputGraph, "missing", result.Page == nil) {
			return fmt.Errorf("invalid PDF page %d", n)
		}
		*result.Page = strings.ReplaceAll(*result.Page, "\x00", "")
		if _, err = db.Exec("INSERT OR REPLACE INTO pages VALUES (?,?,?)", p.key, n, *result.Page); err != nil {
			return err
		}
		p.pages[n] = *result.Page
		progress()
	}
}
