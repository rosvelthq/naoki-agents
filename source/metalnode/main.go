// nknode boots Firecracker microVMs for the Naoki microvm environments adapter.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	"naokiagents/services/ecosystem"
)

const (
	nkpodPort                = 9090
	defaultProjectTTLMinutes = 120
	maximumProjectTTLMinutes = 24 * 60
)

// dataDir holds this node's whole runtime: rootfs templates, per-VM directories,
// state.json and the nkpod/mount binaries. It is a variable and not a constant so
// a second node can run on the same host without sharing any of it.
//
// That sharing is not a tidiness question. The reconciler removes directories
// under dataDir/vms that it does not recognise, so two nodes pointed at one
// dataDir will each read the other's machines as orphans and tear them down.
var dataDir = dataDirFromEnv()

func dataDirFromEnv() string {
	if v := strings.TrimSpace(os.Getenv("NAOKI_METALNODE_DATA_DIR")); v != "" {
		return v
	}
	return "/var/lib/naoki"
}

type server struct {
	mu                 sync.Mutex
	admission          *hostAdmissionLedger
	exportOutstanding  uint64
	stateStore         runtimeStateStore
	projectTimer       func(time.Duration, func()) *time.Timer
	reservations       map[*project]map[string]resourceCommitment
	hostRAM            func() (uint64, error)
	statFilesystem     func(string) (nodeFilesystem, error)
	building           map[string]*pendingArtifactLease
	projects           map[string]*project
	imageBuilds        map[string]*pendingImageBuild
	scripts            string
	bootEnvironment    func(context.Context, *project, ecosystem.WireUnitSpec) (ecosystem.WireUnit, error)
	refreshNetwork     func(context.Context, *project) error
	configureHostFiles func(context.Context, *project)
	terminalPodPort    int // tests may redirect /pty; zero uses nkpodPort
}

type project struct {
	buildLimited  bool
	mu            sync.RWMutex
	opMu          sync.Mutex
	jobID         string
	vms           map[string]*vm
	status        string
	statusEnvs    []ecosystem.WireUnit
	bridge        string
	egress        *bridgeEgressLease
	gateway       string
	subnetOctet   int
	nextPodHost   int
	dnsmasqPID    int
	dnsProcess    *projectDNSProcess
	ttlTimer      *time.Timer
	ttlGeneration uint64
	expiresAt     time.Time // durable TTL deadline; restored across restarts
}

type vm struct {
	controlSessions  controlSessions
	template         string
	diskBackend      string
	ociSpec          ecosystem.OCIStartSpec
	resources        resourceCommitment
	resourceWarning  sync.Once
	controlTransport string
	jail             *vmJail
	name             string
	tap              string
	podIP            string
	fcPID            int
	process          *watchedVMM
	vmDir            string
	rootfs           string // per-VM writable clone; never the shared template
	image            string
	env              map[string]string // boot-time snapshot; not in status or durable state
	containerPorts   []int
	publishedPorts   []int
	forwards         []*forwardLease
}

func metalnodeRootfsDir() string {
	scripts := strings.TrimSpace(os.Getenv("NAOKI_METALNODE_ROOTFS"))
	if scripts == "" {
		scripts = "/opt/naoki/metalnode/rootfs"
	}
	script := filepath.Join(scripts, "build-rootfs-from-oci.sh")
	if _, err := os.Stat(script); err != nil {
		log.Fatalf("invalid NAOKI_METALNODE_ROOTFS %q: %v", scripts, err)
	}
	return scripts
}

func main() {
	os.Exit(runCLI(os.Args[1:]))
}

// runServe is the daemon entrypoint (`nknode serve`). It re-adopts durable
// runtimes instead of wiping host networking, and on SIGTERM detaches without
// destroying Firecracker children (see systemd KillMode=process).
func runServe() {
	// systemd starts the service without HOME. Without this the registry
	// keychain finds no ~/.docker/config.json, and every guest-disks pull of a
	// private ECR image is anonymous until some publish happened to set HOME.
	ensureDockerConfigHome(currentUserHome)
	var err error
	instance, err = parseInstance(os.Getenv("NAOKI_METALNODE_INSTANCE"))
	if err != nil {
		log.Fatal(err)
	}
	if err := validateInstanceConfig(instance); err != nil {
		log.Fatal(err)
	}
	lock, err := acquireServeLock()
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		_ = lock.Close()
	}()

	var uids jailUIDInterval
	if jailerEnabled() {
		cfg, err := jailerConfig()
		if err != nil {
			log.Fatal(err)
		}
		uids = jailUIDInterval{Min: uint64(cfg.UIDMin), Count: uint64(cfg.UIDCount)}
	}
	ledger, err := openHostAdmission(filepath.Join(hostNetworkLockDir, "admission"), instance, uids)
	if err != nil {
		log.Fatal(err)
	}
	defer ledger.lifetime.Close()

	if jailerEnabled() {
		jailParent, err = prepareJailCgroups()
		if err != nil {
			log.Fatal(err)
		}
	}

	logVMMIsolation()

	if err := recoverDiskHelpers(); err != nil {
		log.Fatal(err)
	}
	// Bad helper configuration rejects new disk work, not adoption of stage/prod.
	if diskHelperEnabled() {
		if _, pin, err := diskHelperImage(); err != nil {
			log.Printf("disk-helper unavailable (no host fallback): %v", err)
		} else {
			log.Printf("disk-helper image pin sha256=%s", pin[:12])
		}
	}
	initNetworkConfig()
	// Rebuilt on every start; on failure new bridges retry and refuse.
	if err := ensureGuestFirewall(context.Background(), true); err != nil {
		log.Printf("guest firewall: %v", err)
	}
	scripts := metalnodeRootfsDir()
	s := &server{
		admission:   ledger,
		projects:    make(map[string]*project),
		imageBuilds: make(map[string]*pendingImageBuild),
		scripts:     scripts,
	}
	if err := s.reconcileRuntime(); err != nil {
		log.Fatal(err)
	}

	if err := s.restoreImageBuilds(); err != nil {
		log.Printf("restore pending image builds: %v", err)
	}
	s.mu.Lock()
	err = s.publishAdmissionLocked()
	s.mu.Unlock()
	if err != nil {
		log.Fatal(err)
	}
	s.logResourceHeadroom()
	shutdownCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go s.expireImageBuildsLoop(shutdownCtx)
	mux := s.routes()

	addr := os.Getenv("NAOKI_METALNODE_ADDR")
	if addr == "" {
		addr = ":8090"
	}
	httpServer := &http.Server{Addr: addr, Handler: mux}
	serverErr := make(chan error, 1)
	go func() {
		log.Printf("nknode listening on %s scripts=%s state=%s", addr, scripts, runtimeStatePath())
		serverErr <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	case <-shutdownCtx.Done():
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
		// Detach only: persist the map and leave Firecracker/socat/dnsmasq
		// running so the next serve can re-adopt. Explicit DELETE / TTL still
		// tear down via destroyProject.
		s.persistState()
		log.Printf("nknode shutdown: detached %d project(s); runtimes left running", len(s.snapshotDurableState().Projects))
	}
}

