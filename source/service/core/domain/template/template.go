package template

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// Template is a versioned project scaffold available in the marketplace.
// package_id groups versions; the marketplace shows the latest published,
// non-deprecated version per package.
type Template struct {
	ID           string
	PackageID    string
	Version      int
	Name         string
	Description  string
	Stacks       Stacks
	Naokifile    string
	Installation InstallationSteps
	PublishedAt  *time.Time
	DeprecatedAt *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Stacks maps layer→key→value for tech-stack metadata (e.g.
// {"project": {"next":"15", "react":"19"}}). Used for marketplace filtering.
type Stacks map[string]map[string]string

// Scan implements sql.Scanner for JSONB decoding.
func (s *Stacks) Scan(src any) error {
	if src == nil {
		*s = nil
		return nil
	}
	b, ok := src.([]byte)
	if !ok {
		return fmt.Errorf("stacks: expected []byte, got %T", src)
	}
	return json.Unmarshal(b, s)
}

// Value implements driver.Valuer for JSONB encoding.
func (s Stacks) Value() (driver.Value, error) {
	if s == nil {
		return nil, nil
	}
	return json.Marshal(s)
}

// InstallationStep is a single scaffolding command executed inside an
// ephemeral environment before the first commit.
type InstallationStep struct {
	Run            string `json:"run"`
	Workdir        string `json:"workdir"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

// InstallationSteps is an ordered sequence of scaffolding commands.
type InstallationSteps []InstallationStep

// Scan implements sql.Scanner for JSONB decoding.
func (is *InstallationSteps) Scan(src any) error {
	if src == nil {
		*is = nil
		return nil
	}
	b, ok := src.([]byte)
	if !ok {
		return fmt.Errorf("installation_steps: expected []byte, got %T", src)
	}
	return json.Unmarshal(b, is)
}

// Value implements driver.Valuer for JSONB encoding.
func (is InstallationSteps) Value() (driver.Value, error) {
	if is == nil {
		return nil, nil
	}
	return json.Marshal(is)
}
