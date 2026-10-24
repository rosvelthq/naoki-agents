package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const runtimeStateVersion = 1

// runtimeStateStore owns snapshot through publication, so an older writer
// cannot overwrite a newer durable generation. It does not lock VM work.
type runtimeStateStore struct {
	mu            sync.Mutex
	afterSnapshot func() // optional rendezvous for persistence tests
}

// durableState is the on-disk publish gate. Boot env secrets are never stored
// here or on new guest disks (see env.go); the live guest retains them in tmpfs.
// Runtime truth is live Firecracker; this file only overlays
// metadata (ids, TTL, ports, image) onto discovered VMs.
type durableState struct {
	Version  int                       `json:"version"`
	Projects map[string]durableProject `json:"projects"`
}

type durableProject struct {
	JobID       string               `json:"jobId"`
	Bridge      string               `json:"bridge"`
	Gateway     string               `json:"gateway"`
	SubnetOctet int                  `json:"subnetOctet"`
	NextPodHost int                  `json:"nextPodHost"`
	DnsmasqPID  int                  `json:"dnsmasqPid,omitempty"`
	ExpiresAt   *time.Time           `json:"expiresAt,omitempty"`
	VMs         map[string]durableVM `json:"vms"`
}

type durableVM struct {
	process *watchedVMM // runtime-only handle; JSON stays backward compatible

	Template         string  `json:"template,omitempty"`
	DiskBackend      string  `json:"diskBackend,omitempty"`
	ControlTransport string  `json:"controlTransport,omitempty"`
	Jail             *vmJail `json:"jail,omitempty"`
	Name             string  `json:"name"`
	Tap              string  `json:"tap"`
	PodIP            string  `json:"podIp"`
	FcPID            int     `json:"fcPid"`
	VmDir            string  `json:"vmDir"`
	Rootfs           string  `json:"rootfs"`
	Image            string  `json:"image"`
	ContainerPorts   []int   `json:"containerPorts"`
	PublishedPorts   []int   `json:"publishedPorts"`
}

func runtimeStatePath() string {
	if v := strings.TrimSpace(os.Getenv("NAOKI_METALNODE_STATE")); v != "" {
		return v
	}
	return filepath.Join(dataDir, "state.json")
}

func runtimeLockPath() string {
	return runtimeStatePath() + ".lock"
}

func emptyDurableState() durableState {
	return durableState{
		Version:  runtimeStateVersion,
		Projects: map[string]durableProject{},
	}
}

func loadRuntimeState(path string) (durableState, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return emptyDurableState(), nil
		}
		return durableState{}, err
	}
	if len(raw) == 0 {
		return emptyDurableState(), nil
	}
	var st durableState
	if err := json.Unmarshal(raw, &st); err != nil {
		return durableState{}, fmt.Errorf("parse runtime state: %w", err)
	}
	if st.Projects == nil {
		st.Projects = map[string]durableProject{}
	}
	if st.Version == 0 {
		st.Version = runtimeStateVersion
	}
	return st, nil
}

func writeRuntimeState(path string, st durableState) error {
	if st.Projects == nil {
		st.Projects = map[string]durableProject{}
	}
	st.Version = runtimeStateVersion
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (s *server) snapshotDurableState() durableState {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := emptyDurableState()
	for id, p := range s.projects {
		st.Projects[id] = snapshotDurableProject(p)
	}
	return st
}

func snapshotDurableProject(p *project) durableProject {
	p.mu.RLock()
	defer p.mu.RUnlock()
	dp := durableProject{
		JobID:       p.jobID,
		Bridge:      p.bridge,
		Gateway:     p.gateway,
		SubnetOctet: p.subnetOctet,
		NextPodHost: p.nextPodHost,
		DnsmasqPID:  p.dnsmasqPID,
		VMs:         make(map[string]durableVM, len(p.vms)),
	}
	if !p.expiresAt.IsZero() {
		t := p.expiresAt.UTC()
		dp.ExpiresAt = &t
	}
	for name, v := range p.vms {
		dp.VMs[name] = durableVM{
			Template:         v.template,
			DiskBackend:      v.diskBackend,
			Jail:             v.jail,
			ControlTransport: v.controlTransport,
			Name:             name,
			Tap:              v.tap,
			PodIP:            v.podIP,
			FcPID:            v.fcPID,
			VmDir:            v.vmDir,
			Rootfs:           v.rootfs,
			Image:            v.image,
			ContainerPorts:   append([]int(nil), v.containerPorts...),
			PublishedPorts:   append([]int(nil), v.publishedPorts...),
		}
	}
	return dp
}

func (s *server) persistState() {
	s.stateStore.mu.Lock()
	defer s.stateStore.mu.Unlock()
	path := runtimeStatePath()
	st := s.snapshotDurableState()
	if s.stateStore.afterSnapshot != nil {
		s.stateStore.afterSnapshot()
	}
	if err := writeRuntimeState(path, st); err != nil {
		log.Printf("persist runtime state %s: %v", path, err)
	}
}