// routes is the node's real routing table. It is a method so a test can drive
// the same mux production serves instead of rebuilding a subset of it and
// believing the subset.
func (s *server) routes() http.Handler {
	return loadNodeAPIAuth(os.Getenv("NAOKI_NODE_API_AUTH"), os.Getenv("NAOKI_NODE_API_TOKENS_FILE")).wrap(s.apiRoutes())
}

func (s *server) apiRoutes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /v1/projects/{projectId}/environments", s.handleGet)
	mux.HandleFunc("POST /v1/projects/{projectId}/environments", s.handleCreate)
	mux.HandleFunc("DELETE /v1/projects/{projectId}/environments", s.handleDelete)
	mux.HandleFunc("POST /v1/projects/{projectId}/ttl", s.handleRenewTTL)
	mux.HandleFunc("POST /v1/projects/{projectId}/environments/{name}/exec", s.handleExec)
	mux.HandleFunc("GET /v1/projects/{projectId}/environments/{name}/pty", s.handlePTY)
	mux.HandleFunc("POST /v1/projects/{projectId}/environments/{name}/tools/{tool}", s.handleTool)
	// Image build = same microVM lifecycle, then capture rootfs → OCI (no CodeBuild/DinD path).
	mux.HandleFunc("POST /v1/image-builds/{fingerprint}/build", s.handleImageBuild)
	mux.HandleFunc("POST /v1/image-builds/{fingerprint}/verify", s.handleImageVerify)
	mux.HandleFunc("POST /v1/image-builds/{fingerprint}/publish", s.handleImagePublish)
	return mux
}

func (s *server) handlePTY(w http.ResponseWriter, r *http.Request) {
	if !websocket.IsWebSocketUpgrade(r) {
		writeErr(w, http.StatusBadRequest, ecosystem.CodeInvalid, "websocket upgrade required")
		return
	}
	projectID := r.PathValue("projectId")
	name := r.PathValue("name")
	s.mu.Lock()
	p, ok := s.projects[projectID]
	s.mu.Unlock()
	if !ok {
		writeErr(w, http.StatusNotFound, ecosystem.CodeNotFound, "project not found")
		return
	}
	p.mu.RLock()
	v, ok := p.vms[name]
	p.mu.RUnlock()
	if !ok {
		writeErr(w, http.StatusNotFound, ecosystem.CodeNotFound, "environment not found")
		return
	}

	port := s.terminalPodPort
	if port == 0 {
		port = nkpodPort
	}
	upstream := url.URL{Scheme: "ws", Host: v.controlHost(port), Path: "/pty"}
	query := upstream.Query()
	for _, key := range []string{"cols", "rows", "cwd"} {
		if value := r.URL.Query().Get(key); value != "" {
			query.Set(key, value)
		}
	}
	upstream.RawQuery = query.Encode()
	headers := http.Header{}
	if raw, err := json.Marshal(v.env); err == nil {
		headers.Set("X-Naoki-Environment", base64.RawURLEncoding.EncodeToString(raw))
	}
	podConn, resp, err := v.controlDialer().DialContext(r.Context(), upstream.String(), headers)
	if err != nil {
		if resp != nil {
			resp.Body.Close()
		}
		writeErr(w, http.StatusBadGateway, ecosystem.CodeUnavailable, "nkpod terminal unavailable")
		return
	}
	defer podConn.Close()

	clientConn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer clientConn.Close()

	errCh := make(chan error, 2)
	go proxyWebSocketMessages(clientConn, podConn, errCh)
	go proxyWebSocketMessages(podConn, clientConn, errCh)
	select {
	case <-r.Context().Done():
	case <-errCh:
	}
}

func proxyWebSocketMessages(dst, src *websocket.Conn, errCh chan<- error) {
	for {
		messageType, reader, err := src.NextReader()
		if err != nil {
			errCh <- err
			return
		}
		writer, err := dst.NextWriter(messageType)
		if err != nil {
			errCh <- err
			return
		}
		// Stream fragmented messages with fixed buffers, preserving message
		// boundaries without retaining guest-controlled payloads in memory.
		if _, err := io.Copy(writer, reader); err != nil {
			errCh <- err
			return
		}
		if err := writer.Close(); err != nil {
			errCh <- err
			return
		}
	}
}

func (s *server) handleGet(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	s.mu.Lock()
	p, ok := s.projects[projectID]
	s.mu.Unlock()
	if !ok {
		writeErr(w, http.StatusNotFound, ecosystem.CodeNotFound, "not found")
		return
	}
	writeJSON(w, http.StatusOK, s.projectResp(p))
}

