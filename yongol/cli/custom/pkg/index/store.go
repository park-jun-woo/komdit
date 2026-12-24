package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// New indexes use home. An index created before the rename stays in legacyHome.
const home = ".mdman"
const legacyHome = ".komdit"
const schema = `
CREATE TABLE source(root TEXT NOT NULL);
CREATE TABLE files(id INTEGER PRIMARY KEY,path TEXT,identity TEXT,digest TEXT,state TEXT,reason TEXT);
CREATE TABLE cache(key TEXT PRIMARY KEY,body TEXT NOT NULL);`

// Never guess between two indexes: picking the wrong one would reconvert
// everything and reassign document IDs.
func indexHome() (string, error) {
	_, current := os.Lstat(home)
	_, legacy := os.Lstat(legacyHome)
	for _, err := range []error{current, legacy} {
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	if current == nil && legacy == nil {
		return "", fmt.Errorf("both %s and %s exist; refusing to choose an index. Move the unused one out of this folder", home, legacyHome)
	}
	if legacy == nil {
		return legacyHome, nil
	}
	return home, nil
}

// setting reads MDMAN_<name> and falls back to the former KOMDIT_<name>.
// An MDMAN_ variable that is set but empty still wins.
func setting(name string) string {
	if v, ok := os.LookupEnv("MDMAN_" + name); ok {
		return v
	}
	return os.Getenv("KOMDIT_" + name)
}

// ocrModelEnv hands the resolved model path to the Python scripts,
// which only read the current name.
func ocrModelEnv() string { return "MDMAN_OCR_MODEL=" + setting("OCR_MODEL") }

func watch(c any) error {
	dir, e := indexHome()
	if e != nil {
		return e
	}
	if _, e := os.Stat(dir + "/index.db"); e != nil {
		return e
	}
	ctx, ok := c.(context.Context)
	if !ok {
		ctx = context.Background()
	}
	// An index in use is free again later, unlike one that belongs elsewhere.
	// Until it can be read, nothing is written to it, not even the lock.
	for {
		e := refuseForeign(dir)
		if e == nil {
			break
		}
		if !errors.Is(e, errIndexBusy) {
			return e
		}
		fmt.Fprintln(os.Stderr, e)
		if !waitWatch(ctx) {
			return nil
		}
	}
	lock, e := lockWatch(dir)
	if e != nil {
		return e
	}
	defer lock.Close()
	reports := startTongmunWatch(ctx)
	defer reports.close()
	for {
		var converted int
		mode := batchMode{ctx: ctx, converted: &converted}
		err := mode.execute("sync")
		if errors.Is(err, errStopped) {
			return nil
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		reports.report(err == nil, converted)
		if !waitWatch(ctx) {
			return nil
		}
	}
}

func run(op string) error {
	if op == "init" {
		return initialize(".")
	}
	return execute(op)
}

func initialize(inputs ...string) error {
	var roots []string
	for _, input := range inputs {
		root, err := validateSource(input, roots)
		if err != nil {
			return err
		}
		roots = append(roots, root)
	}
	return execute("init", roots...)
}

func execute(op string, roots ...string) error { return batchMode{}.execute(op, roots...) }
func (mode batchMode) execute(op string, roots ...string) error {
	return explainBusy(mode.perform(op, roots...))
}
func (mode batchMode) perform(op string, roots ...string) error {
	dir := home
	if op == "init" {
		if _, e := os.Lstat("docs"); !os.IsNotExist(e) {
			return errors.New("docs already exists; refusing to overwrite")
		}
		if _, e := os.Lstat(legacyHome); !os.IsNotExist(e) {
			return fmt.Errorf("%s already exists; run mdman sync to continue with it", legacyHome)
		}
		if err := os.Mkdir(home, 0700); err != nil {
			return err
		}
		for _, p := range []string{"docs", home + "/inactive"} {
			if err := os.Mkdir(p, 0700); err != nil {
				return err
			}
		}
	} else {
		var err error
		if dir, err = indexHome(); err != nil {
			return err
		}
		for _, p := range []string{dir, "docs", dir + "/inactive", dir + "/index.db"} {
			info, err := os.Lstat(p)
			if err != nil || info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("invalid %s; run mdman init in the document root first", p)
			}
		}
	}
	if op == "init" {
		db, err := openWritable(dir)
		if err != nil {
			return err
		}
		defer db.Close()
		tx, e := db.Begin()
		if e != nil {
			return e
		}
		defer tx.Rollback()
		if _, e = tx.Exec(schema); e != nil {
			return e
		}
		for _, root := range roots {
			if _, e = tx.Exec("INSERT INTO source VALUES (?)", root); e != nil {
				return e
			}
		}
		if e = recordOwner(tx); e != nil {
			return e
		}
		return tx.Commit()
	}
	db, lock, err := openIndex(dir, op)
	if err != nil {
		return err
	}
	if lock != nil {
		defer lock.Close()
	}
	defer db.Close()
	if op == "list" {
		return manageSources(db, op, "")
	}
	if op == "add" || op == "remove" {
		return manageSources(db, op, roots[0])
	}
	if op == "status" {
		text, err := describeIndex(db)
		fmt.Print(text)
		return err
	}
	if op == "prune" {
		return previewPrune(db)
	}
	if op == "prune-apply" {
		return applyPrune(db)
	}
	mode.notes = new(runNotes)
	if op == "retry" {
		return runReported(db, mode.convert, mode.retryOnly, mode.notes, selected)
	}
	return runReported(db, mode.convert, mode.syncAvailable, mode.notes, finished)
}

// describeIndex returns the text of mdman status. The query must not stay open
// while a terminal or a pager holds up the output.
func describeIndex(db *sql.DB) (string, error) {
	var text strings.Builder
	rows, err := db.Query("SELECT state,count(*) FROM files GROUP BY state")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		var n int
		if err = rows.Scan(&s, &n); err != nil {
			return text.String(), err
		}
		fmt.Fprintln(&text, s, n)
	}
	if err = rows.Err(); err != nil {
		return text.String(), err
	}
	issues, err := db.Query("SELECT path,reason FROM files WHERE " + issueFilter)
	if err != nil {
		return text.String(), err
	}
	defer issues.Close()
	for issues.Next() {
		var p, r string
		if err = issues.Scan(&p, &r); err != nil {
			return text.String(), err
		}
		fmt.Fprintf(&text, "%q %q\n", p, r)
	}
	return text.String(), issues.Err()
}

