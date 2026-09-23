package main

import (
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestStayedUpCatchesAServerThatDied is the half of the DNS start that was
// missing. exec.Cmd.Start() succeeds for a process that is about to fail, and
// dnsmasq fails in about two milliseconds when the gateway address is taken.
// Without this check the node recorded a pid and told the client "running".
func TestStayedUpCatchesAServerThatDied(t *testing.T) {
	cmd := exec.Command("sh", "-c", "exit 2")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	err := stayedUp(cmd, dnsStartGrace)
	if err == nil {
		t.Fatal("stayedUp accepted a process that had already exited")
	}
	if !strings.Contains(err.Error(), "exit status 2") {
		t.Errorf("error = %v, want it to carry the exit status the server failed with", err)
	}
}

// TestStayedUpAcceptsAServerThatKeepsRunning is the other half: a check that
// fails everything would only trade one broken provision for another.
func TestStayedUpAcceptsAServerThatKeepsRunning(t *testing.T) {
	cmd := exec.Command("sleep", "5")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	// No Wait here: stayedUp owns it, and a second concurrent Wait on the same
	// Cmd is a data race -- which is how this comment got written.
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	if err := stayedUp(cmd, 100*time.Millisecond); err != nil {
		t.Fatalf("stayedUp rejected a live process: %v", err)
	}
}

// TestKillingTheGroupReachesTheChild is the leak. dnsmasq runs as a child of
// sudo inside the session sudo leads, so killing the recorded pid -- sudo's --
// leaves dnsmasq holding the project's gateway. This reproduces that shape with
// a shell in place of sudo and a sleep in place of dnsmasq.
func TestKillingTheGroupReachesTheChild(t *testing.T) {
	// The shell execs nothing: it starts a child and waits, exactly as sudo does.
	cmd := exec.Command("sh", "-c", "sleep 30 & echo $!; wait")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	leader := cmd.Process.Pid

	buf := make([]byte, 32)
	n, _ := out.Read(buf)
	childPID := strings.TrimSpace(string(buf[:n]))
	if childPID == "" {
		t.Fatal("the child never reported its pid")
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-leader, syscall.SIGKILL)
		_ = cmd.Wait()
	})

	// What the old code did: kill the leader only.
	if err := syscall.Kill(leader, syscall.SIGKILL); err != nil {
		t.Fatalf("kill leader: %v", err)
	}
	_ = cmd.Wait()
	if !pidAlive(t, childPID) {
		t.Skip("this platform reaped the child with its leader, so the leak this test describes cannot be shown here")
	}

	// What it does now: kill the group.
	if err := syscall.Kill(-leader, syscall.SIGKILL); err != nil {
		t.Fatalf("kill group: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for pidAlive(t, childPID) {
		if time.Now().After(deadline) {
			t.Fatal("the child survived a group kill, so the orphan would still hold the gateway")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestIsDNSCmdlineMatchesOneArgument: the gateway also appears inside
// --address=/name/<ip> arguments, so a substring search over the whole cmdline
// would match a dnsmasq that is not listening on that gateway at all.
func TestIsDNSCmdlineMatchesOneArgument(t *testing.T) {
	nul := "\x00"
	listening := strings.Join([]string{
		"/usr/sbin/dnsmasq", "--keep-in-foreground", "--interface=br-nab12",
		"--listen-address=10.57.31.1", "--address=/probe/10.57.31.2",
	}, nul) + nul
	elsewhere := strings.Join([]string{
		"/usr/sbin/dnsmasq", "--listen-address=10.57.99.1", "--address=/probe/10.57.31.1",
	}, nul) + nul
	notDNS := strings.Join([]string{"/usr/bin/socat", "--listen-address=10.57.31.1"}, nul) + nul

	want := "--listen-address=10.57.31.1"
	if !isDNSCmdline(listening, want) {
		t.Error("did not recognise the dnsmasq that is listening on the gateway")
	}
	if isDNSCmdline(elsewhere, want) {
		t.Error("matched a dnsmasq that only mentions the gateway as a host record")
	}
	if isDNSCmdline(notDNS, want) {
		t.Error("matched a process that is not dnsmasq")
	}
}

// pidAlive asks the OS, because reconcile.go's processAlive takes an int and this
// test only ever has the pid the shell printed.
func pidAlive(t *testing.T, pid string) bool {
	t.Helper()
	return exec.Command("kill", "-0", pid).Run() == nil
}
