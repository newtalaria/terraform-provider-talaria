package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const (
	problemMIME = "application/problem+json"
	pageSize    = 100
)

// Client talks to the Talaria public REST API with a Bearer org token.
type Client struct {
	endpoint   string
	token      string
	httpClient *http.Client
}

// New returns a Client for the given API base URL and Bearer token.
func New(endpoint, token string) *Client {
	return &Client{
		endpoint:   strings.TrimRight(endpoint, "/"),
		token:      token,
		httpClient: http.DefaultClient,
	}
}

// Organization is the GET /api/v1/organization body.
type Organization struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// Project is a project object from the public API.
type Project struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	Name           string `json:"name"`
	Slug           string `json:"slug"`
	Description    string `json:"description"`
	IsActive       bool   `json:"isActive"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

// Report is a saved-query report from the public API.
type Report struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Kind       string         `json:"kind"`
	Filters    map[string]any `json:"filters"`
	Visibility string         `json:"visibility"`
	UpdatedAt  string         `json:"updatedAt"`
}

// ProblemError is an RFC 9457 application/problem+json error from the API.
type ProblemError struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	Code      string `json:"code"`
	RequestID string `json:"requestId"`
}

func (e *ProblemError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("%s (%s): %s", e.Title, e.Code, e.Detail)
	}
	return fmt.Sprintf("%s (%s)", e.Title, e.Code)
}

type projectsResponse struct {
	Projects []Project `json:"projects"`
}

type reportsResponse struct {
	Reports []Report `json:"reports"`
}

// GetOrganization fetches the organization for the configured token.
func (c *Client) GetOrganization(ctx context.Context) (*Organization, error) {
	var org Organization
	if err := c.get(ctx, "/api/v1/organization", nil, &org); err != nil {
		return nil, err
	}
	return &org, nil
}

// ListProjects lists projects, optionally filtered by search. pageSize is fixed at 100.
func (c *Client) ListProjects(ctx context.Context, search string) ([]Project, error) {
	q := url.Values{}
	q.Set("pageSize", fmt.Sprintf("%d", pageSize))
	if search != "" {
		q.Set("search", search)
	}
	var body projectsResponse
	if err := c.get(ctx, "/api/v1/projects", q, &body); err != nil {
		return nil, err
	}
	return body.Projects, nil
}

// GetProject fetches a single project by id.
func (c *Client) GetProject(ctx context.Context, projectID string) (*Project, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID)
	var project Project
	if err := c.get(ctx, path, nil, &project); err != nil {
		return nil, err
	}
	return &project, nil
}

// ListReports lists saved reports visible to the token.
func (c *Client) ListReports(ctx context.Context) ([]Report, error) {
	var body reportsResponse
	if err := c.get(ctx, "/api/v1/reports", nil, &body); err != nil {
		return nil, err
	}
	return body.Reports, nil
}

// GetReport fetches a single saved report by id.
func (c *Client) GetReport(ctx context.Context, reportID string) (*Report, error) {
	path := "/api/v1/reports/" + url.PathEscape(reportID)
	var report Report
	if err := c.get(ctx, path, nil, &report); err != nil {
		return nil, err
	}
	return &report, nil
}

func (c *Client) get(ctx context.Context, path string, query url.Values, dest any) error {
	u := c.endpoint + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return c.decodeProblem(resp, body)
	}

	if err := json.Unmarshal(body, dest); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func (c *Client) decodeProblem(resp *http.Response, body []byte) error {
	ct := resp.Header.Get("Content-Type")
	if strings.Contains(ct, problemMIME) || json.Valid(body) {
		var problem ProblemError
		if err := json.Unmarshal(body, &problem); err == nil && (problem.Code != "" || problem.Status != 0) {
			if problem.Status == 0 {
				problem.Status = resp.StatusCode
			}
			return &problem
		}
	}
	return fmt.Errorf("unexpected status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
}
