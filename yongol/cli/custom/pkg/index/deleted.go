package index

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tangine/tangstd/go/pkg/atomicfile"
)

// sourceMissing marks a document whose source is gone while its copy stays in
// docs. "deleted" means there is no copy in docs any more.
const sourceMissing = "missing"

const deletedNotice = "> **원본이 삭제됨** · 마지막으로 동기화한 내용을 보존한 사본입니다.\n\n"

func rootOf(roots []string, path string) (string, bool) {
	for _, root := range roots {
		if containsPath(root, path) {
			return root, true
		}
	}
	return "", false
}

// foundPaths ignores letter case so that a renamed file on Windows is found.
func foundPaths(now []*record) map[string]*record {
	found := make(map[string]*record, len(now))
	for _, r := range now {
		found[strings.ToLower(r.path)] = r
	}
	return found
}

// sourceGone reports true only when the file is absent from a readable root,
// or when another scanned document took over its path. Anything unclear is an
// error, never a deletion.
func sourceGone(root string, prior *record, found map[string]*record) (bool, error) {
	path := prior.path
	info, err := os.Lstat(path)
	if err == nil {
		other, ok := found[strings.ToLower(path)]
		if !ok {
			return false, nil
		}
		current, err := os.Lstat(other.path)
		if err != nil || !os.SameFile(info, current) || !current.Mode().IsRegular() {
			return false, err
		}
		// Only the replacement we actually scanned counts. A file that has
		// returned since then must prevent pruning.
		latest, err := inspect(path)
		return err == nil && latest.digest == other.digest && latest.key == other.key, err
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("source file could not be checked: %w", err)
	}
	// A dropped drive also reports missing files, so look at the root afterwards.
	dir, err := os.Open(root)
	if err != nil {
		return false, fmt.Errorf("source %q could not be checked: %w", root, err)
	}
	defer dir.Close()
	if _, err = dir.Readdirnames(1); errors.Is(err, io.EOF) {
		// The last local file can disappear legitimately. When the source
		// is on another volume, an empty listing may also mean disconnection.
		if sameWorkspaceVolume(dir, prior.key) {
			return true, nil
		}
		return false, fmt.Errorf("source %q is empty and may be disconnected; its copies are kept. Run mdman source remove if it is no longer used", root)
	}
	if err != nil {
		return false, fmt.Errorf("source %q could not be checked: %w", root, err)
	}
	return true, nil
}

func sameWorkspaceVolume(dir *os.File, previous string) bool {
	volume, _, ok := strings.Cut(previous, ":")
	if !ok || volume == "" || !strings.HasPrefix(identity(dir), volume+":") {
		return false
	}
	work, err := os.Open(".")
	if err != nil {
		return false
	}
	defer work.Close()
	return strings.HasPrefix(identity(work), volume+":")
}

// A path of another operating system cannot be looked up here, so its absence
// says nothing about the document.
var errForeignSource = errors.New("sources recorded on another operating system could not be checked; their copies are kept")

// absentState decides the state of a document the scan did not match.
func absentState(r *record, roots []string, found map[string]*record) (string, error) {
	root, managed := rootOf(roots, r.path)
	if foreignPath(r.path) {
		return "", errForeignSource
	}
	if !managed {
		return "deleted", nil
	}
	gone, err := sourceGone(root, r, found)
	usable := supported(r.path)
	switch {
	case err != nil:
		return "", err
	case !gone && usable, r.state == "excluded" && !usable:
		return r.state, nil
	case !gone: // Current settings no longer convert this file.
		return "excluded", nil
	}
	return sourceMissing, nil
}

// settleAbsent records unmatched documents. Unclear ones keep their state and
// are reported in the first error.
func settleAbsent(tx *sql.Tx, old, now []*record, used map[int64]bool, roots []string) (int, error, error) {
	found := foundPaths(now)
	reported := map[string]bool{}
	var partial error
	count := 0
	for _, r := range old {
		if used[r.id] {
			continue
		}
		state, err := absentState(r, roots, found)
		if err != nil {
			if !reported[err.Error()] {
				reported[err.Error()] = true
				partial = errors.Join(partial, err)
			}
			continue
		}
		if state == sourceMissing {
			if state, err = markDeleted(r); err != nil {
				return 0, partial, err
			}
		}
		if state == r.state {
			continue
		}
		if state != sourceMissing {
			if err = publish(&record{id: r.id, state: state}, ""); err != nil {
				return 0, partial, err
			}
		}
		if state != "excluded" {
			count++
		}
		if _, err = tx.Exec("UPDATE files SET state=?,reason='' WHERE id=?", state, r.id); err != nil {
			return 0, partial, err
		}
	}
	return count, partial, nil
}

// managedCopy reads a copy and refuses files this index did not write.
func managedCopy(file string, id int64) (string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	text := string(raw)
	if !strings.HasPrefix(text, copyHeader(home, id)) && !strings.HasPrefix(text, copyHeader(legacyHome, id)) {
		return "", fmt.Errorf("unmanaged file %s", file)
	}
	return text, nil
}

const headerEnd = "\n---\n\n"

// markDeleted puts the notice between the unchanged metadata and body and
// returns the resulting state. A copy hidden by an ignore rule comes back when
// the rule is lifted, unless it is older than the last known source.
func markDeleted(r *record) (string, error) {
	dir, err := indexHome()
	if err != nil {
		return "", err
	}
	name := copyName(r.id)
	file := filepath.Join("docs", name)
	old, err := managedCopy(file, r.id)
	hidden := os.IsNotExist(err) && r.state == "excluded"
	if hidden {
		old, err = managedCopy(filepath.Join(dir, "inactive", name), r.id)
	}
	if os.IsNotExist(err) && hidden {
		return r.state, nil
	}
	if os.IsNotExist(err) {
		return "deleted", nil
	}
	if err != nil {
		return "", err
	}
	head, body, ok := strings.Cut(old, headerEnd)
	if !ok {
		return "", fmt.Errorf("metadata not found in the copy of %q (%s)", r.path, name)
	}
	if hidden && !strings.HasSuffix(head, "\nsha256: "+quote(r.digest)) {
		return r.state, nil
	}
	if strings.HasPrefix(body, deletedNotice) {
		if !hidden {
			return sourceMissing, nil
		}
		body = strings.TrimPrefix(body, deletedNotice)
	}
	return sourceMissing, atomicfile.WriteFile(file, []byte(head+headerEnd+deletedNotice+body), 0o600)
}

func markedDeleted(file string, id int64) (bool, error) {
	info, err := os.Lstat(file)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("not a regular file: %s", file)
	}
	text, err := managedCopy(file, id)
	if err != nil {
		return false, err
	}
	_, body, ok := strings.Cut(text, headerEnd)
	return ok && strings.HasPrefix(body, deletedNotice), nil
}
