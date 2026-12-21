package index

import (
	"errors"
	"strings"
	"testing"
)

func TestBatchMode(t *testing.T) {
	for _, tc := range []struct {
		serial               bool
		n                    int64
		free, total, weights int64
		want                 int
		msg                  string
	}{
		{false, -1, 0, 0, 0, 4, ""},
		{true, -1, 0, 0, 0, 1, ""},
		{true, 2, 16, 16, 2, 0, "mutually exclusive"},
		{false, 0, 16, 16, 2, 0, "positive integer"},
		{false, 2, 5, 16, 2, 2, ""},
		{false, 3, 5, 16, 2, 0, "maximum 2"},
		{false, 3, 8, 8, 2, 0, "maximum 2"},
		{false, 8, 16, 16, 2, 8, ""},
		{false, 9, 48, 48, 2, 0, "maximum 8"},
		{false, 8, 48, 48, 4, 0, "maximum 7"},
		{false, 1, 0, 16, 2, 0, "maximum 0"},
		{false, 1, 16, 16, 0, 0, "unknown"},
	} {
		mode, err := selectBatch(tc.serial, tc.n, tc.n != -1, func() (gpuStats, error) { return gpuStats{tc.free * gib, tc.total * gib, tc.weights * gib}, nil })
		if tc.msg != "" {
			if err == nil || !strings.Contains(err.Error(), tc.msg) {
				t.Fatal(tc, err)
			}
		} else if err != nil || mode.size() != tc.want || mode.strict != (tc.n > 0) {
			t.Fatal(tc, mode, err)
		}
	}
	_, err := selectBatch(false, int64(2), true, func() (gpuStats, error) { return gpuStats{}, errors.New("offline") })
	if err == nil || !strings.Contains(err.Error(), "offline") {
		t.Fatal(err)
	}
}
