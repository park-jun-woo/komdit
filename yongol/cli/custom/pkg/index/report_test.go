package index

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// reportWorkspace is an initialized working folder whose converter fails for
// every source that holds "bad".
type reportWorkspace struct {
	*testing.T
	db    *sql.DB
	scope reportScope // of the next sync
}

func newReportWorkspace(t *testing.T, sources ...string) *reportWorkspace {
	t.Chdir(t.TempDir())
	t.Setenv("MDMAN_OCR_MODEL", "")
	t.Setenv("MDMAN_IMAGE_MODEL", "")
	if len(sources) == 0 {
		sources = []string{"."}
	}
	if err := initialize(sources...); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", home+"/index.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &reportWorkspace{T: t, db: db}
}

func (w *reportWorkspace) sync(at string, process func(batchMode) func(*sql.Tx, convertFunc, func() (*sql.Tx, error)) (int, error, error)) error {
	w.Helper()
	stamp, err := time.Parse(time.RFC3339, at)
	if err != nil {
		w.Fatal(err)
	}
	old := reportNow
	reportNow = func() time.Time { return stamp }
	defer func() { reportNow = old }()
	mode := batchMode{notes: new(runNotes)}
	return runReported(w.db, func(path, _ string) (string, error) {
		raw, err := os.ReadFile(path)
		if strings.Contains(string(raw), "bad") {
			return "", errors.New("broken\nsecond line")
		}
		return string(raw), err
	}, process(mode), mode.notes, w.scope)
}

func full(mode batchMode) func(*sql.Tx, convertFunc, func() (*sql.Tx, error)) (int, error, error) {
	return mode.syncAvailable
}

func retry(mode batchMode) func(*sql.Tx, convertFunc, func() (*sql.Tx, error)) (int, error, error) {
	return mode.retryOnly
}

func (w *reportWorkspace) write(path, text string) {
	w.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		w.Fatal(err)
	}
}

// report returns docs/README.md, or "" when there is none.
func (w *reportWorkspace) report() string {
	w.Helper()
	raw, err := os.ReadFile(filepath.Join("docs", reportName))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		w.Fatal(err)
	}
	return string(raw)
}

func (w *reportWorkspace) want(text string, parts ...string) {
	w.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			w.Fatalf("report lacks %q:\n%s", part, text)
		}
	}
}

// copyNames lists docs without the issue report.
func copyNames(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir("docs")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.Name() != reportName {
			names = append(names, entry.Name())
		}
	}
	return names
}

func TestReportFollowsIssues(t *testing.T) {
	w := newReportWorkspace(t)
	w.write("good.txt", "fine")
	if err := w.sync("2026-12-24T10:00:00+09:00", full); err != nil {
		t.Fatal(err)
	}
	if text := w.report(); text != "" {
		t.Fatalf("report without an issue:\n%s", text)
	}

	w.write("나쁜 문서.txt", "bad")
	if err := w.sync("2026-12-24T11:00:00+09:00", full); err == nil {
		t.Fatal("failed conversion not reported by sync")
	}
	first := w.report()
	head := strings.SplitN(first, "\n", 8)
	if len(head) < 8 || head[0] != reportMark || head[1] != "# MDMan 보고: 이슈 1건" {
		t.Fatalf("unexpected head:\n%s", first)
	}
	w.want(strings.Join(head[:7], "\n"), "MDMan이 관리합니다", "- 기록 시각: 2026-12-24T11:00:00+09:00", "- 이슈: 1건 (변환 실패 1)", "아래 목록부터 보세요")
	w.want(first, "- 변환 실패(failed) · `나쁜 문서.txt` · broken / second line\n")
	if strings.Contains(first, "good.txt") {
		t.Fatalf("converted document listed:\n%s", first)
	}

	// The same issues are not written again, so the time stays.
	for scope, process := range map[reportScope]func(batchMode) func(*sql.Tx, convertFunc, func() (*sql.Tx, error)) (int, error, error){finished: full, selected: retry} {
		w.scope = scope
		if err := w.sync("2026-12-24T12:00:00+09:00", process); err == nil {
			t.Fatal("failed conversion not reported by sync")
		}
		if text := w.report(); text != first {
			t.Fatalf("unchanged issues rewritten:\n%s", text)
		}
	}

	// The report is not a source, a copy or a leftover.
	var n int
	if err := w.db.QueryRow("SELECT count(*) FROM files").Scan(&n); err != nil || n != 2 {
		t.Fatalf("files in the index: %d, %v", n, err)
	}
	entries, err := os.ReadDir("docs")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if got := strings.Join(names, " "); got != "000001.md README.md" {
		t.Fatalf("docs holds %q", got)
	}

	w.scope = finished
	w.write("둘째.txt", "bad too")
	if err := w.sync("2026-12-24T13:00:00+09:00", full); err == nil {
		t.Fatal("failed conversion not reported by sync")
	}
	w.want(w.report(), "# MDMan 보고: 이슈 2건", "- 기록 시각: 2026-12-24T13:00:00+09:00", "`나쁜 문서.txt`", "`둘째.txt`")

	w.write("나쁜 문서.txt", "repaired")
	w.write("둘째.txt", "repaired too")
	if err := w.sync("2026-12-24T14:00:00+09:00", full); err != nil {
		t.Fatal(err)
	}
	solved := w.report()
	w.want(solved, reportMark+"\n# MDMan 보고: 이슈 없음\n", "- 기록 시각: 2026-12-24T14:00:00+09:00", "- 이슈: 0건")
	if strings.Contains(solved, "나쁜 문서") || strings.Contains(solved, "이슈 목록") {
		t.Fatalf("solved issue still listed:\n%s", solved)
	}
	if err := w.sync("2026-12-24T15:00:00+09:00", full); err != nil {
		t.Fatal(err)
	}
	if text := w.report(); text != solved {
		t.Fatalf("report without a change rewritten:\n%s", text)
	}
}

