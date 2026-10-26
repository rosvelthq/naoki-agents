package main

import "os"

// provisionalVM owns resources until bootEnvWithOverlay commits the VM.
// Abort order is an invariant, including the creation order of forwards:
//   - Forwards precede control sessions to stop published traffic before draining control.
//   - Sessions precede the VMM to drain control before its endpoint disappears.
//   - The VMM precedes the console so its sole waiter has captured the final output.
//   - The console precedes the TAP to report the failure before dismantling networking.
//   - The TAP precedes the directory to keep VM files available through network teardown.
type provisionalVM struct {
	vmDir     string
	tap       string
	process   *watchedVMM
	console   *guestConsole
	controlVM *vm
	forwards  []provisionalForward
}

type provisionalForward struct {
	hostPort int
	lease    *forwardLease
}

func (p *provisionalVM) abort(jobID, name string) {
	for _, forward := range p.forwards {
		stopPortForward(forward.hostPort, forward.lease)
	}
	if p.controlVM != nil {
		p.controlVM.controlSessions.closeAndWait()
	}
	if p.process != nil {
		_ = stopFirecracker(p.process)
	}
	if p.console != nil {
		p.console.logFailure(jobID + "/" + name)
	}
	if p.tap != "" {
		_ = teardownTap(p.tap)
	}
	if p.vmDir != "" {
		_ = os.RemoveAll(p.vmDir)
	}
}
