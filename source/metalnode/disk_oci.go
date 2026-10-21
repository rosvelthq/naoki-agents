package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

func diskBytesInput(name string, data []byte) diskInput {
	return diskInput{diskFrame{name, int64(len(data))}, func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }}
}

// Only compressed blobs and small OCI metadata cross the host. Layer inflation,
// DiffID verification and flattening take place in the disposable guest.
func diskOCIInputs(img v1.Image) ([]diskInput, string, error) {
	manifest, err := img.RawManifest()
	if err != nil {
		return nil, "", err
	}
	config, err := img.RawConfigFile()
	if err != nil {
		return nil, "", err
	}
	digest, err := img.Digest()
	if err != nil {
		return nil, "", err
	}
	configHash, err := img.ConfigName()
	if err != nil {
		return nil, "", err
	}
	if digest.Algorithm != "sha256" || configHash.Algorithm != "sha256" || len(manifest) > int(diskMaxMetadata) || len(config) > int(diskMaxMetadata) {
		return nil, "", fmt.Errorf("unsupported OCI metadata")
	}
	mediaType, err := img.MediaType()
	if err != nil {
		return nil, "", err
	}
	if mediaType != types.OCIManifestSchema1 && mediaType != types.DockerManifestSchema2 {
		return nil, "", fmt.Errorf("unsupported OCI manifest")
	}
	index, err := json.Marshal(v1.IndexManifest{SchemaVersion: 2, MediaType: types.OCIImageIndex, Manifests: []v1.Descriptor{{MediaType: mediaType, Size: int64(len(manifest)), Digest: digest}}})
	if err != nil {
		return nil, "", err
	}
	inputs := []diskInput{
		diskBytesInput("layout/oci-layout", []byte(`{"imageLayoutVersion":"1.0.0"}`)),
		diskBytesInput("layout/index.json", index),
		diskBytesInput("layout/blobs/sha256/"+digest.Hex, manifest),
		diskBytesInput("layout/blobs/sha256/"+configHash.Hex, config),
	}
	layers, err := img.Layers()
	if err != nil {
		return nil, "", err
	}
	seen := map[string]bool{digest.String(): true, configHash.String(): true}
	total := int64(len(manifest) + len(config) + len(index))
	for _, layer := range layers {
		hash, err := layer.Digest()
		if err != nil {
			return nil, "", err
		}
		size, err := layer.Size()
		if err != nil {
			return nil, "", err
		}
		if hash.Algorithm != "sha256" || !validDiskHash(hash.Hex) || size < 0 || size > diskMaxBytes-total || len(inputs) >= diskMaxFiles-1 {
			return nil, "", fmt.Errorf("OCI input exceeds helper limits")
		}
		if seen[hash.String()] {
			continue
		}
		seen[hash.String()] = true
		total += size
		inputs = append(inputs, diskInput{diskFrame{"layout/blobs/sha256/" + hash.Hex, size}, layer.Compressed})
	}
	return inputs, digest.String(), nil
}

// Validate the complete OCI descriptor graph without inflating any layer. The
// receiver has already checked every blob's SHA256 against its filename.
func validateDiskLayout(dir string, files map[string]int64) (string, error) {
	readJSON := func(name string, value any) error {
		size, ok := files["layout/"+name]
		if !ok || size > diskMaxMetadata {
			return fmt.Errorf("missing/oversized OCI metadata %s", name)
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, value)
	}
	var layout struct {
		Version string `json:"imageLayoutVersion"`
	}
	if err := readJSON("oci-layout", &layout); err != nil {
		return "", err
	}
	if layout.Version != "1.0.0" {
		return "", fmt.Errorf("unsupported OCI layout")
	}
	var index v1.IndexManifest
	if err := readJSON("index.json", &index); err != nil {
		return "", err
	}
	if index.SchemaVersion != 2 || len(index.Manifests) != 1 {
		return "", fmt.Errorf("expected one OCI image")
	}
	used := map[string]bool{"layout/index.json": true, "layout/oci-layout": true}
	check := func(d v1.Descriptor) (string, error) {
		if d.Digest.Algorithm != "sha256" || !validDiskHash(d.Digest.Hex) || d.Size < 0 || len(d.URLs) != 0 {
			return "", fmt.Errorf("invalid OCI descriptor")
		}
		name := "blobs/sha256/" + d.Digest.Hex
		size, ok := files["layout/"+name]
		if !ok || size != d.Size {
			return "", fmt.Errorf("OCI descriptor size mismatch")
		}
		used["layout/"+name] = true
		return name, nil
	}
	d := index.Manifests[0]
	if d.MediaType != types.OCIManifestSchema1 && d.MediaType != types.DockerManifestSchema2 {
		return "", fmt.Errorf("unsupported manifest media type")
	}
	name, err := check(d)
	if err != nil {
		return "", err
	}
	var manifest v1.Manifest
	if err := readJSON(name, &manifest); err != nil {
		return "", err
	}
	if manifest.SchemaVersion != 2 || len(manifest.Layers) > diskMaxFiles-4 {
		return "", fmt.Errorf("invalid OCI manifest")
	}
	if manifest.Config.MediaType != types.OCIConfigJSON && manifest.Config.MediaType != types.DockerConfigJSON {
		return "", fmt.Errorf("unsupported config media type")
	}
	name, err = check(manifest.Config)
	if err != nil {
		return "", err
	}
	var config v1.ConfigFile
	if err := readJSON(name, &config); err != nil {
		return "", err
	}
	if (config.Architecture != "" && config.Architecture != runtime.GOARCH) || (config.OS != "" && config.OS != "linux") || config.RootFS.Type != "layers" || len(config.RootFS.DiffIDs) != len(manifest.Layers) {
		return "", fmt.Errorf("invalid OCI config")
	}
	for i, layer := range manifest.Layers {
		if layer.MediaType != types.OCILayerZStd && layer.MediaType != types.OCILayer && layer.MediaType != types.OCIUncompressedLayer && layer.MediaType != types.DockerLayer {
			return "", fmt.Errorf("unsupported layer media type")
		}
		if _, err := check(layer); err != nil {
			return "", err
		}
		if config.RootFS.DiffIDs[i].Algorithm != "sha256" || !validDiskHash(config.RootFS.DiffIDs[i].Hex) {
			return "", fmt.Errorf("invalid DiffID")
		}
	}
	for name := range files {
		if !used[name] {
			return "", fmt.Errorf("unexpected OCI output file %s", name)
		}
	}
	return manifest.Config.Digest.String(), nil
}

func runDiskOCI(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("disk-oci requires one operation")
	}
	img, err := singleOCILayoutImage("/work/input/layout")
	if err != nil {
		return err
	}
	switch args[0] {
	case "config-digest":
		hash, err := img.ConfigName()
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(os.Stdout, hash)
		return err
	case "start-config":
		cfg, err := img.ConfigFile()
		if err != nil {
			return err
		}
		writeOCIStartConfig(os.Stdout, cfg.Config)
		return nil
	case "export":
		img, _, release, err := cacheOCIImage(img, "/work/cache")
		if err != nil {
			return err
		}
		defer release()
		r := mutate.Extract(img)
		defer r.Close()
		_, err = io.Copy(os.Stdout, r)
		return err
	default:
		return fmt.Errorf("unknown disk-oci operation")
	}
}
