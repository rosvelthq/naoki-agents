package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

// A serving dnsmasq is accepted as soon as it outlives the early-exit window,
// instead of every project boot paying the whole grace.
func TestStayedUpServingReturnsOnceServing(t *testing.T) {
	cmd := exec.Command("sleep", "5")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	start := time.Now()
	if err := stayedUpServing(cmd, dnsStartGrace, func() bool { return true }); err != nil {
		t.Fatalf("stayedUpServing rejected a live process: %v", err)
	}
	if took := time.Since(start); took < dnsMinAlive || took > dnsStartGrace/2 {
		t.Fatalf("returned after %v, want between %v and %v", took, dnsMinAlive, dnsStartGrace/2)
	}
}

// Another process already answering on the gateway must not mask our dnsmasq
// dying on bind.
func TestStayedUpServingStillCatchesEarlyExit(t *testing.T) {
	cmd := exec.Command("sh", "-c", "exit 2")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := stayedUpServing(cmd, dnsStartGrace, func() bool { return true }); err == nil || !strings.Contains(err.Error(), "exit status 2") {
		t.Fatalf("err = %v, want the exit status", err)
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

// TestDNSBridgeNamesOnlyProjectServers: the orphan sweep kills by bridge, so
// it must recognise a project dnsmasq and nothing else -- not the sudo that
// launched it, not a host dnsmasq, not another program with the same flag.
func TestDNSBridgeNamesOnlyProjectServers(t *testing.T) {
	nul := "\x00"
	cmd := func(args ...string) string { return strings.Join(args, nul) + nul }
	cases := []struct {
		name    string
		cmdline string
		want    string
		ok      bool
	}{
		{"project dnsmasq", cmd("/usr/sbin/dnsmasq", "--keep-in-foreground", "--interface=br-n921a3e7032", "--listen-address=10.57.152.1"), "br-n921a3e7032", true},
		{"sudo launcher", cmd("sudo", "dnsmasq", "--interface=br-n921a3e7032"), "", false},
		{"host dnsmasq", cmd("/usr/sbin/dnsmasq", "--interface=eth0"), "", false},
		{"not dnsmasq", cmd("/usr/bin/socat", "--interface=br-n921a3e7032"), "", false},
	}
	for _, tc := range cases {
		got, ok := dnsBridge(tc.cmdline)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: dnsBridge = (%q, %v), want (%q, %v)", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

// TestFindDNSOutsideKeepsLiveBridges runs a fake dnsmasq per bridge -- a shell
// whose argv[0] is named dnsmasq -- and checks that only the one whose bridge
// was not kept is selected.
func TestFindDNSOutsideKeepsLiveBridges(t *testing.T) {
	if _, err := os.Stat("/proc/self/cmdline"); err != nil {
		t.Skip("no /proc on this platform")
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh binary")
	}
	start := func(bridge string) int {
		c := &exec.Cmd{
			Path: sh,
			Args: []string{"/usr/sbin/dnsmasq", "-c", "while :; do sleep 1; done", "--interface=" + bridge},
		}
		if err := c.Start(); err != nil {
			t.Fatalf("start fake dnsmasq: %v", err)
		}
		t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
		return c.Process.Pid
	}
	live := start("br-ntestlive")
	orphan := start("br-ntestorphan")

	got := findDNSOutside(map[string]struct{}{"br-ntestlive": {}})
	defer func() {
		for _, p := range got {
			p.release()
		}
	}()
	has := func(pid int) bool {
		for _, p := range got {
			if p.pid == pid {
				return true
			}
		}
		return false
	}
	if !has(orphan) {
		t.Errorf("orphan dnsmasq %d not selected; got %v", orphan, got)
	}
	if has(live) {
		t.Errorf("dnsmasq %d on a kept bridge was selected", live)
	}
}

// pidAlive asks the OS, because reconcile.go's processAlive takes an int and this
// test only ever has the pid the shell printed.
func pidAlive(t *testing.T, pid string) bool {
	t.Helper()
	return exec.Command("kill", "-0", pid).Run() == nil
}

// Concurrent project DNS servers must not race on dnsmasq's default pid file.
func TestProjectDNSDisablesSharedPidFile(t *testing.T) {
	dir := t.TempDir()
	trace := filepath.Join(dir, "commands")
	t.Setenv("DNS_TRACE", trace)
	writeTestFile(t, filepath.Join(dir, "sudo"), "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$DNS_TRACE\"\ncase \"$1\" in dnsmasq) exec sleep 5 ;; esac\n", 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	p := &project{jobID: "dns-pid", bridge: "br-nab12", gateway: "127.0.0.1", vms: map[string]*vm{"web": {podIP: "10.57.1.2"}}}
	if err := refreshJobDNS(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stopJobDNS(p) })
	raw, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "dnsmasq ") {
			if !slices.Contains(strings.Fields(line), "--pid-file=") {
				t.Fatalf("dnsmasq without --pid-file=: %s", line)
			}
			return
		}
	}
	t.Fatalf("no dnsmasq started:\n%s", raw)
}
