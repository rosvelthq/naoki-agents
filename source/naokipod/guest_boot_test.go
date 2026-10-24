package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"naokiagents/services/ecosystem"
)

func TestGuestDiskDescriptor(t *testing.T) {
	disks := []ecosystem.BootDisk{{Device: "vda", Path: "/"}, {Device: "vdb", Path: "/work space:semicolon;colon:", New: true}, {Device: "vdc", Path: "/cache"}}
	encoded, err := ecosystem.EncodeBootDisks(disks)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(encoded, " ;:\t\n=") {
		t.Fatal("unsafe cmdline encoding")
	}
	got, err := ecosystem.ParseBootDisks(encoded)
	if err != nil || !reflect.DeepEqual(got, disks) {
		t.Fatalf("%+v %v", got, err)
	}
	for _, invalid := range []string{"", "%%%", encoded + "=", base64.RawURLEncoding.EncodeToString([]byte(`[]`)), base64.RawURLEncoding.EncodeToString([]byte(`[{"device":"vda","path":"/","unexpected":true}]`))} {
		if _, err := ecosystem.ParseBootDisks(invalid); err == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
	for _, path := range []string{"/", "/a/../b", "/run/data", "/.naoki", "/sys", "relative", "/data\x00"} {
		if _, err := ecosystem.EncodeBootDisks([]ecosystem.BootDisk{{Device: "vda", Path: "/"}, {Device: "vdb", Path: path, New: true}}); err == nil {
			t.Fatalf("accepted %q", path)
		}
	}
	for _, invalid := range [][]ecosystem.BootDisk{
		{{Device: "vda", Path: "/", New: true}},
		{{Device: "vdb", Path: "/"}},
		{{Device: "vda", Path: "/"}, {Device: "vdc", Path: "/data"}},
		{{Device: "vda", Path: "/"}, {Device: "vdb", Path: "/data"}, {Device: "vdc", Path: "/data/sub"}},
	} {
		if _, err := ecosystem.EncodeBootDisks(invalid); err == nil {
			t.Fatalf("accepted %+v", invalid)
		}
	}
}

type recordingInit struct {
	steps []initStep
	fail  string
}

func (r *recordingInit) Apply(s initStep) error {
	r.steps = append(r.steps, s)
	if s.Kind == r.fail {
		return errors.New("injected")
	}
	return nil
}

func TestGuestInitPlan(t *testing.T) {
	descriptor, err := ecosystem.EncodeBootDisks([]ecosystem.BootDisk{{Device: "vda", Path: "/"}, {Device: "vdb", Path: "/data", New: true}, {Device: "vdc", Path: "/cache"}})
	if err != nil {
		t.Fatal(err)
	}
	cmdline := "console=ttyS0 naoki.mode=boot naoki.disks=" + descriptor
	plan, err := planGuestInit(cmdline)
	if err != nil {
		t.Fatal(err)
	}
	want := []initStep{{"mount", "/dev/vda", "/newroot"}, {"grow", "/dev/vda", "/newroot"}, {"seed", "/dev/vdb", ""}, {"mount", "/dev/vdb", "/newroot/data"}, {"grow", "/dev/vdb", "/newroot/data"}, {"empty", "", "/newroot/data"}, {"mount", "/dev/vdc", "/newroot/cache"}, {"grow", "/dev/vdc", "/newroot/cache"}, {"trusted", "", "/newroot/.naoki"}, {"switch", "", "/newroot"}}
	if !reflect.DeepEqual(plan, want) {
		t.Fatalf("%+v", plan)
	}
	recorder := &recordingInit{}
	if err := executeGuestInit(plan, recorder); err != nil || !reflect.DeepEqual(recorder.steps, want) {
		t.Fatal(err)
	}
	recorder = &recordingInit{fail: "grow"}
	if err := executeGuestInit(plan, recorder); err == nil || len(recorder.steps) != 2 {
		t.Fatal("did not stop on resize failure")
	}
	for _, bad := range []string{"", "naoki.mode=export naoki.disks=" + descriptor, cmdline + " naoki.mode=boot", cmdline + " naoki.disks=" + descriptor} {
		if _, err := planGuestInit(bad); err == nil {
			t.Fatal("invalid cmdline accepted")
		}
	}
}

func TestOverlayGuestInitPlan(t *testing.T) {
	descriptor, err := ecosystem.EncodeBootDisks([]ecosystem.BootDisk{
		{Device: "vda", Path: "/", Overlay: true}, {Device: "vdb", New: true, Upper: true},
		{Device: "vdc", Path: "/data", New: true}, {Device: "vdd", Path: "/cache"},
	})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := planGuestInit("naoki.mode=boot naoki.disks=" + descriptor)
	if err != nil {
		t.Fatal(err)
	}
	want := []initStep{
		{"lower", "/dev/vda", "/lower"},
		{"seed", "/dev/vdb", ""}, {"mount", "/dev/vdb", "/upper"},
		{"grow", "/dev/vdb", "/upper"}, {"empty", "", "/upper"},
		{"overlay", "", "/newroot"},
		{"seed", "/dev/vdc", ""}, {"mount", "/dev/vdc", "/newroot/data"},
		{"grow", "/dev/vdc", "/newroot/data"}, {"empty", "", "/newroot/data"},
		{"mount", "/dev/vdd", "/newroot/cache"}, {"grow", "/dev/vdd", "/newroot/cache"},
		{"trusted", "", "/newroot/.naoki"}, {"switch", "", "/newroot"},
	}
	if !reflect.DeepEqual(plan, want) {
		t.Fatalf("plan: %+v", plan)
	}
	for i, step := range plan {
		recorder := &recordingInit{fail: step.Kind}
		if err := executeGuestInit(plan[:i+1], recorder); err == nil {
			t.Fatalf("ignored %s failure", step.Kind)
		}
		if step.Kind == "lower" && len(recorder.steps) != 1 {
			t.Fatal("did not fail closed on lower mount")
		}
	}
}

func TestGuestResizeTarget(t *testing.T) {
	for _, size := range []uint64{64 << 20, 2 << 30, 32 << 30} {
		for _, block := range []uint64{1024, 4096} {
			got, err := resizeTarget(size, block)
			if err != nil || got != size/block {
				t.Fatalf("%d %v", got, err)
			}
		}
	}
	for _, pair := range [][2]uint64{{0, 4096}, {32 << 20, 4096}, {64 << 20, 0}, {64 << 20, 3000}, {(64 << 20) + 1, 4096}} {
		if _, err := resizeTarget(pair[0], pair[1]); err == nil {
			t.Fatalf("accepted %v", pair)
		}
	}
}

func TestGuestSeedSparseWriter(t *testing.T) {
	seed := make([]byte, seedSize)
	copy(seed[1024:], "seed metadata")
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(seed); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	file, err := os.CreateTemp(t.TempDir(), "disk")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := file.Truncate(seedSize * 2); err != nil {
		t.Fatal(err)
	}
	if err := writeSparseSeed(file, bytes.NewReader(compressed.Bytes())); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	actual, err := io.ReadAll(io.LimitReader(file, seedSize))
	if err != nil || !bytes.Equal(actual, seed) {
		t.Fatal("seed mismatch", err)
	}
	info, err := file.Stat()
	if err != nil || info.Size() != seedSize*2 {
		t.Fatal("seed truncated device", err)
	}
	if err := writeSparseSeed(file, bytes.NewReader(compressed.Bytes()[:compressed.Len()-4])); err == nil {
		t.Fatal("damaged gzip accepted")
	}
}

func TestGuestWorkloadAssembly(t *testing.T) {
	spec := ecosystem.OCIStartSpec{Entrypoint: []string{"entry", "a b"}, Cmd: []string{"arg'quoted", "$(not shell)"}, Env: []string{"PATH=/image", "A=image", "BAD-NAME=drop", "NOVALUE", "A=last"}, WorkingDir: "/image"}
	argv, env, dir, err := workloadCommand(spec, map[string]string{"A": "runtime\nvalue", "PATH": "/runtime"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(argv, []string{"entry", "a b", "arg'quoted", "$(not shell)"}) || dir != "/image" {
		t.Fatal(argv, dir)
	}
	if !reflect.DeepEqual(env, []string{"A=runtime\nvalue", "NOVALUE=NOVALUE", "PATH=/runtime"}) {
		t.Fatal(env)
	}
	_, env, dir, err = workloadCommand(ecosystem.OCIStartSpec{}, nil)
	if err != nil || dir != "/" || !reflect.DeepEqual(env, []string{"PATH=" + workloadPath}) {
		t.Fatal(env, dir, err)
	}
	if _, _, _, err := workloadCommand(ecosystem.OCIStartSpec{Cmd: []string{"x\x00y"}}, nil); err == nil {
		t.Fatal("NUL accepted")
	}
}

func TestGuestBootSpecAndLegacyCompatibility(t *testing.T) {
	store := testBootEnvStore(t)
	spec := ecosystem.BootSpec{Env: map[string]string{"A": "runtime"}, OCI: ecosystem.OCIStartSpec{Cmd: []string{"/bin/app"}, Env: []string{"BAD-NAME=dropped"}}}
	raw, _ := json.Marshal(spec)
	w := httptest.NewRecorder()
	store.serveSpecHTTP(w, httptest.NewRequest(http.MethodPut, "/boot-spec", bytes.NewReader(raw)))
	if w.Code != http.StatusNoContent {
		t.Fatal(w.Code, w.Body.String())
	}
	saved, err := os.ReadFile(filepath.Join(store.dir, "oci.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got ecosystem.OCIStartSpec
	if json.Unmarshal(saved, &got) != nil || !reflect.DeepEqual(got, spec.OCI) {
		t.Fatal(string(saved))
	}
	if _, err := os.Stat(filepath.Join(store.dir, "runtime.env.ready")); err != nil {
		t.Fatal(err)
	}
	// The old handler and flat-map protocol remain fully supported.
	if w := putTestBootEnv(t, store, map[string]string{"OLD": "payload"}); w.Code != http.StatusNoContent {
		t.Fatal(w.Code)
	}
	for _, bad := range []string{`{"env":null}`, `{"env":{"BAD-NAME":"secret"}}`, `{"env":{},"oci":{}} {}`, strings.Repeat(" ", ecosystem.BootSpecMaxBytes) + `{"env":{}}`} {
		fresh := testBootEnvStore(t)
		w := httptest.NewRecorder()
		fresh.serveSpecHTTP(w, httptest.NewRequest(http.MethodPut, "/boot-spec", strings.NewReader(bad)))
		if w.Code != http.StatusBadRequest {
			t.Fatal(w.Code)
		}
		if _, err := os.Stat(filepath.Join(fresh.dir, "runtime.env.ready")); !os.IsNotExist(err) {
			t.Fatal("invalid spec became ready")
		}
	}
	store.prepare = func(string) error { return errors.New("no tmpfs") }
	w = httptest.NewRecorder()
	store.serveSpecHTTP(w, httptest.NewRequest(http.MethodPut, "/boot-spec", bytes.NewReader(raw)))
	if w.Code != http.StatusInternalServerError {
		t.Fatal(w.Code)
	}
}
