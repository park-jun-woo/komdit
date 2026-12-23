package index

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func lockWatchWindows(f *os.File) error {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return errWatchRunning
	}
	return err
}

// logonUser returns the current user's SID and the environment a new logon
// would get, without the changes made only in this console.
func windowsLogonUser() (string, []string, error) {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, &token); err != nil {
		return "", nil, err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", nil, err
	}
	env, err := token.Environ(false)
	if err != nil {
		return "", nil, err
	}
	return user.User.Sid.String(), env, nil
}

// The logon environment also avoids a PSModulePath inherited from PowerShell 7,
// which Windows PowerShell cannot load modules from.
func runWindowsTaskScript(body string, logon []string, name, definition string) (taskReply, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return taskReply{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"),
		"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", taskBegin+body+taskEnd)
	cmd.Env = append(append([]string{}, logon...), "MDMAN_TASK_NAME="+name, "MDMAN_TASK_XML="+definition)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return taskReply{}, fmt.Errorf("Task Scheduler: %w", ctx.Err())
	}
	if err != nil {
		return taskReply{}, fmt.Errorf("Task Scheduler: %w", err)
	}
	return parseTaskReply(out)
}

func init() {
	lockFile = lockWatchWindows
	logonUser = windowsLogonUser
	runTaskScript = runWindowsTaskScript
}
