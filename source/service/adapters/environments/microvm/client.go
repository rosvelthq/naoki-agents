package microvm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"naokiagents/service/core/ports/output"
)

type client struct {
	baseURL          string
	http             *http.Client
	provisionTimeout time.Duration
}

type portRequest struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol,omitempty"`
}

type environmentRequest struct {
	Name       string            `json:"name"`
	Image      string            `json:"image"`
	Ports      []portRequest     `json:"ports"`
	CPU        int               `json:"cpu,omitempty"`
	Memory     int               `json:"memory,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	Command    []string          `json:"command,omitempty"`
	WorkingDir string            `json:"workingDir,omitempty"`
	Mounts     []mountRequest    `json:"mounts,omitempty"`
}

type mountRequest struct {
	Path      string `json:"path"`
	Ephemeral bool   `json:"ephemeral"`
	ReadOnly  bool   `json:"readOnly,omitempty"`
}

type createRequest struct {
	Environments []environmentRequest `json:"environments"`
	TTLMinutes   int                  `json:"ttlMinutes"`
}

type projectResponse struct {
	ProjectID    string                `json:"projectId"`
	Namespace    string                `json:"namespace"`
	Status       string                `json:"status"`
	Error        string                `json:"error"`
	Environments []environmentResponse `json:"environments"`
}

type environmentResponse struct {
	Name           string `json:"name"`
	Host           string `json:"host"`
	Ports          []int  `json:"ports"`
	ContainerPorts []int  `json:"containerPorts,omitempty"`
	PublishedHost  string `json:"publishedHost,omitempty"`
	PublishedPorts []int  `json:"publishedPorts,omitempty"`
	Endpoint       string `json:"endpoint"`
	Status         string `json:"status"`
	Error          string `json:"error"`
}

type execRequest struct {
	Command        []string `json:"command"`
	WorkingDir     string   `json:"workDir,omitempty"`
	TimeoutSeconds int      `json:"timeoutSeconds"`
}

type execResponse struct {
	ExitCode int    `json:"exitCode"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	Error    string `json:"error"`
}

type apiError struct {
	StatusCode int
	Message    string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("nknode returned HTTP %d: %s", e.StatusCode, e.Message)
}

func (c *client) create(ctx context.Context, projectID string, req createRequest) (projectResponse, error) {
	var response projectResponse
	err := c.doWithTimeout(ctx, http.MethodPost, projectID, req, &response, c.provisionTimeout)
	return response, err
}

func (c *client) get(ctx context.Context, projectID string) (projectResponse, error) {
	var response projectResponse
	err := c.do(ctx, http.MethodGet, projectID, nil, &response)
	return response, err
}

func (c *client) destroy(ctx context.Context, projectID string) error {
	return c.do(ctx, http.MethodDelete, projectID, nil, nil)
}

func (c *client) exec(
	ctx context.Context,
	projectID string,
	environmentName string,
	req execRequest,
) (execResponse, error) {
	var response execResponse
	endpoint := c.baseURL + "/v1/projects/" + url.PathEscape(projectID) +
		"/environments/" + url.PathEscape(environmentName) + "/exec"
	timeout := time.Duration(req.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	err := c.doEndpoint(ctx, http.MethodPost, endpoint, req, &response, timeout)
	return response, err
}

type toolResponse struct {
	OK      bool   `json:"ok"`
	Content string `json:"content,omitempty"`
	Error   string `json:"error,omitempty"`
}

func (c *client) tool(
	ctx context.Context,
	projectID string,
	environmentName string,
	name string,
	args json.RawMessage,
) (toolResponse, int, error) {
	endpoint := c.baseURL + "/v1/projects/" + url.PathEscape(projectID) +
		"/environments/" + url.PathEscape(environmentName) +
		"/tools/" + url.PathEscape(name)
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(args))
	if err != nil {
		return toolResponse{}, 0, fmt.Errorf("build nknode tool request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return toolResponse{}, 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return toolResponse{}, 0, err
	}
	if resp.StatusCode == http.StatusNotFound {
		return toolResponse{}, resp.StatusCode, nil
	}
	if resp.StatusCode >= 500 {
		return toolResponse{}, resp.StatusCode, &apiError{StatusCode: resp.StatusCode, Message: string(raw)}
	}
	var out toolResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return toolResponse{}, resp.StatusCode, fmt.Errorf("decode nknode tool response: %w", err)
	}
	return out, resp.StatusCode, nil
}

func (c *client) do(
	ctx context.Context,
	method string,
	projectID string,
	requestBody any,
	responseBody any,
) error {
	endpoint := c.baseURL + "/v1/projects/" + url.PathEscape(projectID) + "/environments"
	return c.doEndpoint(ctx, method, endpoint, requestBody, responseBody, 0)
}

func (c *client) doWithTimeout(
	ctx context.Context,
	method string,
	projectID string,
	requestBody any,
	responseBody any,
	timeout time.Duration,
) error {
	endpoint := c.baseURL + "/v1/projects/" + url.PathEscape(projectID) + "/environments"
	return c.doEndpoint(ctx, method, endpoint, requestBody, responseBody, timeout)
}

func (c *client) doEndpoint(
	ctx context.Context,
	method string,
	endpoint string,
	requestBody any,
	responseBody any,
	timeout time.Duration,
) error {
	var body io.Reader
	if requestBody != nil {
		encoded, err := json.Marshal(requestBody)
		if err != nil {
			return fmt.Errorf("encode nknode request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return fmt.Errorf("build nknode request: %w", err)
	}
	if requestBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	httpClient := c.http
	if timeout > 0 {
		httpClient = &http.Client{Timeout: timeout}
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("%w: %v", output.ErrRuntimeUnavailable, err)
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return fmt.Errorf("read nknode response: %w", err)
	}
	if resp.StatusCode >= 400 {
		msg := strings.TrimSpace(string(payload))
		if msg == "" {
			msg = resp.Status
		}
		return &apiError{StatusCode: resp.StatusCode, Message: msg}
	}
	if responseBody != nil && len(payload) > 0 {
		if err := json.Unmarshal(payload, responseBody); err != nil {
			return fmt.Errorf("decode nknode response: %w", err)
		}
	}
	return nil
}
