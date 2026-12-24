package index

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var errWatchRunning = errors.New("mdman watch is already running for this index")
var errFileLocked = errors.New("locked by another process")
var errWindowsOnly = errors.New("watch --install, --uninstall and --status are only available on Windows")

// lockFile fails with errFileLocked instead of waiting.
var lockFile func(*os.File) error
var logonUser = func() (string, []string, error) { return "", nil, errWindowsOnly }
var runTaskScript = func(string, []string, string, string) (taskReply, error) { return taskReply{}, errWindowsOnly }

// lockWatch holds one watch per index, however it was started.
func lockWatch(dir string) (*os.File, error) {
	return lockHome(dir, "watch.lock", errWatchRunning)
}

// lockWriter holds one command that changes the index. A sync commits document
// by document and holds no lock of the database in between, so without this one
// a second command could get in there and make the running sync fail.
func lockWriter(dir string) (*os.File, error) {
	return lockHome(dir, "sync.lock", errIndexBusy)
}

// lockHome returns held when another process has the lock. The OS drops it when
// the process ends, so a crash leaves nothing to clean up.
func lockHome(dir, name string, held error) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err = lockFile(f); err != nil {
		f.Close()
		if errors.Is(err, errFileLocked) {
			err = held
		}
		return nil, err
	}
	return f, nil
}

// taskReply is what the scheduler script reports back.
type taskReply struct {
	Error      string
	Registered bool
	State      int
	LastRun    string
	LastResult int64
	Command    string
	Directory  string
}

// The scripts are constants. Names, paths and the task definition reach them
// only through environment variables, so no input is ever parsed as code.
const taskBegin = `
$ErrorActionPreference = 'Stop'
$out = @{ Error = '' }
try {
  $name = $env:MDMAN_TASK_NAME
  $service = New-Object -ComObject Schedule.Service
  $service.Connect()
  $folder = $service.GetFolder('\')
  $task = $null
  foreach ($item in $folder.GetTasks(1)) { if ($item.Name -eq $name) { $task = $item } }
  $out.Registered = [bool]$task
`

// 6 creates or updates the task, 3 uses the interactive logon token.
const taskInstall = `
  [void]$folder.RegisterTask($name, $env:MDMAN_TASK_XML, 6, $null, $null, 3)
`

// 4 is the running state.
const taskUninstall = `
  if ($task) {
    if ($task.State -eq 4) { $task.Stop(0) }
    $folder.DeleteTask($name, 0)
  }
`
const taskStatus = `
  if ($task) {
    $action = $task.Definition.Actions.Item(1)
    $out.State = [int]$task.State
    $out.LastRun = $task.LastRunTime.ToString('s')
    $out.LastResult = [int64]$task.LastTaskResult
    $out.Command = [string]$action.Path
    $out.Directory = [string]$action.WorkingDirectory
  }
`

// Base64 keeps Korean text intact whatever the console code page is.
const taskEnd = `
} catch {
  $out.Error = [string]$_.Exception.Message
}
[Console]::Out.Write([Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes((ConvertTo-Json $out -Compress))))
`

func parseTaskReply(raw []byte) (taskReply, error) {
	var reply taskReply
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err == nil {
		err = json.Unmarshal(data, &reply)
	}
	if err != nil {
		return reply, fmt.Errorf("invalid Task Scheduler response: %w", err)
	}
	if reply.Error != "" {
		return reply, fmt.Errorf("Task Scheduler: %s", reply.Error)
	}
	return reply, nil
}

// watchTaskName gives each user and index its own task.
func watchTaskName(sid, dir string) string {
	sum := sha256.Sum256([]byte(sid + "\n" + strings.ToLower(dir)))
	return fmt.Sprintf("MDMan-watch-%x", sum[:16])
}

// RestartOnFailure may ignore a process that started and exited later, so
// the trigger also repeats. IgnoreNew drops repeats while watch is running.
const watchTaskFormat = `<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>MDMan watch: %[3]s</Description></RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Repetition><Interval>PT5M</Interval><StopAtDurationEnd>false</StopAtDurationEnd></Repetition>
      <UserId>%[1]s</UserId>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>%[1]s</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <StartWhenAvailable>true</StartWhenAvailable>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <RestartOnFailure><Interval>PT1M</Interval><Count>3</Count></RestartOnFailure>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>"%[2]s"</Command>
      <Arguments>watch</Arguments>
      <WorkingDirectory>%[3]s</WorkingDirectory>
    </Exec>
  </Actions>
</Task>`

func watchTaskXML(sid, exe, dir string) (string, error) {
	values := []any{sid, exe, dir}
	for i, v := range values {
		s := v.(string)
		// Task Scheduler expands %NAME% and $(Arg0) and has no escape for them.
		if strings.Contains(s, "%") || strings.Contains(s, "$(") {
			return "", fmt.Errorf("Task Scheduler cannot use a path containing %% or $(: %q", s)
		}
		var b bytes.Buffer
		if err := xml.EscapeText(&b, []byte(s)); err != nil {
			return "", err
		}
		values[i] = b.String()
	}
	return fmt.Sprintf(watchTaskFormat, values...), nil
}

