package index

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Each applyScan owns one map, including across its transaction checkpoints.
// Never persist errors. A later sync may have a working converter again.
type syncFailures map[string]error

func conversionFailureKey(r *record, engine string, lines int) string {
	if engine == paddle {
		return ocrKey(r, lines)
	}
	return engine + ":" + strings.ToLower(filepath.Ext(r.path)) + ":" + r.digest
}

func conversionError(engine, body string, err error) error {
	if err != nil {
		return err
	}
	if verdict(rejectPlaceholderGraph, "links", imageReferencesOnly(engine, body)) {
		return errOnlyImages
	}
	if engine != paddle && verdict(emptyOutputGraph, "chars", int64(len(strings.TrimSpace(body)))) {
		return errors.New("empty conversion")
	}
	return nil
}

func (failed syncFailures) wrap(r *record, lines int, fn convertFunc) convertFunc {
	return func(path, engine string) (string, error) {
		key := conversionFailureKey(r, engine, lines)
		if err := failed[key]; err != nil {
			return "", err
		}
		body, err := fn(path, engine)
		err = conversionError(engine, body, err)
		// A missing or inaccessible source is not evidence about another copy.
		var pathErr *os.PathError
		if err != nil && (engine != paddle || body == "") && !errors.As(err, &pathErr) {
			failed[key] = err
		}
		return body, err
	}
}

// Do not queue an OCR reply that wrap will skip. The worker reads in order.
func (failed syncFailures) window(records []*record, lines int) []*record {
	for i := 1; i < len(records) && i < maxBatch; i++ {
		if failed[ocrKey(records[i], lines)] != nil {
			return records[:i]
		}
	}
	return records
}