// A README.md that mdman did not write stays byte for byte.
func TestReportKeepsForeignFile(t *testing.T) {
	for name, content := range map[string]string{
		"user file":     "# 내 메모\n",
		"empty file":    "",
		"mark not atop": "# 내 메모\n" + reportMark + "\n",
		"similar start": "<!-- my notes -->\n",
	} {
		t.Run(name, func(t *testing.T) {
			w := newReportWorkspace(t)
			w.write(filepath.Join("docs", reportName), content)
			w.write("bad.txt", "bad")
			if err := w.sync("2026-12-24T11:00:00+09:00", full); err == nil {
				t.Fatal("failed conversion not reported by sync")
			}
			if text := w.report(); text != content {
				t.Fatalf("foreign file changed:\n%s", text)
			}
			w.write("bad.txt", "repaired")
			if err := w.sync("2026-12-24T12:00:00+09:00", full); err != nil {
				t.Fatal(err)
			}
			if text := w.report(); text != content {
				t.Fatalf("foreign file changed:\n%s", text)
			}
		})
	}
}

// A report saved by an editor with a byte order mark and CRLF is still ours.
func TestReportSurvivesEditor(t *testing.T) {
	w := newReportWorkspace(t)
	w.write(filepath.Join("docs", reportName), "\ufeff"+reportTag+" · 이전 버전의 안내문 -->\r\n# 고친 내용\r\n")
	w.write("bad.txt", "bad")
	if err := w.sync("2026-12-24T11:00:00+09:00", full); err == nil {
		t.Fatal("failed conversion not reported by sync")
	}
	w.want(w.report(), reportMark+"\n# MDMan 보고: 이슈 1건\n")
}

// A source folder that cannot be read is no row of the index, but its copies
// are stale all the same.
func TestReportNamesUnreadSource(t *testing.T) {
	base := t.TempDir()
	a, b := filepath.Join(base, "가"), filepath.Join(base, "나")
	for _, dir := range []string{a, b} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	w := newReportWorkspace(t, a, b)
	w.write(filepath.Join(a, "a.txt"), "one")
	w.write(filepath.Join(b, "b.txt"), "two")
	if err := w.sync("2026-12-24T10:00:00+09:00", full); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(b, b+"-offline"); err != nil {
		t.Fatal(err)
	}
	if err := w.sync("2026-12-24T11:00:00+09:00", full); err == nil {
		t.Fatal("unread source not reported by sync")
	}
	text := w.report()
	w.want(text, "# MDMan 보고: 이슈 1건", "- 이슈: 1건 (동기화하지 못한 것 1)", "## 동기화하지 못한 것", "skipped")
	if !strings.Contains(text, filepath.Base(b)) {
		t.Fatalf("source not named:\n%s", text)
	}
	if strings.Contains(text, "## 이슈 목록") {
		t.Fatalf("empty list printed:\n%s", text)
	}
	// A retry does not look at the sources, so it cannot take the note away.
	unread := w.report()
	w.scope = selected
	if err := w.sync("2026-12-24T11:30:00+09:00", retry); err != nil {
		t.Fatal(err)
	}
	if text := w.report(); text != unread {
		t.Fatalf("retry changed the notes:\n%s", text)
	}
	w.scope = finished
	if err := os.Rename(b+"-offline", b); err != nil {
		t.Fatal(err)
	}
	if err := w.sync("2026-12-24T12:00:00+09:00", full); err != nil {
		t.Fatal(err)
	}
	w.want(w.report(), "# MDMan 보고: 이슈 없음", "- 기록 시각: 2026-12-24T12:00:00+09:00")
}

