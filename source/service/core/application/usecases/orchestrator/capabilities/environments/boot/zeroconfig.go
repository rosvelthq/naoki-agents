package boot

import (
	"fmt"
	"hash/fnv"

	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/naokifile"
)

// devHostPortLow/High bound the host-port range used for zero-config development
// boots. It sits above the ephemeral range typical apps use and below 60000 to
// stay clear of the OS ephemeral range, giving ~20k slots.
const (
	devHostPortLow  = 20000
	devHostPortHigh = 45000
)

// DevHostPortFor derives a deterministic host port for a zero-config development
// environment/service. Determinism keeps the published preview port stable for a
// given (environmentID, serviceKey) across reboots; the wide range makes cross-
// environment collisions unlikely. This is a development-only convenience — the
// strict pipeline path still uses explicit compose-style host ports from the
// evaluated NAOKIFILE.
func DevHostPortFor(environmentID, serviceKey string) uint16 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(environmentID))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(serviceKey))
	span := uint32(devHostPortHigh - devHostPortLow)
	return uint16(devHostPortLow + int(h.Sum32()%span))
}

// UniversalDevBaseImage is the container base for zero-config development boots:
// a linked repo that ships no evaluated OCI image and/or no NAOKIFILE. Node is
// mandatory here because the boot readiness probe (WaitEnvironmentReady) shells
// out to `node -e` for the HTTP health check, so a node base guarantees health
// checks work regardless of the repo's own stack. This mirrors Cursor's model:
// a universal base image + agent-led setup, no repo Dockerfile required.
const UniversalDevBaseImage = "node:20-bookworm"

// SynthesizeZeroConfigNaokifile builds a best-effort, domain-valid, runnable
// NAOKIFILE for a repository that ships none. It boots on the universal base
// image, auto-detects the package manager in SETUP, and starts a dev server in
// RUN. The result is the seed the session agent later refines into a committed
// NAOKIFILE — the NAOKIFILE is an output of working the repo, not a precondition
// for booting it. Only used on the development value target; production/pipeline
// boots keep the strict evaluated-image gate.
func SynthesizeZeroConfigNaokifile(imageName string, hostPort, containerPort uint16) naokifile.Naokifile {
	if containerPort == 0 {
		containerPort = domainenvironment.DefaultPort
	}
	if hostPort == 0 {
		hostPort = containerPort
	}
	if imageName == "" {
		imageName = "zeroconfig"
	}
	return naokifile.Naokifile{
		Compiler: "zeroconfig",
		Tag:      "dev",
		Image: naokifile.Image{
			Name:    imageName,
			Base:    UniversalDevBaseImage,
			Workdir: "/workspace",
			Ports:   []string{fmt.Sprintf("%d:%d", hostPort, containerPort)},
			// Zero-config never bakes an OCI image (boot runs on the base directly);
			// a no-op BUILD keeps the document domain-valid for later promotion.
			Build: naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}},
		},
		Workflows: naokifile.Workflows{
			Scripts: map[string]naokifile.Script{
				naokifile.SetupScriptName: {{Kind: naokifile.ActionRun, Run: zeroConfigSetupScript}},
				naokifile.RunScriptName:   {{Kind: naokifile.ActionRun, Run: zeroConfigRunScript(containerPort)}},
			},
		},
	}
}

// zeroConfigSetupScript auto-detects the dependency manifest and installs.
// Node stacks work on the universal base out of the box; other ecosystems fall
// through to a no-op and are left to agent-led setup.
const zeroConfigSetupScript = `set -e
if [ -f package.json ]; then
  if [ -f pnpm-lock.yaml ]; then corepack enable && pnpm install --prefer-offline || pnpm install;
  elif [ -f yarn.lock ]; then corepack enable && yarn install || yarn install;
  else npm install; fi
else
  echo "zero-config: no package.json; skipping install (agent will configure setup)"
fi`

// zeroConfigRunScript starts a long-running dev server bound to the resolved
// port. It prefers an explicit npm start, then common Node entrypoints. When it
// cannot infer a start command it holds the container open so the agent can
// start the process itself instead of the boot failing.
func zeroConfigRunScript(port uint16) string {
	return fmt.Sprintf(`export PORT=%d
if [ -f package.json ] && grep -q '"start"' package.json; then exec npm start;
elif [ -f server.js ]; then exec node server.js;
elif [ -f index.js ]; then exec node index.js;
elif [ -f app.js ]; then exec node app.js;
else
  echo "zero-config: could not infer a start command; workspace is live for agent-led start"
  tail -f /dev/null
fi`, port)
}
