package service

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"script-manager/internal/commandline"
	"script-manager/internal/processutil"
)

const (
	StatusStopped      = "stopped"
	StatusStarting     = "starting"
	StatusRunning      = "running"
	StatusStopping     = "stopping"
	StatusExited       = "exited"
	StatusFailed       = "failed"
	StatusPortConflict = "port_conflict"

	maxLogLines = 1000
)

type LogEntry struct {
	ID        int64  `json:"id"`
	Line      string `json:"line"`
	IsError   bool   `json:"isError"`
	Timestamp string `json:"timestamp"`
}

type Snapshot struct {
	ID        int64  `json:"id"`
	Status    string `json:"status"`
	Running   bool   `json:"running"`
	PID       int    `json:"pid"`
	StartedAt string `json:"started_at"`
	StoppedAt string `json:"stopped_at"`
	ExitCode  int    `json:"exit_code"`
	LastError string `json:"last_error"`
}

type Callbacks struct {
	OnLog    func(LogEntry)
	OnStatus func(Snapshot)
}

type lineWriter struct {
	buf    bytes.Buffer
	onLine func(string)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf.Write(p)
	for {
		b := w.buf.Bytes()
		idx := bytes.IndexByte(b, '\n')
		if idx < 0 {
			break
		}
		line := string(b[:idx])
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		w.onLine(line)
		w.buf.Next(idx + 1)
	}
	return len(p), nil
}

func (w *lineWriter) Flush() {
	if w.buf.Len() == 0 {
		return
	}
	line := strings.TrimSuffix(w.buf.String(), "\r")
	w.buf.Reset()
	if line != "" {
		w.onLine(line)
	}
}

type runtimeState struct {
	process       *os.Process
	status        string
	pid           int
	startedAt     time.Time
	stoppedAt     time.Time
	exitCode      int
	lastError     string
	stopRequested bool
	logs          []LogEntry
}

var (
	mu     sync.Mutex
	states = map[int64]*runtimeState{}
)

func Start(id int64, command, workDir string, port int, cbs Callbacks) error {
	mu.Lock()
	st := ensureStateLocked(id)
	if st.status == StatusStarting {
		mu.Unlock()
		return nil
	}
	if st.process != nil {
		snap := snapshotLocked(id, st)
		mu.Unlock()
		emitStatus(cbs, snap)
		return fmt.Errorf("service is already running")
	}
	st.status = StatusStarting
	st.pid = 0
	st.startedAt = time.Time{}
	st.stoppedAt = time.Time{}
	st.exitCode = 0
	st.lastError = ""
	st.stopRequested = false
	st.logs = nil
	snap := snapshotLocked(id, st)
	mu.Unlock()
	emitStatus(cbs, snap)

	if port > 0 {
		owner, err := FindPortOwner(port)
		if err != nil {
			emitStatus(cbs, failStart(id, StatusFailed, err))
			return err
		}
		if owner != nil {
			err := fmt.Errorf("端口 %d 已被 PID %d (%s) 占用，本次未启动", port, owner.PID, owner.ProcessName)
			emitStatus(cbs, failStart(id, StatusPortConflict, err))
			return err
		}
	}

	exe, args, err := commandline.Parse(command)
	if err != nil {
		snap = failStart(id, StatusFailed, err)
		emitStatus(cbs, snap)
		return err
	}

	exe = commandline.ResolveExecutable(exe, workDir)
	cmd := exec.Command(exe, args...)
	if workDir != "" {
		cmd.Dir = workDir
	}
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8")

	var stdoutWriter, stderrWriter *lineWriter
	stdoutWriter = &lineWriter{onLine: func(line string) { appendLog(id, line, false, cbs) }}
	stderrWriter = &lineWriter{onLine: func(line string) { appendLog(id, line, true, cbs) }}
	cmd.Stdout = stdoutWriter
	cmd.Stderr = stderrWriter

	closeJob, err := startInJob(cmd)
	if err != nil {
		snap = failStart(id, StatusFailed, err)
		emitStatus(cbs, snap)
		return err
	}

	mu.Lock()
	st = ensureStateLocked(id)
	st.process = cmd.Process
	st.status = StatusRunning
	st.pid = cmd.Process.Pid
	st.startedAt = time.Now()
	snap = snapshotLocked(id, st)
	mu.Unlock()
	emitStatus(cbs, snap)

	go func() {
		defer closeJob()
		waitForExit(id, cmd, stdoutWriter, stderrWriter, cbs)
	}()
	return nil
}

