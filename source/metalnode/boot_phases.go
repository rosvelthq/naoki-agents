package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"naokiagents/services/ecosystem"
)

type bootVMConfig struct {
	cfgPath, fcSock     string
	resources, readOnly []string
	ephemeralMounts     []ecosystem.WireMount
}

// bootAttempt is the state one VM boot accumulates across its phases. The
// phases only acquire; owner and the single defer in bootEnvWithOverlay
// release, so a phase never cleans up after itself.
type bootAttempt struct {
	s                *server
	p                *project
	env              ecosystem.WireUnitSpec
	backend          string
	overlay          bool
	upgradeControl   bool
	name             string
	image            string
	rootfsTemplate   string
	memMiB           int
	vcpu             int
	vmDir            string
	nkpodBin         string
	jail             *vmJail
	jc               jailConfig
	owner            provisionalVM
	rootfs           string
	ociSpec          ecosystem.OCIStartSpec
	importing        *guestImportSession
	retainedTemplate string
	tap              string
	podIP            string
	cfg              bootVMConfig
	containerPorts   []int
	publishedPorts   []int
	forwards         []*forwardLease
	cancelBoot       context.CancelFunc
	kernelDone       func()
}

func (b *bootAttempt) validateBootRequest(_ context.Context) error {
	if b.backend != guestDisksBackend && b.backend != legacyDisksBackend {
		return fmt.Errorf("unknown disk backend %q", b.backend)
	}
	if !validRuntimeID(b.p.jobID) {
		return errors.New("invalid projectId")
	}
	if err := validateUnitInputs(b.env); err != nil {
		return err
	}
	b.name = strings.TrimSpace(b.env.Name)
	b.image = strings.TrimSpace(b.env.Image)
	b.rootfsTemplate = strings.TrimSpace(b.env.RootfsTemplate)
	if b.overlay && (b.backend != guestDisksBackend || b.rootfsTemplate == "") {
		return errors.New("overlay requires a guest-disks verify photo")
	}
	if b.name == "" || (b.image == "" && b.rootfsTemplate == "") {
		return errors.New("name and image or rootfs template required")
	}
	b.memMiB = b.env.Memory / (1024 * 1024)
	if b.memMiB <= 0 {
		b.memMiB = 512
	}
	b.vcpu = b.env.CPU
	if b.vcpu <= 0 {
		b.vcpu = 1
	}
	return nil
}

func (b *bootAttempt) ensureBootArtifacts(ctx context.Context) error {
	b.nkpodBin = filepath.Join(dataDir, "nkpod")
	if b.backend == guestDisksBackend {
		if err := bootArtifacts.verify(filepath.Join(dataDir, "vmlinux"), initramfsPath(), os.Getenv("NAOKI_KERNEL_SHA256"), os.Getenv("NAOKI_INITRAMFS_SHA256")); err != nil {
			return err
		}
		b.kernelDone()
	} else {
		if err := runScript(ctx, filepath.Join(b.s.scripts, "ensure-kernel.sh")); err != nil {
			return fmt.Errorf("kernel: %w", err)
		}
		b.kernelDone()
		if err := b.s.buildNkpod(ctx, b.nkpodBin); err != nil {
			return err
		}
		if err := b.s.buildNaokiMountExt4(ctx, filepath.Join(dataDir, "naoki-mount-ext4")); err != nil {
			return err
		}
	}
	return nil
}

