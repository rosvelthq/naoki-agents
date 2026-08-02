package awslambda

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
	executionBaseURL string
	apiKey           string
	http             *http.Client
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
	Name     string `json:"name"`
	Host     string `json:"host"`
	Ports    []int  `json:"ports"`
	Endpoint string `json:"endpoint"`
	Status   string `json:"status"`
	Error    string `json:"error"`
}

type executionRequest struct {
	Command        []string `json:"command"`
	WorkingDir     string   `json:"workingDir,omitempty"`
	TimeoutSeconds int      `json:"timeoutSeconds"`
}

type executionResponse struct {
	ExecutionID     string `json:"executionId"`
	Status          string `json:"status"`
	ExitCode        int    `json:"exitCode"`
	Stdout          string `json:"stdout"`
	Stderr          string `json:"stderr"`
	Error           string `json:"error"`
	TimedOut        bool   `json:"timedOut"`
	OutputTruncated bool   `json:"outputTruncated"`
}

type apiError struct {
	StatusCode int
	Message    string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("provisioner returned HTTP %d: %s", e.StatusCode, e.Message)
}

func (c *client) create(ctx context.Context, projectID string, req createRequest) error {
	return c.do(ctx, http.MethodPost, projectID, req, nil)
}

func (c *client) get(ctx context.Context, projectID string) (projectResponse, error) {
	var response projectResponse
	err := c.do(ctx, http.MethodGet, projectID, nil, &response)
	return response, err
}

func (c *client) destroy(ctx context.Context, projectID string) error {
	return c.do(ctx, http.MethodDelete, projectID, nil, nil)
}

func (c *client) submitExecution(
	ctx context.Context,
	projectID string,
	environmentName string,
	req executionRequest,
) (executionResponse, error) {
	var response executionResponse
	err := c.doEndpoint(
		ctx,
		http.MethodPost,
		c.executionEndpoint(projectID, environmentName, ""),
		req,
		&response,
	)
	return response, err
}

func (c *client) getExecution(
	ctx context.Context,
	projectID string,
	environmentName string,
	executionID string,
) (executionResponse, error) {
	var response executionResponse
	err := c.doEndpoint(
		ctx,
		http.MethodGet,
		c.executionEndpoint(projectID, environmentName, executionID),
		nil,
		&response,
	)
	return response, err
}

func (c *client) cancelExecution(
	projectID string,
	environmentName string,
	executionID string,
) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = c.doEndpoint(
		ctx,
		http.MethodDelete,
		c.executionEndpoint(projectID, environmentName, executionID),
		nil,
		nil,
	)
}

func (c *client) do(
	ctx context.Context,
	method string,
	projectID string,
	requestBody any,
	responseBody any,
) error {
	endpoint := c.baseURL + "/projects/" + url.PathEscape(projectID) + "/environments"
	return c.doEndpoint(ctx, method, endpoint, requestBody, responseBody)
}

func (c *client) doEndpoint(
	ctx context.Context,
	method string,
	endpoint string,
	requestBody any,
	responseBody any,
) error {
	var body io.Reader
	if requestBody != nil {
		encoded, err := json.Marshal(requestBody)
		if err != nil {
			return fmt.Errorf("encode provisioner request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return fmt.Errorf("build provisioner request: %w", err)
	}
	if requestBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.apiKey != "" {
		req.Header.Set("x-api-key", c.apiKey)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("%w: %v", output.ErrRuntimeUnavailable, err)
	}
	defer resp.Body.Close()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return fmt.Errorf("read provisioner response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiBody struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(payload, &apiBody)
		message := strings.TrimSpace(apiBody.Error)
		if message == "" {
			message = strings.TrimSpace(string(payload))
		}
		if message == "" {
			message = http.StatusText(resp.StatusCode)
		}
		return &apiError{StatusCode: resp.StatusCode, Message: message}
	}
	if responseBody != nil {
		if err := json.Unmarshal(payload, responseBody); err != nil {
			return fmt.Errorf("decode provisioner response: %w", err)
		}
	}
	return nil
}

func (c *client) executionEndpoint(
	projectID string,
	environmentName string,
	executionID string,
) string {
	endpoint := c.executionBaseURL +
		"/projects/" + url.PathEscape(projectID) +
		"/environments/" + url.PathEscape(environmentName) +
		"/executions"
	if executionID != "" {
		endpoint += "/" + url.PathEscape(executionID)
	}
	return endpoint
}
