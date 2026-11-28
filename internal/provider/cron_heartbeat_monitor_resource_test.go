package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/newtalaria/terraform-provider-talaria/internal/client"
)

func TestCronMonitorCreateTokenNotInState(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	monitor := map[string]any{
		"id":                "mon_cron_1",
		"projectId":         "proj_1",
		"slug":              "nightly",
		"kind":              "cron",
		"status":            "ok",
		"crontab":           "0 2 * * *",
		"timezone":          "UTC",
		"marginSeconds":     60,
		"maxRuntimeSeconds": 300,
		"createdAt":         "2026-01-07T00:00:00.000Z",
		"updatedAt":         "2026-01-08T00:00:00.000Z",
	}
	var createReturnedToken bool
	var getAfterCreateSeen bool
	var createKind string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/proj_1/monitors":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if kind, ok := body["kind"].(string); ok {
				createKind = kind
			}
			createReturnedToken = true
			w.WriteHeader(http.StatusCreated)
			respBody := map[string]any{}
			for k, v := range monitor {
				respBody[k] = v
			}
			respBody["monitorToken"] = "tok_once_secret"
			_ = json.NewEncoder(w).Encode(respBody)

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/proj_1/monitors/mon_cron_1":
			getAfterCreateSeen = true
			_ = json.NewEncoder(w).Encode(monitor)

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

	res := NewCronMonitorResource().(*cronMonitorResource)
	res.config = cfg

	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("Schema: %v", schemaResp.Diagnostics)
	}
	tfType := schemaResp.Schema.Type().TerraformType(ctx)

	planAttrs := map[string]tftypes.Value{
		"id":                 tftypes.NewValue(tftypes.String, nil),
		"project_id":         tftypes.NewValue(tftypes.String, "proj_1"),
		"slug":               tftypes.NewValue(tftypes.String, "nightly"),
		"kind":               tftypes.NewValue(tftypes.String, nil),
		"status":             tftypes.NewValue(tftypes.String, nil),
		"crontab":            tftypes.NewValue(tftypes.String, "0 2 * * *"),
		"timezone":           tftypes.NewValue(tftypes.String, "UTC"),
		"margin_seconds":     tftypes.NewValue(tftypes.Number, 60),
		"max_runtime_seconds": tftypes.NewValue(tftypes.Number, 300),
		"monitor_token":      tftypes.NewValue(tftypes.String, nil),
		"created_at":         tftypes.NewValue(tftypes.String, nil),
		"updated_at":         tftypes.NewValue(tftypes.String, nil),
	}

	createReq := resource.CreateRequest{
		Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, planAttrs)},
		Plan:   tfsdk.Plan{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, planAttrs)},
	}
	createResp := resource.CreateResponse{
		State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, nil)},
	}
	res.Create(ctx, createReq, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("Create: %v", createResp.Diagnostics)
	}

	mu.Lock()
	gotToken := createReturnedToken
	gotGet := getAfterCreateSeen
	gotKind := createKind
	mu.Unlock()
	if !gotToken || !gotGet {
		t.Fatalf("create flow token=%v get=%v", gotToken, gotGet)
	}
	if gotKind != "cron" {
		t.Fatalf("create kind = %q", gotKind)
	}

	var state cronMonitorResourceModel
	diags := createResp.State.Get(ctx, &state)
	if diags.HasError() {
		t.Fatalf("State.Get: %v", diags)
	}
	if state.ID.ValueString() != "mon_cron_1" ||
		state.ProjectID.ValueString() != "proj_1" ||
		state.Slug.ValueString() != "nightly" ||
		state.Crontab.ValueString() != "0 2 * * *" ||
		state.Kind.ValueString() != "cron" ||
		!state.MonitorToken.IsNull() {
		t.Fatalf("create state = %+v", state)
	}
}

