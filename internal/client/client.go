package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	"golang.org/x/time/rate"
)

const (
	problemMIME = "application/problem+json"
	pageSize    = 100

	defaultRetryMax             = 4 // 1 initial + 4 retries = 5 attempts
	defaultRetryWaitMin         = 1 * time.Second
	defaultRetryWaitMax         = 30 * time.Second
	defaultMaxRequestsPerMinute = 50
	defaultRateBurst            = 3
)

// RetryPolicy configures client retries for 429/5xx and transport errors.
type RetryPolicy struct {
	// RetryMax is the maximum number of retries after the first attempt.
	RetryMax int
	// RetryWaitMin is the minimum backoff between retries.
	RetryWaitMin time.Duration
	// RetryWaitMax is the maximum backoff between retries.
	RetryWaitMax time.Duration
}

// Option configures a Client.
type Option func(*Client)

// WithHTTPClient sets the underlying HTTP client used for each attempt.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		c.baseHTTP = httpClient
	}
}

// WithRetryPolicy overrides the default retry settings.
func WithRetryPolicy(p RetryPolicy) Option {
	return func(c *Client) {
		c.retryPolicy = p
	}
}

// WithRateLimit sets the client-side request rate (requests per minute).
// A value <= 0 disables the limiter. Burst defaults to a small constant.
func WithRateLimit(requestsPerMinute int) Option {
	return func(c *Client) {
		c.rateLimitPerMinute = requestsPerMinute
	}
}

// Client talks to the Talaria public REST API with a Bearer org token.
type Client struct {
	endpoint           string
	token              string
	httpClient         *http.Client
	baseHTTP           *http.Client
	retryPolicy        RetryPolicy
	rateLimitPerMinute int
	limiter            *rate.Limiter
}

