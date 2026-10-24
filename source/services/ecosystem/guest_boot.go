package ecosystem

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path"
	"strings"
)

const TrustedInitIdentity = "guest-disks/1"
const BootSpecMaxBytes = 1 << 20

type OCIStartSpec struct {
	Entrypoint   []string            `json:"entrypoint"`
	Cmd          []string            `json:"cmd"`
	Env          []string            `json:"env"`
	WorkingDir   string              `json:"workingDir"`
	User         string              `json:"user,omitempty"`
	ExposedPorts map[string]struct{} `json:"exposedPorts,omitempty"`
}

type BootSpec struct {
	Env map[string]string `json:"env"`
	OCI OCIStartSpec      `json:"oci"`
}

// Devices are addressed by the fixed Firecracker drive order, never by UUID.
type BootDisk struct {
	Device  string `json:"device"`
	Path    string `json:"path"`
	New     bool   `json:"new,omitempty"`
	Import  bool   `json:"import,omitempty"`
	Overlay bool   `json:"overlay,omitempty"`
	Upper   bool   `json:"upper,omitempty"`
}

func ValidateBootDisks(disks []BootDisk) error {
	if len(disks) == 0 || len(disks) > 26 {
		return fmt.Errorf("invalid disk count")
	}
	if disks[0].Overlay && (disks[0].Import || len(disks) < 2 || !disks[1].Upper) {
		return fmt.Errorf("overlay root requires an upper disk and cannot import")
	}
	for i, d := range disks {
		if d.Device != fmt.Sprintf("vd%c", 'a'+i) {
			return fmt.Errorf("invalid disk order")
		}
		if i == 0 {
			if d.Path != "/" || d.New || d.Upper {
				return fmt.Errorf("invalid root disk")
			}
			continue
		}
		if d.Import || d.Overlay {
			return fmt.Errorf("only root may import or overlay")
		}
		if d.Upper {
			if i != 1 || !disks[0].Overlay || !d.New || d.Path != "" {
				return fmt.Errorf("invalid overlay upper disk")
			}
			continue
		}
		if !strings.HasPrefix(d.Path, "/") || path.Clean(d.Path) != d.Path || strings.ContainsAny(d.Path, "\x00\n\r") {
			return fmt.Errorf("invalid mount path")
		}
		for _, reserved := range []string{"/", "/.naoki", "/proc", "/sys", "/dev", "/run", "/tmp", "/var/tmp"} {
			if d.Path == reserved || strings.HasPrefix(d.Path, reserved+"/") {
				return fmt.Errorf("reserved mount path")
			}
		}
		for _, previous := range disks[1:i] {
			if previous.Upper {
				continue
			}
			if d.Path == previous.Path || strings.HasPrefix(d.Path, previous.Path+"/") || strings.HasPrefix(previous.Path, d.Path+"/") {
				return fmt.Errorf("overlapping mounts")
			}
		}
	}
	return nil
}

func EncodeBootDisks(disks []BootDisk) (string, error) {
	if err := ValidateBootDisks(disks); err != nil {
		return "", err
	}
	raw, err := json.Marshal(disks)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	if len(encoded) > 2048 {
		return "", fmt.Errorf("disk descriptor too large")
	}
	return encoded, nil
}

func ParseBootDisks(encoded string) ([]BootDisk, error) {
	if len(encoded) > 2048 {
		return nil, fmt.Errorf("disk descriptor too large")
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("invalid disk descriptor: %w", err)
	}
	var disks []BootDisk
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&disks); err != nil {
		return nil, err
	}
	canonical, err := EncodeBootDisks(disks)
	if err != nil {
		return nil, err
	}
	if canonical != encoded {
		return nil, fmt.Errorf("noncanonical disk descriptor")
	}
	return disks, nil
}
