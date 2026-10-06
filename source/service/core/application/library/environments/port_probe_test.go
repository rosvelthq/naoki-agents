package environments

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestListeningStateParsesProcTCP(t *testing.T) {
	sh := requireShell(t)
	tcp, tcp6 := writeProcFixtures(t,
		procHeader+procLine("0100007F:0BB8", "0A")+procLine("00000000:1538", "0A")+
			procLine("0100007F:1F90", "0A")+procLine("020011AC:1F90", "0A"),
		procHeader+procLine("00000000000000000000000001000000:0BB9", "0A"),
	)
	tests := []struct {
		port int
		want string
	}{
		{port: 3000, want: "loopback"},
		{port: 3001, want: "loopback"},
		{port: 5432, want: "wildcard"},
		{port: 8080, want: "none"},
	}
	for _, tt := range tests {
		cmd := exec.Command(sh, "-c", ListeningState(tt.port))
		cmd.Env = append(os.Environ(), "NAOKI_PROC_NET_TCP="+tcp, "NAOKI_PROC_NET_TCP6="+tcp6)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("port %d: %v: %s", tt.port, err, out)
		}
		if got := strings.TrimSpace(string(out)); got != tt.want {
			t.Errorf("port %d: got %q want %q", tt.port, got, tt.want)
		}
	}
}

func TestListeningPortsDeduplicatesAndClassifies(t *testing.T) {
	sh := requireShell(t)
	tcp, tcp6 := writeProcFixtures(t,
		procHeader+procLine("0100007F:0BB8", "0A")+procLine("00000000:1538", "0A")+procLine("0100007F:1538", "0A"),
		procHeader+procLine("00000000000000000000000000000000:0BB8", "0A")+procLine("0000000000000000FFFF00000100007F:0BB9", "0A"),
	)
	cmd := exec.Command(sh, "-c", ListeningPorts())
	cmd.Env = append(os.Environ(), "NAOKI_PROC_NET_TCP="+tcp, "NAOKI_PROC_NET_TCP6="+tcp6)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ListeningPorts: %v: %s", err, out)
	}
	if got, want := strings.TrimSpace(string(out)), "5432(wildcard) 3000(wildcard) 3001(loopback)"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestLastLinesScriptUsesOnlyRequestedTail(t *testing.T) {
	sh := requireShell(t)
	path := filepath.Join(t.TempDir(), "run.log")
	var body strings.Builder
	for i := 1; i <= 35; i++ {
		body.WriteString(fmt.Sprintf("line-%d\n", i))
	}
	if err := os.WriteFile(path, []byte(body.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(sh, "-c", lastLinesScript(path, 30)).CombinedOutput()
	if err != nil {
		t.Fatalf("lastLinesScript: %v: %s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 30 || lines[0] != "line-6" || lines[29] != "line-35" {
		t.Fatalf("unexpected tail: len=%d first=%q last=%q", len(lines), lines[0], lines[len(lines)-1])
	}
}

func requireShell(t *testing.T) string {
	t.Helper()
	sh, err := exec.LookPath("/bin/sh")
	if err != nil {
		t.Skip("/bin/sh is unavailable")
	}
	return sh
}

func writeProcFixtures(t *testing.T, tcpBody, tcp6Body string) (string, string) {
	t.Helper()
	tcp := filepath.Join(t.TempDir(), "tcp")
	tcp6 := filepath.Join(t.TempDir(), "tcp6")
	if err := os.WriteFile(tcp, []byte(tcpBody), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tcp6, []byte(tcp6Body), 0o600); err != nil {
		t.Fatal(err)
	}
	return tcp, tcp6
}

const procHeader = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt uid timeout inode\n"

func procLine(local, state string) string {
	return "   0: " + local + " 00000000:0000 " + state + " 00000000:00000000 00:00000000 00000000 1000 0 1\n"
}