func (s *server) handleCreate(w http.ResponseWriter, r *http.Request) {
	projectID := strings.TrimSpace(r.PathValue("projectId"))
	if !validRuntimeID(projectID) {
		writeErr(w, http.StatusBadRequest, ecosystem.CodeInvalid, "invalid projectId")
		return
	}
	ctxPhases := withGuestResolveCache(withPhases(r.Context(), "env", projectID))
	defer startPhase(ctxPhases, "total")()
	admissionDone := startPhase(ctxPhases, "admission-reserve")
	defer admissionDone()
	var req ecosystem.WireProvisionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, ecosystem.CodeInvalid, err.Error())
		return
	}
	if len(req.Units) == 0 {
		writeErr(w, http.StatusBadRequest, ecosystem.CodeInvalid, "environments required")
		return
	}

	for _, env := range req.Units {
		if err := validateUnitInputs(env); err != nil {
			writeErr(w, http.StatusBadRequest, ecosystem.CodeInvalid, err.Error())
			return
		}
	}

	p, created, err := s.lockProjectForCreate(projectID)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, ecosystem.CodeExhausted, err.Error())
		return
	}
	defer p.opMu.Unlock()

	ctx, cancel := context.WithTimeout(ctxPhases, 10*time.Minute)
	defer cancel()

	existing := p.environmentNames()
	wanted := make(map[string]struct{}, len(req.Units))
	pending := make([]ecosystem.WireUnitSpec, 0, len(req.Units))
	for _, env := range req.Units {
		name := strings.TrimSpace(env.Name)
		if name == "" {
			s.rollbackCreate(projectID, p, created, nil)
			writeErr(w, http.StatusBadRequest, ecosystem.CodeInvalid, "environment name required")
			return
		}
		if _, duplicate := wanted[name]; duplicate {
			s.rollbackCreate(projectID, p, created, nil)
			writeErr(w, http.StatusBadRequest, ecosystem.CodeInvalid, "duplicate environment "+name)
			return
		}
		wanted[name] = struct{}{}
		if _, alreadyRunning := existing[name]; alreadyRunning {
			continue
		}
		pending = append(pending, env)
	}

	if len(pending) == 0 {
		s.resetProjectTTL(projectID, p, req.TTLMinutes)
		s.persistState()
		writeJSON(w, http.StatusOK, s.projectResp(p))
		return
	}

	if err := s.reserveResources(p, pending, ctx); err != nil {
		s.rollbackCreate(projectID, p, created, nil)
		if !created {
			s.resetProjectTTL(projectID, p, req.TTLMinutes)
		}
		writeAdmissionErr(w, err)
		return
	}
	admissionDone()
	defer s.releaseResources(p)
	if created {
		if err := ensureJobBridge(ctx, p); err != nil {
			_ = s.destroyProjectLocked(projectID, p)
			writeJSON(w, http.StatusAccepted, ecosystem.WireEcosystem{
				ID:        projectID,
				Namespace: projectID + ".naoki.local",
				Status:    ecosystem.WireStatusFailed,
				Error:     err.Error(),
				Code:      ecosystem.CodeInternal,
			})
			return
		}
	}

	responses := make([]ecosystem.WireUnit, 0, len(pending))
	added := make([]string, 0, len(pending))
	for _, env := range pending {
		resp, bootErr := s.bootEnvironmentForCreate(ctx, p, env)
		if bootErr != nil {
			resp = ecosystem.WireUnit{
				Name:   env.Name,
				Status: ecosystem.WireStatusFailed,
				Error:  bootErr.Error(),
				Code:   ecosystem.CodeInternal,
			}
			responses = append(responses, resp)
			s.rollbackCreate(projectID, p, created, added)
			var admission *admissionError
			if errors.As(bootErr, &admission) {
				writeErr(w, http.StatusServiceUnavailable, ecosystem.CodeExhausted, admission.Error())
				return
			}
			writeJSON(w, http.StatusAccepted, ecosystem.WireEcosystem{
				ID:        projectID,
				Namespace: projectID + ".naoki.local",
				Status:    ecosystem.WireStatusFailed,
				Error:     bootErr.Error(),
				Code:      ecosystem.CodeInternal,
				Units:     responses,
			})
			return
		}
		responses = append(responses, resp)
		added = append(added, strings.TrimSpace(env.Name))
	}

	if err := s.refreshProjectNetwork(ctx, p); err != nil {
		s.rollbackCreate(projectID, p, created, added)
		writeJSON(w, http.StatusAccepted, ecosystem.WireEcosystem{
			ID:        projectID,
			Namespace: projectID + ".naoki.local",
			Status:    ecosystem.WireStatusFailed,
			Error:     err.Error(),
			Code:      ecosystem.CodeInternal,
			Units:     responses,
		})
		return
	}
	s.configureProjectHosts(ctx, p)
	p.refreshRunningStatus()
	s.resetProjectTTL(projectID, p, req.TTLMinutes)
	s.persistState()
	writeJSON(w, http.StatusAccepted, s.projectResp(p))
}

func (s *server) bootEnvironmentForCreate(ctx context.Context, p *project, env ecosystem.WireUnitSpec) (ecosystem.WireUnit, error) {
	if s.bootEnvironment != nil {
		return s.bootEnvironment(ctx, p, env)
	}
	return s.bootEnv(ctx, p, env)
}

func (s *server) refreshProjectNetwork(ctx context.Context, p *project) error {
	if s.refreshNetwork != nil {
		return s.refreshNetwork(ctx, p)
	}
	return refreshJobDNS(ctx, p)
}

func (s *server) configureProjectHosts(ctx context.Context, p *project) {
	if s.configureHostFiles != nil {
		s.configureHostFiles(ctx, p)
		return
	}
	configureJobHosts(ctx, p)
}

