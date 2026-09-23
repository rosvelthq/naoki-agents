package docker

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/docker/docker/api/types"
	"github.com/docker/go-connections/nat"
)

// ContainerReachableAddr returns host:port to dial the container from the API process.
// When the container publishes ports to the host (environment dev on Docker Desktop), the
// bound localhost address is preferred over the bridge IP.
func (r *Runtime) ContainerReachableAddr(ctx context.Context, containerID, jobID string, port int) (string, error) {
	if containerID == "" {
		return "", fmt.Errorf("container id is required")
	}
	if port <= 0 {
		return "", fmt.Errorf("port must be positive")
	}
	var insp types.ContainerJSON
	var err error
	if insp, err = r.cli.ContainerInspect(ctx, containerID); err != nil {
		return "", translateError(err)
	}
	if hostAddr, ok := publishedHostAddr(insp, port); ok {
		return hostAddr, nil
	}
	if strings.TrimSpace(jobID) == "" {
		return "", fmt.Errorf("group id is required")
	}
	networkName := r.groupNetworkName(jobID)
	if insp.NetworkSettings == nil || insp.NetworkSettings.Networks == nil {
		return "", fmt.Errorf("container %s has no network settings", containerID)
	}
	net, ok := insp.NetworkSettings.Networks[networkName]
	if !ok || net == nil || net.IPAddress == "" {
		return "", fmt.Errorf("container %s has no address on network %s", containerID, networkName)
	}
	return fmt.Sprintf("%s:%d", net.IPAddress, port), nil
}

func publishedHostAddr(insp types.ContainerJSON, port int) (string, bool) {
	if insp.NetworkSettings == nil || len(insp.NetworkSettings.Ports) == 0 {
		return "", false
	}
	wantTCP, err := nat.NewPort("tcp", strconv.Itoa(port))
	if err != nil {
		return "", false
	}
	bindings, ok := insp.NetworkSettings.Ports[wantTCP]
	if !ok || len(bindings) == 0 {
		return "", false
	}
	hostPort := strings.TrimSpace(bindings[0].HostPort)
	if hostPort == "" || hostPort == "0" {
		return "", false
	}
	hostIP := strings.TrimSpace(bindings[0].HostIP)
	if hostIP == "" || hostIP == "0.0.0.0" {
		hostIP = "127.0.0.1"
	}
	return fmt.Sprintf("%s:%s", hostIP, hostPort), true
}
