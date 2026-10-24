package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"naokiagents/services/ecosystem"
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

// subnetPrefix is the /16 every project's /24 is carved out of. Each node
// allocates octets from its own in-memory view, so two nodes on one host must
// not share a prefix: they would hand out the same 10.x.N.0/24 to different
// bridges and the second `ip addr add` loses.
func subnetPrefix() string {
	if v := strings.TrimSpace(os.Getenv("NAOKI_METALNODE_SUBNET_PREFIX")); v != "" {
		return strings.TrimSuffix(v, ".") + "."
	}
	return "10.57."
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
	sum := sha256.Sum256([]byte(strings.TrimSpace(jobID)))
	return fmt.Sprintf("%s%x", instanceBridgePrefix(), sum[:5])
}

func ensureJobBridge(ctx context.Context, p *project) error {
	defer startPhase(ctx, "network-bridge")()
	if p.bridge != "" {
		return nil
	}
	if p.subnetOctet <= 0 || p.subnetOctet > 250 {
		return fmt.Errorf("job subnet not allocated")
	}
	// No bridge comes up without the guest firewall in front of it.
	if err := ensureGuestFirewall(ctx, false); err != nil {
		return err
	}
	p.gateway = fmt.Sprintf("%s%d.1", subnetPrefix(), p.subnetOctet)
	p.bridge = bridgeName(p.jobID)
	p.nextPodHost = 2

	steps := [][]string{
		{"ip", "link", "add", p.bridge, "type", "bridge"},
		// Guests get IPv4 only, and the guest chains are iptables only. With no
		// IPv6 address on the bridge, the host is unreachable from guests over
		// link-local IPv6 whatever the host's ip6tables policy is.
		{"sysctl", "-q", "-w", "net.ipv6.conf." + p.bridge + ".disable_ipv6=1"},
		{"ip", "addr", "add", p.gateway + "/24", "dev", p.bridge},
		{"ip", "link", "set", p.bridge, "up"},
	}
	for _, args := range steps {
		if err := runCmd(ctx, "sudo", args...); err != nil {
			if strings.Contains(err.Error(), "File exists") ||
				strings.Contains(err.Error(), "exists") {
				continue
			}
			// A kernel without IPv6 has no such key and nothing to disable.
			if args[0] == "sysctl" && strings.Contains(err.Error(), "cannot stat") {
				continue
			}
			return fmt.Errorf("job bridge: %w", err)
		}
	}
	subnet := fmt.Sprintf("%s%d.0/24", subnetPrefix(), p.subnetOctet)
	egressDone := startPhase(ctx, "network-iptables")
	defer egressDone()
	if err := enableBridgeEgress(ctx, p.bridge, subnet); err != nil {
		return err
	}
	return nil
}

func (p *project) allocPodIP() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	ip := fmt.Sprintf("%s%d.%d", subnetPrefix(), p.subnetOctet, p.nextPodHost)
	p.nextPodHost++
	return ip
}