func Stop(id int64) (Snapshot, error) {
	mu.Lock()
	st := ensureStateLocked(id)
	if st.process == nil {
		st.status = StatusStopped
		st.pid = 0
		st.stopRequested = false
		snap := snapshotLocked(id, st)
		mu.Unlock()
		return snap, nil
	}

	process := st.process
	st.status = StatusStopping
	st.stopRequested = true
	snap := snapshotLocked(id, st)
	mu.Unlock()

	err := processutil.KillTree(process.Pid)
	if err != nil {
		mu.Lock()
		if st.process == process {
			st.status = StatusRunning
			st.stopRequested = false
			st.lastError = err.Error()
		}
		snap = snapshotLocked(id, st)
		mu.Unlock()
	}
	return snap, err
}

func SnapshotFor(id int64) Snapshot {
	mu.Lock()
	defer mu.Unlock()
	return snapshotLocked(id, ensureStateLocked(id))
}

func Logs(id int64) []LogEntry {
	mu.Lock()
	defer mu.Unlock()
	st := ensureStateLocked(id)
	out := make([]LogEntry, len(st.logs))
	copy(out, st.logs)
	return out
}

func ClearLogs(id int64) {
	mu.Lock()
	ensureStateLocked(id).logs = nil
	mu.Unlock()
}

func IsRunning(id int64) bool {
	mu.Lock()
	defer mu.Unlock()
	return ensureStateLocked(id).process != nil
}

func WaitStopped(id int64, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		if !IsRunning(id) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("service did not stop within %s", timeout)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func Forget(id int64) {
	mu.Lock()
	delete(states, id)
	mu.Unlock()
}

func StopAll() {
	mu.Lock()
	ids := make([]int64, 0, len(states))
	for id, st := range states {
		if st.process != nil {
			ids = append(ids, id)
		}
	}
	mu.Unlock()
	// 并发停止所有服务
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(serviceID int64) {
			defer wg.Done()
			_, _ = Stop(serviceID)
		}(id)
	}
	wg.Wait()
}

func waitForExit(id int64, cmd *exec.Cmd, stdoutWriter, stderrWriter *lineWriter, cbs Callbacks) {
	err := cmd.Wait()
	stdoutWriter.Flush()
	stderrWriter.Flush()
	finishExit(id, cmd.Process, processExitCode(cmd, err), err, cbs)
}

func finishExit(id int64, process *os.Process, code int, err error, cbs Callbacks) {
	mu.Lock()
	st, ok := states[id]
	if !ok || st.process != process {
		mu.Unlock()
		return
	}

	st.process = nil
	st.pid = 0
	st.stoppedAt = time.Now()
	st.exitCode = code
	switch {
	case st.stopRequested:
		st.status = StatusStopped
		st.lastError = ""
	case err != nil:
		st.status = StatusFailed
		st.lastError = err.Error()
	default:
		st.status = StatusExited
		st.lastError = ""
	}
	st.stopRequested = false
	snap := snapshotLocked(id, st)
	mu.Unlock()

	emitStatus(cbs, snap)
}

func failStart(id int64, status string, err error) Snapshot {
	mu.Lock()
	defer mu.Unlock()
	st := ensureStateLocked(id)
	st.process = nil
	st.status = status
	st.pid = 0
	st.stoppedAt = time.Now()
	st.exitCode = -1
	st.lastError = err.Error()
	st.stopRequested = false
	return snapshotLocked(id, st)
}

func appendLog(id int64, line string, isError bool, cbs Callbacks) {
	entry := LogEntry{
		ID:        id,
		Line:      line,
		IsError:   isError,
		Timestamp: time.Now().Format("15:04:05"),
	}

	mu.Lock()
	st := ensureStateLocked(id)
	st.logs = append(st.logs, entry)
	if len(st.logs) > maxLogLines {
		st.logs = st.logs[len(st.logs)-maxLogLines:]
	}
	mu.Unlock()

	if cbs.OnLog != nil {
		cbs.OnLog(entry)
	}
}

func ensureStateLocked(id int64) *runtimeState {
	st, ok := states[id]
	if !ok {
		st = &runtimeState{status: StatusStopped}
		states[id] = st
	}
	return st
}

func snapshotLocked(id int64, st *runtimeState) Snapshot {
	return Snapshot{
		ID:        id,
		Status:    st.status,
		Running:   st.process != nil,
		PID:       st.pid,
		StartedAt: formatTime(st.startedAt),
		StoppedAt: formatTime(st.stoppedAt),
		ExitCode:  st.exitCode,
		LastError: st.lastError,
	}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

func processExitCode(cmd *exec.Cmd, err error) int {
	if cmd.ProcessState != nil {
		return cmd.ProcessState.ExitCode()
	}
	if err != nil {
		return -1
	}
	return 0
}

func emitStatus(cbs Callbacks, snap Snapshot) {
	if cbs.OnStatus != nil {
		cbs.OnStatus(snap)
	}
}