func TestCronMonitorImport(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	monitor := map[string]any{
		"id":            "mon_cron_1",
		"projectId":     "proj_1",
		"slug":          "nightly",
		"kind":          "cron",
		"status":        "ok",
		"crontab":       "0 2 * * *",
		"timezone":      "UTC",
		"marginSeconds": 60,
		"createdAt":     "2026-01-07T00:00:00.000Z",
		"updatedAt":     "2026-01-08T00:00:00.000Z",
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/proj_1/monitors/mon_cron_1" {
			_ = json.NewEncoder(w).Encode(monitor)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)

	cfg := &Config{
		Endpoint: server.URL,
		Token:    "test-token",
		Client:   client.New(server.URL, "test-token"),
	}
	ctx := context.Background()

	res := NewCronMonitorResource().(*cronMonitorResource)
	res.config = cfg

	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("Schema: %v", schemaResp.Diagnostics)
	}
	tfType := schemaResp.Schema.Type().TerraformType(ctx)

	importResp := resource.ImportStateResponse{
		State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, nil)},
	}
	res.ImportState(ctx, resource.ImportStateRequest{ID: "proj_1/mon_cron_1"}, &importResp)
	if importResp.Diagnostics.HasError() {
		t.Fatalf("ImportState: %v", importResp.Diagnostics)
	}
	var importProjectID, importMonitorID types.String
	diags := importResp.State.GetAttribute(ctx, path.Root("project_id"), &importProjectID)
	if diags.HasError() {
		t.Fatalf("import project_id: %v", diags)
	}
	diags = importResp.State.GetAttribute(ctx, path.Root("id"), &importMonitorID)
	if diags.HasError() || importProjectID.ValueString() != "proj_1" || importMonitorID.ValueString() != "mon_cron_1" {
		t.Fatalf("import state project=%v id=%v diags=%v", importProjectID, importMonitorID, diags)
	}

	readResp := resource.ReadResponse{
		State: tfsdk.State{Schema: schemaResp.Schema, Raw: importResp.State.Raw},
	}
	res.Read(ctx, resource.ReadRequest{State: importResp.State}, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read: %v", readResp.Diagnostics)
	}

	var state cronMonitorResourceModel
	diags = readResp.State.Get(ctx, &state)
	if diags.HasError() {
		t.Fatalf("Read State.Get: %v", diags)
	}
	if state.Slug.ValueString() != "nightly" ||
		state.Kind.ValueString() != "cron" ||
		state.Crontab.ValueString() != "0 2 * * *" ||
		!state.MonitorToken.IsNull() {
		t.Fatalf("read state = %+v", state)
	}
}

func TestCronMonitorImportKindMismatch(t *testing.T) {
	t.Parallel()

	monitor := map[string]any{
		"id":              "mon_hb_1",
		"projectId":       "proj_1",
		"slug":            "pulse",
		"kind":            "heartbeat",
		"status":          "ok",
		"intervalSeconds": 60,
		"marginSeconds":   60,
		"createdAt":       "2026-01-07T00:00:00.000Z",
		"updatedAt":       "2026-01-08T00:00:00.000Z",
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/proj_1/monitors/mon_hb_1" {
			_ = json.NewEncoder(w).Encode(monitor)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)

	cfg := &Config{
		Endpoint: server.URL,
		Token:    "test-token",
		Client:   client.New(server.URL, "test-token"),
	}
	ctx := context.Background()

	res := NewCronMonitorResource().(*cronMonitorResource)
	res.config = cfg

	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("Schema: %v", schemaResp.Diagnostics)
	}
	tfType := schemaResp.Schema.Type().TerraformType(ctx)

	importResp := resource.ImportStateResponse{
		State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, nil)},
	}
	res.ImportState(ctx, resource.ImportStateRequest{ID: "proj_1/mon_hb_1"}, &importResp)
	if importResp.Diagnostics.HasError() {
		t.Fatalf("ImportState: %v", importResp.Diagnostics)
	}

	readResp := resource.ReadResponse{
		State: tfsdk.State{Schema: schemaResp.Schema, Raw: importResp.State.Raw},
	}
	res.Read(ctx, resource.ReadRequest{State: importResp.State}, &readResp)
	if !readResp.Diagnostics.HasError() {
		t.Fatal("expected kind mismatch error on Read")
	}
}

