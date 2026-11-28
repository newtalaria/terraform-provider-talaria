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