func (b *bootAttempt) prepareRootfs(ctx context.Context) error {
	if err := os.MkdirAll(b.vmDir, 0o755); err != nil {
		return err
	}
	b.owner.vmDir = b.vmDir
	cloneTemplate := func(template string) error {
		retainTemplate(template)
		b.retainedTemplate = template
		defer startPhase(ctx, "clone")()
		if err := b.s.reserveActualRootfs(b.p, b.name, template); err != nil {
			return err
		}
		if b.p.buildLimited {
			if err := checkBuildDisksForBackend(b.backend, template); err != nil {
				return err
			}
		}
		if b.backend == guestDisksBackend {
			var err error
			b.ociSpec, err = readTemplateStartSpec(template)
			if err != nil {
				return err
			}
			return cloneGuestRootfs(template, b.rootfs, b.env.RootfsSizeMB)
		}
		if err := cloneRootfsForVM(template, b.rootfs); err != nil {
			return fmt.Errorf("rootfs clone: %w", err)
		}
		return nil
	}
	var rootfsErr error
	if b.rootfsTemplate != "" {
		lock := templateLock(b.rootfsTemplate)
		lock.RLock()
		if rootfsErr = b.s.pendingTemplateReadable(ctx, b.rootfsTemplate); rootfsErr != nil {
			// Retirement forbids new readers even while an existing VM retains it.
		} else if b.overlay {
			retainTemplate(b.rootfsTemplate)
			b.retainedTemplate = b.rootfsTemplate
			b.rootfs = b.rootfsTemplate
			b.ociSpec, rootfsErr = readTemplateStartSpec(b.rootfsTemplate)
			if rootfsErr == nil {
				rootfsErr = b.s.reserveRootfsBytes(b.p, b.name, ephemeralEstimateBytes)
			}
		} else {
			rootfsErr = cloneTemplate(b.rootfsTemplate)
		}
		lock.RUnlock()
	} else if b.backend == guestDisksBackend {
		b.importing, b.ociSpec, rootfsErr = prepareGuestImage(ctx, b.image, b.rootfs, b.env.RootfsSizeMB, cloneTemplate, func(size uint64) error { return b.s.reserveRootfsBytes(b.p, b.name, addResource(size, size)) })
		if rootfsErr == nil && b.importing != nil {
			retainTemplate(b.importing.template)
			b.retainedTemplate = b.importing.template
			rootfsErr = b.s.reserveActualRootfs(b.p, b.name, b.rootfs)
		}
	} else {
		rootfsErr = withTemplateRootfs(ctx, b.s.scripts, b.image, b.nkpodBin, cloneTemplate)
	}
	if rootfsErr != nil {
		return rootfsErr
	}

	return nil
}

func (b *bootAttempt) attachNetwork(ctx context.Context) error {
	b.tap = tapName(b.p.jobID, b.name)
	b.podIP = b.p.allocPodIP()
	tapDone := startPhase(ctx, "network-tap")
	var netErr error
	bridge := b.p.bridge
	if b.importing != nil {
		bridge = ""
	}
	if b.jail == nil {
		netErr = attachTapToBridge(ctx, b.tap, bridge)
	} else {
		netErr = attachOwnedTapToBridge(ctx, b.tap, bridge, b.jail.UID)
	}
	tapDone()
	if err := netErr; err != nil {
		return fmt.Errorf("network: %w", err)
	}
	b.owner.tap = b.tap
	return nil
}

func (b *bootAttempt) buildVMConfig(ctx context.Context) error {
	// Restored pre-H2 pending builds have no transport metadata. Upgrade only
	// their verification clone; H3 does the same inside its helper when enabled.
	if b.backend != guestDisksBackend && b.upgradeControl && !diskHelperEnabled() {
		if err := upgradeLegacyBuildAgent(b.rootfs, b.nkpodBin); err != nil {
			return fmt.Errorf("upgrade verification agent: %w", err)
		}
	}
	rootDone := startPhase(ctx, "root-prepare")
	err := prepareVMRootfs(ctx, b.backend, b.rootfs, b.env.RootfsSizeMB)
	rootDone()
	if err != nil {
		return fmt.Errorf("prepare rootfs: %w", err)
	}

	ephemeralMounts := resolveEphemeralMounts(b.env.Mounts)
	drives := []any{bootRootDrive(b.backend, b.rootfs)}
	resources := []string{filepath.Join(dataDir, "vmlinux"), b.rootfs, filepath.Join(b.vmDir, "config.json")}
	var readOnly []string
	if b.overlay {
		drives[0].(map[string]any)["is_read_only"] = true
		readOnly = append(readOnly, b.rootfs)
		upper := filepath.Join(b.vmDir, "upper.ext4")
		info, err := os.Stat(b.rootfs)
		if err != nil {
			return err
		}
		if info.Size()%(1<<20) != 0 {
			return errors.New("verify photo size must be whole MiB")
		}
		if err := createGuestWorkDisk(upper, int(info.Size()>>20)); err != nil {
			return err
		}
		resources = append(resources, upper)
		drives = append(drives, map[string]any{"drive_id": "upper", "path_on_host": upper, "is_root_device": false, "is_read_only": false})
	}
	if b.backend == guestDisksBackend {
		resources = append(resources, initramfsPath())
	}
	sizeMB := ephemeralSizeMB()
	for i, m := range ephemeralMounts {
		volPath := filepath.Join(b.vmDir, fmt.Sprintf("ephemeral-%d.ext4", i))
		workDone := startPhase(ctx, fmt.Sprintf("work-disk-%d", i))
		err := createVMWorkDisk(b.backend, volPath, sizeMB)
		workDone()
		if err != nil {
			return fmt.Errorf("ephemeral volume %s: %w", m.Path, err)
		}
		resources = append(resources, volPath)
		drives = append(drives, map[string]any{
			"drive_id":       fmt.Sprintf("ephemeral%d", i),
			"path_on_host":   volPath,
			"is_root_device": false,
			"is_read_only":   false,
		})
	}

	fcSock := filepath.Join(b.vmDir, "firecracker.sock")
	cfgPath := filepath.Join(b.vmDir, "config.json")
	boot, err := bootSourceWithOverlay(b.backend, filepath.Join(dataDir, "vmlinux"), initramfsPath(), b.podIP, b.p.gateway, ephemeralMounts, b.importing != nil, b.overlay)
	if err != nil {
		return err
	}

	cfg := map[string]any{
		"boot-source": boot,
		"drives":      drives,
		"vsock":       vsockConfig(b.vmDir),
		"network-interfaces": []any{
			map[string]any{
				"iface_id":      "eth0",
				"guest_mac":     podMAC(b.p.jobID, b.name),
				"host_dev_name": b.tap,
			},
		},
		"machine-config": map[string]any{
			"vcpu_count":   b.vcpu,
			"mem_size_mib": b.memMiB,
		},
	}
	applyNestedVirtPolicy(cfg, runtime.GOARCH, os.Getenv("NAOKI_EXPOSE_NESTED_VIRT"))
	applyIOLimits(cfg)
	if b.jail != nil {
		if err := translateJailConfig(cfg, b.vmDir, readOnly...); err != nil {
			return err
		}
	}
	if err := writeJSONFile(cfgPath, cfg); err != nil {
		return err
	}

	b.cfg = bootVMConfig{cfgPath: cfgPath, fcSock: fcSock, resources: resources, readOnly: readOnly, ephemeralMounts: ephemeralMounts}
	return nil
}

