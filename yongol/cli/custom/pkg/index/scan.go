package index

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangine/tangast/go/pkg/ignore"
)

type record struct {
	skip, retried, unchanged                           bool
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
func workspaceRules() (*ignore.Matcher, error) {
	return ignore.ReadFile(".kmdignore", ignore.FoldCase, ignore.TrimBOM)
}

// Judge a stored path as scan would, without walking its root.
func excludedPath(roots []string, path string, rules *ignore.Matcher) bool {
	for _, root := range roots {
		if foreignPath(root) || !containsPath(root, path) {
			continue
		}
		rel, err := filepath.Rel(root, path)
		return err == nil && rel != "." && rules.MatchWithParents(filepath.ToSlash(rel), false)
	}
	return false
}

// skipFolder reports whether path is the folder called name next to it. Where
// letter case counts, Docs is another folder than docs and may hold sources.
func skipFolder(path, name string) bool {
	base := filepath.Base(path)
	named := strings.EqualFold(base, name)
	return verdict(skipFolderGraph, "named", named, "same", named && (base == name || sameFolder(path, filepath.Join(filepath.Dir(path), name))))
}

func sameFolder(a, b string) bool {
	first, err := os.Lstat(a)
	if err != nil {
		return false
	}
	second, err := os.Lstat(b)
	return err == nil && os.SameFile(first, second)
}

func scan(ctx context.Context, root string, rules *ignore.Matcher) ([]*record, error) {
	var list []*record
	info, e := os.Lstat(root)
	if e != nil {
		return nil, e
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("source is not a directory")
	}
	e = rules.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if ctx.Err() != nil {
			return errStopped
		}
		if d.IsDir() {
			names := []string{home, legacyHome, ".git"}
			if root == "." && filepath.Dir(p) == "." {
				names = append(names, "docs")
			}
			for _, name := range names {
				if skipFolder(p, name) {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !d.Type().IsRegular() || !supported(p) {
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

// dated reports whether an identity holds the creation time. Without it an
// inode that was freed and reused looks like the same file.
func dated(key string) bool { return strings.Count(key, ":") != 1 }

// fileNumber is the device and inode of a Unix identity, dated or not.
func fileNumber(key string) string {
	parts := strings.Split(key, ":")
	if len(parts) != 2 && len(parts) != 3 {
		return ""
	}
	return parts[0] + ":" + parts[1]
}

// match gives scanned files their previous IDs. Documents marked as deleted come
// last, and never by file identity: an inode may be reused by an unrelated file.
func match(old, now []*record) map[int64]bool {
	var live, missing []*record
	for _, r := range old {
		if r.state == sourceMissing {
			missing = append(missing, r)
		} else {
			live = append(live, r)
		}
	}
	byPath := func(r *record) string { return r.path }
	byDigest := func(r *record) string { return r.digest }
	byCopy := func(r *record) string { return r.digest + "\n" + filepath.Base(r.path) }
	byIdentity := func(r *record) string {
		if r.key == "" || !verdict(trustIdentityGraph, "dated", dated(r.key)) {
			return ""
		}
		return r.key
	}
	byPathAndDigest := func(r *record) string { return r.digest + "\n" + r.path }
	// Undated identities come from file systems without creation times and from
	// older versions. They count only while the content is the same.
	undated := map[string]bool{}
	for _, r := range live {
		if r.key != "" && !dated(r.key) {
			undated[r.key] = true
		}
	}
	byNumberAndDigest := func(r *record) string {
		if number := fileNumber(r.key); undated[number] {
			return number + "\n" + r.digest
		}
		return ""
	}
	used := map[int64]bool{}
	matchUnique(live, now, used, byIdentity, byPathAndDigest, byNumberAndDigest, byPath, byDigest)
	matchAny(live, now, used, byCopy, byDigest)
	matchAny(missing, now, used, byPathAndDigest, byPath, byCopy, byDigest)
	return used
}

// matchAny pairs the leftovers. Which of several identical copies gets an ID
// does not matter, but leaving one unmatched would keep a duplicate in docs.
func matchAny(old, now []*record, used map[int64]bool, keys ...func(*record) string) {
	for _, key := range keys {
		candidates := map[string][]*record{}
		for _, r := range old {
			if !used[r.id] {
				candidates[key(r)] = append(candidates[key(r)], r)
			}
		}
		for _, r := range now {
			k := key(r)
			if left := candidates[k]; r.id == 0 && len(left) > 0 {
				r.id = left[len(left)-1].id
				used[r.id] = true
				candidates[k] = left[:len(left)-1]
			}
		}
	}
}

// Match only one-to-one candidates. Resolve hardlinks and duplicate content by path before hash fallback.
func matchUnique(old, now []*record, used map[int64]bool, keys ...func(*record) string) {
	for _, key := range keys {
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
}

var identity func(*os.File) string
