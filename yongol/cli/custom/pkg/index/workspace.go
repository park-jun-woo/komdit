package index

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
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
// lock is not visible here. In that case the file is read as it is.
//
// While a query runs, a commit has to wait. Read everything before printing or
// doing other slow work.
func openReadOnly(dir string) (*sql.DB, error) {
	var failure error
	for _, mode := range []string{"mode=ro&" + waitForLock, "mode=ro&immutable=1"} {
		db, err := sql.Open("sqlite", "file:"+dir+"/index.db?"+mode)
		if err != nil {
			return nil, err
		}
		var n int
		if err = db.QueryRow("SELECT count(*) FROM sqlite_master").Scan(&n); err == nil {
			return db, nil
		}
		db.Close()
		failure = errors.Join(failure, err)
		if indexBusy(err) {
			break
		}
	}
	return nil, failure
}

// workspaceOrigin is what an index tells about where it is used.
type workspaceOrigin struct {
	recorded string // runtime.GOOS of the system that owns it, "" in older indexes
	foreign  bool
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

func readOrigin(dir string) (workspaceOrigin, error) {
	var origin workspaceOrigin
	db, err := openReadOnly(dir)
	if err != nil {
		if indexBusy(err) {
			return origin, err
		}
		// Not evidence of another system. The command itself reports the damage.
		return origin, nil
	}
	defer db.Close()
	var n int
	if err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='workspace'").Scan(&n); err != nil {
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
	own, other, err := systemTraces(db)
	if err != nil {
		return origin, err
	}
	origin.foreign = verdict(foreignTraceGraph, "other", other, "own", own)
	return origin, nil
}

// systemTraces looks for the forms of both systems in an index without a
// record. Sources and documents in use come first: retired rows may be left
// from an earlier time when the folder was used on the other system.
func systemTraces(db *sql.DB) (own, other bool, err error) {
	note := func(system string) {
		own = own || system == ownSystem()
		other = other || system != "" && system != ownSystem()
	}
	roots, err := readSources(db)
	if err != nil {
		return false, false, err
	}
	for _, root := range roots {
		note(pathSystem(root))
	}
	const retired = "('deleted','" + sourceMissing + "','excluded')"
	for _, rows := range []string{"NOT IN " + retired, "IN " + retired} {
		if err = identityTraces(db, rows, note); err != nil {
			return false, false, err
		}
		if own || other {
			break
		}
	}
	return own, other, nil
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
	return service.New(501, "foreign_workspace", fmt.Sprintf("this workspace belongs to %s, but this mdman runs on %s; nothing was changed. Paths and file IDs differ, so use a workspace from one operating system only: run mdman on %s, or run mdman init in a separate folder", origin.name(), runtime.GOOS, origin.name()))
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
		fmt.Fprintf(os.Stderr, "WARN: this workspace belongs to %s; showing its last recorded state. Other commands work only there.\n", origin.name())
	}
	if !changes(op) {
		db, err := openReadOnly(dir)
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
