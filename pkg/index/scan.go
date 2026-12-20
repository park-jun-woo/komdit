package index

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type record struct {
	id                                                 int64
	path, key, digest, state, reason, modified, engine string
}

func inspect(path string) (*record, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil {
		return nil, e
	}
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return nil, e
	}
	return &record{path: path, key: identity(f), digest: fmt.Sprintf("%x", h.Sum(nil)), modified: s.ModTime().UTC().Format("2006-01-02T15:04:05.999999999Z")}, nil
}
func scan() ([]*record, error) {
	var list []*record
	e := filepath.WalkDir(".", func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			if strings.EqualFold(p, "docs") || strings.EqualFold(p, home) || strings.EqualFold(d.Name(), ".git") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !supported(p) || strings.HasPrefix(d.Name(), "~$") {
			return nil
		}
		r, e := inspect(p)
		if e != nil {
			return e
		}
		list = append(list, r)
		return nil
	})
	return list, e
}

// Match only one-to-one candidates. Resolve hardlinks and duplicate content by path before hash fallback.
func match(old, now []*record) map[int64]bool {
	used := map[int64]bool{}
	for _, key := range []func(*record) string{
		func(r *record) string { return r.key },
		func(r *record) string { return r.path },
		func(r *record) string { return r.digest },
	} {
		candidates := map[string]*record{}
		for _, r := range old {
			if used[r.id] {
				continue
			}
			k := key(r)
			if _, ok := candidates[k]; ok {
				candidates[k] = nil
			} else {
				candidates[k] = r
			}
		}
		counts := map[string]int{}
		for _, r := range now {
			if r.id == 0 {
				counts[key(r)]++
			}
		}
		for _, r := range now {
			k := key(r)
			o := candidates[k]
			if r.id == 0 && k != "" && o != nil && counts[k] == 1 {
				r.id = o.id
				used[o.id] = true
			}
		}
	}
	return used
}

var identity func(*os.File) string
