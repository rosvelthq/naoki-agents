package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/user"
	"runtime"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

func resolveOCIImage(ctx context.Context, imageRef string) (v1.Image, error) {
	ref, err := name.ParseReference(imageRef)
	if err != nil {
		return nil, fmt.Errorf("parse image reference %q: %w", imageRef, err)
	}
	if insecureOCIRegistry(ref.Context().RegistryStr()) {
		ref, err = name.ParseReference(imageRef, name.Insecure)
		if err != nil {
			return nil, fmt.Errorf("parse insecure image reference %q: %w", imageRef, err)
		}
	}
	img, err := remote.Image(ref,
		remote.WithContext(ctx),
		remote.WithAuthFromKeychain(authn.DefaultKeychain),
		remote.WithPlatform(v1.Platform{OS: "linux", Architecture: runtime.GOARCH}),
	)
	if err != nil {
		return nil, fmt.Errorf("fetch image %q: %w", imageRef, err)
	}
	return img, nil
}

func insecureOCIRegistry(host string) bool {
	for _, registry := range strings.Split(os.Getenv("NAOKI_OCI_INSECURE_REGISTRIES"), ",") {
		if strings.TrimSpace(registry) == host {
			return true
		}
	}
	return false
}

func runOCI(args []string) int {
	ensureDockerConfigHome(currentUserHome)
	return runOCIWithIO(context.Background(), args, os.Stdout, os.Stderr)
}

// ensureDockerConfigHome lets the keychain find ~/.docker/config.json when the
// process has no HOME: nknode runs under systemd, which sets none, and the
// keychain then reads no config at all and pulls anonymously (ECR answers 401).
// The Docker CLI falls back to the user database the same way.
func ensureDockerConfigHome(lookup func() (string, error)) {
	if os.Getenv("DOCKER_CONFIG") != "" || os.Getenv("HOME") != "" {
		return
	}
	if home, err := lookup(); err == nil && home != "" {
		_ = os.Setenv("HOME", home)
	}
}

func currentUserHome() (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	return u.HomeDir, nil
}

func runOCIWithIO(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, "usage: nknode oci <config-digest|start-config|export> <image-ref>")
		return 2
	}
	if args[0] != "config-digest" && args[0] != "start-config" && args[0] != "export" {
		fmt.Fprintf(stderr, "unknown oci command %q\n", args[0])
		fmt.Fprintln(stderr, "usage: nknode oci <config-digest|start-config|export> <image-ref>")
		return 2
	}

	img, err := resolveOCIImage(ctx, args[1])
	if err != nil {
		fmt.Fprintf(stderr, "oci %s: %v\n", args[0], err)
		return 1
	}

	switch args[0] {
	case "config-digest":
		digest, err := img.ConfigName()
		if err != nil {
			fmt.Fprintf(stderr, "oci config-digest: %v\n", err)
			return 1
		}
		_, _ = fmt.Fprintln(stdout, digest.String())
		return 0
	case "start-config":
		config, err := img.ConfigFile()
		if err != nil {
			fmt.Fprintf(stderr, "oci start-config: %v\n", err)
			return 1
		}
		writeOCIStartConfig(stdout, config.Config)
		return 0
	case "export":
		tar := mutate.Extract(img)
		defer tar.Close()
		if _, err := io.Copy(stdout, tar); err != nil {
			fmt.Fprintf(stderr, "oci export: %v\n", err)
			return 1
		}
		return 0
	}
	return 2
}

func writeOCIStartConfig(w io.Writer, config v1.Config) {
	for _, entrypoint := range config.Entrypoint {
		_, _ = fmt.Fprintln(w, entrypoint)
	}
	_, _ = fmt.Fprintln(w, "---")
	for _, cmd := range config.Cmd {
		_, _ = fmt.Fprintln(w, cmd)
	}
	_, _ = fmt.Fprintln(w, "---")
	_, _ = fmt.Fprintln(w, config.WorkingDir)
	_, _ = fmt.Fprintln(w, "---")
	for _, entry := range config.Env {
		_, _ = fmt.Fprintln(w, entry)
	}
}