// A sync that ends with an error leaves the index as it was committed, and the
// report says that the sync did not finish.
func TestReportNamesFailedSync(t *testing.T) {
	w := newReportWorkspace(t)
	w.write("a.txt", "fine")
	err := w.sync("2026-12-24T11:00:00+09:00", func(batchMode) func(*sql.Tx, convertFunc, func() (*sql.Tx, error)) (int, error, error) {
		return func(*sql.Tx, convertFunc, func() (*sql.Tx, error)) (int, error, error) {
			return 0, nil, errors.New("disk on fire")
		}
	})
	if err == nil {
		t.Fatal("no error")
	}
	w.want(w.report(), "# MDMan 보고: 이슈 1건", "- sync ended early: disk on fire\n")
}

// watch and sync take the same way, with the real converters.
func TestWatchWritesReport(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MDMAN_OCR_MODEL", "")
	t.Setenv("MDMAN_IMAGE_MODEL", "")
	t.Setenv("TONGMUN_CLIENT_URL", "")
	if err := run("init"); err != nil {
		t.Fatal(err)
	}
	wait := waitWatch
	defer func() { waitWatch = wait }()
	waitWatch = func(context.Context) bool { return false }
	cycle := func() string {
		t.Helper()
		if err := watch(context.Background()); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join("docs", reportName))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		return string(raw)
	}
	if err := os.WriteFile("빈 문서.txt", nil, 0600); err != nil {
		t.Fatal(err)
	}
	text := cycle()
	if !strings.HasPrefix(text, reportMark+"\n# MDMan 보고: 이슈 1건\n") || !strings.Contains(text, "`빈 문서.txt`") {
		t.Fatalf("unexpected report:\n%s", text)
	}
	if !regexp.MustCompile(`(?m)^- 기록 시각: \d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(Z|[+-]\d\d:\d\d)$`).MatchString(text) {
		t.Fatalf("no time with its zone:\n%s", text)
	}
	if err := os.WriteFile("빈 문서.txt", []byte("이제 본문이 있다"), 0600); err != nil {
		t.Fatal(err)
	}
	if text = cycle(); !strings.Contains(text, "# MDMan 보고: 이슈 없음") {
		t.Fatalf("unexpected report:\n%s", text)
	}
}

// A long sync does not keep its failures to itself until the end.
func TestReportDuringSync(t *testing.T) {
	w := newReportWorkspace(t)
	w.write("1.txt", "bad")
	w.write("2.txt", "fine")
	seen := ""
	mode := batchMode{notes: new(runNotes)}
	err := runReported(w.db, func(path, _ string) (string, error) {
		if path == "1.txt" {
			return "", errors.New("broken")
		}
		seen = w.report()
		return "fine", nil
	}, mode.syncAvailable, mode.notes, finished)
	if err == nil {
		t.Fatal("failed conversion not reported by sync")
	}
	w.want(seen, "# MDMan 보고: 이슈 1건", "`1.txt`")
}

// Until a sync has come to every document, the report only gains entries:
// what it listed before may be solved by the end, or not.
func TestReportOnlyGrowsDuringSync(t *testing.T) {
	w := newReportWorkspace(t)
	w.write("1.txt", "bad")
	if err := w.sync("2026-12-24T10:00:00+09:00", full); err == nil {
		t.Fatal("failed conversion not reported by sync")
	}
	before := w.report()
	w.write("1.txt", "repaired")
	w.write("2.txt", "bad")
	w.write("3.txt", "fine")
	var seen []string
	mode := batchMode{notes: new(runNotes)}
	err := runReported(w.db, func(path, _ string) (string, error) {
		seen = append(seen, w.report())
		if path == "2.txt" {
			return "", errors.New("broken")
		}
		return "fine", nil
	}, mode.syncAvailable, mode.notes, finished)
	if err == nil {
		t.Fatal("failed conversion not reported by sync")
	}
	if len(seen) != 3 || seen[1] != before || seen[2] != before {
		t.Fatalf("report changed during the sync:\n%s", strings.Join(seen, "\n---\n"))
	}
	after := w.report()
	w.want(after, "# MDMan 보고: 이슈 1건", "`2.txt`")
	if strings.Contains(after, "`1.txt`") {
		t.Fatalf("solved issue still listed:\n%s", after)
	}
}

// The random name of a temporary file must not make the same failure a new
// issue in every cycle of watch.
func TestReportSameFailureSameText(t *testing.T) {
	w := newReportWorkspace(t)
	var texts []string
	for _, name := range []string{".tmp-123", ".tmp-98765"} {
		err := w.sync("2026-12-24T1"+name[len(name)-1:]+":00:00+09:00", func(batchMode) func(*sql.Tx, convertFunc, func() (*sql.Tx, error)) (int, error, error) {
			return func(*sql.Tx, convertFunc, func() (*sql.Tx, error)) (int, error, error) {
				return 0, nil, errors.New("rename docs/" + name + " docs/000001.md: in use")
			}
		})
		if err == nil {
			t.Fatal("no error")
		}
		texts = append(texts, w.report())
	}
	w.want(texts[0], "- sync ended early: rename docs/.tmp-* docs/000001.md: in use\n")
	if texts[0] != texts[1] {
		t.Fatalf("same failure rewritten:\n%s", texts[1])
	}
}
