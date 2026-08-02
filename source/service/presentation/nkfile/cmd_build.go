package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	imagebuilderlocal "naokiagents/service/adapters/imagebuilder/localregistry"
	envlib "naokiagents/service/core/application/library/environments"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/domain/naokifile"
)

type buildRow struct {
	Slug        string `json:"slug"`
	Path        string `json:"path"`
	Fingerprint string `json:"fingerprint"`
	Digest      string `json:"digest"`
	ImageRef    string `json:"imageRef"`
}

func runBuild(_ invocation, args []string) error {
	registry := defaultRegistry()
	verify := true
	publish := false
	var kept []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--registry" && i+1 < len(args):
			registry = args[i+1]
			i++
		case strings.HasPrefix(a, "--registry="):
			registry = strings.TrimPrefix(a, "--registry=")
		case a == "--verify":
			verify = true
		case a == "--no-verify":
			verify = false
		case a == "--publish":
			publish = true
		default:
			kept = append(kept, a)
		}
	}
	gf, rest, err := parseGroupFlags(kept)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return usageError{msg: fmt.Sprintf("unknown build flag %q", rest[0])}
	}

	builder, err := imagebuilderlocal.New(imagebuilderlocal.Config{
		RegistryHost: registry,
		PlainHTTP:    true,
	})
	if err != nil {
		return err
	}

	ctx := context.Background()
	rows := make([]buildRow, 0, len(gf.services))
	images := map[string]string{}
	for _, spec := range gf.services {
		n, err := parseAndValidate(ctx, spec)
		if err != nil {
			return err
		}
		slug := envlib.ServiceName(proclib.WorkspaceEnv{ShortName: spec.name, Naoki: n})
		fp := naokifile.Fingerprint(n)

		fmt.Fprintf(os.Stderr, "build %s (%s)\n", slug, spec.label)
		digest, err := builder.Build(ctx, n.Image, fp)
		if err != nil {
			return fmt.Errorf("%s: build: %w", slug, err)
		}
		if verify {
			fmt.Fprintf(os.Stderr, "verify %s\n", slug)
			if err := builder.Verify(ctx, digest, n.Image.Verify); err != nil {
				return fmt.Errorf("%s: verify: %w", slug, err)
			}
		}
		// Default is Docker's default: the image stays in the local daemon under
		// its fingerprint tag, which is exactly where `up` looks for it. Pushing
		// somewhere a teammate can pull from is a separate decision, so --publish
		// is opt-in.
		imageRef, err := localBuildRef(fp)
		if err != nil {
			return err
		}
		if publish {
			ref, err := builder.Publish(ctx, digest, fp, n.Tag)
			if err != nil {
				return fmt.Errorf("%s: publish: %w", slug, err)
			}
			if strings.TrimSpace(ref) != "" {
				imageRef = ref
			}
		}
		rows = append(rows, buildRow{
			Slug:        slug,
			Path:        spec.label,
			Fingerprint: fp,
			Digest:      string(digest),
			ImageRef:    imageRef,
		})
		images[slug] = imageRef
		fmt.Fprintf(os.Stderr, "built %s → %s\n", slug, imageRef)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{"images": images, "builds": rows})
}

// parseAndValidate is the one place the runtime commands turn a service's text
// into a NAOKIFILE. Building or booting an invalid document fails later and less
// clearly, so it is rejected here.
func parseAndValidate(ctx context.Context, spec serviceSpec) (naokifile.Naokifile, error) {
	res, err := naokifileParser.Parse(ctx, []byte(spec.text))
	if err != nil {
		return naokifile.Naokifile{}, fmt.Errorf("%s: %w", spec.label, err)
	}
	if err := naokifile.Validate(res.Naokifile); err != nil {
		return naokifile.Naokifile{}, fmt.Errorf("%s: %w", spec.label, err)
	}
	return res.Naokifile, nil
}

func defaultRegistry() string {
	if v := strings.TrimSpace(os.Getenv("INTERNAL__OCI__REGISTRY")); v != "" {
		return strings.TrimPrefix(strings.TrimPrefix(v, "http://"), "https://")
	}
	return "127.0.0.1:11032"
}
