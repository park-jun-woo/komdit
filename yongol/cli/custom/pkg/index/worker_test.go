package index

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestDelayedImageReply(t *testing.T) {
	if os.Getenv("KOMDIT_TEST_SLEEP") == "1" {
		time.Sleep(200 * time.Millisecond)
		fmt.Println(`{"page":"image"}`)
		fmt.Println(`{"done":true}`)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestDelayedImageReply$")
	cmd.Env = append(os.Environ(), "KOMDIT_TEST_SLEEP=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	w := ocrWorker{cmd: cmd, output: json.NewDecoder(out), pending: []string{"file.png"}}
	defer cmd.Wait()
	if body, err := w.next("file.png"); err != nil || body != "image" {
		t.Fatal(body, err)
	}
}

func TestResumeAfterCheckpoint(t *testing.T) {
	if os.Getenv("KOMDIT_TEST_INTERRUPT") == "1" {
		db, e := sql.Open("sqlite", home+"/index.db")
		if e != nil {
			t.Fatal(e)
		}
		calls := 0
		err := runSync(db, func(path, engine string) (string, error) {
			calls++
			if calls == 3 {
				os.Exit(23)
			} // Simulate process loss without deferred rollback.
			return convert(path, engine)
		})
		t.Fatalf("expected interruption: %v", err)
	}
	t.Chdir(t.TempDir())
	t.Setenv("KOMDIT_OCR_MODEL", "")
	if err := run("init"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if err := os.WriteFile(fmt.Sprintf("%d.txt", i), []byte(fmt.Sprint(i)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestResumeAfterCheckpoint$")
	cmd.Env = append(os.Environ(), "KOMDIT_TEST_INTERRUPT=1")
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 23 {
		t.Fatalf("%v %s", err, out)
	}
	if err := os.WriteFile("0.txt", []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	db, e := sql.Open("sqlite", home+"/index.db")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	for _, want := range []int{3, 0} {
		calls := 0
		err := runSync(db, func(path, engine string) (string, error) {
			calls++
			return convert(path, engine)
		})
		if err != nil || calls != want {
			t.Fatalf("calls=%d want=%d err=%v", calls, want, err)
		}
	}
}

func TestMinOCRLines(t *testing.T) {
	for raw, want := range map[string]int{"": 3, "0": 0, "4": 4, "-1": -1, "bad": -1} {
		t.Setenv("KOMDIT_OCR_MIN_LINES", raw)
		got, err := minOCRLines()
		if (err != nil) != (want < 0) || err == nil && got != want {
			t.Fatalf("%q: %d %v", raw, got, err)
		}
	}
}

func TestImageCacheByMinimum(t *testing.T) {
	t.Setenv("KOMDIT_OCR_MODEL", "test")
	path := t.TempDir() + "/test.jpg"
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("CREATE TABLE cache(key TEXT PRIMARY KEY,body TEXT NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		lines int
		fresh bool
		text  string
	}{{3, true, ""}, {0, true, "ok"}, {3, false, ""}, {4, true, ""}, {0, false, "ok"}} {
		body, fresh, e := loadBody(tx, r, func(string, string) (string, error) { return tc.text, nil }, true, tc.lines)
		if e != nil || fresh != tc.fresh || body != tc.text {
			t.Fatalf("%d: %v %q %v", tc.lines, fresh, body, e)
		}
	}
}

func TestOCRWindow(t *testing.T) {
	t.Setenv("KOMDIT_OCR_MODEL", "test")
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(schema); err != nil {
		t.Fatal(err)
	}
	var records []*record
	for i := 0; i < 6; i++ {
		records = append(records, &record{path: fmt.Sprintf("%d.pdf", i), digest: fmt.Sprint(i)})
	}
	check := func(n int) {
		t.Helper()
		if got := len(batchMode{}.ocrWindow(tx, records, 3)); got != n {
			t.Fatalf("window: got %d want %d", got, n)
		}
	}
	check(4)
	records[2].path = "2.jpg"
	check(2)
	records[2].path = "2.pdf"
	records[2].digest = "0"
	check(2)
	if _, err = tx.Exec("INSERT INTO cache VALUES (?,?)", ocrKey(records[1], 3), ""); err != nil {
		t.Fatal(err)
	}
	check(1)
}

func TestDeferredRetries(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(schema); err != nil {
		t.Fatal(err)
	}
	old := []*record{
		{id: 1, state: "failed", digest: "failed"},
		{id: 2, state: "active", digest: "fallback"},
		{id: 3, state: "failed", digest: "old"},
		{id: 4, state: "active", digest: "saved"},
	}
	now := []*record{
		{id: 1, path: "a.jpg", digest: "failed"},
		{id: 2, path: "b.pdf", digest: "fallback"},
		{id: 3, path: "c.pdf", digest: "edited"},
		{id: 4, path: "d.pdf", digest: "saved"},
		{path: "e.pdf", digest: "new"},
	}
	if _, err = tx.Exec("INSERT INTO cache VALUES (?,?)", ocrKey(now[3], 3), "ok"); err != nil {
		t.Fatal(err)
	}
	start, err := deferRetries(tx, old, now, true)
	if err != nil || start != 3 {
		t.Fatalf("start=%d err=%v", start, err)
	}
	for i, want := range []int64{3, 4, 0, 1, 2} {
		if now[i].id != want {
			t.Fatalf("position %d got %d want %d", i, now[i].id, want)
		}
	}
}

func TestPDFFallbackWarning(t *testing.T) {
	t.Setenv("KOMDIT_OCR_MODEL", "test")
	path := t.TempDir() + "/test.pdf"
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(schema); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		body, _, err := loadBody(tx, r, func(path, engine string) (string, error) {
			if engine == paddle && i < 2 {
				return "", errors.New("TruncatedOutput")
			}
			if engine == paddle {
				return "full", nil
			}
			return "fallback", nil
		}, true, 3)
		if err != nil || i < 2 && (body != "fallback" || r.reason == "") || i == 2 && (body != "full" || r.reason != "") {
			t.Fatalf("pass=%d body=%q reason=%q err=%v", i, body, r.reason, err)
		}
	}
}

type answerBuffer struct{ bytes.Buffer }

func (*answerBuffer) Close() error { return nil }

func TestWorkerPolicy(t *testing.T) {
	for _, tc := range []struct {
		ask, facts, want string
		strict           bool
	}{
		{"image", "{\"rows\":3,\"area\":100,\"expected\":2,\"uniform\":false,\"bright\":4001}", "ocr", false},
		{"image", "{\"rows\":2,\"area\":100,\"expected\":2,\"uniform\":false,\"bright\":4001}", "", false},
		{"image", "{\"rows\":3,\"area\":99,\"expected\":2,\"uniform\":false,\"bright\":4001}", "", false},
		{"page", jsonFacts(1, true), "ocr", false},
		{"page", jsonFacts(80, true), "", false},
		{"page", jsonFacts(3, false), "", false},
		{"page", jsonFacts(0, false), "ocr", false},
		{"page", `{"chars":0,"raster":true,"white":true}`, "", false},
		{"recover", recoveryFacts("TruncatedOutput", 4, 2, true), "single", false},
		{"recover", recoveryFacts("OutOfMemoryError", 4, 2, true), "batch", false},
		{"recover", recoveryFacts("OutOfMemoryError", 4, 2, true), "stop", true},
		{"recover", recoveryFacts("OutOfMemoryError", 1, 2, true), "resolution", false},
		{"recover", recoveryFacts("TruncatedOutput", 1, 2, true), "resolution", false},
		{"recover", recoveryFacts("TruncatedOutput", 1, 2, false), "split", false},
		{"recover", recoveryFacts("TruncatedOutput", 1, 0, false), "", false},
	} {
		req := fmt.Sprintf("{\"ask\":%q,\"facts\":%s}\n{\"done\":true}\n", tc.ask, tc.facts)
		out := new(answerBuffer)
		w := ocrWorker{mode: batchMode{strict: tc.strict}, input: out, output: json.NewDecoder(strings.NewReader(req))}
		msg, err := w.read()
		if err != nil || !msg.Done || out.String() != fmt.Sprintf("%q\n", tc.want) {
			t.Errorf("%s got %q err=%v", req, out.String(), err)
		}
	}
}
func jsonFacts(chars int, raster bool) string {
	return fmt.Sprintf("{\"chars\":%d,\"raster\":%t,\"white\":false}", chars, raster)
}
func recoveryFacts(cause string, count, depth int, smaller bool) string {
	return fmt.Sprintf("{\"cause\":%q,\"count\":%d,\"depth\":%d,\"smaller\":%t,\"pixels\":600000}", cause, count, 2-depth, smaller)
}

func TestEvidence(t *testing.T) {
	t.Chdir(t.TempDir())
	if body, e := cleanBody("test", "\x00성\x00공"); body != "성공" || e != nil {
		t.Fatal(body, e)
	}
	if _, e := cleanBody("test", "\x00"); e == nil {
		t.Fatal("empty")
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	part, _ := z.CreateHeader(&zip.FileHeader{Name: "word/document.xml", Method: zip.Store})
	io.WriteString(part, "document-body")
	z.Close()
	damaged := strings.Replace(b.String(), "document-body", "document-BODY", 1)
	encrypted := bytes.Clone(b.Bytes())
	encrypted[bytes.Index(encrypted, []byte("PK\x01\x02"))+8] |= 1
	for _, tc := range []struct{ raw, want string }{
		{"", "빈 파일"}, {"%PDF-1.7\n", "확장자 불일치"}, {"unknown", ""}, {"PK\x03\x04", "손상 의심"},
		{damaged, "손상"}, {string(encrypted), "암호화"},
	} {
		if err := os.WriteFile("sample.docx", []byte(tc.raw), 0600); err != nil {
			t.Fatal(err)
		}
		got := sourceIssue("sample.docx")
		if tc.want == "" && got != "" || tc.want != "" && (!strings.HasPrefix(got, "PERMANENT:") && !strings.HasPrefix(got, "SKIP:") && !strings.HasPrefix(got, "WARN:") || !strings.Contains(got, tc.want)) {
			t.Errorf("got %q want %q", got, tc.want)
		}
	}
}

func TestSkipOnlyIdenticalPermanent(t *testing.T) {
	for _, tc := range []struct{ changed, moved, manual, want bool }{{false, false, false, true}, {true, false, false, false}, {false, true, false, false}, {false, false, true, false}} {
		if got := verdict(skipPermanentGraph, "permanent", true, "changed", tc.changed, "moved", tc.moved, "manual", tc.manual); got != tc.want {
			t.Fatal(tc)
		}
	}
	if !verdict(partialResultGraph, "warning", true, "chars", int64(3)) || verdict(recoveredResultGraph, "warning", true, "retried", true, "chars", int64(3)) {
		t.Fatal("partial treated as success")
	}
}