// New returns a Client for the given API base URL and Bearer token.
// Optional Option values configure the HTTP client, retry policy, and rate limit.
func New(endpoint, token string, opts ...Option) *Client {
	c := &Client{
		endpoint: strings.TrimRight(endpoint, "/"),
		token:    token,
		retryPolicy: RetryPolicy{
			RetryMax:     defaultRetryMax,
			RetryWaitMin: defaultRetryWaitMin,
			RetryWaitMax: defaultRetryWaitMax,
		},
		rateLimitPerMinute: defaultMaxRequestsPerMinute,
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.rateLimitPerMinute > 0 {
		c.limiter = rate.NewLimiter(
			rate.Every(time.Minute/time.Duration(c.rateLimitPerMinute)),
			defaultRateBurst,
		)
	}
	c.httpClient = c.buildHTTPClient()
	return c
}

func (c *Client) buildHTTPClient() *http.Client {
	retryClient := retryablehttp.NewClient()
	retryClient.Logger = nil
	retryClient.RetryMax = c.retryPolicy.RetryMax
	retryClient.RetryWaitMin = c.retryPolicy.RetryWaitMin
	retryClient.RetryWaitMax = c.retryPolicy.RetryWaitMax
	retryClient.CheckRetry = retryablehttp.DefaultRetryPolicy
	retryClient.Backoff = exponentialJitterBackoff
	if c.baseHTTP != nil {
		retryClient.HTTPClient = c.baseHTTP
	}
	return retryClient.StandardClient()
}

// exponentialJitterBackoff honours Retry-After on 429/503, otherwise uses
// exponential backoff with full jitter, capped at max.
func exponentialJitterBackoff(min, max time.Duration, attemptNum int, resp *http.Response) time.Duration {
	base := retryablehttp.DefaultBackoff(min, max, attemptNum, resp)
	if resp != nil {
		status := resp.StatusCode
		if (status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable) &&
			resp.Header.Get("Retry-After") != "" {
			return base
		}
	}
	if base <= 0 {
		return base
	}
	return time.Duration(rand.Int63n(int64(base) + 1))
}

// Organization is the GET /api/v1/organization body.
type Organization struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// Project is a project object from the public API.
type Project struct {
	ID                     string `json:"id"`
	OrganizationID         string `json:"organizationId"`
	Name                   string `json:"name"`
	Slug                   string `json:"slug"`
	Description            string `json:"description"`
	IsActive               bool   `json:"isActive"`
	CreatedAt              string `json:"createdAt"`
	UpdatedAt              string `json:"updatedAt"`
	HasSlackWebhookURL     bool   `json:"hasSlackWebhookUrl"`
	HasAlertWebhookURL     bool   `json:"hasAlertWebhookUrl"`
	HasAlertWebhookSecret  bool   `json:"hasAlertWebhookSecret"`
	HasPagerDutyRoutingKey bool   `json:"hasPagerDutyRoutingKey"`
	HasTeamsWebhookURL     bool   `json:"hasTeamsWebhookUrl"`
}

// ProjectInput is the body for create/update project writes.
// Sink fields are write-only and never echoed on read.
type ProjectInput struct {
	Name                 string `json:"name,omitempty"`
	Slug                 string `json:"slug,omitempty"`
	Description          string `json:"description,omitempty"`
	IsActive             *bool  `json:"isActive,omitempty"`
	SlackWebhookURL      string `json:"slackWebhookUrl,omitempty"`
	AlertWebhookURL      string `json:"alertWebhookUrl,omitempty"`
	AlertWebhookSecret   string `json:"alertWebhookSecret,omitempty"`
	PagerDutyRoutingKey  string `json:"pagerDutyRoutingKey,omitempty"`
	TeamsWebhookURL      string `json:"teamsWebhookUrl,omitempty"`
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

// Alert is an alert object from the public API.
type Alert struct {
	ID                   string   `json:"id"`
	ProjectID            string   `json:"projectId"`
	Name                 string   `json:"name"`
	Description          string   `json:"description"`
	Kind                 string   `json:"kind"`
	Query                string   `json:"query"`
	Threshold            *float64 `json:"threshold"`
	GaugeOperator        string   `json:"gaugeOperator"`
	NoDataAfterSeconds   *int     `json:"noDataAfterSeconds"`
	ForSeconds           *int     `json:"forSeconds"`
	ThresholdMode        string   `json:"thresholdMode"`
	TimeWindowSeconds    int      `json:"timeWindowSeconds"`
	NotificationChannels []string `json:"notificationChannels"`
	Enabled              bool     `json:"enabled"`
	LastFiredAt          string   `json:"lastFiredAt"`
	CreatedAt            string   `json:"createdAt"`
	UpdatedAt            string   `json:"updatedAt"`
}

// AlertInput is the body for create/update alert writes.
type AlertInput struct {
	Name                 string   `json:"name,omitempty"`
	Description          string   `json:"description,omitempty"`
	Kind                 string   `json:"kind,omitempty"`
	Query                string   `json:"query,omitempty"`
	Environment          string   `json:"environment,omitempty"`
	Threshold            *float64 `json:"threshold,omitempty"`
	GaugeOperator        string   `json:"gaugeOperator,omitempty"`
	NoDataAfterSeconds   *int     `json:"noDataAfterSeconds,omitempty"`
	ForSeconds           *int     `json:"forSeconds,omitempty"`
	ThresholdMode        string   `json:"thresholdMode,omitempty"`
	TimeWindowSeconds    *int     `json:"timeWindowSeconds,omitempty"`
	NotificationChannels []string `json:"notificationChannels,omitempty"`
	Enabled              *bool    `json:"enabled,omitempty"`
}

// Monitor is a monitor from the public API (uptime, cron, or heartbeat).
type Monitor struct {
	ID                string `json:"id"`
	ProjectID         string `json:"projectId"`
	Slug              string `json:"slug"`
	Kind              string `json:"kind"`
	Status            string `json:"status"`
	IntervalSeconds   *int   `json:"intervalSeconds"`
	URL               string `json:"url"`
	Method            string `json:"method"`
	ExpectedStatus    *int   `json:"expectedStatus"`
	ExpectedKeyword   string `json:"expectedKeyword"`
	TimeoutSeconds    *int   `json:"timeoutSeconds"`
	Crontab           string `json:"crontab"`
	Timezone          string `json:"timezone"`
	MarginSeconds     *int   `json:"marginSeconds"`
	MaxRuntimeSeconds *int   `json:"maxRuntimeSeconds"`
	// MonitorToken is returned once on create for cron/heartbeat; never on GET.
	MonitorToken string `json:"monitorToken,omitempty"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

// MonitorInput is the body for create/update monitor writes.
type MonitorInput struct {
	Slug              string `json:"slug,omitempty"`
	Kind              string `json:"kind,omitempty"`
	URL               string `json:"url,omitempty"`
	Method            string `json:"method,omitempty"`
	IntervalSeconds   *int   `json:"intervalSeconds,omitempty"`
	TimeoutSeconds    *int   `json:"timeoutSeconds,omitempty"`
	ExpectedStatus    *int   `json:"expectedStatus,omitempty"`
	ExpectedKeyword   string `json:"expectedKeyword,omitempty"`
	Crontab           string `json:"crontab,omitempty"`
	Timezone          string `json:"timezone,omitempty"`
	MarginSeconds     *int   `json:"marginSeconds,omitempty"`
	MaxRuntimeSeconds *int   `json:"maxRuntimeSeconds,omitempty"`
}

// ApiKey is a client API key from the public API (secret only on create).
type ApiKey struct {
	ID                string   `json:"id"`
	ProjectID         string   `json:"projectId"`
	Name              string   `json:"name"`
	KeyValue          string   `json:"keyValue"`
	Prefix            string   `json:"prefix"`
	KeyClass          string   `json:"keyClass"`
	Scopes            []string `json:"scopes"`
	AllowedDomains    []string `json:"allowedDomains"`
	RateLimitPerMinute *int    `json:"rateLimitPerMinute"`
	Environment       string   `json:"environment"`
	LastUsedAt        string   `json:"lastUsedAt"`
	ExpiresAt         string   `json:"expiresAt"`
	CreatedAt         string   `json:"createdAt"`
	UpdatedAt         string   `json:"updatedAt"`
}

// ApiKeyInput is the body for create/update API key writes.
type ApiKeyInput struct {
	Name               string   `json:"name,omitempty"`
	KeyClass           string   `json:"keyClass,omitempty"`
	Preset             string   `json:"preset,omitempty"`
	Scopes             []string `json:"scopes,omitempty"`
	AllowedDomains     []string `json:"allowedDomains,omitempty"`
	Environment        string   `json:"environment,omitempty"`
	RateLimitPerMinute *int     `json:"rateLimitPerMinute,omitempty"`
	ExpiresAt          string   `json:"expiresAt,omitempty"`
	ClearExpiresAt     *bool    `json:"clearExpiresAt,omitempty"`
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

type alertsResponse struct {
	Alerts []Alert `json:"alerts"`
}

type monitorsResponse struct {
	Monitors []Monitor `json:"monitors"`
}

type apiKeysResponse struct {
	ApiKeys []ApiKey `json:"apiKeys"`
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

// CreateProject creates a project (or returns the existing one for matching slug).
func (c *Client) CreateProject(ctx context.Context, in *ProjectInput) (*Project, error) {
	var project Project
	if err := c.do(ctx, http.MethodPost, "/api/v1/projects", nil, "", in, &project); err != nil {
		return nil, err
	}
	return &project, nil
}

// UpdateProject patches a project. ifMatch must be the current ISO-8601 updatedAt.
func (c *Client) UpdateProject(ctx context.Context, projectID, ifMatch string, in *ProjectInput) (*Project, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID)
	var project Project
	if err := c.do(ctx, http.MethodPatch, path, nil, ifMatch, in, &project); err != nil {
		return nil, err
	}
	return &project, nil
}

// DeleteProject deletes a project. ifMatch must be the current ISO-8601 updatedAt.
func (c *Client) DeleteProject(ctx context.Context, projectID, ifMatch string) error {
	path := "/api/v1/projects/" + url.PathEscape(projectID)
	return c.do(ctx, http.MethodDelete, path, nil, ifMatch, nil, nil)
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

// ListAlerts lists alerts for a project.
func (c *Client) ListAlerts(ctx context.Context, projectID string) ([]Alert, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/alerts"
	var body alertsResponse
	if err := c.get(ctx, path, nil, &body); err != nil {
		return nil, err
	}
	return body.Alerts, nil
}

// GetAlert fetches a single alert by id.
func (c *Client) GetAlert(ctx context.Context, projectID, alertID string) (*Alert, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/alerts/" + url.PathEscape(alertID)
	var alert Alert
	if err := c.get(ctx, path, nil, &alert); err != nil {
		return nil, err
	}
	return &alert, nil
}

// CreateAlert creates an alert (or returns an existing matching name+config).
func (c *Client) CreateAlert(ctx context.Context, projectID string, in *AlertInput) (*Alert, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/alerts"
	var alert Alert
	if err := c.do(ctx, http.MethodPost, path, nil, "", in, &alert); err != nil {
		return nil, err
	}
	return &alert, nil
}

// UpdateAlert patches an alert. ifMatch must be the current ISO-8601 updatedAt.
func (c *Client) UpdateAlert(ctx context.Context, projectID, alertID, ifMatch string, in *AlertInput) (*Alert, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/alerts/" + url.PathEscape(alertID)
	var alert Alert
	if err := c.do(ctx, http.MethodPatch, path, nil, ifMatch, in, &alert); err != nil {
		return nil, err
	}
	return &alert, nil
}

// DeleteAlert deletes an alert. ifMatch must be the current ISO-8601 updatedAt.
func (c *Client) DeleteAlert(ctx context.Context, projectID, alertID, ifMatch string) error {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/alerts/" + url.PathEscape(alertID)
	return c.do(ctx, http.MethodDelete, path, nil, ifMatch, nil, nil)
}

// ListMonitors lists monitors for a project.
func (c *Client) ListMonitors(ctx context.Context, projectID string) ([]Monitor, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/monitors"
	var body monitorsResponse
	if err := c.get(ctx, path, nil, &body); err != nil {
		return nil, err
	}
	return body.Monitors, nil
}

// GetMonitor fetches a single monitor by id.
func (c *Client) GetMonitor(ctx context.Context, projectID, monitorID string) (*Monitor, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/monitors/" + url.PathEscape(monitorID)
	var monitor Monitor
	if err := c.get(ctx, path, nil, &monitor); err != nil {
		return nil, err
	}
	return &monitor, nil
}

// CreateMonitor creates a monitor (or returns an existing matching slug+config).
func (c *Client) CreateMonitor(ctx context.Context, projectID string, in *MonitorInput) (*Monitor, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/monitors"
	var monitor Monitor
	if err := c.do(ctx, http.MethodPost, path, nil, "", in, &monitor); err != nil {
		return nil, err
	}
	return &monitor, nil
}

// UpdateMonitor patches a monitor. ifMatch must be the current ISO-8601 updatedAt.
func (c *Client) UpdateMonitor(ctx context.Context, projectID, monitorID, ifMatch string, in *MonitorInput) (*Monitor, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/monitors/" + url.PathEscape(monitorID)
	var monitor Monitor
	if err := c.do(ctx, http.MethodPatch, path, nil, ifMatch, in, &monitor); err != nil {
		return nil, err
	}
	return &monitor, nil
}

// DeleteMonitor deletes a monitor. ifMatch must be the current ISO-8601 updatedAt.
func (c *Client) DeleteMonitor(ctx context.Context, projectID, monitorID, ifMatch string) error {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/monitors/" + url.PathEscape(monitorID)
	return c.do(ctx, http.MethodDelete, path, nil, ifMatch, nil, nil)
}

// ListApiKeys lists client API keys for a project (no secrets).
func (c *Client) ListApiKeys(ctx context.Context, projectID string) ([]ApiKey, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/api-keys"
	var body apiKeysResponse
	if err := c.get(ctx, path, nil, &body); err != nil {
		return nil, err
	}
	return body.ApiKeys, nil
}

// GetApiKey fetches a single client API key by id (no secret).
func (c *Client) GetApiKey(ctx context.Context, projectID, apiKeyID string) (*ApiKey, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/api-keys/" + url.PathEscape(apiKeyID)
	var key ApiKey
	if err := c.get(ctx, path, nil, &key); err != nil {
		return nil, err
	}
	return &key, nil
}

// CreateApiKey creates a client API key. The plaintext secret is returned once in KeyValue.
func (c *Client) CreateApiKey(ctx context.Context, projectID string, in *ApiKeyInput) (*ApiKey, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/api-keys"
	var key ApiKey
	if err := c.do(ctx, http.MethodPost, path, nil, "", in, &key); err != nil {
		return nil, err
	}
	return &key, nil
}

// UpdateApiKey patches a client API key. ifMatch must be the current ISO-8601 updatedAt.
func (c *Client) UpdateApiKey(ctx context.Context, projectID, apiKeyID, ifMatch string, in *ApiKeyInput) (*ApiKey, error) {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/api-keys/" + url.PathEscape(apiKeyID)
	var key ApiKey
	if err := c.do(ctx, http.MethodPatch, path, nil, ifMatch, in, &key); err != nil {
		return nil, err
	}
	return &key, nil
}

// DeleteApiKey revokes a client API key. ifMatch must be the current ISO-8601 updatedAt.
func (c *Client) DeleteApiKey(ctx context.Context, projectID, apiKeyID, ifMatch string) error {
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/api-keys/" + url.PathEscape(apiKeyID)
	return c.do(ctx, http.MethodDelete, path, nil, ifMatch, nil, nil)
}

func (c *Client) get(ctx context.Context, path string, query url.Values, dest any) error {
	return c.do(ctx, http.MethodGet, path, query, "", nil, dest)
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, ifMatch string, reqBody any, dest any) error {
	if c.limiter != nil {
		if err := c.limiter.Wait(ctx); err != nil {
			return fmt.Errorf("rate limit wait: %w", err)
		}
	}

	u := c.endpoint + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}

	var bodyReader io.Reader
	if reqBody != nil {
		encoded, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		bodyReader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, u, bodyReader)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}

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

	if dest == nil || resp.StatusCode == http.StatusNoContent || len(body) == 0 {
		return nil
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
