package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"script-manager/internal/commandline"

	"golang.org/x/sys/windows"
)

type Candidate struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Port            int    `json:"port"`
	PID             int    `json:"pid"`
	ListenerPID     int    `json:"listenerPid"`
	Path            string `json:"path"`
	Created         string `json:"created"`
	ListenerCreated string `json:"listenerCreated"`
}

// 只检查当前用户会话的监听进程及其直接父进程。虚拟环境和打包程序
// 常由启动器创建真正的监听进程，停止时需要管理启动器所在的整棵树。
func FindCandidate(id int64, name, command, workDir string, port int) (Candidate, bool) {
	if port <= 0 || IsRunning(id) {
		return Candidate{}, false
	}
	exe, args, err := commandline.Parse(command)
	if err != nil {
		return Candidate{}, false
	}
	path, err := exec.LookPath(commandline.ResolveExecutable(exe, workDir))
	if err != nil {
		return Candidate{}, false
	}
	owner, err := FindPortOwner(port)
	if err != nil || owner == nil {
		return Candidate{}, false
	}
	listener, ok := inspectProcess(owner.PID)
	if !ok {
		return Candidate{}, false
	}
	root := listener
	if parent, ok := inspectProcess(owner.ParentPID); ok && !parent.created.After(listener.created) && parent.matches(path, args) {
		root = parent
	}
	if !root.matches(path, args) {
		return Candidate{}, false
	}
	mu.Lock()
	managed := alreadyManagedLocked(owner.PID, root.pid)
	mu.Unlock()
	if managed {
		return Candidate{}, false
	}
	return Candidate{
		ID: id, Name: name, Port: port, PID: root.pid, ListenerPID: owner.PID, Path: root.path,
		Created: root.created.Format(time.RFC3339Nano), ListenerCreated: listener.created.Format(time.RFC3339Nano),
	}, true
}

func alreadyManagedLocked(listenerPID, rootPID int) bool {
	processes, err := snapshotProcesses()
	if err != nil {
		return true
	}
	for _, st := range states {
		if st.pid > 0 && (processBelongsToTree(listenerPID, st.pid, processes) || processBelongsToTree(st.pid, rootPID, processes)) {
			return true
		}
	}
	return false
}

type processIdentity struct {
	pid     int
	path    string
	args    []string
	created time.Time
}

func (p processIdentity) matches(path string, args []string) bool {
	return strings.EqualFold(filepath.Clean(p.path), filepath.Clean(path)) && slices.Equal(p.args, args)
}

func inspectProcess(pid int) (processIdentity, bool) {
	if pid <= 4 || pid == os.Getpid() {
		return processIdentity{}, false
	}
	var currentSession, session uint32
	if windows.ProcessIdToSessionId(uint32(os.Getpid()), &currentSession) != nil ||
		windows.ProcessIdToSessionId(uint32(pid), &session) != nil || session != currentSession {
		return processIdentity{}, false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return processIdentity{}, false
	}
	defer windows.CloseHandle(h)
	var token windows.Token
	if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token) != nil {
		return processIdentity{}, false
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	me, selfErr := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || selfErr != nil || !me.User.Sid.Equals(user.User.Sid) {
		return processIdentity{}, false
	}
	var created, exited, kernel, cpu windows.Filetime
	if windows.GetProcessTimes(h, &created, &exited, &kernel, &cpu) != nil {
		return processIdentity{}, false
	}
	path := make([]uint16, maxProcessImagePathLength)
	size := uint32(len(path))
	if windows.QueryFullProcessImageName(h, 0, &path[0], &size) != nil {
		return processIdentity{}, false
	}
	// NT 返回 UNICODE_STRING 和内联的命令行，最多 32767 个 UTF-16 字符。
	var buf [65536 + unsafe.Sizeof(windows.NTUnicodeString{})]byte
	var used uint32
	if windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), uint32(len(buf)), &used) != nil {
		return processIdentity{}, false
	}
	_, args, err := commandline.Parse((*windows.NTUnicodeString)(unsafe.Pointer(&buf[0])).String())
	if result, waitErr := windows.WaitForSingleObject(h, 0); err != nil || waitErr != nil || result != uint32(windows.WAIT_TIMEOUT) {
		return processIdentity{}, false
	}
	return processIdentity{pid: pid, path: windows.UTF16ToString(path[:size]), args: args, created: time.Unix(0, created.Nanoseconds())}, true
}

func Adopt(want Candidate, name, command, workDir string, port int, cbs Callbacks) error {
	// 先持有句柄，再核对监听者和创建时间，防止确认期间 PID 被复用。
	process, err := os.FindProcess(want.PID)
	if err != nil {
		return fmt.Errorf("进程已退出或无法访问，请重新扫描")
	}
	current, ok := FindCandidate(want.ID, name, command, workDir, port)
	if !ok || current != want {
		process.Release()
		return fmt.Errorf("服务配置或进程已变化，请重新扫描")
	}
	startedAt, _ := time.Parse(time.RFC3339Nano, current.Created)
	mu.Lock()
	st := ensureStateLocked(want.ID)
	if st.status == StatusStarting || st.process != nil {
		mu.Unlock()
		process.Release()
		return fmt.Errorf("服务已启动或正在启动")
	}
	if alreadyManagedLocked(want.ListenerPID, want.PID) {
		mu.Unlock()
		process.Release()
		return fmt.Errorf("进程已由其他服务管理")
	}
	*st = runtimeState{process: process, pid: process.Pid, startedAt: startedAt, status: StatusRunning}
	snap := snapshotLocked(want.ID, st)
	mu.Unlock()
	emitStatus(cbs, snap)
	appendLog(want.ID, fmt.Sprintf("已接管 PID %d。原进程的标准输出无法接入，重启服务后可查看新日志。", process.Pid), false, cbs)
	go func() {
		state, err := process.Wait()
		code := -1
		if err == nil {
			code = state.ExitCode()
			if code != 0 {
				err = &exec.ExitError{ProcessState: state}
			}
		}
		finishExit(want.ID, process, code, err, cbs)
	}()
	return nil
}
