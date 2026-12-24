package index

import (
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed qwen.py
var captionScript string

const qwen = "local-image-description"

type captioner struct {
	worker   ocrWorker
	root     string
	parallel int
}

func (c *captioner) start() error {
	cmd := exec.Command(pythonName(), "-P", "-u", "-c", captionScript, c.root, strconv.Itoa(c.parallel))
	if err := c.worker.open(cmd); err != nil {
		return err
	}
	reply, err := c.worker.read()
	if err != nil {
		return err
	}
	if !reply.Done {
		return fmt.Errorf("startup failed: %s", reply.Error)
	}
	return nil
}

func imageFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".bmp", ".tif", ".tiff", ".webp", ".gif", ".avif", ".jfif":
		return true
	}
	return false
}

type captionResult struct {
	fresh bool
	text  string
	err   error
}

func addCaption(r *record, body string, c captionResult) string {
	if c.err != nil {
		warning := fmt.Sprintf("WARN: image description unavailable (%v)", c.err)
		fmt.Fprintf(os.Stderr, "%s id=%d\n", warning, r.id)
		r.reason = strings.TrimSpace(r.reason + " " + warning)
		return body
	}
	if c.text == "" {
		return body
	}
	extra := "## 이미지 설명 (AI 생성)\n\n" + c.text
	if body == "" {
		r.engine = qwen
		return extra
	}
	r.engine += "+" + qwen
	return body + "\n\n" + extra
}
func imageParallel() (int, error) {
	raw := strings.TrimSpace(setting("IMAGE_PARALLEL"))
	if raw == "" {
		return 1, nil
	}
	n, e := strconv.Atoi(raw)
	if e != nil || n < 1 || n > 8 {
		return 0, errors.New("MDMAN_IMAGE_PARALLEL must be 1..8")
	}
	return n, nil
}

// Release the image model before OCR loads its weights.
func (c *captioner) prepare(tx *sql.Tx, now []*record, checkpoint func() (*sql.Tx, error)) (map[string]captionResult, *sql.Tx, error) {
	defer c.worker.stop()
	result := map[string]captionResult{}
	folder, err := filepath.Abs(c.root)
	if err != nil {
		return nil, tx, err
	}
	prefix := fmt.Sprintf("%s:nf4:v1:%x:", qwen, sha256.Sum256([]byte(folder)))
	var queue []*record
	for _, r := range now {
		if r.skip || !imageFile(r.path) {
			continue
		}
		if _, ok := result[r.digest]; ok {
			continue
		}
		var text string
		err = tx.QueryRow("SELECT body FROM cache WHERE key=?", prefix+r.digest).Scan(&text)
		if errors.Is(err, sql.ErrNoRows) {
			queue = append(queue, r)
		} else if err != nil {
			return nil, tx, err
		}
		result[r.digest] = captionResult{text: text}
	}
	if len(queue) == 0 {
		return result, tx, nil
	}
	if c.worker.cmd == nil {
		if err = c.start(); err != nil {
			if stop := c.worker.mode.stopped(); stop != nil {
				return nil, tx, stop
			}
			if strings.Contains(err.Error(), "exceeds GPU estimate") && c.parallel > 1 {
				return nil, tx, err
			}
			fmt.Fprintf(os.Stderr, "WARN: check MDMAN_IMAGE_MODEL, CUDA/BF16 and Python dependencies: %v\n", err)
			for _, r := range queue {
				result[r.digest] = captionResult{err: err}
			}
			return result, tx, nil
		}
	}
	saved := 0
	for len(queue) > 0 {
		if err = c.worker.mode.stopped(); err != nil {
			return nil, tx, err
		}
		batch := queue[:min(c.parallel, len(queue))]
		queue = queue[len(batch):]
		paths := make([]string, len(batch))
		for i, r := range batch {
			paths[i] = r.path
		}
		for i, r := range batch {
			var text string
			if i == 0 {
				text, err = c.worker.request(paths)
			} else {
				text, err = c.worker.next(r.path)
			}
			if err != nil {
				if stop := c.worker.mode.stopped(); stop != nil {
					return nil, tx, stop
				}
				if c.worker.cmd == nil || strings.Contains(err.Error(), "OutOfMemoryError") {
					return nil, tx, fmt.Errorf("image description stopped, check worker and MDMAN_IMAGE_PARALLEL: %w", err)
				}
				result[r.digest] = captionResult{err: err}
				continue
			}
			after, err := inspect(r.path)
			if err != nil || after.digest != r.digest {
				return nil, tx, fmt.Errorf("changed during description: %s", r.path)
			}
			if _, err = tx.Exec("INSERT INTO cache VALUES (?,?)", prefix+r.digest, text); err != nil {
				return nil, tx, err
			}
			result[r.digest] = captionResult{text: text, fresh: true}
			saved++
			if checkpoint != nil {
				tx, err = checkpoint()
				if err != nil {
					return nil, tx, err
				}
				fmt.Printf("image description saved=%d\n", saved)
			}
		}
	}
	return result, tx, nil
}
