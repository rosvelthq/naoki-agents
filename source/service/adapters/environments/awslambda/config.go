package awslambda

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	defaultPort           = 8022
	defaultTTLMinutes     = 120
	defaultRequestTimeout = 15 * time.Second
	defaultPollInterval   = 2 * time.Second
	defaultProvisionTime  = 3 * time.Minute
	defaultDeleteTime     = 3 * time.Minute
)

// Config configures the HTTP adapter for the Python provisioner.
type Config struct {
	BaseURL          string
	ExecutionBaseURL string
	APIKey           string
	RequestTimeout   time.Duration
	PollInterval     time.Duration
	ProvisionTimeout time.Duration
	DeleteTimeout    time.Duration
	DefaultPort      int
	TTLMinutes       int
}

func (c Config) withDefaults() (Config, error) {
	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if c.BaseURL == "" {
		return Config{}, fmt.Errorf("provisioner base URL is required")
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Config{}, fmt.Errorf("invalid provisioner base URL %q", c.BaseURL)
	}
	c.ExecutionBaseURL = strings.TrimRight(strings.TrimSpace(c.ExecutionBaseURL), "/")
	if c.ExecutionBaseURL == "" {
		c.ExecutionBaseURL = c.BaseURL
	}
	execURL, execErr := url.Parse(c.ExecutionBaseURL)
	if execErr != nil || (execURL.Scheme != "http" && execURL.Scheme != "https") || execURL.Host == "" {
		return Config{}, fmt.Errorf("invalid execution broker base URL %q", c.ExecutionBaseURL)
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
	if c.DefaultPort <= 0 {
		c.DefaultPort = defaultPort
	}
	if c.TTLMinutes <= 0 {
		c.TTLMinutes = defaultTTLMinutes
	}
	return c, nil
}
