package index

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
)

// pruneTargets rescans every source and returns the marked copies whose source
// is still gone. Any failed check returns an error, because a document may have
// moved to the place that could not be read.
func pruneTargets(q sourceReader) (targets []*record, roots []string, found map[string]*record, err error) {
	roots, err = readSources(q)
	if err != nil {
		return nil, nil, nil, err
	}
	rules, err := workspaceRules()
	if err != nil {
		return nil, nil, nil, err
	}
	var now []*record
	for _, root := range roots {
		batch, err := scan(context.Background(), root, rules)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("source %q could not be checked: %w", root, err)
		}
		now = append(now, batch...)
	}
	all, err := liveRecords(q)
	if err != nil {
		return nil, nil, nil, err
	}
	var old []*record
	for _, r := range all {
		if !excludedPath(roots, r.path, rules) {
			old = append(old, r)
		}
	}
	used := match(old, now)
	found = foundPaths(now)
	for _, r := range old {
		if used[r.id] {
			continue
		}
		if r.state != sourceMissing {
			continue
		}
		root, managed := rootOf(roots, r.path)
		if !managed {
			continue
		}
		gone, err := sourceGone(root, r, found)
		if err != nil {
			return nil, nil, nil, err
		}
		if !gone {
			continue
		}
		if !supported(r.path) {
			fmt.Fprintf(os.Stderr, "WARN: kept id=%d %q: restore the OCR or image settings to check whether it moved\n", r.id, r.path)
			continue
		}
		marked, err := markedDeleted(filepath.Join("docs", copyName(r.id)), r.id)
		if err != nil {
			return nil, nil, nil, err
		}
		if marked {
			targets = append(targets, r)
		}
	}
	return targets, roots, found, nil
}

func previewPrune(db *sql.DB) error {
	targets, _, _, err := pruneTargets(db)
	if err != nil {
		return fmt.Errorf("prune stopped: %w", err)
	}
	for _, r := range targets {
		fmt.Printf("%s %q\n", filepath.Join("docs", copyName(r.id)), r.path)
	}
	fmt.Printf("prunable=%d\n", len(targets))
	if len(targets) > 0 {
		fmt.Println("nothing was deleted; run mdman prune --apply to delete these copies")
	}
	return nil
}

// applyPrune holds the write lock from the rescan to the last removal, so sync
// cannot change the index in between. If it stops halfway, the next sync
// settles documents whose copy is already gone.
func applyPrune(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	targets, roots, found, err := pruneTargets(tx)
	if err != nil {
		return fmt.Errorf("prune stopped, nothing was deleted: %w", err)
	}
	pruned := 0
	for _, r := range targets {
		ok, err := pruneCopy(r, roots, found)
		if err != nil {
			return fmt.Errorf("prune stopped after deleting %d: %w", pruned, err)
		}
		if !ok {
			fmt.Fprintf(os.Stderr, "WARN: kept id=%d %q: changed during prune\n", r.id, r.path)
			continue
		}
		pruned++
		fmt.Printf("deleted %s %q\n", filepath.Join("docs", copyName(r.id)), r.path)
		if _, err = tx.Exec("UPDATE files SET state='deleted' WHERE id=?", r.id); err != nil {
			return fmt.Errorf("prune stopped after deleting %d: %w", pruned, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	fmt.Printf("pruned=%d\n", pruned)
	return nil
}

// pruneCopy checks the source and the notice once more right before removal.
func pruneCopy(r *record, roots []string, found map[string]*record) (bool, error) {
	root, managed := rootOf(roots, r.path)
	if !managed || r.state != sourceMissing || !supported(r.path) {
		return false, nil
	}
	gone, err := sourceGone(root, r, found)
	if err != nil || !gone {
		return false, err
	}
	file := filepath.Join("docs", copyName(r.id))
	marked, err := markedDeleted(file, r.id)
	if err != nil || !marked {
		return false, err
	}
	return true, os.Remove(file)
}