func (b *bootAttempt) startVMM(ctx context.Context) error {
	var err error
	if b.jail != nil {
		stageDone := startPhase(ctx, "jail-stage")
		err := stageJail(b.jail, b.cfg.resources, b.cfg.readOnly...)
		stageDone()
		if err != nil {
			return err
		}
	}
	if b.importing != nil {
		if err := b.importing.listen(b.vmDir, b.jail); err != nil {
			return err
		}
	}
	vmmDone := startPhase(ctx, "vmm-start")
	var process *watchedVMM
	console := &guestConsole{}
	if b.jail == nil {
		process, err = startFirecracker(b.cfg.fcSock, b.cfg.cfgPath, console)
	} else {
		process, err = startJailedFirecracker(b.jail, b.jc.Binary, b.vcpu, b.memMiB, console)
	}
	vmmDone()
	if err != nil {
		return err
	}
	controlVM := &vm{fcPID: process.process.pid, process: process, diskBackend: b.backend, ociSpec: b.ociSpec, controlTransport: controlVsock, vmDir: b.vmDir, podIP: b.podIP}
	b.owner.process, b.owner.console, b.owner.controlVM = process, console, controlVM

	return nil
}

func (b *bootAttempt) awaitReady(ctx, bootCtx context.Context) error {
	exited := watchVMM(bootCtx, b.owner.process, b.cancelBoot)
	if b.importing != nil {
		b.importing.beforePhoto = func() error { return b.s.reserveActualRootfs(b.p, b.name, b.rootfs) }
		if err := b.importing.serveAndConnect(bootCtx, b.rootfs, b.tap, b.p.bridge); err != nil {
			return vmmBootError(exited, err)
		}
		if err := enforceTemplateCacheBudget(b.importing.template); err != nil {
			fmt.Fprintf(os.Stderr, "template cache eviction: %v\n", err)
		}
	}
	if err := bootReady(bootCtx, b.owner.controlVM, b.env.Env); err != nil {
		return vmmBootError(exited, err)
	}
	mountDone := startPhase(ctx, "work-disk-mount")
	err := mountEphemeralInPod(ctx, b.owner.controlVM, b.cfg.ephemeralMounts)
	mountDone()
	if err != nil {
		return fmt.Errorf("ephemeral mounts: %w", err)
	}
	b.owner.controlVM.controlSessions.closeAndWait()

	return nil
}

func (b *bootAttempt) publishPorts(_ context.Context) error {
	b.containerPorts = containerPortsFromReq(b.env)
	b.publishedPorts = make([]int, 0, len(b.containerPorts))
	b.forwards = make([]*forwardLease, 0, len(b.containerPorts))
	for _, containerPort := range b.containerPorts {
		fwd, err := allocatePortForward(b.podIP, containerPort)
		if err != nil {
			return fmt.Errorf("publish port %d: %w", containerPort, err)
		}
		b.owner.forwards = append(b.owner.forwards, provisionalForward{hostPort: fwd.port, lease: fwd})
		b.publishedPorts = append(b.publishedPorts, fwd.port)
		b.forwards = append(b.forwards, fwd)
	}
	return nil
}
