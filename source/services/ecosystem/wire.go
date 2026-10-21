package ecosystem

import "net/http"

// The types in this file are the nknode protocol, field for field and tag for
// tag as it is spoken today between the control plane and nknode. They live
// here so that there is exactly one definition: before this package they were
// unexported in the legacy nknode client, now deleted, with a
// second copy inside source/metalnode.
//
// The Go names use this package's vocabulary (ecosystem, unit) and the JSON
// tags keep the protocol's (project, environment). The tags are the contract —
// the golden fixtures in testdata/ freeze them, and changing one is a breaking
// protocol change by definition.
//
// One field is new: Code. Everything else already travels.

// WireStatus values are the only two statuses the protocol uses.
const (
	// WireStatusRunning is the success status. Note that it arrives with HTTP
	// 202, not 200.
	WireStatusRunning = "running"

	// WireStatusFailed is a provisioning failure. It also arrives with HTTP
	// 202 and a 2xx body: the status field, not the HTTP code, is what says
	// the call failed.
	WireStatusFailed = "failed"
)

// WireProvisionRequest is the body of POST /v1/projects/{id}/environments.
// The project id travels in the path, not in the body.
type WireProvisionRequest struct {
	// Units is "environments" on the wire.
	Units []WireUnitSpec `json:"environments"`

	// TTLMinutes is whole minutes. Zero means the node's configured default.
	TTLMinutes int `json:"ttlMinutes"`
}

// WireRenewRequest is the body of POST /v1/projects/{id}/ttl.
type WireRenewRequest struct {
	TTLMinutes int `json:"ttlMinutes"`
}

// WireUnitSpec is one unit to bring up.
type WireUnitSpec struct {
	Name  string     `json:"name"`
	Image string     `json:"image"`
	Ports []WirePort `json:"ports"`

	// CPU is whole cores. There is no field for a fraction. Zero means the
	// node's default of one.
	CPU int `json:"cpu,omitempty"`

	// Memory is bytes, despite the name. nknode divides by 1 MiB and truncates
	// (source/metalnode/main.go: memMiB := env.Memory / (1024 * 1024)), so a
	// value that is not a whole number of MiB silently becomes less memory than
	// was asked for. Zero means the node's default of 512 MiB.
	Memory int `json:"memory,omitempty"`

	Env        map[string]string `json:"env,omitempty"`
	Command    []string          `json:"command,omitempty"`
	WorkingDir string            `json:"workingDir,omitempty"`
	Mounts     []WireMount       `json:"mounts,omitempty"`

	// RootfsTemplate is an nknode-local ext4 template. It is used internally
	// for short-lived image verification VMs instead of resolving Image. It is
	// a host path, so it never travels on the wire.
	RootfsTemplate string `json:"-"`

	// RootfsSizeMB grows the unit's disk, in whole MiB despite the name
	// (source/metalnode/rootfs.go: sizeMB * 1024 * 1024). It is a floor, not a
	// cap: growRootfs never shrinks below the template, so a smaller value is
	// ignored. nknode has had this field since image builds needed room for
	// docker layers, but the control plane's own client never declared it, so
	// no caller could ask for it. Limits.DiskMiB maps here.
	RootfsSizeMB int `json:"rootfsSizeMB,omitempty"`
}

// WirePort is a port the unit listens on. There is no field for a requested
// host-side port: the node assigns those.
type WirePort struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol,omitempty"`
}

// WireMount is a path inside the unit. There is no host path: a caller cannot
// name a file on the node's disk.
type WireMount struct {
	Path      string `json:"path"`
	Ephemeral bool   `json:"ephemeral"`
	ReadOnly  bool   `json:"readOnly,omitempty"`
}

// WireEcosystem is the response to provision, inspect and any project read.
type WireEcosystem struct {
	ID string `json:"projectId"`

	// Namespace is the in-ecosystem DNS suffix. It is derived from the id
	// ("<id>.naoki.local"), so it carries no information the id does not, and
	// nothing in the contract is built from it.
	Namespace string `json:"namespace"`

	// Status is WireStatusRunning or WireStatusFailed.
	Status string `json:"status"`

	// Error is the human-readable reason when Status is WireStatusFailed.
	Error string `json:"error,omitempty"`

	// Code classifies that reason. It is the one field this contract adds to
	// the protocol, and the reason it exists is that an HTTP status cannot say
	// whether a driver lacks a capability or ran out of room — and on this
	// path there is not even an HTTP status to read, because a failure arrives
	// with 202. Absent or unrecognized, it reads as CodeInternal.
	Code Code `json:"code,omitempty"`

	// Units is "environments" on the wire.
	Units []WireUnit `json:"environments"`
}