func attachTapToBridge(ctx context.Context, tap, bridge string) error {
	steps := [][]string{
		{"ip", "tuntap", "add", tap, "mode", "tap"},
		tapBridgeArgs(tap, bridge),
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

// The jailed VMM has no CAP_NET_ADMIN: TUNSETIFF must authorize its UID.
func attachOwnedTapToBridge(ctx context.Context, tap, bridge string, uid int) error {
	// Do not accept or delete an existing TAP with an unknown owner.
	if err := runCmd(ctx, "sudo", "ip", "tuntap", "add", tap, "mode", "tap", "user", strconv.Itoa(uid)); err != nil {
		return err
	}
	steps := [][]string{
		tapBridgeArgs(tap, bridge),
		{"ip", "link", "set", tap, "up"},
	}
	for _, args := range steps {
		if err := runCmd(ctx, "sudo", args...); err != nil {
			_ = teardownTap(tap)
			return err
		}
	}
	return nil
}

// An empty bridge leaves the carrier up but the TAP isolated during import.
func tapBridgeArgs(tap, bridge string) []string {
	if bridge == "" {
		return []string{"ip", "link", "set", tap, "nomaster"}
	}
	return []string{"ip", "link", "set", tap, "master", bridge}
}
func connectTapToBridge(ctx context.Context, tap, bridge string) error {
	return runCmd(ctx, "sudo", tapBridgeArgs(tap, bridge)...)
}

func enableBridgeEgress(ctx context.Context, bridge, subnet string) error {
	if os.Getenv("NAOKI_METALNODE_DISABLE_POD_EGRESS") == "1" {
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
	// FORWARD. Rules only in FORWARD after that jump never see Pod traffic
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
					return fmt.Errorf("pod egress %s: %w", chain, err)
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

// publishListenBacklog is the socat TCP-LISTEN backlog. socat's default is 5,
// which SYN-floods / drops under Vite/Next preview fan-out (many parallel
// asset + HMR + bootstrap connections) and leaves the product iframe blank
// while the guest app is already ready. Match a typical somaxconn floor.
const publishListenBacklog = 4096

func socatPublishListenArg(hostPort int) string {
	return fmt.Sprintf(
		"TCP-LISTEN:%d,fork,reuseaddr,backlog=%d,bind=%s",
		hostPort,
		publishListenBacklog,
		publishHost,
	)
}

func startPortForward(hostPort int, podIP string, podPort int) (*exec.Cmd, error) {
	if podPort < 1 || podPort > 65535 || podPort == nkpodPort {
		return nil, fmt.Errorf("invalid application port %d", podPort)
	}
	// Kill any orphan listener left by a previous agent process (reuseaddr).
	killListenersOnPort(hostPort)
	cmd := exec.Command(
		"socat",
		socatPublishListenArg(hostPort),
		fmt.Sprintf("TCP:%s:%d", podIP, podPort),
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

// cleanupStaleRuntime is intentionally gone: a volatile wipe of every br-n* /
// firecracker / vm dir made restarts and accidental second processes catastrophic.
// Boot path is reconcileRuntime in reconcile.go.

func isNaokiTap(name string) bool {
	prefix := instanceTapPrefix()
	if len(name) != len(prefix)+8 || !strings.HasPrefix(name, prefix) {
		return false
	}
	for _, r := range name[len(prefix):] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func refreshJobDNS(ctx context.Context, p *project) error {
	defer startPhase(ctx, "network-dnsmasq")()
	p.mu.RLock()
	vms := make(map[string]*vm, len(p.vms))
	for name, v := range p.vms {
		vms[name] = v
	}
	p.mu.RUnlock()
	if p.bridge == "" || len(vms) == 0 {
		return nil
	}
	stopJobDNS(p)
	_ = runCmd(ctx, "sudo", "systemctl", "stop", "dnsmasq")
	// Forward unknown names to public DNS so Pods can reach package registries
	// (npm, etc.). Service names still win via --address= below. Inbound stays on
	// the job bridge only — this is egress resolution, not opening the host.
	// Never the host's resolver: it answers tailnet names.
	args := []string{
		"dnsmasq",
		"--keep-in-foreground",
		// Every project dnsmasq (and any other nknode instance's) would share
		// /var/run/dnsmasq.pid; two starting at once fail with "File exists".
		// The node tracks its own pids.
		"--pid-file=",
		"--bind-interfaces",
		"--except-interface=lo",
		"--interface=" + p.bridge,
		"--listen-address=" + p.gateway,
		"--no-resolv",
		"--server=1.1.1.1",
		"--server=8.8.8.8",
		"--port=53",
	}
	for name, vm := range vms {
		key := strings.TrimSpace(name)
		if key == "" {
			continue
		}
		args = append(args, fmt.Sprintf("--address=/%s/%s", key, vm.podIP))
		args = append(args, fmt.Sprintf("--address=/%s.%s.naoki.local/%s", key, sanitizeID(p.jobID), vm.podIP))
	}
	command, args := rootNetworkCommand(networkEUID(), "sudo", args)
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("dnsmasq: %w", err)
	}
	listen := net.JoinHostPort(p.gateway, "53")
	if err := stayedUpServing(cmd, dnsStartGrace, func() bool { return tcpListening(listen) }); err != nil {
		return fmt.Errorf("dnsmasq on %s: %w", p.gateway, err)
	}
	p.mu.Lock()
	p.dnsmasqPID = cmd.Process.Pid
	p.mu.Unlock()
	return nil
}

// dnsStartGrace is how long refreshJobDNS waits to see whether dnsmasq stayed
// up. The failure that matters -- "failed to create listening socket for
// <gateway>: Address already in use" -- happens within a couple of milliseconds
// of exec, so a fraction of a second separates a dead server from a live one
// without slowing a boot down.
const dnsStartGrace = 750 * time.Millisecond

// stayedUp returns nil when cmd was still running after grace, and why it
// stopped when it was not.
//
// Start() returns as soon as the process exists, which for a server is not the
// same question as "is it serving". Without this the node recorded a pid,
// answered the client status "running", and described a network whose DNS server
// had already died. That is not a hypothesis: reproduced against a real node,
// whose reply carried a host, a published port and an endpoint, while dnsmasq had
// exited two milliseconds after exec because another process held the gateway
// address. refreshJobDNS's caller already rolls the create back and answers
// status "failed" when this returns an error -- the error was the missing half.
//
// On the happy path the Wait goroutine outlives this call and reaps the process
// when it eventually exits, which is one goroutine per live project and exactly
// what stops dnsmasq becoming a zombie. That makes this function the owner of
// cmd.Wait: a caller that waits as well has two concurrent Waits on one Cmd,
// which is a data race.
func stayedUp(cmd *exec.Cmd, grace time.Duration) error {
	return stayedUpServing(cmd, grace, nil)
}

// dnsMinAlive keeps the early-exit check: a dnsmasq that loses the gateway to
// another holder dies within milliseconds, while that holder already answers.
const dnsMinAlive = 50 * time.Millisecond

// stayedUpServing is stayedUp that returns early once serving reports true and
// the process has outlived dnsMinAlive, instead of always waiting out grace.
func stayedUpServing(cmd *exec.Cmd, grace time.Duration, serving func() bool) error {
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	start := time.Now()
	for {
		wait := grace - time.Since(start)
		if serving != nil {
			wait = min(wait, 10*time.Millisecond)
		}
		select {
		case err := <-done:
			if err == nil {
				return fmt.Errorf("exited immediately without an error, so it is not serving")
			}
			return err
		case <-time.After(wait):
		}
		elapsed := time.Since(start)
		if elapsed >= grace || serving != nil && elapsed >= dnsMinAlive && serving() {
			return nil
		}
	}
}

func tcpListening(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 20*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func configureJobHosts(ctx context.Context, p *project) {
	p.mu.RLock()
	vms := make(map[string]*vm, len(p.vms))
	for name, v := range p.vms {
		vms[name] = v
	}
	p.mu.RUnlock()
	if len(vms) == 0 {
		return
	}
	var hosts strings.Builder
	fmt.Fprintf(&hosts, "127.0.0.1 localhost\n::1 localhost ip6-localhost ip6-loopback\n")
	for name, vm := range vms {
		key := strings.TrimSpace(name)
		if key == "" {
			continue
		}
		fmt.Fprintf(&hosts, "%s %s\n", vm.podIP, key)
	}
	// Point Pods at public resolvers over NATed egress. Service discovery stays
	// in /etc/hosts (above). Avoid depending on host dnsmasq + UFW INPUT to the
	// bridge gateway — that path dropped Pod queries under UFW DROP policy.
	resolv := "nameserver 1.1.1.1\nnameserver 8.8.8.8\n"
	script := fmt.Sprintf(
		"cat > /etc/hosts <<'EOF'\n%sEOF\ncat > /etc/resolv.conf <<'EOF'\n%sEOF\n",
		hosts.String(),
		resolv,
	)
	for _, vm := range vms {
		_, _ = podExec(ctx, vm, ecosystem.WirePodExecRequest{
			Argv:           []string{"/bin/sh", "-c", script},
			TimeoutSeconds: 30,
		})
	}
}

// stopJobDNS kills the project's DNS server.
//
// Two things here are not obvious. The recorded pid is sudo's, not dnsmasq's:
// the server is started as `sudo dnsmasq …` with Setsid, so sudo leads a new
// session and dnsmasq is its child in that group. Killing the pid alone leaves
// dnsmasq running, reparented to init, still bound to the project's gateway --
// which is why the group is signalled and not the process.
//
// And the pid is not enough on its own. It is only valid while this node process
// lives; after a restart it names whatever the OS reused it for, and the real
// dnsmasq is unreachable through it. So the gateway address is used as the
// identity of last resort: a dnsmasq holding --listen-address=<gateway> is this
// project's, whatever pid it has today.
//
// The leak this closes was measured, not imagined. A node whose state.json
// listed no projects at all had 34 orphan dnsmasq processes, one per project
// that had ever existed, each still holding a /24 gateway. The subnet octet is
// derived from the project id, so every burned gateway poisons one project name
// for as long as the node lives -- and until stayedUp existed, a project that
// landed on a burned octet was answered "running".
func stopJobDNS(p *project) {
	if p == nil {
		return
	}
	p.mu.Lock()
	pid := p.dnsmasqPID
	gateway := p.gateway
	p.dnsmasqPID = 0
	p.mu.Unlock()

	if pid > 0 {
		// Negative pid: the process group sudo leads, dnsmasq included.
		if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
			if proc, findErr := os.FindProcess(pid); findErr == nil {
				_ = proc.Kill()
			}
		}
	}
	for _, orphan := range findDNSByGateway(gateway) {
		if orphan == pid {
			continue
		}
		killDNS(orphan)
	}
}

// killDNS stops one dnsmasq found through /proc. An orphan's parent is init, so
// it no longer leads the group its sudo led; the group signal is for the case
// where it still does, and the direct kill is the one that reaches an orphan.
func killDNS(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	if proc, err := os.FindProcess(pid); err == nil {
		_ = proc.Kill()
	}
}

// findDNSByGateway returns the pids of every dnsmasq listening on gateway.
//
// It reads /proc, so it finds nothing on a platform without one -- which is the
// right answer there, because this node only ever runs on Linux.
func findDNSByGateway(gateway string) []int {
	gateway = strings.TrimSpace(gateway)
	if gateway == "" {
		return nil
	}
	want := "--listen-address=" + gateway
	return scanDNS(func(cmdline string) bool { return isDNSCmdline(cmdline, want) })
}

// findDNSOutside returns the pids of every project dnsmasq whose bridge is not
// in keep.
//
// Killing by gateway only reaches a project the node still knows about. A
// bridge that reconcile deletes as an orphan has no project left to name its
// gateway, so its dnsmasq outlived it -- and each one holds an inotify instance
// as user nobody. The stage node reached 109 of them and every new project then
// failed with "dnsmasq: failed to create inotify: Too many open files", because
// fs.inotify.max_user_instances is 128.
func findDNSOutside(keep map[string]struct{}) []int {
	return scanDNS(func(cmdline string) bool {
		bridge, ok := dnsBridge(cmdline)
		if !ok {
			return false
		}
		_, kept := keep[bridge]
		return !kept
	})
}

// scanDNS returns the pids whose /proc cmdline satisfies match.
func scanDNS(match func(cmdline string) bool) []int {
	entries, err := filepath.Glob("/proc/[0-9]*/cmdline")
	if err != nil {
		return nil
	}
	var out []int
	for _, entry := range entries {
		raw, readErr := os.ReadFile(entry)
		if readErr != nil {
			// The process exited between the glob and the read. Normal.
			continue
		}
		if !match(string(raw)) {
			continue
		}
		pid, convErr := strconv.Atoi(filepath.Base(filepath.Dir(entry)))
		if convErr != nil {
			continue
		}
		out = append(out, pid)
	}
	return out
}

// dnsBridge returns the project bridge a dnsmasq cmdline serves. Only bridges
// this instance creates count, so a host dnsmasq is never a candidate. The
// sudo that launched it carries the same arguments and is skipped: killing
// dnsmasq ends it.
func dnsBridge(cmdline string) (string, bool) {
	args := strings.Split(strings.TrimRight(cmdline, "\x00"), "\x00")
	if len(args) == 0 || !strings.HasSuffix(args[0], "dnsmasq") {
		return "", false
	}
	for _, arg := range args[1:] {
		bridge, ok := strings.CutPrefix(arg, "--interface=")
		if ok && isNodeBridge(bridge) {
			return bridge, true
		}
	}
	return "", false
}

// isDNSCmdline reports whether a /proc cmdline is a dnsmasq holding want. The
// arguments are NUL-separated, so an exact match on one argument is possible and
// a substring match over the whole blob is not: --address=/x/10.57.31.2 must not
// be mistaken for --listen-address=10.57.31.2.
func isDNSCmdline(cmdline, want string) bool {
	// Gateway cleanup must respect the interface namespace too. Keep the
	// legacy fallback for cmdlines without an interface on the default node.
	bridge, owned := dnsBridge(cmdline)
	if instance != "" && !owned {
		return false
	}
	if bridge == "" {
		for _, arg := range strings.Split(cmdline, "\x00") {
			if name, ok := strings.CutPrefix(arg, "--interface="); ok && strings.HasPrefix(name, "br-") && !isNodeBridge(name) {
				return false
			}
		}
	}
	args := strings.Split(strings.TrimRight(cmdline, "\x00"), "\x00")
	found := false
	isDNS := false
	for _, arg := range args {
		if strings.HasSuffix(arg, "dnsmasq") {
			isDNS = true
		}
		if arg == want {
			found = true
		}
	}
	return isDNS && found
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
	if strings.TrimSpace(v.tap) != "" {
		_ = teardownTap(v.tap)
	}
}

func teardownJobBridge(bridge, subnet string) {
	if !isNodeBridge(bridge) {
		return
	}
	ctx := context.Background()
	// Orphan GC may have no durable subnet. Read it before deleting the link.
	if subnet == "" {
		interfaces, err := egressInterfaces(ctx)
		if err != nil {
			log.Printf("bridge %s: read egress subnet: %v", bridge, err)
		}
		for _, iface := range interfaces {
			if iface.Name != bridge {
				continue
			}
			for _, addr := range iface.Addresses {
				_, network, err := net.ParseCIDR(fmt.Sprintf("%s/%d", addr.Local, addr.PrefixLen))
				if err == nil && allocatedSubnet(network.String()) {
					subnet = network.String()
					break
				}
			}
		}
	}
	removed, err := removeBridgeEgress(ctx, func(ruleBridge, ruleSubnet string) bool {
		return ruleBridge == bridge || (subnet != "" && ruleSubnet == subnet)
	})
	log.Printf("bridge %s: egress removed=%d err=%v", bridge, removed, err)
	if err := runCmd(ctx, "sudo", "ip", "link", "delete", bridge); err != nil {
		log.Printf("bridge %s: delete: %v", bridge, err)
	}
}

// Tests replace it so their fake sudo intercepts network commands even when
// the suite runs as root.
var networkEUID = os.Geteuid

// Preserve the unprivileged launch path; root needs no sudo/PAM round trip.
func rootNetworkCommand(euid int, name string, args []string) (string, []string) {
	if euid == 0 && name == "sudo" && len(args) > 0 {
		switch args[0] {
		case "ip", "iptables", "iptables-restore", "dnsmasq", "sysctl":
			return args[0], args[1:]
		}
	}
	return name, args
}
