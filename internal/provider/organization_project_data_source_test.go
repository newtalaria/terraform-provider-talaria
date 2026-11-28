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

func TestOrganizationProjectDataSources(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/organization":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"id":   "org_1",
				"name": "Acme",
				"slug": "acme",
			})
		case "/api/v1/projects/proj_1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":             "proj_1",
				"organizationId": "org_1",
				"name":           "Dashboard",
				"slug":           "dashboard",
				"description":    "web",
				"isActive":       true,
				"createdAt":      "2026-01-01T00:00:00.000Z",
				"updatedAt":      "2026-01-02T00:00:00.000Z",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	cfg := &Config{
		Endpoint: server.URL,
		Token:    "test-token",
		Client:   client.New(server.URL, "test-token"),
	}
	ctx := context.Background()

	t.Run("organization", func(t *testing.T) {
		ds := NewOrganizationDataSource().(*organizationDataSource)
		ds.config = cfg

		var schemaResp datasource.SchemaResponse
		ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
		if schemaResp.Diagnostics.HasError() {
			t.Fatalf("Schema: %v", schemaResp.Diagnostics)
		}

		tfType := schemaResp.Schema.Type().TerraformType(ctx)
		configVal := tftypes.NewValue(tfType, map[string]tftypes.Value{
			"id":   tftypes.NewValue(tftypes.String, nil),
			"name": tftypes.NewValue(tftypes.String, nil),
			"slug": tftypes.NewValue(tftypes.String, nil),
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
				Raw:    tftypes.NewValue(tfType, nil),
			},
		}
		ds.Read(ctx, req, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read: %v", resp.Diagnostics)
		}

		var state organizationDataSourceModel
		diags := resp.State.Get(ctx, &state)
		if diags.HasError() {
			t.Fatalf("State.Get: %v", diags)
		}
		if state.ID.ValueString() != "org_1" || state.Name.ValueString() != "Acme" || state.Slug.ValueString() != "acme" {
			t.Fatalf("state = %+v", state)
		}
	})

	t.Run("project", func(t *testing.T) {
		ds := NewProjectDataSource().(*projectDataSource)
		ds.config = cfg

		var schemaResp datasource.SchemaResponse
		ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
		if schemaResp.Diagnostics.HasError() {
			t.Fatalf("Schema: %v", schemaResp.Diagnostics)
		}

		tfType := schemaResp.Schema.Type().TerraformType(ctx)
		configVal := tftypes.NewValue(tfType, map[string]tftypes.Value{
			"id":              tftypes.NewValue(tftypes.String, "proj_1"),
			"organization_id": tftypes.NewValue(tftypes.String, nil),
			"name":            tftypes.NewValue(tftypes.String, nil),
			"slug":            tftypes.NewValue(tftypes.String, nil),
			"description":     tftypes.NewValue(tftypes.String, nil),
			"is_active":       tftypes.NewValue(tftypes.Bool, nil),
			"created_at":      tftypes.NewValue(tftypes.String, nil),
			"updated_at":      tftypes.NewValue(tftypes.String, nil),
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
				Raw:    tftypes.NewValue(tfType, nil),
			},
		}
		ds.Read(ctx, req, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read: %v", resp.Diagnostics)
		}

		var state projectDataSourceModel
		diags := resp.State.Get(ctx, &state)
		if diags.HasError() {
			t.Fatalf("State.Get: %v", diags)
		}
		if state.ID.ValueString() != "proj_1" ||
			state.OrganizationID.ValueString() != "org_1" ||
			state.Name.ValueString() != "Dashboard" ||
			state.Slug.ValueString() != "dashboard" ||
			state.Description.ValueString() != "web" ||
			!state.IsActive.ValueBool() ||
			state.CreatedAt.ValueString() != "2026-01-01T00:00:00.000Z" ||
			state.UpdatedAt.ValueString() != "2026-01-02T00:00:00.000Z" {
			t.Fatalf("state = %+v", state)
		}
	})
}
