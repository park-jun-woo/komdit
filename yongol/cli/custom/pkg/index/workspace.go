package index

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	service "github.com/tangine/tangstd/go/pkg/errors"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// One index belongs to one operating system. Paths and file identities have
// another form on the other one, and their locks do not see each other, so
// a sync there would take every source for deleted and reassign document IDs.
const workspaceSchema = `
CREATE TABLE IF NOT EXISTS workspace(os TEXT NOT NULL);`

const windowsSystem = "windows"
const unixSystem = "unix"

// ownSystem is the form in which this build writes paths and identities.
func ownSystem() string {
	if runtime.GOOS == windowsSystem {
		return windowsSystem
	}
	return unixSystem
}

// pathSystem returns "" for a relative path, which does not tell.
func pathSystem(path string) string {
	switch {
	case strings.HasPrefix(path, "/"):
		return unixSystem
	case strings.HasPrefix(path, `\\`):
		return windowsSystem
	case len(path) > 2 && path[1] == ':' && (path[2] == '\\' || path[2] == '/'):
		return windowsSystem
	}
	return ""
}

func foreignPath(path string) bool {
	system := pathSystem(path)
	return system != "" && system != ownSystem()
}

// containsForeign is containsPath for a root of the other operating system,
// whose separator and letter case path/filepath does not know here.
func containsForeign(parent, child string) bool {
	separator := "/"
	if pathSystem(parent) == windowsSystem {
		separator = `\`
		parent = strings.ToLower(strings.ReplaceAll(parent, "/", separator))
		child = strings.ToLower(strings.ReplaceAll(child, "/", separator))
	}
	parent = strings.TrimSuffix(parent, separator)
	return child == parent || strings.HasPrefix(child, parent+separator)
}

// openReadOnly never changes the index, not even to roll back a journal: on a
// drive shared by two systems that journal may belong to a running sync whose
// lock is not visible here. In that case the file is read as it is, which the
// second result tells.
//
// While a query runs, a commit has to wait. Read everything before printing or
// doing other slow work.
func openReadOnly(dir string) (*sql.DB, bool, error) {
	const asItIs = "mode=ro&immutable=1"
	var failure error
	for _, mode := range []string{"mode=ro&" + waitForLock, asItIs} {
		db, err := sql.Open("sqlite", "file:"+dir+"/index.db?"+mode)
		if err != nil {
			return nil, false, err
		}
		var n int
		if err = db.QueryRow("SELECT count(*) FROM sqlite_master").Scan(&n); err == nil {
			return db, mode == asItIs, nil
		}
		db.Close()
		failure = errors.Join(failure, err)
		if indexBusy(err) {
			break
		}
	}
	return nil, false, failure
}

// withRestoredCopy calls read with a private copy of an index that cannot be
// read before its journal is rolled back. The copy is rolled back instead.
func withRestoredCopy(dir string, read func(*sql.DB) error) error {
	temporary, err := os.MkdirTemp("", "mdman-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporary)
	for _, name := range []string{"index.db-journal", "index.db"} {
		if err = copyFile(filepath.Join(dir, name), filepath.Join(temporary, name)); err != nil {
			return err
		}
	}
	db, err := sql.Open("sqlite", filepath.Join(temporary, "index.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	return read(db)
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// workspaceOrigin is what an index tells about where it is used.
type workspaceOrigin struct {
	recorded string   // runtime.GOOS of the system that owns it, "" in older indexes
	foreign  bool     // of the other system, or not certainly of this one
	traces   traceSet // what an index without a record was judged by
}

// belongs completes the sentence "this workspace ...".
func (o workspaceOrigin) belongs() string {
	switch {
	case o.traces.own:
		return "was last synced partly on " + runtime.GOOS + " and partly on " + o.name()
	case o.traces.files:
		return "was last synced on " + o.name()
	}
	return "belongs to " + o.name()
}

func (o workspaceOrigin) name() string {
	switch {
	case o.recorded != "":
		return o.recorded
	case ownSystem() == windowsSystem:
		return "Linux or another Unix system"
	}
	return windowsSystem
}

// readOrigin fails when the index does not tell. An index that cannot be read
// may belong to a sync running on the other system, so opening it for writing
// to find out more could destroy it.
func readOrigin(dir string) (workspaceOrigin, error) {
	var origin workspaceOrigin
	read := func(db *sql.DB) (err error) {
		origin, err = originOf(db)
		return err
	}
	db, _, err := openReadOnly(dir)
	if err == nil {
		err = read(db)
		db.Close()
	}
	if err == nil || indexBusy(err) {
		return origin, err
	}
	if withRestoredCopy(dir, read) == nil {
		return origin, nil
	}
	return origin, fmt.Errorf("the index could not be read; nothing was changed: %w", err)
}

func originOf(db *sql.DB) (workspaceOrigin, error) {
	var origin workspaceOrigin
	var n int
	err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='workspace'").Scan(&n)
	if err != nil {
		return origin, err
	}
	if n > 0 {
		err = db.QueryRow("SELECT os FROM workspace").Scan(&origin.recorded)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return origin, err
		}
	}
	if origin.recorded != "" {
		origin.foreign = verdict(foreignWorkspaceGraph, "recorded", origin.recorded, "current", runtime.GOOS)
		return origin, nil
	}
	if origin.traces, err = systemTraces(db); err != nil {
		return origin, err
	}
	origin.foreign = verdict(foreignTraceGraph, "other", origin.traces.other, "root", origin.traces.own && !origin.traces.files)
	return origin, nil
}

// traceSet tells which systems wrote the paths or, with files set, the file
// identities that an index holds.
type traceSet struct{ own, other, files bool }

// systemTraces looks for the forms of both systems in an index without a
// record. Absolute sources decide. The working folder is stored as "." and
// does not tell, so then the last sync counts: it renews the identity of every
// document in use, while failed rows may keep an older one and retired rows do.
func systemTraces(db *sql.DB) (traceSet, error) {
	var found traceSet
	note := func(system string) {
		found.own = found.own || system == ownSystem()
		found.other = found.other || system != "" && system != ownSystem()
	}
	roots, err := readSources(db)
	if err != nil {
		return found, err
	}
	for _, root := range roots {
		note(pathSystem(root))
	}
	const retired = "('deleted','" + sourceMissing + "','excluded')"
	for _, rows := range []string{"NOT IN ('failed'," + retired[1:], "='failed'", "IN " + retired} {
		if found.own || found.other {
			break
		}
		found.files = true
		if err = identityTraces(db, rows, note); err != nil {
			return found, err
		}
	}
	return found, nil
}

func identityTraces(db *sql.DB, states string, note func(string)) error {
	rows, err := db.Query("SELECT DISTINCT length(identity)-length(replace(identity,':','')) FROM files WHERE identity!='' AND state " + states)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var colons int
		if err = rows.Scan(&colons); err != nil {
			return err
		}
		switch colons {
		case 3: // volume, two halves of the file index, creation time
			note(windowsSystem)
		case 1, 2: // device and inode, with or without the creation time
			note(unixSystem)
		}
	}
	return rows.Err()
}

func foreignError(origin workspaceOrigin) error {
	advice := fmt.Sprintf("run mdman on %s, or run mdman init in a separate folder", origin.name())
	if origin.traces.files {
		// Older versions sync in a workspace of the other system without asking.
		// The way back would do harm in a workspace that really belongs there.
		advice += fmt.Sprintf(". If it was made on %s and an older mdman synced it on the other system by mistake, see the operating systems section of the README", runtime.GOOS)
	}
	return service.New(501, "foreign_workspace", fmt.Sprintf("this workspace %s, but this mdman runs on %s; nothing was changed. Paths and file IDs differ, so use a workspace from one operating system only: %s", origin.belongs(), runtime.GOOS, advice))
}

// refuseForeign guards the commands that change something.
func refuseForeign(dir string) error {
	origin, err := readOrigin(dir)
	if err == nil && origin.foreign {
		err = foreignError(origin)
	}
	return explainBusy(err)
}

// claimWorkspace records the owner in an index that has none yet.
func claimWorkspace(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = recordOwner(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func recordOwner(tx *sql.Tx) error {
	if _, err := tx.Exec(workspaceSchema); err != nil {
		return err
	}
	_, err := tx.Exec("INSERT INTO workspace SELECT ? WHERE NOT EXISTS (SELECT 1 FROM workspace)", runtime.GOOS)
	return err
}

// A commit needs the index alone for a moment, and so waits for the queries that
// are running; no new one starts meanwhile. Without waiting, any mdman status
// could end a running sync.
const waitForLock = "_pragma=busy_timeout(10000)"

// openWritable opens the index for the holder of lockWriter. Without
// cache_spill a large transaction would write to the index before its commit
// and lock out every reader from then on.
func openWritable(dir string) (*sql.DB, error) {
	return sql.Open("sqlite", "file:"+dir+"/index.db?_txlock=immediate&_pragma=cache_spill(0)&"+waitForLock)
}

func indexBusy(err error) bool {
	var failure *sqlite.Error
	return errors.As(err, &failure) && failure.Code()&0xff == sqlite3.SQLITE_BUSY
}

var errIndexBusy = errors.New("another mdman command is using this index. Wait for it to finish, then run the command again")

func explainBusy(err error) error {
	if indexBusy(err) {
		return errIndexBusy
	}
	return err
}

// readsOnly lists the commands that only show what the index holds. Prune is
// not one of them: even its preview judges whether sources are gone.
func readsOnly(op string) bool { return op == "status" || op == "list" }

// changes lists the commands that write. The preview of prune does not.
func changes(op string) bool { return !readsOnly(op) && op != "prune" }

// openIndex opens an existing index for op and makes sure it is ours first.
// Close the lock, which is nil for commands that only read, after the index.
func openIndex(dir, op string) (*sql.DB, *os.File, error) {
	origin, err := readOrigin(dir)
	if err != nil {
		return nil, nil, err
	}
	if verdict(refuseWorkspaceGraph, "foreign", origin.foreign, "reads", readsOnly(op)) {
		return nil, nil, foreignError(origin)
	}
	if origin.foreign {
		fmt.Fprintf(os.Stderr, "WARN: this workspace %s; showing its last recorded state. Other commands do not run here.\n", origin.belongs())
	}
	if !changes(op) {
		db, unfinished, err := openReadOnly(dir)
		if err == nil && unfinished && !origin.foreign {
			fmt.Fprintln(os.Stderr, "WARN: the last command that changed this index was interrupted; showing the index as it is. Run mdman sync to restore it.")
		}
		return db, nil, err
	}
	lock, err := lockWriter(dir)
	if err != nil {
		return nil, nil, err
	}
	db, err := openWritable(dir)
	if err == nil && origin.recorded == "" {
		if err = claimWorkspace(db); err != nil {
			db.Close()
		}
	}
	if err != nil {
		lock.Close()
		return nil, nil, err
	}
	return db, lock, nil
}