func (s *server) handleDelete(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	if err := s.destroyProject(r.Context(), projectID); err != nil {
		writeErr(w, http.StatusNotFound, ecosystem.CodeNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleRenewTTL(w http.ResponseWriter, r *http.Request) {
	projectID := strings.TrimSpace(r.PathValue("projectId"))
	var req ecosystem.WireRenewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, ecosystem.CodeInvalid, err.Error())
		return
	}
	if projectID == "" || req.TTLMinutes < 1 || req.TTLMinutes > maximumProjectTTLMinutes {
		writeErr(w, http.StatusBadRequest, ecosystem.CodeInvalid, "projectId and ttlMinutes between 1 and 1440 are required")
		return
	}
	s.mu.Lock()
	p, ok := s.projects[projectID]
	s.mu.Unlock()
	if !ok {
		writeErr(w, http.StatusNotFound, ecosystem.CodeNotFound, "project not found")
		return
	}
	p.opMu.Lock()
	defer p.opMu.Unlock()
	s.mu.Lock()
	current := s.projects[projectID]
	s.mu.Unlock()
	if current != p {
		writeErr(w, http.StatusNotFound, ecosystem.CodeNotFound, "project not found")
		return
	}
	s.resetProjectTTL(projectID, p, req.TTLMinutes)
	s.persistState()
	w.WriteHeader(http.StatusNoContent)
}

// writeAdmissionErr answers EXHAUSTED only when the node is out of room.
// Resolving the image is part of admission too, and a missing or unreadable
// image is not capacity: retrying the same spec cannot succeed.
func writeAdmissionErr(w http.ResponseWriter, err error) {
	var admission *admissionError
	if errors.As(err, &admission) {
		writeErr(w, http.StatusServiceUnavailable, ecosystem.CodeExhausted, err.Error())
		return
	}
	writeErr(w, http.StatusBadGateway, ecosystem.CodeInternal, err.Error())
}

func (s *server) lockProjectForCreate(projectID string) (*project, bool, error) {
	for {
		s.mu.Lock()
		p, exists := s.projects[projectID]
		if !exists {
			octet, err := s.allocateSubnetOctetLocked(projectID)
			if err != nil {
				s.mu.Unlock()
				return nil, false, err
			}
			p = &project{
				jobID:       projectID,
				vms:         make(map[string]*vm),
				subnetOctet: octet,
			}
			// Lock before publishing the project. Otherwise a concurrent create
			// can acquire opMu first and observe the project before its bridge is
			// initialized by the request that created it.
			p.opMu.Lock()
			s.projects[projectID] = p
			s.mu.Unlock()
			return p, true, nil
		}
		s.mu.Unlock()

		p.opMu.Lock()
		s.mu.Lock()
		current := s.projects[projectID]
		s.mu.Unlock()
		if current == p {
			p.mu.Lock()
			p.ttlGeneration++
			if p.ttlTimer != nil {
				p.ttlTimer.Stop()
				p.ttlTimer = nil
			}
			p.mu.Unlock()
			return p, false, nil
		}
		p.opMu.Unlock()
	}
}

func (s *server) allocateSubnetOctetLocked(projectID string) (int, error) {
	used := make(map[int]struct{}, len(s.projects))
	for _, p := range s.projects {
		if p.subnetOctet > 0 {
			used[p.subnetOctet] = struct{}{}
		}
	}
	preferred := jobSubnetOctet(projectID)
	for offset := 0; offset < 250; offset++ {
		candidate := ((preferred - 1 + offset) % 250) + 1
		if _, exists := used[candidate]; !exists {
			return candidate, nil
		}
	}
	return 0, errors.New("no microvm job subnets available")
}

func (s *server) rollbackCreate(projectID string, p *project, created bool, added []string) {
	if created {
		_ = s.destroyProjectLocked(projectID, p)
		return
	}
	for _, name := range added {
		s.removeEnvironment(p, name)
	}
	p.refreshRunningStatus()
}

func (s *server) resetProjectTTL(projectID string, p *project, ttlMinutes int) {
	if ttlMinutes <= 0 {
		ttlMinutes = defaultProjectTTLMinutes
	}
	if ttlMinutes > maximumProjectTTLMinutes {
		ttlMinutes = maximumProjectTTLMinutes
	}
	d := time.Duration(ttlMinutes) * time.Minute
	s.armProjectTTL(projectID, p, d)
}

func (s *server) expireProject(projectID string, p *project, generation uint64) error {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	p.mu.RLock()
	current := p.ttlGeneration == generation
	p.mu.RUnlock()
	if !current {
		return nil
	}
	return s.destroyProjectLocked(projectID, p)
}

func (s *server) handleExec(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	name := r.PathValue("name")
	var req ecosystem.WireExecRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, ecosystem.CodeInvalid, err.Error())
		return
	}
	s.mu.Lock()
	p, ok := s.projects[projectID]
	if !ok {
		s.mu.Unlock()
		writeErr(w, http.StatusNotFound, ecosystem.CodeNotFound, "project not found")
		return
	}
	s.mu.Unlock()
	p.mu.RLock()
	v, ok := p.vms[name]
	p.mu.RUnlock()
	if !ok {
		writeErr(w, http.StatusNotFound, ecosystem.CodeNotFound, "environment not found")
		return
	}
	timeout := time.Duration(req.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	// Workload execs get the boot-time env snapshot; mounts/DNS helpers do not
	// call handleExec and therefore never see project/ticket secrets.
	result, err := podExec(ctx, v, attachBootEnv(req, v.env))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, ecosystem.WireExecResult{
			Error: err.Error(),
			Code:  ecosystem.CodeUnavailable,
		})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *server) handleTool(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	name := r.PathValue("name")
	tool := strings.TrimSpace(r.PathValue("tool"))
	if tool == "" || tool == "run" {
		writeErr(w, http.StatusNotFound, ecosystem.CodeUnsupported, "tool not found")
		return
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, ecosystem.CodeInvalid, err.Error())
		return
	}
	s.mu.Lock()
	p, ok := s.projects[projectID]
	if !ok {
		s.mu.Unlock()
		writeErr(w, http.StatusNotFound, ecosystem.CodeNotFound, "project not found")
		return
	}
	s.mu.Unlock()
	p.mu.RLock()
	v, ok := p.vms[name]
	p.mu.RUnlock()
	if !ok {
		writeErr(w, http.StatusNotFound, ecosystem.CodeNotFound, "environment not found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	result, status, err := podTool(ctx, v, tool, raw)
	if err != nil {
		writeErr(w, http.StatusBadGateway, ecosystem.CodeUnavailable, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(result)
}

func (s *server) projectResp(p *project) ecosystem.WireEcosystem {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.statusEnvs) > 0 {
		st := p.status
		if st == "" {
			st = "running"
		}
		return ecosystem.WireEcosystem{
			ID:        p.jobID,
			Namespace: p.jobID + ".naoki.local",
			Status:    st,
			Units:     p.statusEnvs,
		}
	}
	envs := make([]ecosystem.WireUnit, 0, len(p.vms))
	for name, v := range p.vms {
		envs = append(envs, vmEnvResp(name, v))
	}
	return ecosystem.WireEcosystem{
		ID:        p.jobID,
		Namespace: p.jobID + ".naoki.local",
		Status:    "running",
		Units:     envs,
	}
}

func (p *project) environmentNames() map[string]struct{} {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make(map[string]struct{}, len(p.vms))
	for name := range p.vms {
		out[name] = struct{}{}
	}
	return out
}

func (p *project) refreshRunningStatus() {
	p.mu.Lock()
	defer p.mu.Unlock()
	envs := make([]ecosystem.WireUnit, 0, len(p.vms))
	for name, v := range p.vms {
		envs = append(envs, vmEnvResp(name, v))
	}
	p.status = "running"
	p.statusEnvs = envs
}

func (s *server) bootEnv(ctx context.Context, p *project, env ecosystem.WireUnitSpec) (ecosystem.WireUnit, error) {
	return s.bootEnvWithControlUpgrade(ctx, p, env, false)
}

func (s *server) bootEnvWithControlUpgrade(ctx context.Context, p *project, env ecosystem.WireUnitSpec, upgradeControl bool) (ecosystem.WireUnit, error) {
	return s.bootEnvUsingBackend(ctx, p, env, upgradeControl, selectedDiskBackend())
}

func (s *server) bootEnvUsingBackend(ctx context.Context, p *project, env ecosystem.WireUnitSpec, upgradeControl bool, backend string) (ecosystem.WireUnit, error) {
	return s.bootEnvWithOverlay(ctx, p, env, upgradeControl, backend, false)
}

func (s *server) bootEnvWithOverlay(ctx context.Context, p *project, env ecosystem.WireUnitSpec, upgradeControl bool, backend string, overlay bool) (ecosystem.WireUnit, error) {
	if ctx.Value(phaseKey{}) == nil && validRuntimeID(p.jobID) {
		ctx = withPhases(ctx, "env", p.jobID)
		defer startPhase(ctx, "total")()
	}
	defer startPhase(ctx, "boot")()
	if backend != guestDisksBackend && backend != legacyDisksBackend {
		return ecosystem.WireUnit{}, fmt.Errorf("unknown disk backend %q", backend)
	}
	if !validRuntimeID(p.jobID) {
		return ecosystem.WireUnit{}, errors.New("invalid projectId")
	}
	if err := validateUnitInputs(env); err != nil {
		return ecosystem.WireUnit{}, err
	}
	name := strings.TrimSpace(env.Name)
	image := strings.TrimSpace(env.Image)
	rootfsTemplate := strings.TrimSpace(env.RootfsTemplate)
	if overlay && (backend != guestDisksBackend || rootfsTemplate == "") {
		return ecosystem.WireUnit{}, errors.New("overlay requires a guest-disks verify photo")
	}
	if name == "" || (image == "" && rootfsTemplate == "") {
		return ecosystem.WireUnit{}, errors.New("name and image or rootfs template required")
	}
	memMiB := env.Memory / (1024 * 1024)
	if memMiB <= 0 {
		memMiB = 512
	}
	vcpu := env.CPU
	if vcpu <= 0 {
		vcpu = 1
	}

	kernelDone := startPhase(ctx, "kernel-ensure")
	defer kernelDone()
	nkpodBin := filepath.Join(dataDir, "nkpod")
	if backend == guestDisksBackend {
		if err := bootArtifacts.verify(filepath.Join(dataDir, "vmlinux"), initramfsPath(), os.Getenv("NAOKI_KERNEL_SHA256"), os.Getenv("NAOKI_INITRAMFS_SHA256")); err != nil {
			return ecosystem.WireUnit{}, err
		}
		kernelDone()
	} else {
		if err := runScript(ctx, filepath.Join(s.scripts, "ensure-kernel.sh")); err != nil {
			return ecosystem.WireUnit{}, fmt.Errorf("kernel: %w", err)
		}
		kernelDone()
		if err := s.buildNkpod(ctx, nkpodBin); err != nil {
			return ecosystem.WireUnit{}, err
		}
		if err := s.buildNaokiMountExt4(ctx, filepath.Join(dataDir, "naoki-mount-ext4")); err != nil {
			return ecosystem.WireUnit{}, err
		}
	}

	vmDir := filepath.Join(dataDir, "vms", sanitizeID(p.jobID), sanitizeID(name))
	jailDone := startPhase(ctx, "jail-prepare")
	jail, jc, err := prepareVMJail(vmDir, vcpu, memMiB)
	jailDone()
	if err != nil {
		return ecosystem.WireUnit{}, err
	}
	booted := false
	var retainedTemplate string
	defer func() {
		if !booted {
			releaseTemplate(retainedTemplate)
			cleanupJail(jail)
		}
	}()
	rootfs := filepath.Join(vmDir, "rootfs.ext4")
	if err := os.MkdirAll(vmDir, 0o755); err != nil {
		return ecosystem.WireUnit{}, err
	}
	var ociSpec ecosystem.OCIStartSpec
	cloneTemplate := func(template string) error {
		retainTemplate(template)
		retainedTemplate = template
		defer startPhase(ctx, "clone")()
		if err := s.reserveActualRootfs(p, name, template); err != nil {
			return err
		}
		if p.buildLimited {
			if err := checkBuildDisksForBackend(backend, template); err != nil {
				return err
			}
		}
		if backend == guestDisksBackend {
			var err error
			ociSpec, err = readTemplateStartSpec(template)
			if err != nil {
				return err
			}
			return cloneGuestRootfs(template, rootfs, env.RootfsSizeMB)
		}
		if err := cloneRootfsForVM(template, rootfs); err != nil {
			return fmt.Errorf("rootfs clone: %w", err)
		}
		return nil
	}
	var rootfsErr error
	var importing *guestImportSession
	defer func() {
		if importing != nil {
			importing.close()
		}
	}()
	if rootfsTemplate != "" {
		lock := templateLock(rootfsTemplate)
		lock.RLock()
		if rootfsErr = s.pendingTemplateReadable(ctx, rootfsTemplate); rootfsErr != nil {
			// Retirement forbids new readers even while an existing VM retains it.
		} else if overlay {
			retainTemplate(rootfsTemplate)
			retainedTemplate = rootfsTemplate
			rootfs = rootfsTemplate
			ociSpec, rootfsErr = readTemplateStartSpec(rootfsTemplate)
			if rootfsErr == nil {
				rootfsErr = s.reserveRootfsBytes(p, name, ephemeralEstimateBytes)
			}
		} else {
			rootfsErr = cloneTemplate(rootfsTemplate)
		}
		lock.RUnlock()
	} else if backend == guestDisksBackend {
		importing, ociSpec, rootfsErr = prepareGuestImage(ctx, image, rootfs, env.RootfsSizeMB, cloneTemplate, func(size uint64) error { return s.reserveRootfsBytes(p, name, addResource(size, size)) })
		if rootfsErr == nil && importing != nil {
			retainTemplate(importing.template)
			retainedTemplate = importing.template
			rootfsErr = s.reserveActualRootfs(p, name, rootfs)
		}
	} else {
		rootfsErr = withTemplateRootfs(ctx, s.scripts, image, nkpodBin, cloneTemplate)
	}
	if rootfsErr != nil {
		_ = os.RemoveAll(vmDir)
		return ecosystem.WireUnit{}, rootfsErr
	}

	tap := tapName(p.jobID, name)
	podIP := p.allocPodIP()
	tapDone := startPhase(ctx, "network-tap")
	var netErr error
	bridge := p.bridge
	if importing != nil {
		bridge = ""
	}
	if jail == nil {
		netErr = attachTapToBridge(ctx, tap, bridge)
	} else {
		netErr = attachOwnedTapToBridge(ctx, tap, bridge, jail.UID)
	}
	tapDone()
	if err := netErr; err != nil {
		_ = os.RemoveAll(vmDir)
		return ecosystem.WireUnit{}, fmt.Errorf("network: %w", err)
	}
	abortNet := func() {
		_ = teardownTap(tap)
		_ = os.RemoveAll(vmDir)
	}
	// Restored pre-H2 pending builds have no transport metadata. Upgrade only
	// their verification clone; H3 does the same inside its helper when enabled.
	if backend != guestDisksBackend && upgradeControl && !diskHelperEnabled() {
		if err := upgradeLegacyBuildAgent(rootfs, nkpodBin); err != nil {
			abortNet()
			return ecosystem.WireUnit{}, fmt.Errorf("upgrade verification agent: %w", err)
		}
	}
	rootDone := startPhase(ctx, "root-prepare")
	err = prepareVMRootfs(ctx, backend, rootfs, env.RootfsSizeMB)
	rootDone()
	if err != nil {
		abortNet()
		return ecosystem.WireUnit{}, fmt.Errorf("prepare rootfs: %w", err)
	}

	ephemeralMounts := resolveEphemeralMounts(env.Mounts)
	drives := []any{bootRootDrive(backend, rootfs)}
	resources := []string{filepath.Join(dataDir, "vmlinux"), rootfs, filepath.Join(vmDir, "config.json")}
	var readOnly []string
	if overlay {
		drives[0].(map[string]any)["is_read_only"] = true
		readOnly = append(readOnly, rootfs)
		upper := filepath.Join(vmDir, "upper.ext4")
		info, err := os.Stat(rootfs)
		if err != nil {
			abortNet()
			return ecosystem.WireUnit{}, err
		}
		if info.Size()%(1<<20) != 0 {
			abortNet()
			return ecosystem.WireUnit{}, errors.New("verify photo size must be whole MiB")
		}
		if err := createGuestWorkDisk(upper, int(info.Size()>>20)); err != nil {
			abortNet()
			return ecosystem.WireUnit{}, err
		}
		resources = append(resources, upper)
		drives = append(drives, map[string]any{"drive_id": "upper", "path_on_host": upper, "is_root_device": false, "is_read_only": false})
	}
	if backend == guestDisksBackend {
		resources = append(resources, initramfsPath())
	}
	sizeMB := ephemeralSizeMB()
	for i, m := range ephemeralMounts {
		volPath := filepath.Join(vmDir, fmt.Sprintf("ephemeral-%d.ext4", i))
		workDone := startPhase(ctx, fmt.Sprintf("work-disk-%d", i))
		err := createVMWorkDisk(backend, volPath, sizeMB)
		workDone()
		if err != nil {
			abortNet()
			return ecosystem.WireUnit{}, fmt.Errorf("ephemeral volume %s: %w", m.Path, err)
		}
		resources = append(resources, volPath)
		drives = append(drives, map[string]any{
			"drive_id":       fmt.Sprintf("ephemeral%d", i),
			"path_on_host":   volPath,
			"is_root_device": false,
			"is_read_only":   false,
		})
	}

	fcSock := filepath.Join(vmDir, "firecracker.sock")
	cfgPath := filepath.Join(vmDir, "config.json")
	boot, err := bootSourceWithOverlay(backend, filepath.Join(dataDir, "vmlinux"), initramfsPath(), podIP, p.gateway, ephemeralMounts, importing != nil, overlay)
	if err != nil {
		abortNet()
		return ecosystem.WireUnit{}, err
	}

	cfg := map[string]any{
		"boot-source": boot,
		"drives":      drives,
		"vsock":       vsockConfig(vmDir),
		"network-interfaces": []any{
			map[string]any{
				"iface_id":      "eth0",
				"guest_mac":     podMAC(p.jobID, name),
				"host_dev_name": tap,
			},
		},
		"machine-config": map[string]any{
			"vcpu_count":   vcpu,
			"mem_size_mib": memMiB,
		},
	}
	applyNestedVirtPolicy(cfg, runtime.GOARCH, os.Getenv("NAOKI_EXPOSE_NESTED_VIRT"))
	applyIOLimits(cfg)
	if jail != nil {
		if err := translateJailConfig(cfg, vmDir, readOnly...); err != nil {
			abortNet()
			return ecosystem.WireUnit{}, err
		}
	}
	if err := writeJSONFile(cfgPath, cfg); err != nil {
		abortNet()
		return ecosystem.WireUnit{}, err
	}

	if jail != nil {
		stageDone := startPhase(ctx, "jail-stage")
		err := stageJail(jail, resources, readOnly...)
		stageDone()
		if err != nil {
			abortNet()
			return ecosystem.WireUnit{}, err
		}
	}
	if importing != nil {
		if err := importing.listen(vmDir, jail); err != nil {
			abortNet()
			return ecosystem.WireUnit{}, err
		}
	}
	vmmDone := startPhase(ctx, "vmm-start")
	var process *watchedVMM
	console := &guestConsole{}
	if jail == nil {
		process, err = startFirecracker(fcSock, cfgPath, console)
	} else {
		process, err = startJailedFirecracker(jail, jc.Binary, vcpu, memMiB, console)
	}
	vmmDone()
	if err != nil {
		abortNet()
		return ecosystem.WireUnit{}, err
	}
	controlVM := &vm{fcPID: process.process.pid, process: process, diskBackend: backend, ociSpec: ociSpec, controlTransport: controlVsock, vmDir: vmDir, podIP: podIP}
	fail := func(err error) (ecosystem.WireUnit, error) {
		controlVM.controlSessions.closeAndWait()
		_ = stopFirecracker(process)
		console.logFailure(p.jobID + "/" + name)
		_ = teardownTap(tap)
		_ = os.RemoveAll(vmDir)
		return ecosystem.WireUnit{}, err
	}

	bootCtx, cancelBoot := context.WithCancel(ctx)
	defer cancelBoot()
	exited := watchVMM(bootCtx, process, cancelBoot)
	if importing != nil {
		importing.beforePhoto = func() error { return s.reserveActualRootfs(p, name, rootfs) }
		if err := importing.serveAndConnect(bootCtx, rootfs, tap, p.bridge); err != nil {
			return fail(vmmBootError(exited, err))
		}
		if err := enforceTemplateCacheBudget(importing.template); err != nil {
			fmt.Fprintf(os.Stderr, "template cache eviction: %v\n", err)
		}
	}
	if err := bootReady(bootCtx, controlVM, env.Env); err != nil {
		return fail(vmmBootError(exited, err))
	}
	mountDone := startPhase(ctx, "work-disk-mount")
	err = mountEphemeralInPod(ctx, controlVM, ephemeralMounts)
	mountDone()
	if err != nil {
		return fail(fmt.Errorf("ephemeral mounts: %w", err))
	}
	controlVM.controlSessions.closeAndWait()

	containerPorts := containerPortsFromReq(env)
	publishedPorts := make([]int, 0, len(containerPorts))
	forwards := make([]*forwardLease, 0, len(containerPorts))
	for _, containerPort := range containerPorts {
		fwd, err := allocatePortForward(podIP, containerPort)
		if err != nil {
			for i, hp := range publishedPorts {
				stopPortForward(hp, forwards[i])
			}
			return fail(fmt.Errorf("publish port %d: %w", containerPort, err))
		}
		publishedPorts = append(publishedPorts, fwd.port)
		forwards = append(forwards, fwd)
	}
	vm := &vm{
		template:    retainedTemplate,
		diskBackend: backend, ociSpec: ociSpec,
		controlTransport: controlVsock,
		jail:             jail,
		name:             name,
		tap:              tap,
		podIP:            podIP,
		fcPID:            process.process.pid,
		process:          process,
		vmDir:            vmDir,
		rootfs:           rootfs,
		image:            image,
		env:              cloneEnvMap(env.Env),
		containerPorts:   containerPorts,
		publishedPorts:   publishedPorts,
		forwards:         forwards,
	}
	p.mu.Lock()
	p.vms[name] = vm
	p.mu.Unlock()
	booted = true
	return vmEnvResp(name, vm), nil
}

func containerPortsFromReq(env ecosystem.WireUnitSpec) []int {
	ports := make([]int, 0, len(env.Ports))
	for _, p := range env.Ports {
		if p.Port > 0 {
			ports = append(ports, p.Port)
		}
	}
	if len(ports) == 0 {
		ports = []int{8022}
	}
	return ports
}

func vmEnvResp(name string, v *vm) ecosystem.WireUnit {
	resp := ecosystem.WireUnit{
		Name:           name,
		Host:           v.podIP,
		Ports:          append([]int(nil), v.containerPorts...),
		ContainerPorts: append([]int(nil), v.containerPorts...),
		PublishedHost:  publishHost,
		PublishedPorts: append([]int(nil), v.publishedPorts...),
		Status:         "running",
	}
	if len(v.publishedPorts) > 0 {
		resp.Endpoint = fmt.Sprintf("%s:%d", publishHost, v.publishedPorts[0])
	} else if len(v.containerPorts) > 0 {
		resp.Endpoint = fmt.Sprintf("%s:%d", v.podIP, v.containerPorts[0])
	}
	return resp
}

func (s *server) destroyProject(_ context.Context, projectID string) error {
	s.mu.Lock()
	p, ok := s.projects[projectID]
	if !ok {
		s.mu.Unlock()
		return errors.New("not found")
	}
	s.mu.Unlock()

	p.opMu.Lock()
	defer p.opMu.Unlock()
	return s.destroyProjectLocked(projectID, p)
}

// destroyProjectLocked owns the project's names and subnet through cleanup.
// The registered entry and opMu keep create, DELETE, TTL and rollback on the
// same lifecycle until its resources can safely pass to the next generation.
func (s *server) destroyProjectLocked(projectID string, p *project) error {
	s.mu.Lock()
	if s.projects[projectID] != p {
		s.mu.Unlock()
		return errors.New("not found")
	}
	releaseAfterCleanup := s.reserveTeardownLocked(p)
	s.mu.Unlock()
	if releaseAfterCleanup {
		defer s.releaseResources(p)
	}

	p.mu.Lock()
	p.ttlGeneration++
	if p.ttlTimer != nil {
		p.ttlTimer.Stop()
		p.ttlTimer = nil
	}
	vms := make([]*vm, 0, len(p.vms))
	for _, v := range p.vms {
		vms = append(vms, v)
	}
	p.vms = make(map[string]*vm)
	p.statusEnvs = nil
	p.mu.Unlock()

	stopJobDNS(p)
	for _, v := range vms {
		cleanupVM(v)
	}
	// Drop any leftover per-VM disks for this job (failed boots, races).
	_ = os.RemoveAll(filepath.Join(dataDir, "vms", sanitizeID(projectID)))
	teardownJobBridge(p.bridge, fmt.Sprintf("%s%d.0/24", subnetPrefix(), p.subnetOctet), p.egress)
	s.mu.Lock()
	delete(s.projects, projectID)
	s.mu.Unlock()
	s.persistState()
	return nil
}

func (s *server) removeEnvironment(p *project, name string) {
	p.mu.Lock()
	v := p.vms[name]
	delete(p.vms, name)
	p.mu.Unlock()
	cleanupVM(v)
	s.persistState()
}

func cleanupVM(v *vm) {
	if v == nil {
		return
	}
	v.controlSessions.closeAndWait()
	_ = stopFirecracker(v.process)
	teardownVMNetwork(v)
	if v.vmDir != "" {
		_ = os.RemoveAll(v.vmDir)
	}
	cleanupJail(v.jail)
	releaseTemplate(v.template)
}

func (s *server) destroyAll() {
	s.mu.Lock()
	ids := make([]string, 0, len(s.projects))
	for id := range s.projects {
		ids = append(ids, id)
	}
	s.mu.Unlock()
	for _, id := range ids {
		_ = s.destroyProject(context.Background(), id)
	}
}

func (s *server) buildNkpod(ctx context.Context, dest string) error {
	defer startPhase(ctx, "nkpod-build")()
	lease, err := acquireArtifactBuild(ctx, dest)
	if err != nil {
		return err
	}
	defer lease.Close()
	src := strings.TrimSpace(os.Getenv("NAOKI_NAOKIPOD_SRC"))
	if src == "" {
		// rootfs/ sits beside ../naokipod under source/
		src = filepath.Clean(filepath.Join(filepath.Dir(s.scripts), "..", "naokipod"))
	}
	if !nkpodNeedsBuild(src, dest) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	// systemd units often lack HOME/GOPATH; keep Go caches under dataDir.
	goHome := filepath.Join(dataDir, "go")
	// -buildvcs=false: these are deployment artifacts, so a VCS stamp buys
	// nothing, and stamping fails outright when the source is a git worktree
	// (its .git is a file pointing elsewhere) or when the service user cannot
	// read the repository. That failure looks like "error obtaining VCS status:
	// exit status 128" and stops a node from booting anything at all.
	temp, err := artifactTemp(dest)
	if err != nil {
		return err
	}
	defer os.Remove(temp)
	cmd := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", temp, ".")
	cmd.Dir = src
	cmd.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		"GOOS=linux",
		"GOARCH="+goArch(),
		"HOME="+goHome,
		"GOPATH="+filepath.Join(goHome, "gopath"),
		"GOMODCACHE="+filepath.Join(goHome, "pkg", "mod"),
		"GOCACHE="+filepath.Join(goHome, "cache"),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("build nkpod: %w: %s", err, out)
	}
	return os.Rename(temp, dest)
}

func (s *server) buildNaokiMountExt4(ctx context.Context, dest string) error {
	defer startPhase(ctx, "mount-ext4-build")()
	lease, err := acquireArtifactBuild(ctx, dest)
	if err != nil {
		return err
	}
	defer lease.Close()
	src := filepath.Join(s.scripts, "naoki-mount-ext4")
	if !nkpodNeedsBuild(src, dest) {
		// reuse timestamp check on main.go/go.mod
		if _, err := os.Stat(dest); err == nil {
			si, e1 := os.Stat(filepath.Join(src, "main.go"))
			di, e2 := os.Stat(dest)
			if e1 == nil && e2 == nil && !si.ModTime().After(di.ModTime()) {
				return nil
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	goHome := filepath.Join(dataDir, "go")
	// -buildvcs=false: these are deployment artifacts, so a VCS stamp buys
	// nothing, and stamping fails outright when the source is a git worktree
	// (its .git is a file pointing elsewhere) or when the service user cannot
	// read the repository. That failure looks like "error obtaining VCS status:
	// exit status 128" and stops a node from booting anything at all.
	temp, err := artifactTemp(dest)
	if err != nil {
		return err
	}
	defer os.Remove(temp)
	cmd := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", temp, ".")
	cmd.Dir = src
	cmd.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		"GOOS=linux",
		"GOARCH="+goArch(),
		"HOME="+goHome,
		"GOPATH="+filepath.Join(goHome, "gopath"),
		"GOMODCACHE="+filepath.Join(goHome, "pkg", "mod"),
		"GOCACHE="+filepath.Join(goHome, "cache"),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("build naoki-mount-ext4: %w: %s", err, out)
	}
	return os.Rename(temp, dest)
}

func nkpodNeedsBuild(src, dest string) bool {
	di, err := os.Stat(dest)
	if err != nil {
		return true
	}
	// Any Go source or module file of nkpod (tools live in internal/ packages)
	// or of the ecosystem module it replaces locally can change the binary.
	for _, dir := range []string{src, filepath.Join(src, "..", "services", "ecosystem")} {
		if sourceNewerThan(dir, di.ModTime()) {
			return true
		}
	}
	return false
}

func sourceNewerThan(dir string, built time.Time) bool {
	newer := false
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entries cannot be newer; keep walking
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") && name != "go.mod" && name != "go.sum" {
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(built) {
			newer = true
			return filepath.SkipAll
		}
		return nil
	})
	return newer
}

func goArch() string {
	switch runtime.GOARCH {
	case "amd64":
		return "amd64"
	default:
		return "arm64"
	}
}

func runScript(ctx context.Context, script string, args ...string) error {
	return runScriptWithEnv(ctx, script, nil, args...)
}

func runScriptWithEnv(ctx context.Context, script string, extraEnv []string, args ...string) error {
	cmd := diskToolCommand(ctx, "bash", append([]string{script}, args...)...)
	cmd.Env = append(os.Environ(), extraEnv...)
	out := &tailBuffer{limit: 8 << 10}
	cmd.Stdout, cmd.Stderr = out, out
	err := cmd.Run()
	if err != nil {
		// Keep the tail: tar/docker failures can dump multi-MB logs. Embedding
		// that whole buffer in JSON blows past the API client's 2MiB read limit
		// and surfaces as "unexpected end of JSON input".
		return fmt.Errorf("%s: %w: %s", script, err, string(out.data))
	}
	return nil
}

func trimRunOutput(out []byte, max int) string {
	if max <= 0 || len(out) <= max {
		return string(out)
	}
	return "…\n" + string(out[len(out)-max:])
}

func teardownTap(tap string) error {
	return runCmd(context.Background(), "sudo", "ip", "link", "delete", tap)
}

func startFirecracker(sock, cfg string, console *guestConsole) (*watchedVMM, error) {
	_ = os.Remove(sock)
	cmd := exec.Command("firecracker", "--api-sock", sock, "--config-file", cfg)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return startCapturedVMM(cmd, console)
}

// A trusted-init guest answers about 0.1 s after the VMM starts, so a fixed
// 500 ms poll added most of a boot. Poll fast while a ready guest is likely,
// then fall back for slow kernels (nested virtualization, legacy paths).
func nkpodPollInterval(elapsed time.Duration) time.Duration {
	if elapsed < 3*time.Second {
		return 20 * time.Millisecond
	}
	return 500 * time.Millisecond
}

func waitNkpod(ctx context.Context, v *vm) error {
	defer startPhase(ctx, "trusted-init-ready")()
	client := v.controlClient()
	defer client.CloseIdleConnections()
	url := "http://" + v.controlHost(nkpodPort) + "/healthz"
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(2 * time.Minute)
	}
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	start := time.Now()
	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			ready := resp.StatusCode == http.StatusOK
			if ready && v.diskBackend == guestDisksBackend {
				var identity struct {
					Init string `json:"init"`
				}
				ready = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&identity) == nil && identity.Init == ecosystem.TrustedInitIdentity
			}
			resp.Body.Close()
			if ready {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(nkpodPollInterval(time.Since(start))):
		}
	}
	return errors.New("nkpod timeout")
}

