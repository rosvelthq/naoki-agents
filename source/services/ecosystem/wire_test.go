package ecosystem

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden fixtures in testdata/")

// goldenCase is one message of the protocol. value is the canonical Go value;
// empty is where the fixture is decoded back into, so a tag change is caught in
// both directions and not just on the way out.
type goldenCase struct {
	file  string
	value any
	empty func() any
}

// goldenCases covers every message the protocol has. Each one exercises every
// field, including the ones that are omitempty, because a fixture that leaves a
// field out freezes nothing about it.
func goldenCases() []goldenCase {
	return []goldenCase{
		{
			file: "provision_request.json",
			value: WireProvisionRequest{
				TTLMinutes: 90,
				Units: []WireUnitSpec{{
					Name:  "agent",
					Image: "ghcr.io/rosvelthq/naoki-agent:1.4.2",
					Ports: []WirePort{
						{Port: 8080},
						{Port: 9090, Protocol: "udp"},
					},
					CPU:    2,
					Memory: 2147483648,
					Env: map[string]string{
						"NAOKI_ROLE":   "agent",
						"NAOKI_TICKET": "tkt_01JQ8",
					},
					Command:    []string{"/usr/bin/naoki-agent", "serve"},
					WorkingDir: "/workspace",
					Mounts: []WireMount{
						{Path: "/workspace", Ephemeral: true},
						{Path: "/opt/cache", ReadOnly: true},
					},
					RootfsSizeMB: 20480,
				}},
			},
			empty: func() any { return &WireProvisionRequest{} },
		},
		{
			file: "provision_response.json",
			value: WireEcosystem{
				ID:        "job-8f21",
				Namespace: "job-8f21.naoki.local",
				Status:    WireStatusRunning,
				Units: []WireUnit{{
					Name:           "agent",
					Host:           "10.88.0.4",
					Ports:          []int{8080, 9090},
					ContainerPorts: []int{8080, 9090},
					PublishedHost:  "nknode-03.example.internal",
					PublishedPorts: []int{34011, 34012},
					Endpoint:       "nknode-03.example.internal:34011",
					Status:         WireStatusRunning,
				}},
			},
			empty: func() any { return &WireEcosystem{} },
		},
		{
			file:  "renew_request.json",
			value: WireRenewRequest{TTLMinutes: 75},
			empty: func() any { return &WireRenewRequest{} },
		},
		{
			// The failure that arrives with HTTP 202. Without Code there is
			// nothing here a caller can branch on.
			file: "provision_failed_response.json",
			value: WireEcosystem{
				ID:        "job-8f21",
				Namespace: "job-8f21.naoki.local",
				Status:    WireStatusFailed,
				Error:     "no capacity for 2 vcpu on this node",
				Code:      CodeExhausted,
				Units: []WireUnit{{
					// Ports stays nil: on this path nknode builds the entry
					// from the name and the error alone, so "ports" is null.
					Name:   "agent",
					Status: WireStatusFailed,
					Error:  "no capacity for 2 vcpu on this node",
					Code:   CodeExhausted,
				}},
			},
			empty: func() any { return &WireEcosystem{} },
		},
		{
			file: "exec_request.json",
			value: WireExecRequest{
				Argv:           []string{"/bin/sh", "-c", "go test ./..."},
				WorkDir:        "/workspace",
				TimeoutSeconds: 900,
			},
			empty: func() any { return &WireExecRequest{} },
		},
		{
			file: "pod_exec_request.json",
			value: WirePodExecRequest{
				Argv:           []string{"/bin/sh", "-c", "go build ./..."},
				WorkDir:        "/workspace",
				TimeoutSeconds: 600,
				Env: map[string]string{
					"HOME": "/root",
					"PATH": "/usr/local/bin:/usr/bin:/bin",
				},
			},
			empty: func() any { return &WirePodExecRequest{} },
		},
		{
			file: "exec_response.json",
			value: WireExecResult{
				ExitCode: 1,
				Stdout:   "ok  \tnaokiagents/services/ecosystem\n",
				Stderr:   "FAIL\n",
			},
			empty: func() any { return &WireExecResult{} },
		},
		{
			file: "exec_failed_response.json",
			value: WireExecResult{
				Error: "nkpod did not answer",
				Code:  CodeUnavailable,
			},
			empty: func() any { return &WireExecResult{} },
		},
		{
			file: "error.json",
			value: WireError{
				Code:    CodeUnsupported,
				Message: `driver "remote" does not support "host-mounts"`,
			},
			empty: func() any { return &WireError{} },
		},
		{
			file: "tool_response.json",
			value: ToolResult{
				OK:      true,
				Content: "2 files changed, 41 insertions(+)",
			},
			empty: func() any { return &ToolResult{} },
		},
	}
}

// TestGoldenFixtures freezes the protocol. A failure here is not a broken test:
// it is a change to bytes other binaries parse, and the only correct responses
// are to undo it or to version the protocol.
//
// Regenerate deliberately with: go test -run Golden -update
func TestGoldenFixtures(t *testing.T) {
	for _, tc := range goldenCases() {
		t.Run(tc.file, func(t *testing.T) {
			path := filepath.Join("testdata", tc.file)

			encoded, err := json.MarshalIndent(tc.value, "", "  ")
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			encoded = append(encoded, '\n')

			if *update {
				if err := os.WriteFile(path, encoded, 0o644); err != nil {
					t.Fatalf("write fixture: %v", err)
				}
				t.Logf("wrote %s", path)
				return
			}

			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read fixture (run with -update to create it): %v", err)
			}
			if string(encoded) != string(want) {
				t.Errorf("the wire format changed.\n--- fixture %s\n%s\n--- encoded now\n%s",
					path, want, encoded)
			}

			// Decode too: a renamed tag on a field that happens to be empty
			// would slip past the encode comparison alone.
			back := tc.empty()
			if err := json.Unmarshal(want, back); err != nil {
				t.Fatalf("decode fixture: %v", err)
			}
			got := reflect.ValueOf(back).Elem().Interface()
			if !reflect.DeepEqual(got, tc.value) {
				t.Errorf("fixture does not decode back to the same value\n got %#v\nwant %#v", got, tc.value)
			}
		})
	}
}

// TestGoldenFixtures_CoverEveryMessage fails when a wire type is added without a
// fixture. Freezing five of six messages freezes nothing about the sixth.
func TestGoldenFixtures_CoverEveryMessage(t *testing.T) {
	covered := make(map[string]bool)
	for _, tc := range goldenCases() {
		covered[reflect.TypeOf(tc.value).Name()] = true
	}
	// Every type that crosses the network. WireUnitSpec, WirePort, WireMount
	// and WireUnit ride inside the four above and are covered through them.
	for _, name := range []string{
		"WireProvisionRequest",
		"WireEcosystem",
		"WireExecRequest",
		"WirePodExecRequest",
		"WireExecResult",
		"WireError",
		"ToolResult",
	} {
		if !covered[name] {
			t.Errorf("%s crosses the network and has no golden fixture", name)
		}
	}
}

// A host path from a caller must never pick the disk a VM boots from.
func TestProvisionIgnoresCallerRootfsTemplate(t *testing.T) {
	var req WireProvisionRequest
	body := `{"environments":[{"name":"web","rootfsTemplate":"/etc/shadow"}]}`
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatal(err)
	}
	if len(req.Units) != 1 || req.Units[0].RootfsTemplate != "" {
		t.Fatalf("rootfsTemplate decoded from the wire: %#v", req.Units)
	}
}
