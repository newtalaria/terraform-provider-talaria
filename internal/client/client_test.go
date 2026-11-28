package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientGetOrganization(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/organization" {
			t.Errorf("path = %q, want /api/v1/organization", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q, want Bearer test-token", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"id":   "org_1",
			"name": "Acme",
			"slug": "acme",
		})
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token")
	org, err := c.GetOrganization(context.Background())
	if err != nil {
		t.Fatalf("GetOrganization: %v", err)
	}
	if org.ID != "org_1" || org.Name != "Acme" || org.Slug != "acme" {
		t.Fatalf("org = %+v", org)
	}
}

func TestClientListProjects(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/projects" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("pageSize") != "100" {
			t.Errorf("pageSize = %q, want 100", r.URL.Query().Get("pageSize"))
		}
		if r.URL.Query().Get("search") != "dash" {
			t.Errorf("search = %q, want dash", r.URL.Query().Get("search"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"projects": []map[string]any{
				{
					"id":             "proj_1",
					"organizationId": "org_1",
					"name":           "Dashboard",
					"slug":           "dashboard",
					"description":    "web",
					"isActive":       true,
					"createdAt":      "2026-01-01T00:00:00.000Z",
					"updatedAt":      "2026-01-02T00:00:00.000Z",
				},
			},
		})
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token")
	projects, err := c.ListProjects(context.Background(), "dash")
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(projects) != 1 || projects[0].ID != "proj_1" || projects[0].Slug != "dashboard" {
		t.Fatalf("projects = %+v", projects)
	}
}

func TestClientGetProject(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/projects/proj_1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":             "proj_1",
			"organizationId": "org_1",
			"name":           "Dashboard",
			"slug":           "dashboard",
			"description":    nil,
			"isActive":       true,
			"createdAt":      "2026-01-01T00:00:00.000Z",
			"updatedAt":      "2026-01-02T00:00:00.000Z",
		})
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token")
	project, err := c.GetProject(context.Background(), "proj_1")
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if project.ID != "proj_1" || !project.IsActive {
		t.Fatalf("project = %+v", project)
	}
}

func TestClientListReports(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/reports" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"reports": []map[string]any{
				{
					"id":         "rep_1",
					"name":       "Open errors",
					"kind":       "issues",
					"filters":    map[string]any{"status": "open"},
					"visibility": "organization",
					"updatedAt":  "2026-01-03T00:00:00.000Z",
				},
			},
		})
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token")
	reports, err := c.ListReports(context.Background())
	if err != nil {
		t.Fatalf("ListReports: %v", err)
	}
	if len(reports) != 1 || reports[0].ID != "rep_1" || reports[0].Kind != "issues" {
		t.Fatalf("reports = %+v", reports)
	}
}

func TestClientGetReport(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/reports/rep_1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":         "rep_1",
			"name":       "Open errors",
			"kind":       "issues",
			"filters":    map[string]any{"status": "open"},
			"visibility": "organization",
			"updatedAt":  "2026-01-03T00:00:00.000Z",
		})
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token")
	report, err := c.GetReport(context.Background(), "rep_1")
	if err != nil {
		t.Fatalf("GetReport: %v", err)
	}
	if report.Name != "Open errors" || report.Visibility != "organization" {
		t.Fatalf("report = %+v", report)
	}
}

func TestClientProblemJSON(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":      "https://newtalaria.com/docs/reference/errors#not_found",
			"title":     "Not Found",
			"status":    404,
			"detail":    "Project not found",
			"code":      "not_found",
			"requestId": "req_abc",
		})
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token")
	_, err := c.GetProject(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected error")
	}
	problem, ok := err.(*ProblemError)
	if !ok {
		t.Fatalf("err type = %T, want *ProblemError", err)
	}
	if problem.Status != 404 || problem.Code != "not_found" || problem.Detail != "Project not found" {
		t.Fatalf("problem = %+v", problem)
	}
	if problem.RequestID != "req_abc" {
		t.Fatalf("requestId = %q", problem.RequestID)
	}
}

func TestClientCreateAlertSuccess(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/projects/proj_1/alerts" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["name"] != "High errors" {
			t.Errorf("name = %v", body["name"])
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":                   "alert_1",
			"projectId":            "proj_1",
			"name":                 "High errors",
			"description":          "",
			"kind":                 "metric",
			"query":                "error",
			"threshold":            10,
			"gaugeOperator":        "gte",
			"noDataAfterSeconds":   nil,
			"forSeconds":           nil,
			"thresholdMode":        "value",
			"timeWindowSeconds":    300,
			"notificationChannels": []string{"email"},
			"enabled":              true,
			"lastFiredAt":          nil,
			"createdAt":            "2026-01-01T00:00:00.000Z",
			"updatedAt":            "2026-01-01T00:00:00.000Z",
		})
	}))
	t.Cleanup(server.Close)

	window := 300
	c := New(server.URL, "test-token")
	alert, err := c.CreateAlert(context.Background(), "proj_1", &AlertInput{
		Name:                 "High errors",
		Query:                "error",
		TimeWindowSeconds:    &window,
		NotificationChannels: []string{"email"},
	})
	if err != nil {
		t.Fatalf("CreateAlert: %v", err)
	}
	if alert.ID != "alert_1" || alert.Name != "High errors" || alert.TimeWindowSeconds != 300 {
		t.Fatalf("alert = %+v", alert)
	}
}