func podExec(ctx context.Context, v *vm, req ecosystem.WirePodExecRequest) (ecosystem.WireExecResult, error) {
	client := v.controlClient()
	defer client.CloseIdleConnections()
	body, err := json.Marshal(req)
	if err != nil {
		return ecosystem.WireExecResult{}, err
	}
	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		"http://"+v.controlHost(nkpodPort)+"/exec",
		bytes.NewReader(body),
	)
	if err != nil {
		return ecosystem.WireExecResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(httpReq)
	if err != nil {
		return ecosystem.WireExecResult{}, err
	}
	defer resp.Body.Close()
	raw, err := readBounded(resp.Body, maxPodResponseBytes)
	if err != nil {
		return ecosystem.WireExecResult{}, err
	}
	if resp.StatusCode >= 400 {
		return ecosystem.WireExecResult{}, fmt.Errorf("nkpod exec HTTP %d: %s", resp.StatusCode, raw)
	}
	var out ecosystem.WireExecResult
	if err := json.Unmarshal(raw, &out); err != nil {
		return ecosystem.WireExecResult{}, err
	}
	return out, nil
}

func podTool(ctx context.Context, v *vm, tool string, args json.RawMessage) ([]byte, int, error) {
	client := v.controlClient()
	defer client.CloseIdleConnections()
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		"http://"+v.controlHost(nkpodPort)+"/tools/"+url.PathEscape(tool),
		bytes.NewReader(args),
	)
	if err != nil {
		return nil, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, err := readBounded(resp.Body, maxPodResponseBytes)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return raw, http.StatusNotFound, nil
	}
	if resp.StatusCode >= 500 {
		return nil, 0, fmt.Errorf("nkpod tool HTTP %d: %s", resp.StatusCode, raw)
	}
	return raw, resp.StatusCode, nil
}

