package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

var (
	portMu      sync.Mutex
	usedPorts   = map[int]bool{}
	publishHost = "127.0.0.1"
	portMin     = 18000
	portMax     = 18100
)

func initNetworkConfig() {
	if v := strings.TrimSpace(os.Getenv("NAOKI_NODE_PUBLISH_HOST")); v != "" {
		publishHost = v
	}
	if v := strings.TrimSpace(os.Getenv("NAOKI_NODE_PUBLISH_PORT_MIN")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			portMin = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("NAOKI_NODE_PUBLISH_PORT_MAX")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > portMin {
			portMax = n
		}
	}
}

func jobSubnetOctet(jobID string) int {
	sum := sha256.Sum256([]byte(strings.TrimSpace(jobID)))
	n := int(binary.BigEndian.Uint16(sum[:2])) % 250
	if n < 1 {
		n = 1
	}
	return n
}

func bridgeName(jobID string) string {
	id := sanitizeID(jobID)
	if len(id) > 8 {
		id = id[:8]
	}
	name := "br-n" + id
	if len(name) > 15 {
		name = name[:15]
	}
	return name
}

func ensureJobBridge(ctx context.Context, p *project) error {
	if p.bridge != "" {
		return nil
	}
	p.subnetOctet = jobSubnetOctet(p.jobID)
	p.gateway = fmt.Sprintf("10.57.%d.1", p.subnetOctet)
	p.bridge = bridgeName(p.jobID)
	p.nextGuestHost = 2

	steps := [][]string{
		{"ip", "link", "add", p.bridge, "type", "bridge"},
		{"ip", "addr", "add", p.gateway + "/24", "dev", p.bridge},
		{"ip", "link", "set", p.bridge, "up"},
	}
	for _, args := range steps {
		if err := runCmd(ctx, "sudo", args...); err != nil {
			if strings.Contains(err.Error(), "File exists") ||
				strings.Contains(err.Error(), "exists") {
				continue
			}
			return fmt.Errorf("job bridge: %w", err)
		}
	}
	subnet := fmt.Sprintf("10.57.%d.0/24", p.subnetOctet)
	if err := enableBridgeEgress(ctx, p.bridge, subnet); err != nil {
		return err
	}
	return nil
}

func (p *project) allocGuestIP() string {
	ip := fmt.Sprintf("10.57.%d.%d", p.subnetOctet, p.nextGuestHost)
	p.nextGuestHost++
	return ip
}

func attachTapToBridge(ctx context.Context, tap, bridge string) error {
	steps := [][]string{
		{"ip", "tuntap", "add", tap, "mode", "tap"},
		{"ip", "link", "set", tap, "master", bridge},
		{"ip", "link", "set", tap, "up"},
	}
	for _, args := range steps {
		if err := runCmd(ctx, "sudo", args...); err != nil {
			if strings.Contains(err.Error(), "File exists") {
				continue
			}
			return err
		}
	}
	return nil
}

func enableBridgeEgress(ctx context.Context, bridge, subnet string) error {
	if os.Getenv("NAOKI_MICROVM_DISABLE_GUEST_EGRESS") == "1" {
		return nil
	}
	out, err := exec.CommandContext(ctx, "ip", "route", "show", "default").CombinedOutput()
	if err != nil {
		return fmt.Errorf("default route: %w: %s", err, out)
	}
	fields := strings.Fields(string(out))
	var uplink string
	for i, f := range fields {
		if f == "dev" && i+1 < len(fields) {
			uplink = fields[i+1]
			break
		}
	}
	if uplink == "" {
		return fmt.Errorf("default route uplink not found")
	}
	natRule := []string{
		"iptables", "-t", "nat", "-C", "POSTROUTING", "-s", subnet, "-o", uplink, "-j", "MASQUERADE",
	}
	if err := runCmd(ctx, "sudo", natRule...); err != nil {
		if err := runCmd(ctx, "sudo", "iptables", "-t", "nat", "-A", "POSTROUTING",
			"-s", subnet, "-o", uplink, "-j", "MASQUERADE"); err != nil {
			return err
		}
	}
	// Docker installs a jump to DOCKER-USER/DOCKER-FORWARD at the head of
	// FORWARD. Rules only in FORWARD after that jump never see guest traffic
	// when Docker is installed (Lima/OVH nodes). Prefer DOCKER-USER when present.
	chains := []string{"FORWARD"}
	if iptablesChainExists(ctx, "DOCKER-USER") {
		chains = []string{"DOCKER-USER", "FORWARD"}
	}
	for _, chain := range chains {
		forwardRules := [][]string{
			{"iptables", "-C", chain, "-i", bridge, "-o", uplink, "-j", "ACCEPT"},
			{"iptables", "-C", chain, "-i", uplink, "-o", bridge, "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-j", "ACCEPT"},
		}
		for _, args := range forwardRules {
			if err := runCmd(ctx, "sudo", args...); err != nil {
				// args is: iptables -C <chain> <rule...>; skip the chain name on insert.
				insert := append([]string{"iptables", "-I", chain, "1"}, args[3:]...)
				if err := runCmd(ctx, "sudo", insert...); err != nil {
					return fmt.Errorf("guest egress %s: %w", chain, err)
				}
			}
		}
	}
	return nil
}

func iptablesChainExists(ctx context.Context, chain string) bool {
	return runCmd(ctx, "sudo", "iptables", "-L", chain, "-n") == nil
}

