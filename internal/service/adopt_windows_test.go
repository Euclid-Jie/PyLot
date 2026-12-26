package service

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestAdoptLiveListener(t *testing.T) {
	if os.Getenv("PYLOT_TEST_LISTENER") == "1" {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		fmt.Println(ln.Addr().(*net.TCPAddr).Port)
		go func() {
			conn, err := ln.Accept()
			if err == nil {
				defer conn.Close()
				io.Copy(conn, conn)
			}
		}()
		fmt.Scanln()
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestAdoptLiveListener$")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(os.Environ(), "PYLOT_TEST_LISTENER=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	defer in.Close()
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	const id = 78
	defer Forget(id)
	conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	command := fmt.Sprintf(`"%s" %s`, cmd.Path, cmd.Args[1])
	if _, ok := FindCandidate(id, "test", command+" --different", "", port); ok {
		t.Fatal("same port with different arguments matched")
	}
	candidate, ok := FindCandidate(id, "test", command, "", port)
	if !ok || candidate.PID != cmd.Process.Pid {
		t.Fatalf("expected listener %d, got %+v", cmd.Process.Pid, candidate)
	}
	stale := candidate
	stale.Created = "stale"
	if Adopt(stale, "test", command, "", port, Callbacks{}) == nil || IsRunning(id) {
		t.Fatal("accepted a stale process identity")
	}
	if err := Adopt(candidate, "test", command, "", port, Callbacks{}); err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.WriteString(conn, "live"); err != nil {
		t.Fatal(err)
	}
	var reply [4]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil || string(reply[:]) != "live" {
		t.Fatalf("connection lost on adoption: %q, %v", reply, err)
	}
	owner, err := FindPortOwner(port)
	if err != nil || owner == nil || owner.PID != cmd.Process.Pid || SnapshotFor(id).PID != cmd.Process.Pid {
		t.Fatalf("listener changed on adoption: %+v, %v", owner, err)
	}
	if err := Adopt(candidate, "test", command, "", port, Callbacks{}); err == nil {
		t.Fatal("duplicate adoption succeeded")
	}
	in.Close()
	if err := WaitStopped(id, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if snap := SnapshotFor(id); snap.Status != StatusExited || snap.Running || snap.PID != 0 {
		t.Fatalf("unexpected exit state %+v", snap)
	}
}
