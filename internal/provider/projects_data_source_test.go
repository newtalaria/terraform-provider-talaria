package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/newtalaria/terraform-provider-talaria/internal/client"
)

func TestProjectsDataSource(t *testing.T) {
	t.Parallel()

	allProjects := []map[string]any{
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
		{
			"id":             "proj_2",
			"organizationId": "org_1",
			"name":           "API",
			"slug":           "api",
			"description":    "backend",
			"isActive":       true,
			"createdAt":      "2026-01-03T00:00:00.000Z",
			"updatedAt":      "2026-01-04T00:00:00.000Z",
		},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/projects" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		search := r.URL.Query().Get("search")
		projects := allProjects
		if search == "dashboard" {
			projects = allProjects[:1]
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"projects": projects})
	}))
	t.Cleanup(server.Close)

	cfg := &Config{
		Endpoint: server.URL,
		Token:    "test-token",
		Client:   client.New(server.URL, "test-token"),
	}
	ctx := context.Background()

	projectObjType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"id":              tftypes.String,
			"organization_id": tftypes.String,
			"name":            tftypes.String,
			"slug":            tftypes.String,
			"description":     tftypes.String,
			"is_active":       tftypes.Bool,
			"created_at":      tftypes.String,
			"updated_at":      tftypes.String,
		},
	}

	nullProjectAttrs := map[string]tftypes.Value{
		"id":              tftypes.NewValue(tftypes.String, nil),
		"organization_id": tftypes.NewValue(tftypes.String, nil),
		"name":            tftypes.NewValue(tftypes.String, nil),
		"slug":            tftypes.NewValue(tftypes.String, nil),
		"description":     tftypes.NewValue(tftypes.String, nil),
		"is_active":       tftypes.NewValue(tftypes.Bool, nil),
		"created_at":      tftypes.NewValue(tftypes.String, nil),
		"updated_at":      tftypes.NewValue(tftypes.String, nil),
	}

	readProjects := func(t *testing.T, search any) projectsDataSourceModel {
		t.Helper()

		ds := NewProjectsDataSource().(*projectsDataSource)
		ds.config = cfg

		var schemaResp datasource.SchemaResponse
		ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
		if schemaResp.Diagnostics.HasError() {
			t.Fatalf("Schema: %v", schemaResp.Diagnostics)
		}

		tfType := schemaResp.Schema.Type().TerraformType(ctx)
		configVal := tftypes.NewValue(tfType, map[string]tftypes.Value{
			"search":   tftypes.NewValue(tftypes.String, search),
			"projects": tftypes.NewValue(tftypes.List{ElementType: projectObjType}, nil),
		})

		req := datasource.ReadRequest{
			Config: tfsdk.Config{
				Schema: schemaResp.Schema,
				Raw:    configVal,
			},
		}
		resp := datasource.ReadResponse{
			State: tfsdk.State{
				Schema: schemaResp.Schema,
				Raw:    tftypes.NewValue(tfType, map[string]tftypes.Value{
					"search": tftypes.NewValue(tftypes.String, search),
					"projects": tftypes.NewValue(tftypes.List{ElementType: projectObjType}, []tftypes.Value{
						tftypes.NewValue(projectObjType, nullProjectAttrs),
					}),
				}),
			},
		}
		ds.Read(ctx, req, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read: %v", resp.Diagnostics)
		}

		var state projectsDataSourceModel
		diags := resp.State.Get(ctx, &state)
		if diags.HasError() {
			t.Fatalf("State.Get: %v", diags)
		}
		return state
	}

	t.Run("list", func(t *testing.T) {
		state := readProjects(t, nil)
		if len(state.Projects) != 2 {
			t.Fatalf("len(projects) = %d, want 2; state = %+v", len(state.Projects), state)
		}
		if state.Projects[0].ID.ValueString() != "proj_1" ||
			state.Projects[0].Name.ValueString() != "Dashboard" ||
			state.Projects[1].ID.ValueString() != "proj_2" ||
			state.Projects[1].Slug.ValueString() != "api" {
			t.Fatalf("projects = %+v", state.Projects)
		}
	})

	t.Run("search", func(t *testing.T) {
		state := readProjects(t, "dashboard")
		if state.Search.ValueString() != "dashboard" {
			t.Fatalf("search = %q, want dashboard", state.Search.ValueString())
		}
		if len(state.Projects) != 1 {
			t.Fatalf("len(projects) = %d, want 1; state = %+v", len(state.Projects), state)
		}
		p := state.Projects[0]
		if p.ID.ValueString() != "proj_1" ||
			p.OrganizationID.ValueString() != "org_1" ||
			p.Name.ValueString() != "Dashboard" ||
			p.Slug.ValueString() != "dashboard" ||
			p.Description.ValueString() != "web" ||
			!p.IsActive.ValueBool() ||
			p.CreatedAt.ValueString() != "2026-01-01T00:00:00.000Z" ||
			p.UpdatedAt.ValueString() != "2026-01-02T00:00:00.000Z" {
			t.Fatalf("project = %+v", p)
		}
	})
}
