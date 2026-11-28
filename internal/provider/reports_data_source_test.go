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

func TestReportsDataSources(t *testing.T) {
	t.Parallel()

	reportPayload := map[string]any{
		"id":         "rep_1",
		"name":       "Open errors",
		"kind":       "issues",
		"filters":    map[string]any{"status": "open"},
		"visibility": "organization",
		"updatedAt":  "2026-01-03T00:00:00.000Z",
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/reports":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"reports": []map[string]any{reportPayload},
			})
		case "/api/v1/reports/rep_1":
			_ = json.NewEncoder(w).Encode(reportPayload)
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

	reportObjType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"id":         tftypes.String,
			"name":       tftypes.String,
			"kind":       tftypes.String,
			"filters":    tftypes.Map{ElementType: tftypes.String},
			"visibility": tftypes.String,
			"updated_at": tftypes.String,
		},
	}

	assertReport := func(t *testing.T, r reportDataSourceModel) {
		t.Helper()
		if r.ID.ValueString() != "rep_1" ||
			r.Name.ValueString() != "Open errors" ||
			r.Kind.ValueString() != "issues" ||
			r.Visibility.ValueString() != "organization" ||
			r.UpdatedAt.ValueString() != "2026-01-03T00:00:00.000Z" {
			t.Fatalf("report = %+v", r)
		}
		var filters map[string]string
		diags := r.Filters.ElementsAs(ctx, &filters, false)
		if diags.HasError() {
			t.Fatalf("Filters.ElementsAs: %v", diags)
		}
		if filters["status"] != "open" {
			t.Fatalf("filters = %+v", filters)
		}
	}

	t.Run("report", func(t *testing.T) {
		ds := NewReportDataSource().(*reportDataSource)
		ds.config = cfg

		var schemaResp datasource.SchemaResponse
		ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
		if schemaResp.Diagnostics.HasError() {
			t.Fatalf("Schema: %v", schemaResp.Diagnostics)
		}

		tfType := schemaResp.Schema.Type().TerraformType(ctx)
		configVal := tftypes.NewValue(tfType, map[string]tftypes.Value{
			"id":         tftypes.NewValue(tftypes.String, "rep_1"),
			"name":       tftypes.NewValue(tftypes.String, nil),
			"kind":       tftypes.NewValue(tftypes.String, nil),
			"filters":    tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, nil),
			"visibility": tftypes.NewValue(tftypes.String, nil),
			"updated_at": tftypes.NewValue(tftypes.String, nil),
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

		var state reportDataSourceModel
		diags := resp.State.Get(ctx, &state)
		if diags.HasError() {
			t.Fatalf("State.Get: %v", diags)
		}
		assertReport(t, state)
	})

	t.Run("reports", func(t *testing.T) {
		ds := NewReportsDataSource().(*reportsDataSource)
		ds.config = cfg

		var schemaResp datasource.SchemaResponse
		ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
		if schemaResp.Diagnostics.HasError() {
			t.Fatalf("Schema: %v", schemaResp.Diagnostics)
		}

		tfType := schemaResp.Schema.Type().TerraformType(ctx)
		nullReportAttrs := map[string]tftypes.Value{
			"id":         tftypes.NewValue(tftypes.String, nil),
			"name":       tftypes.NewValue(tftypes.String, nil),
			"kind":       tftypes.NewValue(tftypes.String, nil),
			"filters":    tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, nil),
			"visibility": tftypes.NewValue(tftypes.String, nil),
			"updated_at": tftypes.NewValue(tftypes.String, nil),
		}
		configVal := tftypes.NewValue(tfType, map[string]tftypes.Value{
			"reports": tftypes.NewValue(tftypes.List{ElementType: reportObjType}, nil),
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
				Raw: tftypes.NewValue(tfType, map[string]tftypes.Value{
					"reports": tftypes.NewValue(tftypes.List{ElementType: reportObjType}, []tftypes.Value{
						tftypes.NewValue(reportObjType, nullReportAttrs),
					}),
				}),
			},
		}
		ds.Read(ctx, req, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("Read: %v", resp.Diagnostics)
		}

		var state reportsDataSourceModel
		diags := resp.State.Get(ctx, &state)
		if diags.HasError() {
			t.Fatalf("State.Get: %v", diags)
		}
		if len(state.Reports) != 1 {
			t.Fatalf("len(reports) = %d, want 1; state = %+v", len(state.Reports), state)
		}
		assertReport(t, state.Reports[0])
	})
}