func runCmd(ctx context.Context, name string, args ...string) error {
	name, args = rootNetworkCommand(networkEUID(), name, args)
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := boundedCombinedOutput(cmd)
	if err != nil {
		return fmt.Errorf("%s %v: %w: %s", name, args, err, out)
	}
	return nil
}

func tapName(jobID, envName string) string {
	sum := sha256.Sum256([]byte(jobID + ":" + envName))
	name := fmt.Sprintf("%s%x", instanceTapPrefix(), sum[:4])
	if len(name) > 15 {
		name = name[:15]
	}
	return name
}

func podMAC(jobID, envName string) string {
	sum := sha256.Sum256([]byte(jobID + ":" + envName))
	return fmt.Sprintf("AA:FC:%02X:%02X:%02X:%02X", sum[0], sum[1], sum[2], sum[3])
}

func validRuntimeID(s string) bool {
	if s == "" || s == "." || s == ".." || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z') && !(c >= '0' && c <= '9') && c != '-' && c != '_' && c != '.' {
			return false
		}
	}
	return true
}

func validateUnitInputs(env ecosystem.WireUnitSpec) error {
	if !validRuntimeID(strings.TrimSpace(env.Name)) {
		return errors.New("invalid environment name")
	}
	for _, port := range env.Ports {
		if port.Port < 1 || port.Port > 65535 || port.Port == nkpodPort {
			return fmt.Errorf("invalid application port %d", port.Port)
		}
	}
	for k, value := range env.Env {
		if !validEnvName(k) || strings.ContainsRune(value, 0) {
			return fmt.Errorf("invalid environment variable %q", k)
		}
	}
	return nil
}

func sanitizeID(s string) string {
	if validRuntimeID(s) {
		return s
	}
	// Old durable records can contain unsafe IDs. Never resolve them as paths
	// during cleanup, and never collapse them onto another runtime's directory.
	sum := sha256.Sum256([]byte(s))
	return fmt.Sprintf("~%x", sum)
}

// writeErr answers with a coded error. The body keeps its "error" field and
// gains a "code": an HTTP status cannot tell a caller on the far side of the
// network whether a capability is missing or a project is gone, and on the
// provisioning path there is not even a failing status to read, because a
// failure arrives with 202. Callers branch on the code; the message is for
// people.
func writeErr(w http.ResponseWriter, status int, code ecosystem.Code, message string) {
	writeJSON(w, status, ecosystem.WireError{Code: code, Message: message})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONFile(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}