func TestClientCreateProjectSuccess(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		if r.URL.Path != "/api/v1/projects" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":             "proj_1",
			"organizationId": "org_1",
			"name":           "Dashboard",
			"slug":           "dashboard",
			"description":    "",
			"isActive":       true,
			"createdAt":      "2026-01-01T00:00:00.000Z",
			"updatedAt":      "2026-01-01T00:00:00.000Z",
		})
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token")
	project, err := c.CreateProject(context.Background(), &ProjectInput{
		Name: "Dashboard",
		Slug: "dashboard",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if project.ID != "proj_1" || project.Slug != "dashboard" {
		t.Fatalf("project = %+v", project)
	}
}

func TestClientCreateMonitorSuccess(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/projects/proj_1/monitors" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":              "mon_1",
			"projectId":       "proj_1",
			"slug":            "home",
			"kind":            "uptime",
			"status":          "ok",
			"intervalSeconds": 60,
			"url":             "https://example.com",
			"method":          "GET",
			"expectedStatus":  200,
			"expectedKeyword": nil,
			"timeoutSeconds":  10,
			"createdAt":       "2026-01-01T00:00:00.000Z",
			"updatedAt":       "2026-01-01T00:00:00.000Z",
		})
	}))
	t.Cleanup(server.Close)

	interval, timeout, status := 60, 10, 200
	c := New(server.URL, "test-token")
	monitor, err := c.CreateMonitor(context.Background(), "proj_1", &MonitorInput{
		Slug:            "home",
		URL:             "https://example.com",
		Method:          "GET",
		IntervalSeconds: &interval,
		TimeoutSeconds:  &timeout,
		ExpectedStatus:  &status,
	})
	if err != nil {
		t.Fatalf("CreateMonitor: %v", err)
	}
	if monitor.ID != "mon_1" || monitor.Slug != "home" {
		t.Fatalf("monitor = %+v", monitor)
	}
}

func TestClientCreateApiKeySuccess(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/projects/proj_1/api-keys" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":                 "key_1",
			"projectId":          "proj_1",
			"name":               "sdk",
			"keyValue":           "tal_sk_testvalue",
			"prefix":             "tal_sk_",
			"keyClass":           "secret",
			"scopes":             []string{"events:write"},
			"allowedDomains":     []string{},
			"rateLimitPerMinute": 1000,
			"environment":        "development",
			"lastUsedAt":         nil,
			"expiresAt":          nil,
			"createdAt":          "2026-01-01T00:00:00.000Z",
			"updatedAt":          "2026-01-01T00:00:00.000Z",
		})
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token")
	key, err := c.CreateApiKey(context.Background(), "proj_1", &ApiKeyInput{
		Name:     "sdk",
		KeyClass: "secret",
	})
	if err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if key.ID != "key_1" || key.KeyValue != "tal_sk_testvalue" {
		t.Fatalf("key = %+v", key)
	}
}

func TestClientUpdateAlertIfMatchConflict(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %q, want PATCH", r.Method)
		}
		if r.URL.Path != "/api/v1/projects/proj_1/alerts/alert_1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.Header.Get("If-Match"); got != "2026-01-01T00:00:00.000Z" {
			t.Errorf("If-Match = %q", got)
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":      "https://newtalaria.com/docs/reference/errors#conflict",
			"title":     "Conflict",
			"status":    409,
			"detail":    "If-Match does not match current updatedAt",
			"code":      "conflict",
			"requestId": "req_409",
		})
	}))
	t.Cleanup(server.Close)

	enabled := false
	c := New(server.URL, "test-token")
	_, err := c.UpdateAlert(context.Background(), "proj_1", "alert_1", "2026-01-01T00:00:00.000Z", &AlertInput{
		Enabled: &enabled,
	})
	if err == nil {
		t.Fatal("expected error")
	}
	problem, ok := err.(*ProblemError)
	if !ok {
		t.Fatalf("err type = %T, want *ProblemError", err)
	}
	if problem.Status != 409 || problem.Code != "conflict" {
		t.Fatalf("problem = %+v", problem)
	}
}

func TestClientDeleteProjectIfMatchConflict(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %q, want DELETE", r.Method)
		}
		if got := r.Header.Get("If-Match"); got != "stale-etag" {
			t.Errorf("If-Match = %q", got)
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":   "https://newtalaria.com/docs/reference/errors#conflict",
			"title":  "Conflict",
			"status": 409,
			"detail": "If-Match does not match current updatedAt",
			"code":   "conflict",
		})
	}))
	t.Cleanup(server.Close)

	c := New(server.URL, "test-token")
	err := c.DeleteProject(context.Background(), "proj_1", "stale-etag")
	if err == nil {
		t.Fatal("expected error")
	}
	problem, ok := err.(*ProblemError)
	if !ok {
		t.Fatalf("err type = %T, want *ProblemError", err)
	}
	if problem.Status != 409 || problem.Code != "conflict" {
		t.Fatalf("problem = %+v", problem)
	}
}