func TestHeartbeatMonitorCreateUpdate(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	monitor := map[string]any{
		"id":                "mon_hb_1",
		"projectId":         "proj_1",
		"slug":              "pulse",
		"kind":              "heartbeat",
		"status":            "ok",
		"intervalSeconds":   60,
		"marginSeconds":     60,
		"maxRuntimeSeconds": 120,
		"createdAt":         "2026-01-07T00:00:00.000Z",
		"updatedAt":         "2026-01-08T00:00:00.000Z",
	}
	var lastIfMatch string
	var createKind string
	var getAfterCreateSeen bool

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/proj_1/monitors":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if kind, ok := body["kind"].(string); ok {
				createKind = kind
			}
			w.WriteHeader(http.StatusCreated)
			respBody := map[string]any{}
			for k, v := range monitor {
				respBody[k] = v
			}
			respBody["monitorToken"] = "tok_hb_once"
			_ = json.NewEncoder(w).Encode(respBody)

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/proj_1/monitors/mon_hb_1":
			getAfterCreateSeen = true
			_ = json.NewEncoder(w).Encode(monitor)

		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/projects/proj_1/monitors/mon_hb_1":
			lastIfMatch = r.Header.Get("If-Match")
			var patch map[string]any
			_ = json.NewDecoder(r.Body).Decode(&patch)
			if interval, ok := patch["intervalSeconds"].(float64); ok {
				monitor["intervalSeconds"] = int(interval)
			}
			if slug, ok := patch["slug"].(string); ok {
				monitor["slug"] = slug
			}
			monitor["updatedAt"] = "2026-01-11T00:00:00.000Z"
			_ = json.NewEncoder(w).Encode(monitor)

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

	res := NewHeartbeatMonitorResource().(*heartbeatMonitorResource)
	res.config = cfg

	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("Schema: %v", schemaResp.Diagnostics)
	}
	tfType := schemaResp.Schema.Type().TerraformType(ctx)

	planAttrs := map[string]tftypes.Value{
		"id":                 tftypes.NewValue(tftypes.String, nil),
		"project_id":         tftypes.NewValue(tftypes.String, "proj_1"),
		"slug":               tftypes.NewValue(tftypes.String, "pulse"),
		"kind":               tftypes.NewValue(tftypes.String, nil),
		"status":             tftypes.NewValue(tftypes.String, nil),
		"interval_seconds":   tftypes.NewValue(tftypes.Number, 60),
		"margin_seconds":     tftypes.NewValue(tftypes.Number, 60),
		"max_runtime_seconds": tftypes.NewValue(tftypes.Number, 120),
		"monitor_token":      tftypes.NewValue(tftypes.String, nil),
		"created_at":         tftypes.NewValue(tftypes.String, nil),
		"updated_at":         tftypes.NewValue(tftypes.String, nil),
	}

	createReq := resource.CreateRequest{
		Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, planAttrs)},
		Plan:   tfsdk.Plan{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, planAttrs)},
	}
	createResp := resource.CreateResponse{
		State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, nil)},
	}
	res.Create(ctx, createReq, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("Create: %v", createResp.Diagnostics)
	}

	mu.Lock()
	gotKind := createKind
	gotGet := getAfterCreateSeen
	mu.Unlock()
	if gotKind != "heartbeat" || !gotGet {
		t.Fatalf("create kind=%q get=%v", gotKind, gotGet)
	}

	var state heartbeatMonitorResourceModel
	diags := createResp.State.Get(ctx, &state)
	if diags.HasError() {
		t.Fatalf("State.Get: %v", diags)
	}
	if state.ID.ValueString() != "mon_hb_1" ||
		state.IntervalSeconds.ValueInt64() != 60 ||
		!state.MonitorToken.IsNull() {
		t.Fatalf("create state = %+v", state)
	}

	updatePlanAttrs := map[string]tftypes.Value{}
	for k, v := range planAttrs {
		updatePlanAttrs[k] = v
	}
	updatePlanAttrs["id"] = tftypes.NewValue(tftypes.String, "mon_hb_1")
	updatePlanAttrs["slug"] = tftypes.NewValue(tftypes.String, "pulse-v2")
	updatePlanAttrs["interval_seconds"] = tftypes.NewValue(tftypes.Number, 120)
	updatePlanAttrs["kind"] = tftypes.NewValue(tftypes.String, "heartbeat")
	updatePlanAttrs["status"] = tftypes.NewValue(tftypes.String, "ok")
	updatePlanAttrs["created_at"] = tftypes.NewValue(tftypes.String, "2026-01-07T00:00:00.000Z")
	updatePlanAttrs["updated_at"] = tftypes.NewValue(tftypes.String, "2026-01-08T00:00:00.000Z")

	updateReq := resource.UpdateRequest{
		Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, updatePlanAttrs)},
		Plan:   tfsdk.Plan{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, updatePlanAttrs)},
		State:  createResp.State,
	}
	updateResp := resource.UpdateResponse{
		State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, nil)},
	}
	res.Update(ctx, updateReq, &updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("Update: %v", updateResp.Diagnostics)
	}
	mu.Lock()
	gotMatch := lastIfMatch
	mu.Unlock()
	if gotMatch != "2026-01-08T00:00:00.000Z" {
		t.Fatalf("If-Match = %q", gotMatch)
	}
	diags = updateResp.State.Get(ctx, &state)
	if diags.HasError() {
		t.Fatalf("Update State.Get: %v", diags)
	}
	if state.Slug.ValueString() != "pulse-v2" ||
		state.IntervalSeconds.ValueInt64() != 120 ||
		state.UpdatedAt.ValueString() != "2026-01-11T00:00:00.000Z" ||
		!state.MonitorToken.IsNull() {
		t.Fatalf("update state = %+v", state)
	}
}

