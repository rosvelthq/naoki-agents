package microvm

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	defaultTTLMinutes     = 120
	defaultRequestTimeout = 15 * time.Second
	defaultPollInterval   = 2 * time.Second
	defaultProvisionTime  = 5 * time.Minute
	defaultDeleteTime     = 3 * time.Minute
)

// Config configures the HTTP adapter for the node-agent.
type Config struct {
	NodeURL          string
	RequestTimeout   time.Duration
	PollInterval     time.Duration
	ProvisionTimeout time.Duration
	DeleteTimeout    time.Duration
	TTLMinutes       int
	// OCIPullRegistryHost and OCIPullRepository qualify bare sha256:… digests
	// the same way the docker adapter does (session boot stores digest only).
	OCIPullRegistryHost string
	OCIPullRepository   string
}

func (c Config) withDefaults() (Config, error) {
	c.NodeURL = strings.TrimRight(strings.TrimSpace(c.NodeURL), "/")
	if c.NodeURL == "" {
		return Config{}, fmt.Errorf("microvm node URL is required")
	}
	u, err := url.Parse(c.NodeURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Config{}, fmt.Errorf("invalid microvm node URL %q", c.NodeURL)
	}
	if c.RequestTimeout <= 0 {
		c.RequestTimeout = defaultRequestTimeout
	}
	if c.PollInterval <= 0 {
		c.PollInterval = defaultPollInterval
	}
	if c.ProvisionTimeout <= 0 {
		c.ProvisionTimeout = defaultProvisionTime
	}
	if c.DeleteTimeout <= 0 {
		c.DeleteTimeout = defaultDeleteTime
	}
	if c.TTLMinutes <= 0 {
		c.TTLMinutes = defaultTTLMinutes
	}
	return c, nil
}
