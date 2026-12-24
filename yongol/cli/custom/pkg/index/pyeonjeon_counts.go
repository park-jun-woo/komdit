package index

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"time"
)

// mode=ro makes SQLite refuse to create or change the index. The timeout only
// waits out the short moment in which a running sync commits.
const pyeonjeonReadOnly = "?mode=ro&_pragma=busy_timeout(100)"

// Only these states may leave this computer. Any other value is left out.
const pyeonjeonCountsQuery = `SELECT state,count(*) FROM files
WHERE state IN ('active','empty','partial','recovered','failed','skipped','excluded','` + sourceMissing + `','deleted')
GROUP BY state`

// The causes are dropped on purpose: they may contain paths or stored values.
var (
	errPyeonjeonIndex = errors.New("index is not available")
	errPyeonjeonRead  = errors.New("index could not be read")
)

// readPyeonjeonCounts returns the number of documents per state for the index in
// the working folder. States without documents have no entry.
func readPyeonjeonCounts() (map[string]int, error) {
	dir, err := indexHome()
	if err != nil {
		return nil, errPyeonjeonIndex
	}
	path := dir + "/index.db"
	// Lstat does not follow links, so a linked index is refused as in execute.
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return nil, errPyeonjeonIndex
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return nil, errPyeonjeonIndex
	}
	db, err := sql.Open("sqlite", "file:"+path+pyeonjeonReadOnly)
	if err != nil {
		return nil, errPyeonjeonRead
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, pyeonjeonCountsQuery)
	if err != nil {
		return nil, errPyeonjeonRead
	}
	defer rows.Close()
	counts := make(map[string]int)
	for rows.Next() {
		var state string
		var n int
		if err = rows.Scan(&state, &n); err != nil {
			return nil, errPyeonjeonRead
		}
		counts[state] = n
	}
	if rows.Err() != nil {
		return nil, errPyeonjeonRead
	}
	return counts, nil
}
