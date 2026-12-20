package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"strings"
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

func run(op string) error { return execute(op, ".") }

func initialize(root string) error {
	if root == "" {
		return errors.New("source is empty")
	}
	if root != "." {
		abs, e := filepath.Abs(root)
		if e != nil {
			return e
		}
		src, e := filepath.EvalSymlinks(abs)
		if e != nil {
			return e
		}
		info, e := os.Stat(src)
		if e != nil {
			return e
		}
		if !info.IsDir() {
			return errors.New("source must be a directory")
		}
		wd, e := os.Getwd()
		if e != nil {
			return e
		}
		wd, e = filepath.EvalSymlinks(wd)
		if e != nil {
			return e
		}
		if rel, err := filepath.Rel(src, wd); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			if rel != "." {
				return errors.New("workspace must not be inside source")
			}
			src = "."
		}
		root = src
	}
	return execute("init", root)
}

func execute(op, root string) error {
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
		if _, e = tx.Exec("INSERT INTO source VALUES (?)", root); e != nil {
			return e
		}
		return tx.Commit()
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
		rows, err = db.Query("SELECT path,reason FROM files WHERE state='failed'")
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
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	failures, err := syncFiles(tx, convert)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if failures > 0 {
		return errors.New("conversion failed; see komdit status")
	}
	return nil
}
