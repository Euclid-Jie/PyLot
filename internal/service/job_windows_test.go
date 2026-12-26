package service

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestPortConflictIsVisible(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	const id = 77
	defer Forget(id)
	port := listener.Addr().(*net.TCPAddr).Port
	var reported Snapshot
	err = Start(id, "", "", port, Callbacks{OnStatus: func(s Snapshot) { reported = s }})
	if err == nil || reported.Status != StatusPortConflict || reported.Running || reported.PID != 0 {
		t.Fatalf("unexpected conflict result: %+v, %v", reported, err)
	}
	if SnapshotFor(id) != reported || !strings.Contains(reported.LastError, fmt.Sprintf("端口 %d 已被 PID %d", port, os.Getpid())) {
		t.Fatalf("conflict details missing: %+v", reported)
	}
}

func TestServiceJobOwnsBatchChildren(t *testing.T) {
	if os.Getenv("PYLOT_TEST_JOB_CHILD") == "1" {
		fmt.Println(os.Getpid())
		time.Sleep(15 * time.Second)
		return
	}
	batch := filepath.Join(t.TempDir(), "launch.cmd")
	if err := os.WriteFile(batch, []byte("@echo off\r\n\"%PYLOT_TEST_EXE%\" -test.run=^TestServiceJobOwnsBatchChildren$\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(batch)
	cmd.Env = append(os.Environ(), "PYLOT_TEST_JOB_CHILD=1", "PYLOT_TEST_EXE="+os.Args[0])
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	closeJob, err := startInJob(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	defer func() {
		if closeJob != nil {
			closeJob()
		}
	}()
	line, err := bufio.NewReader(output).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	child, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(child)
	closeJob()
	closeJob = nil
	if result, err := windows.WaitForSingleObject(child, 3000); err != nil || result != windows.WAIT_OBJECT_0 {
		t.Fatalf("batch child still running after closing job: result=%d, err=%v", result, err)
	}
}
