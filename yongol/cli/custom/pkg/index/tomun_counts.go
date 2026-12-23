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
const tomunReadOnly = "?mode=ro&_pragma=busy_timeout(100)"

// Only these states may leave this computer. Any other value is left out.
const tomunCountsQuery = `SELECT state,count(*) FROM files
WHERE state IN ('active','empty','partial','recovered','failed','skipped','excluded','` + sourceMissing + `','deleted')
GROUP BY state`

// The causes are dropped on purpose: they may contain paths or stored values.
var (
	errTomunIndex = errors.New("index is not available")
	errTomunRead  = errors.New("index could not be read")
)

// readTomunCounts returns the number of documents per state for the index in
// the working folder. States without documents have no entry.
func readTomunCounts() (map[string]int, error) {
	dir, err := indexHome()
	if err != nil {
		return nil, errTomunIndex
	}
	path := dir + "/index.db"
	// Lstat does not follow links, so a linked index is refused as in execute.
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return nil, errTomunIndex
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return nil, errTomunIndex
	}
	db, err := sql.Open("sqlite", "file:"+path+tomunReadOnly)
	if err != nil {
		return nil, errTomunRead
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, tomunCountsQuery)
	if err != nil {
		return nil, errTomunRead
	}
	defer rows.Close()
	counts := make(map[string]int)
	for rows.Next() {
		var state string
		var n int
		if err = rows.Scan(&state, &n); err != nil {
			return nil, errTomunRead
		}
		counts[state] = n
	}
	if rows.Err() != nil {
		return nil, errTomunRead
	}
	return counts, nil
}