func allocateHostPort() (int, error) {
	portMu.Lock()
	defer portMu.Unlock()
	for port := portMin; port <= portMax; port++ {
		if usedPorts[port] {
			continue
		}
		if !hostPortFree(port) {
			continue
		}
		usedPorts[port] = true
		return port, nil
	}
	return 0, fmt.Errorf("no host ports available in range %d-%d", portMin, portMax)
}

func hostPortFree(port int) bool {
	ln, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

func releaseHostPort(port int) {
	if port <= 0 {
		return
	}
	portMu.Lock()
	delete(usedPorts, port)
	portMu.Unlock()
}

func startPortForward(hostPort int, guestIP string, guestPort int) (*exec.Cmd, error) {
	// Kill any orphan listener left by a previous agent process (reuseaddr).
	killListenersOnPort(hostPort)
	cmd := exec.Command(
		"socat",
		fmt.Sprintf("TCP-LISTEN:%d,fork,reuseaddr,bind=0.0.0.0", hostPort),
		fmt.Sprintf("TCP:%s:%d", guestIP, guestPort),
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		releaseHostPort(hostPort)
		return nil, err
	}
	return cmd, nil
}

func stopPortForward(hostPort int, cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		// Setsid: kill the whole session (socat + forked children).
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Process.Kill()
	}
	killListenersOnPort(hostPort)
	releaseHostPort(hostPort)
}

func killListenersOnPort(port int) {
	if port <= 0 {
		return
	}
	_ = exec.Command("fuser", "-k", fmt.Sprintf("%d/tcp", port)).Run()
}

// reclaimPublishPortRange drops orphan socat/forwards after agent restart.
func reclaimPublishPortRange() {
	for port := portMin; port <= portMax; port++ {
		if !hostPortFree(port) {
			killListenersOnPort(port)
		}
	}
	portMu.Lock()
	usedPorts = map[int]bool{}
	portMu.Unlock()
}

func refreshJobDNS(ctx context.Context, p *project) error {
	if p.bridge == "" || len(p.vms) == 0 {
		return nil
	}
	stopJobDNS(p)
	_ = runCmd(ctx, "sudo", "systemctl", "stop", "dnsmasq")
	// Forward unknown names to upstream DNS so guests can reach package registries
	// (npm, etc.). Service names still win via --address= below. Inbound stays on
	// the job bridge only — this is egress resolution, not opening the host.
	args := []string{
		"dnsmasq",
		"--keep-in-foreground",
		"--bind-interfaces",
		"--except-interface=lo",
		"--interface=" + p.bridge,
		"--listen-address=" + p.gateway,
		"--resolv-file=/etc/resolv.conf",
		"--server=1.1.1.1",
		"--server=8.8.8.8",
		"--port=53",
	}
	for name, vm := range p.vms {
		key := strings.TrimSpace(name)
		if key == "" {
			continue
		}
		args = append(args, fmt.Sprintf("--address=/%s/%s", key, vm.guestIP))
		args = append(args, fmt.Sprintf("--address=/%s.%s.naoki.local/%s", key, sanitizeID(p.jobID), vm.guestIP))
	}
	cmd := exec.CommandContext(ctx, "sudo", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("dnsmasq: %w", err)
	}
	p.dnsmasqPID = cmd.Process.Pid
	return nil
}

func configureGuestResolvers(ctx context.Context, p *project) {
	configureJobHosts(ctx, p)
}

func configureJobHosts(ctx context.Context, p *project) {
	if len(p.vms) == 0 {
		return
	}
	var hosts strings.Builder
	fmt.Fprintf(&hosts, "127.0.0.1 localhost\n::1 localhost ip6-localhost ip6-loopback\n")
	for name, vm := range p.vms {
		key := strings.TrimSpace(name)
		if key == "" {
			continue
		}
		fmt.Fprintf(&hosts, "%s %s\n", vm.guestIP, key)
	}
	// Point guests at public resolvers over NATed egress. Service discovery stays
	// in /etc/hosts (above). Avoid depending on host dnsmasq + UFW INPUT to the
	// bridge gateway — that path dropped guest queries under UFW DROP policy.
	resolv := "nameserver 1.1.1.1\nnameserver 8.8.8.8\n"
	script := fmt.Sprintf(
		"cat > /etc/hosts <<'EOF'\n%sEOF\ncat > /etc/resolv.conf <<'EOF'\n%sEOF\n",
		hosts.String(),
		resolv,
	)
	for _, vm := range p.vms {
		_, _ = guestExec(ctx, vm.guestIP, execReq{
			Command:        []string{"/bin/sh", "-c", script},
			TimeoutSeconds: 30,
		})
	}
}

func stopJobDNS(p *project) {
	if p == nil || p.dnsmasqPID <= 0 {
		return
	}
	proc, err := os.FindProcess(p.dnsmasqPID)
	if err == nil {
		_ = proc.Kill()
	}
	p.dnsmasqPID = 0
}

func teardownVMNetwork(v *vm) {
	for i, hostPort := range v.publishedPorts {
		var cmd *exec.Cmd
		if i < len(v.forwards) {
			cmd = v.forwards[i]
		}
		stopPortForward(hostPort, cmd)
	}
	v.publishedPorts = nil
	v.forwards = nil
	_ = teardownTap(v.tap)
}

func teardownJobBridge(bridge string) {
	if bridge == "" {
		return
	}
	_ = runCmd(context.Background(), "sudo", "ip", "link", "delete", bridge)
}