func lookupIn(env []string, name string) (string, bool) {
	for _, entry := range env {
		if key, value, ok := strings.Cut(entry, "="); ok && strings.EqualFold(key, name) {
			return value, true
		}
	}
	return "", false
}

// findProgram resolves name the way exec.Command would under another PATH.
func findProgram(name, path string) string {
	old, ok := os.LookupEnv("PATH")
	defer func() {
		if ok {
			_ = os.Setenv("PATH", old)
		} else {
			_ = os.Unsetenv("PATH")
		}
	}()
	if os.Setenv("PATH", path) != nil {
		return ""
	}
	found, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return found
}

// logonDifferences lists what this session has but a new logon would not.
// Losing a model setting would retire the existing image copies.
func logonDifferences(logon []string) []string {
	var names []string
	for _, name := range []string{"OCR_MODEL", "IMAGE_MODEL", "OCR_MIN_LINES", "IMAGE_PARALLEL"} {
		value, ok := lookupIn(logon, "MDMAN_"+name)
		if !ok {
			value, _ = lookupIn(logon, "KOMDIT_"+name)
		}
		if value != setting(name) {
			names = append(names, "MDMAN_"+name)
		}
	}
	programs := []string{"unhwp", "markitdown"}
	if setting("OCR_MODEL") != "" || setting("IMAGE_MODEL") != "" {
		programs = append(programs, "python")
	}
	path, _ := lookupIn(logon, "PATH")
	for _, name := range programs {
		if !strings.EqualFold(findProgram(name, os.Getenv("PATH")), findProgram(name, path)) {
			names = append(names, "PATH ("+name+")")
		}
	}
	return names
}

func watchDirectory() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(dir)
}

func installWatch() error {
	home, err := indexHome()
	if err != nil {
		return err
	}
	if _, err = os.Stat(filepath.Join(home, "index.db")); err != nil {
		return fmt.Errorf("run mdman init in this folder first: %w", err)
	}
	if err = refuseForeign(home); err != nil {
		return err
	}
	dir, err := watchDirectory()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	sid, logon, err := logonUser()
	if err != nil {
		return err
	}
	if names := logonDifferences(logon); len(names) > 0 {
		return fmt.Errorf("not registered: %s would differ after logon. Save the values as Windows user environment variables, or clear them here, then retry", strings.Join(names, ", "))
	}
	definition, err := watchTaskXML(sid, exe, dir)
	if err != nil {
		return err
	}
	name := watchTaskName(sid, dir)
	if _, err = runTaskScript(taskInstall, logon, name, definition); err != nil {
		return err
	}
	fmt.Printf("registered %s\nstarts at next logon in %s\n", name, dir)
	return nil
}

// uninstallWatch needs no index, so a task can be removed after its index is.
func uninstallWatch() error {
	dir, err := watchDirectory()
	if err != nil {
		return err
	}
	sid, logon, err := logonUser()
	if err != nil {
		return err
	}
	name := watchTaskName(sid, dir)
	reply, err := runTaskScript(taskUninstall, logon, name, "")
	if err != nil {
		return err
	}
	if !reply.Registered {
		fmt.Println("not registered")
		return nil
	}
	fmt.Println("unregistered", name)
	return nil
}

func showWatch() error {
	dir, err := watchDirectory()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	sid, logon, err := logonUser()
	if err != nil {
		return err
	}
	name := watchTaskName(sid, dir)
	reply, err := runTaskScript(taskStatus, logon, name, "")
	if err != nil {
		return err
	}
	fmt.Print(describeTask(name, exe, reply))
	return nil
}

func describeTask(name, exe string, reply taskReply) string {
	if !reply.Registered {
		return "not registered\n"
	}
	state, ok := map[int]string{1: "disabled", 2: "queued", 3: "ready", 4: "running"}[reply.State]
	if !ok {
		state = "unknown"
	}
	last := fmt.Sprintf("%s result=0x%X", reply.LastRun, uint32(reply.LastResult))
	if uint32(reply.LastResult) == 0x41303 { // SCHED_S_TASK_HAS_NOT_RUN
		last = "never"
	}
	command := strings.Trim(reply.Command, `"`)
	text := fmt.Sprintf("registered %s\nstate=%s\nlast_run=%s\ncommand=%q\ndirectory=%q\n", name, state, last, command, reply.Directory)
	if !strings.EqualFold(command, exe) {
		text += fmt.Sprintf("WARN: this mdman is %q; run mdman watch --install again to use it\n", exe)
	}
	return text
}
