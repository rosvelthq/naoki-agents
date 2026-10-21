// Package limits converts a NAOKIFILE's resolved limits into the Ecosystems
// contract's integers.
//
// It is its own leaf package for a boring reason with a real consequence: its only
// dependencies are naokifile and the contract, so both the environments library and
// the ticket execution library can use it. They cannot share a home — environments
// imports the execution library today, which is the coupling step 04 measured and
// deferred — and a second copy of a unit conversion is how the first one drifted.
package limits

import (
	"math"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/services/ecosystem"
)

// FromNaokifile converts a NAOKIFILE's resolved limits into the contract's
// integers, in one place, because doing it inline at each call site is how the
// two conversions drifted apart.
//
// The NAOKIFILE speaks in cores and bytes; the contract speaks in millicores and
// MiB, so a driver can answer "can I express this exactly?" instead of rounding
// in silence. Where the units do not divide evenly, memory rounds UP, and that is
// one rule with one reason: the platform must never hand a workload less than its
// NAOKIFILE asked for without saying so. Rounding up costs a little capacity at
// worst. Rounding down produces a workload that is mysteriously slow or gets
// OOM-killed, and nothing in the system says why.
//
// That rule also keeps a nonsense request failing the way it already did. MEMORY:
// 1024 is 1024 bytes — a plain number is bytes, see ParseMemoryBytes — which
// becomes 1 MiB here and is still under docker's own 6 MiB floor, so the caller is
// told, by the driver, exactly as before.
//
// An earlier version of this conversion truncated that case to zero instead.
// Every driver reads zero as "use your default", so an explicit request became a
// silent default — the precise failure this contract exists to remove, introduced
// while migrating to it. Kept in this comment because the next person doing a
// unit conversion will be tempted the same way.
//
// CPU is rounded rather than ceiled, for a different reason: millicores are finer
// than anything ParseCPUCores produces, so there is nothing to lose here and the
// only risk is float noise turning 1.234 cores into 1233 millis.
func FromNaokifile(env naokifile.Environment) ecosystem.Limits {
	lim := env.ResolvedLimits()
	return ecosystem.Limits{
		CPUMillis: int(math.Round(lim.CPUCores * 1000)),
		MemoryMiB: mibCeil(lim.MemoryBytes),
	}
}

// ForDriver rounds fractional CPU requests up to whole virtual CPUs when the
// driver cannot serve fractions. The workload must get at least what its
// NAOKIFILE asked for instead of quietly less: truncating 1.5 CPUs to 1 would
// underprovision it. Rounding up costs capacity on a microVM node.
// Memory and disk limits are unchanged.
func ForDriver(l ecosystem.Limits, decl ecosystem.Declaration) ecosystem.Limits {
	if l.CPUMillis%1000 != 0 && !decl.Supports(ecosystem.CapFractionalCPU) {
		l.CPUMillis = ((l.CPUMillis / 1000) + 1) * 1000
	}
	return l
}

// mibCeil is bytes in whole MiB, rounded up, and never zero for a non-zero ask.
// Zero means "the driver's default" to every driver, so a request must not be
// able to become one by accident.
func mibCeil(bytes uint64) int {
	const mib = 1024 * 1024
	if bytes == 0 {
		return 0
	}
	return int((bytes + mib - 1) / mib)
}