// leftover is the name atomicfile gives a file it is still writing.
var leftover = regexp.MustCompile(`^\.tmp-[0-9]+$`)

// removeLeftovers clears what a killed run left in docs. Copies are written
// only under the write lock of the index, so the caller must hold it: then no
// other command is still writing these files.
func removeLeftovers() {
	entries, err := os.ReadDir("docs")
	if err != nil {
		return // Writing the copies reports it.
	}
	for _, entry := range entries {
		if !leftover.MatchString(entry.Name()) || !entry.Type().IsRegular() {
			continue
		}
		if err = os.Remove(filepath.Join("docs", entry.Name())); err != nil {
			fmt.Fprintln(os.Stderr, "WARN: unfinished copy not removed:", err)
		}
	}
}

func runSync(db *sql.DB, fn convertFunc) error {
	return runSelected(db, fn, batchMode{}.syncAvailable)
}
func runSelected(db *sql.DB, fn convertFunc, process func(*sql.Tx, convertFunc, func() (*sql.Tx, error)) (int, error, error)) error {
	return runReported(db, fn, process, nil, finished)
}

// runReported keeps docs/README.md in line with the index while process runs.
// After every commit the report gains what is new. At the end it is replaced
// by what a run of the given scope knows, also when the sync fails. notes is
// what process adds for the report.
func runReported(db *sql.DB, fn convertFunc, process func(*sql.Tx, convertFunc, func() (*sql.Tx, error)) (int, error, error), notes *runNotes, scope reportScope) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()
	checkpoint := func() (*sql.Tx, error) {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		reportIssues(db, notes.all(), underway)
		tx, err = db.Begin()
		return tx, err
	}
	removeLeftovers()
	failures, partial, err := process(tx, fn, checkpoint)
	if errors.Is(err, errStopped) {
		// Copies already written to docs must stay known to the index.
		// The report stays as the last commit left it. A stopped sync has not
		// come to every document, so it cannot take anything off the report.
		return errors.Join(err, tx.Commit())
	}
	if err != nil {
		// The index keeps what was committed before, so the report does too.
		if tx != nil {
			_ = tx.Rollback()
			tx = nil
		}
		ended := append(append([]string{}, notes.all()...), noteLines(fmt.Errorf("sync ended early: %w", err))...)
		reportIssues(db, ended, scope)
		return err
	}
	err = tx.Commit()
	tx = nil
	if err != nil {
		return err
	}
	reportIssues(db, notes.all(), scope)
	if failures > 0 {
		return errors.Join(partial, errors.New("conversion failed; see mdman status"))
	}
	return partial
}
