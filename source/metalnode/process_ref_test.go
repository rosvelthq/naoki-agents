package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func TestReadoptionKeepsPinnedProcessAndStateJSON(t *testing.T) {
	ownersSandbox(t)
	oldOpen, oldRead, oldLink := openProcessHandle, readCmdline, checkLinkExists
	t.Cleanup(func() { openProcessHandle, readCmdline, checkLinkExists = oldOpen, oldRead, oldLink })
	handle := &ownersProcessHandle{alive: true}
	opens := 0
	openProcessHandle = func(int) (processHandle, error) { opens++; return handle, nil }
	dir := t.TempDir()
	readCmdline = func(int) (string, error) { return "firecracker\x00--config-file\x00" + dir + "/config.json", nil }
	ref, err := pinFirecracker(42, dir)
	if err != nil {
		t.Fatal(err)
	}
	process := &watchedVMM{process: ref}
	dvm := durableFromLive(liveVM{process: process, FcPID: 42, VmDir: dir, Tap: "ntaabbccdd", PodIP: "10.57.1.2"})
	withHandle, err := json.Marshal(dvm)
	if err != nil {
		t.Fatal(err)
	}
	legacy := dvm
	legacy.process = nil
	withoutHandle, err := json.Marshal(legacy)
	if err != nil || !bytes.Equal(withHandle, withoutHandle) {
		t.Fatalf("runtime handle changed state JSON: %s %s %v", withHandle, withoutHandle, err)
	}
	openProcessHandle = func(int) (processHandle, error) { opens++; return nil, fmt.Errorf("must retain discovery handle") }
	checkLinkExists = func(string) bool { return true }
	fakeBootControl(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	v, ok := adoptDurableVM(dvm)
	if !ok || v.process != process || opens != 1 {
		ref.release()
		t.Fatalf("readoption lost process reference: ok=%v opens=%d", ok, opens)
	}
	cleanupVM(v)
	if !handle.killed || !handle.released || handle.killAttempts != 1 {
		t.Fatalf("destroy did not stop the adopted generation: %+v", handle)
	}
}
