package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	_ "modernc.org/sqlite"
	"os"
	"time"
)

const home = ".komdit"
const schema = `
CREATE TABLE source(root TEXT NOT NULL);
CREATE TABLE files(id INTEGER PRIMARY KEY,path TEXT,identity TEXT,digest TEXT,state TEXT,reason TEXT);
CREATE TABLE cache(key TEXT PRIMARY KEY,body TEXT NOT NULL);`

func watch(c any) error {
	if _, e := os.Stat(home + "/index.db"); e != nil {
		return e
	}
	ctx, ok := c.(context.Context)
	if !ok {
		ctx = context.Background()
	}
	for {
		if err := run("sync"); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(30 * time.Second):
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
	if op == "init" {
		if _, e := os.Lstat("docs"); !os.IsNotExist(e) {
			return errors.New("docs already exists; refusing to overwrite")
		}
		if err := os.Mkdir(home, 0700); err != nil {
			return err
		}
		for _, dir := range []string{"docs", home + "/inactive"} {
			if err := os.Mkdir(dir, 0700); err != nil {
				return err
			}
		}
	} else {
		for _, p := range []string{home, "docs", home + "/inactive", home + "/index.db"} {
			info, err := os.Lstat(p)
			if err != nil || info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("invalid %s; run komdit init in the document root first", p)
			}
		}
	}
	db, err := sql.Open("sqlite", "file:.komdit/index.db?_txlock=immediate")
	if err != nil {
		return err
	}
	defer db.Close()
	if op == "init" {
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
		return tx.Commit()
	}
	if op == "list" {
		return manageSources(db, op, "")
	}
	if op == "add" || op == "remove" {
		return manageSources(db, op, roots[0])
	}
	if op == "status" {
		rows, err := db.Query("SELECT state,count(*) FROM files GROUP BY state")
		if err != nil {
			return err
		}
		for rows.Next() {
			var s string
			var n int
			if err = rows.Scan(&s, &n); err != nil {
				return err
			}
			fmt.Println(s, n)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		rows, err = db.Query("SELECT path,reason FROM files WHERE state IN ('failed','partial','skipped') OR (state IN ('active','empty') AND reason!='')")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p, r string
			if err = rows.Scan(&p, &r); err != nil {
				return err
			}
			fmt.Printf("%q %q\n", p, r)
		}
		return rows.Err()
	}
	if op == "retry" {
		return runSelected(db, convert, mode.retryOnly)
	}
	return runSelected(db, convert, mode.syncAvailable)
}

func runSync(db *sql.DB, fn convertFunc) error {
	return runSelected(db, fn, batchMode{}.syncAvailable)
}
func runSelected(db *sql.DB, fn convertFunc, process func(*sql.Tx, convertFunc, func() (*sql.Tx, error)) (int, error, error)) error {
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
		tx, err = db.Begin()
		return tx, err
	}
	failures, partial, err := process(tx, fn, checkpoint)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if failures > 0 {
		return errors.Join(partial, errors.New("conversion failed; see komdit status"))
	}
	return partial
}
