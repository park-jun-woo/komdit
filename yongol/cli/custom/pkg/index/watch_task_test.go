package index

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	tm "github.com/tangine/tangine/go/pkg/tangine"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWatchRunsOncePerIndex(t *testing.T) {
	t.Setenv("PYEONJEON_CLIENT_URL", "")
	t.Chdir(t.TempDir())
	t.Setenv("MDMAN_OCR_MODEL", "")
	t.Setenv("MDMAN_IMAGE_MODEL", "")
	if err := initialize(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lock, err := lockWatch(home)
	if err != nil {
		t.Fatal(err)
	}
	if err = watch(ctx); !errors.Is(err, errWatchRunning) {
		t.Fatal(err)
	}
	// The lock must not block a manual sync.
	if err = run("sync"); err != nil {
		t.Fatal(err)
	}
	if err = lock.Close(); err != nil {
		t.Fatal(err)
	}
	// A leftover lock file does not count, and watch releases its own lock.
	for range 2 {
		if err = watch(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWatchOptionsAreExclusive(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, on := range [][3]bool{{true, true, false}, {true, false, true}, {false, true, true}, {true, true, true}} {
		b := tm.Backing{tm.InSpec{Name: "install", Value: on[0]}, tm.InSpec{Name: "uninstall", Value: on[1]}, tm.InSpec{Name: "status", Value: on[2]}}
		if err := Watch(tm.NewContext(), b); err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
			t.Fatal(on, err)
		}
	}
}

func TestInstallWatchNeedsIndex(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := installWatch(); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestWatchTaskOptIn(t *testing.T) {
	t.Setenv("PYEONJEON_CLIENT_URL", "")
	t.Chdir(t.TempDir())
	origUser, origScript := logonUser, runTaskScript
	defer func() { logonUser, runTaskScript = origUser, origScript }()
	logonUser = func() (string, []string, error) { return "S-1-5-21-1", os.Environ(), nil }
	var calls []string
	var registered bool
	var key string
	runTaskScript = func(body string, _ []string, name, definition string) (taskReply, error) {
		if key != "" && name != key {
			t.Fatal("different workspaces")
		}
		key = name
		calls = append(calls, body)
		reply := taskReply{Registered: registered}
		switch body {
		case taskInstall:
			if !strings.Contains(definition, "<Arguments>watch</Arguments>") {
				t.Fatal("missing watch action")
			}
			registered = true
		case taskUninstall:
			registered = false
		case taskStatus:
		default:
			t.Fatal("unexpected script")
		}
		return reply, nil
	}
	if err := initialize(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := watch(ctx); err != nil || len(calls) > 0 {
		t.Fatal("manual watch touched scheduler", err)
	}
	for i, test := range []struct {
		option, expected string
		on               bool
	}{
		{"status", taskStatus, false}, {"install", taskInstall, true}, {"status", taskStatus, true},
		{"uninstall", taskUninstall, false}, {"status", taskStatus, false},
	} {
		if err := Watch(tm.NewContext(), tm.Backing{tm.InSpec{Name: test.option, Value: true}}); err != nil {
			t.Fatal(err)
		}
		if len(calls) != i+1 || calls[i] != test.expected || registered != test.on {
			t.Fatal(test.option)
		}
	}
}

func TestWatchTaskName(t *testing.T) {
	name := watchTaskName("S-1-5-21-1", `C:\문서`)
	if name != watchTaskName("S-1-5-21-1", `c:\문서`) {
		t.Fatal("name depends on letter case")
	}
	if name == watchTaskName("S-1-5-21-2", `C:\문서`) || name == watchTaskName("S-1-5-21-1", `C:\문서2`) {
		t.Fatal("name shared between users or indexes")
	}
	if strings.Trim(strings.TrimPrefix(name, "MDMan-watch-"), "0123456789abcdef") != "" {
		t.Fatal(name)
	}
}

func TestWatchTaskXML(t *testing.T) {
	const sid = "S-1-5-21-1"
	exe := `C:\Program Files\R&D's\mdman.exe`
	dir := `D:\자료 '; Remove-Item x; $env:A </WorkingDirectory><Exec>`
	raw, err := watchTaskXML(sid, exe, dir)
	if err != nil {
		t.Fatal(err)
	}
	var task struct {
		Trigger struct {
			UserID   string `xml:"UserId"`
			Interval string `xml:"Repetition>Interval"`
			Duration string `xml:"Repetition>Duration"`
		} `xml:"Triggers>LogonTrigger"`
		Principal struct {
			UserID    string `xml:"UserId"`
			LogonType string
			RunLevel  string
		} `xml:"Principals>Principal"`
		Settings struct {
			MultipleInstancesPolicy    string
			DisallowStartIfOnBatteries string
			StopIfGoingOnBatteries     string
			ExecutionTimeLimit         string
			Restart                    string `xml:"RestartOnFailure>Interval"`
		}
		Exec []struct {
			Command          string
			Arguments        string
			WorkingDirectory string
		} `xml:"Actions>Exec"`
	}
	if err = xml.Unmarshal([]byte(raw), &task); err != nil {
		t.Fatal(err)
	}
	if len(task.Exec) != 1 || task.Exec[0].Command != `"`+exe+`"` || task.Exec[0].Arguments != "watch" || task.Exec[0].WorkingDirectory != dir {
		t.Fatalf("%+v", task.Exec)
	}
	if task.Trigger.UserID != sid || task.Trigger.Interval != "PT5M" || task.Trigger.Duration != "" {
		t.Fatalf("%+v", task.Trigger)
	}
	if p := task.Principal; p.UserID != sid || p.LogonType != "InteractiveToken" || p.RunLevel != "LeastPrivilege" {
		t.Fatalf("%+v", p)
	}
	if s := task.Settings; s.MultipleInstancesPolicy != "IgnoreNew" || s.DisallowStartIfOnBatteries != "false" || s.StopIfGoingOnBatteries != "false" || s.ExecutionTimeLimit != "PT0S" || s.Restart != "PT1M" {
		t.Fatalf("%+v", s)
	}
	for _, bad := range []string{`C:\%TEMP%`, `C:\$(Arg0)`} {
		if _, err = watchTaskXML(sid, exe, bad); err == nil {
			t.Fatal("expandable directory accepted", bad)
		}
		if _, err = watchTaskXML(sid, bad, dir); err == nil {
			t.Fatal("expandable command accepted", bad)
		}
	}
}

func TestLogonDifferences(t *testing.T) {
	for _, name := range []string{"OCR_MODEL", "IMAGE_MODEL", "OCR_MIN_LINES", "IMAGE_PARALLEL"} {
		t.Setenv("MDMAN_"+name, "")
	}
	bin := t.TempDir()
	add := func(name string) {
		t.Helper()
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if err := os.WriteFile(filepath.Join(bin, name), nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	add("python")
	t.Setenv("PATH", bin)
	check := func(want string, logon ...string) {
		t.Helper()
		if got := strings.Join(logonDifferences(logon), ","); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
		if os.Getenv("PATH") != bin {
			t.Fatal("PATH not restored")
		}
	}
	// python matters only when a model needs it.
	check("", "Path=")
	check("MDMAN_OCR_MIN_LINES", "Path=", "MDMAN_OCR_MIN_LINES=4")
	t.Setenv("MDMAN_OCR_MODEL", "model")
	check("MDMAN_OCR_MODEL,PATH (python)", "Path=")
	check("", "Path="+bin, "mdman_ocr_model=model")
	check("", "Path="+bin, "KOMDIT_OCR_MODEL=model")
	check("MDMAN_OCR_MODEL", "Path="+bin, "MDMAN_OCR_MODEL=", "KOMDIT_OCR_MODEL=model")
	add("markitdown")
	check("PATH (markitdown),PATH (python)", "Path=", "MDMAN_OCR_MODEL=model")
}

func TestTaskReply(t *testing.T) {
	encode := func(s string) []byte { return []byte(base64.StdEncoding.EncodeToString([]byte(s)) + "\r\n") }
	reply, err := parseTaskReply(encode(`{"Error":"","Registered":true,"State":4,"LastRun":"2026-12-24T09:00:00","LastResult":267009,"Command":"\"C:\\문서\\mdman.exe\"","Directory":"D:\\자료"}`))
	if err != nil {
		t.Fatal(err)
	}
	text := describeTask("task", `c:\문서\MDMan.exe`, reply)
	if !strings.Contains(text, "state=running\n") || !strings.Contains(text, "2026-12-24T09:00:00 result=0x41301\n") || !strings.Contains(text, "자료") || strings.Contains(text, "WARN") {
		t.Fatal(text)
	}
	if text = describeTask("task", `C:\새 폴더\mdman.exe`, reply); !strings.Contains(text, "WARN") {
		t.Fatal(text)
	}
	reply.LastResult = 0x41303
	if text = describeTask("task", "", reply); !strings.Contains(text, "last_run=never\n") {
		t.Fatal(text)
	}
	if text = describeTask("task", "", taskReply{}); text != "not registered\n" {
		t.Fatal(text)
	}
	if _, err = parseTaskReply(encode(`{"Error":"액세스 거부"}`)); err == nil || !strings.Contains(err.Error(), "액세스 거부") {
		t.Fatal(err)
	}
	if _, err = parseTaskReply([]byte("not base64!")); err == nil {
		t.Fatal("invalid reply accepted")
	}
}