func TestHeartbeatMonitorImportKindMismatch(t *testing.T) {
	t.Parallel()

	monitor := map[string]any{
		"id":            "mon_cron_1",
		"projectId":     "proj_1",
		"slug":          "nightly",
		"kind":          "cron",
		"status":        "ok",
		"crontab":       "0 2 * * *",
		"timezone":      "UTC",
		"marginSeconds": 60,
		"createdAt":     "2026-01-07T00:00:00.000Z",
		"updatedAt":     "2026-01-08T00:00:00.000Z",
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/proj_1/monitors/mon_cron_1" {
			_ = json.NewEncoder(w).Encode(monitor)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)

	cfg := &Config{
		Endpoint: server.URL,
		Token:    "test-token",
		Client:   client.New(server.URL, "test-token"),
	}
	ctx := context.Background()

	res := NewHeartbeatMonitorResource().(*heartbeatMonitorResource)
	res.config = cfg

	var schemaResp resource.SchemaResponse
	res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("Schema: %v", schemaResp.Diagnostics)
	}
	tfType := schemaResp.Schema.Type().TerraformType(ctx)

	importResp := resource.ImportStateResponse{
		State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, nil)},
	}
	res.ImportState(ctx, resource.ImportStateRequest{ID: "proj_1/mon_cron_1"}, &importResp)
	if importResp.Diagnostics.HasError() {
		t.Fatalf("ImportState: %v", importResp.Diagnostics)
	}

	readResp := resource.ReadResponse{
		State: tfsdk.State{Schema: schemaResp.Schema, Raw: importResp.State.Raw},
	}
	res.Read(ctx, resource.ReadRequest{State: importResp.State}, &readResp)
	if !readResp.Diagnostics.HasError() {
		t.Fatal("expected kind mismatch error on Read")
	}
}
