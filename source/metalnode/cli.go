package main

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
)

func runCLI(args []string) int {
	if len(args) == 0 {
		printUsage(os.Stderr)
		return 2
	}
	switch args[0] {
	case "disk-worker":
		if len(args) != 1 {
			return 2
		}
		if err := runDiskWorker(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "disk-oci":
		if err := runDiskOCI(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "serve":
		runServe()
		return 0
	case "version", "-version", "--version":
		fmt.Printf("nknode %s/%s\n", runtime.GOOS, runtime.GOARCH)
		return 0
	case "status":
		return cmdStatus()
	case "list":
		return cmdList()
	case "rootfs-env-path":
		if len(args) != 2 {
			return 2
		}
		root, err := os.OpenRoot(args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer root.Close()
		path, err := guestParentPath(root, "usr/local/lib/naoki/runtime.env")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println(path)
		return 0
	case "rootfs-apply":
		if len(args) != 3 {
			fmt.Fprintln(os.Stderr, "usage: nknode rootfs-apply <guest-tree> <trusted-overlay>")
			return 2
		}
		if err := applyRootfsContract(args[1], args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "oci":
		return runOCI(args[1:])
	case "oci-build":
		return runOCIBuild(args[1:])
	case "oci-push":
		return runOCIPush(args[1:])
	case "help", "-h", "--help":
		printUsage(os.Stdout)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		printUsage(os.Stderr)
		return 2
	}
}

func printUsage(w *os.File) {
	fmt.Fprintf(w, `nknode — Naoki Firecracker node agent

Usage:
  nknode serve              Start the HTTP daemon (systemd entrypoint)
  nknode version            Print version
  nknode status             Show durable runtime map + summary (read-only)
  nknode list               List projects from durable state (read-only)
  nknode oci <command>      OCI image helper for rootfs construction
  nknode oci-build <flags>  Build an OCI layout from a rootfs tar on stdin
  nknode oci-push <flags>   Push the single image in an OCI layout
  nknode help               Show this help

Read-only commands never run cleanup or mutate host networking.
Do not invoke a bare "nknode" expecting a CLI listing — that used to start
the server and wipe bridges. Always use an explicit subcommand.
`)
}

func cmdStatus() int {
	path := runtimeStatePath()
	st, err := loadRuntimeState(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "status: load %s: %v\n", path, err)
		return 1
	}
	projects := 0
	vms := 0
	for _, p := range st.Projects {
		projects++
		vms += len(p.VMs)
	}
	fmt.Printf("state=%s projects=%d vms=%d\n", path, projects, vms)
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "status: encode: %v\n", err)
		return 1
	}
	fmt.Println(string(raw))
	return 0
}

func cmdList() int {
	path := runtimeStatePath()
	st, err := loadRuntimeState(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "list: load %s: %v\n", path, err)
		return 1
	}
	if len(st.Projects) == 0 {
		fmt.Println("(no projects in durable state)")
		return 0
	}
	for id, p := range st.Projects {
		fmt.Printf("%s bridge=%s subnet=%s%d.0/24 envs=%d\n", id, p.Bridge, subnetPrefix(), p.SubnetOctet, len(p.VMs))
		for name, v := range p.VMs {
			fmt.Printf("  - %s pod=%s tap=%s fcPid=%d published=%v\n", name, v.PodIP, v.Tap, v.FcPID, v.PublishedPorts)
		}
	}
	return 0
}