// WireUnit is the state of one unit.
type WireUnit struct {
	Name string `json:"name"`

	// Host is the address inside the ecosystem.
	Host string `json:"host"`

	// Ports and ContainerPorts carry the same value: the ports the process
	// inside the unit listens on. Ports is the older name and nknode still
	// emits both, so a reader prefers ContainerPorts and falls back to Ports.
	Ports          []int `json:"ports"`
	ContainerPorts []int `json:"containerPorts,omitempty"`

	// PublishedHost is the address outside the ecosystem. Empty means the node
	// does not republish, and then Host is the only address.
	PublishedHost string `json:"publishedHost,omitempty"`

	// PublishedPorts is index-parallel to ContainerPorts: the nth published
	// port belongs to the nth container port.
	PublishedPorts []int `json:"publishedPorts,omitempty"`

	// Endpoint is a host:port string the node formats for logs.
	Endpoint string `json:"endpoint"`

	Status string `json:"status"`
	Error  string `json:"error,omitempty"`

	// Code classifies Error. See WireEcosystem.Code.
	Code Code `json:"code,omitempty"`
}

// There are two exec legs, not one, and they are different messages:
//
//	control plane -> nknode   WireExecRequest      (no env)
//	nknode        -> nkpod    WirePodExecRequest   (env is the point)
//
// Today a single struct in nknode serves both, decoding the first and encoding
// the second with attachBootEnv overwriting env in between
// (source/metalnode/env.go:18). That is why the first leg appears to have an
// env field: it does, and whatever a caller puts there is discarded before
// anything runs. Splitting them is what stops a caller from setting a value
// that cannot have an effect.

// WireExecRequest is the body of POST .../environments/{name}/exec, the leg the
// control plane speaks. Unit.Env at provision time is how environment gets set;
// there is no per-exec env on this leg.
type WireExecRequest struct {
	Argv []string `json:"command"`

	WorkDir string `json:"workDir,omitempty"`

	// TimeoutSeconds is whole seconds. Zero means the node's default.
	TimeoutSeconds int `json:"timeoutSeconds"`
}

// WirePodExecRequest is the body nknode sends to nkpod's /exec. Env here is
// the unit's boot-time snapshot, applied to this one process and its children
// and never persisted (source/naokipod/main.go).
//
// nkpod answers with a WireExecResult, and its tools answer with a ToolResult:
// the response side of this leg is already the same contract.
type WirePodExecRequest struct {
	Argv    []string          `json:"command"`
	WorkDir string            `json:"workDir,omitempty"`
	Env     map[string]string `json:"env,omitempty"`

	// TimeoutSeconds is on the wire and nkpod does not read it: handleExec
	// calls cmd.Run() with no deadline at all (source/naokipod/main.go), so the
	// only thing bounding a command is nknode's own HTTP timeout. The field
	// stays because it is what nknode sends today, and dropping a field is a
	// protocol decision that deserves its own change rather than arriving as a
	// side effect of moving a type. Whoever gives nkpod a real deadline has the
	// field waiting.
	TimeoutSeconds int `json:"timeoutSeconds"`
}

// WireExecResult is the result of a command that ran. A non-zero ExitCode is
// a result; Error means the command could not be run.
type WireExecResult struct {
	ExitCode int    `json:"exitCode"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	Error    string `json:"error,omitempty"`

	// Code classifies Error. See WireEcosystem.Code.
	Code Code `json:"code,omitempty"`
}

// CodeForStatus maps an HTTP status to a Code, for a response whose body
// carried no code: an older node, or a failure produced by something in front
// of it. It is a fallback, never the primary source — that is why Code exists
// on every response body in this file.
func CodeForStatus(status int) Code {
	switch status {
	case http.StatusUnauthorized:
		return CodeUnauthenticated
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return CodeInvalid
	case http.StatusNotFound:
		return CodeNotFound
	case http.StatusConflict:
		return CodeConflict
	case http.StatusTooManyRequests, http.StatusInsufficientStorage:
		return CodeExhausted
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return CodeUnavailable
	default:
		return CodeInternal
	}
}
