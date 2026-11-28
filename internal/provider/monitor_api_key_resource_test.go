package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/newtalaria/terraform-provider-talaria/internal/client"
)

func TestMonitorApiKeyResources(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	monitor := map[string]any{
		"id":              "mon_1",
		"projectId":       "proj_1",
		"slug":            "home",
		"kind":            "uptime",
		"status":          "ok",
		"intervalSeconds": 60,
		"url":             "https://example.com",
		"method":          "GET",
		"expectedStatus":  200,
		"expectedKeyword": "",
		"timeoutSeconds":  10,
		"createdAt":       "2026-01-07T00:00:00.000Z",
		"updatedAt":       "2026-01-08T00:00:00.000Z",
	}
	apiKey := map[string]any{
		"id":                 "key_1",
		"projectId":          "proj_1",
		"name":               "sdk",
		"prefix":             "tal_sk_",
		"keyClass":           "secret",
		"scopes":             []string{"events:write"},
		"allowedDomains":     []string{},
		"rateLimitPerMinute": 1000,
		"environment":        "development",
		"lastUsedAt":         "",
		"expiresAt":          "",
		"createdAt":          "2026-01-09T00:00:00.000Z",
		"updatedAt":          "2026-01-10T00:00:00.000Z",
	}
	var lastIfMatch string
	var createKeyReturnedSecret bool
	var getAfterCreateSeen bool

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/proj_1/monitors":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(monitor)

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/proj_1/monitors/mon_1":
			_ = json.NewEncoder(w).Encode(monitor)

		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/projects/proj_1/monitors/mon_1":
			lastIfMatch = r.Header.Get("If-Match")
			var patch map[string]any
			_ = json.NewDecoder(r.Body).Decode(&patch)
			if slug, ok := patch["slug"].(string); ok {
				monitor["slug"] = slug
			}
			if url, ok := patch["url"].(string); ok {
				monitor["url"] = url
			}
			monitor["updatedAt"] = "2026-01-11T00:00:00.000Z"
			_ = json.NewEncoder(w).Encode(monitor)

		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/projects/proj_1/monitors/mon_1":
			lastIfMatch = r.Header.Get("If-Match")
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/proj_1/api-keys":
			createKeyReturnedSecret = true
			w.WriteHeader(http.StatusCreated)
			body := map[string]any{}
			for k, v := range apiKey {
				body[k] = v
			}
			body["keyValue"] = "tal_sk_testvalue_once"
			_ = json.NewEncoder(w).Encode(body)

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/proj_1/api-keys/key_1":
			getAfterCreateSeen = true
			// GET never returns the secret.
			_ = json.NewEncoder(w).Encode(apiKey)

		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/projects/proj_1/api-keys/key_1":
			lastIfMatch = r.Header.Get("If-Match")
			var patch map[string]any
			_ = json.NewDecoder(r.Body).Decode(&patch)
			if name, ok := patch["name"].(string); ok {
				apiKey["name"] = name
			}
			apiKey["updatedAt"] = "2026-01-12T00:00:00.000Z"
			_ = json.NewEncoder(w).Encode(apiKey)

		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/projects/proj_1/api-keys/key_1":
			lastIfMatch = r.Header.Get("If-Match")
			w.WriteHeader(http.StatusNoContent)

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

	t.Run("monitor", func(t *testing.T) {
		res := NewMonitorResource().(*monitorResource)
		res.config = cfg

		var schemaResp resource.SchemaResponse
		res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
		if schemaResp.Diagnostics.HasError() {
			t.Fatalf("Schema: %v", schemaResp.Diagnostics)
		}
		tfType := schemaResp.Schema.Type().TerraformType(ctx)

		planAttrs := map[string]tftypes.Value{
			"id":               tftypes.NewValue(tftypes.String, nil),
			"project_id":       tftypes.NewValue(tftypes.String, "proj_1"),
			"slug":             tftypes.NewValue(tftypes.String, "home"),
			"kind":             tftypes.NewValue(tftypes.String, nil),
			"status":           tftypes.NewValue(tftypes.String, nil),
			"url":              tftypes.NewValue(tftypes.String, "https://example.com"),
			"method":           tftypes.NewValue(tftypes.String, "GET"),
			"interval_seconds": tftypes.NewValue(tftypes.Number, 60),
			"timeout_seconds":  tftypes.NewValue(tftypes.Number, 10),
			"expected_status":  tftypes.NewValue(tftypes.Number, 200),
			"expected_keyword": tftypes.NewValue(tftypes.String, nil),
			"created_at":       tftypes.NewValue(tftypes.String, nil),
			"updated_at":       tftypes.NewValue(tftypes.String, nil),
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

		var state monitorResourceModel
		diags := createResp.State.Get(ctx, &state)
		if diags.HasError() {
			t.Fatalf("State.Get: %v", diags)
		}
		if state.ID.ValueString() != "mon_1" ||
			state.ProjectID.ValueString() != "proj_1" ||
			state.Slug.ValueString() != "home" ||
			state.URL.ValueString() != "https://example.com" ||
			state.UpdatedAt.ValueString() != "2026-01-08T00:00:00.000Z" {
			t.Fatalf("create state = %+v", state)
		}

		readResp := resource.ReadResponse{
			State: tfsdk.State{Schema: schemaResp.Schema, Raw: createResp.State.Raw},
		}
		res.Read(ctx, resource.ReadRequest{State: createResp.State}, &readResp)
		if readResp.Diagnostics.HasError() {
			t.Fatalf("Read: %v", readResp.Diagnostics)
		}

		updatePlanAttrs := map[string]tftypes.Value{}
		for k, v := range planAttrs {
			updatePlanAttrs[k] = v
		}
		updatePlanAttrs["id"] = tftypes.NewValue(tftypes.String, "mon_1")
		updatePlanAttrs["slug"] = tftypes.NewValue(tftypes.String, "home-v2")
		updatePlanAttrs["url"] = tftypes.NewValue(tftypes.String, "https://example.com/health")
		updatePlanAttrs["kind"] = tftypes.NewValue(tftypes.String, "uptime")
		updatePlanAttrs["status"] = tftypes.NewValue(tftypes.String, "ok")
		updatePlanAttrs["created_at"] = tftypes.NewValue(tftypes.String, "2026-01-07T00:00:00.000Z")
		updatePlanAttrs["updated_at"] = tftypes.NewValue(tftypes.String, "2026-01-08T00:00:00.000Z")

		updateReq := resource.UpdateRequest{
			Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, updatePlanAttrs)},
			Plan:   tfsdk.Plan{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, updatePlanAttrs)},
			State:  readResp.State,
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
		if state.Slug.ValueString() != "home-v2" ||
			state.URL.ValueString() != "https://example.com/health" ||
			state.UpdatedAt.ValueString() != "2026-01-11T00:00:00.000Z" {
			t.Fatalf("update state = %+v", state)
		}

		importResp := resource.ImportStateResponse{
			State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, nil)},
		}
		res.ImportState(ctx, resource.ImportStateRequest{ID: "proj_1/mon_1"}, &importResp)
		if importResp.Diagnostics.HasError() {
			t.Fatalf("ImportState: %v", importResp.Diagnostics)
		}
		var importProjectID, importMonitorID types.String
		diags = importResp.State.GetAttribute(ctx, path.Root("project_id"), &importProjectID)
		if diags.HasError() {
			t.Fatalf("import project_id: %v", diags)
		}
		diags = importResp.State.GetAttribute(ctx, path.Root("id"), &importMonitorID)
		if diags.HasError() || importProjectID.ValueString() != "proj_1" || importMonitorID.ValueString() != "mon_1" {
			t.Fatalf("import state project=%v id=%v diags=%v", importProjectID, importMonitorID, diags)
		}

		deleteReq := resource.DeleteRequest{State: updateResp.State}
		deleteResp := resource.DeleteResponse{}
		res.Delete(ctx, deleteReq, &deleteResp)
		if deleteResp.Diagnostics.HasError() {
			t.Fatalf("Delete: %v", deleteResp.Diagnostics)
		}
		mu.Lock()
		gotMatch = lastIfMatch
		mu.Unlock()
		if gotMatch != "2026-01-11T00:00:00.000Z" {
			t.Fatalf("delete If-Match = %q", gotMatch)
		}
	})

	t.Run("api_key", func(t *testing.T) {
		res := NewApiKeyResource().(*apiKeyResource)
		res.config = cfg

		var schemaResp resource.SchemaResponse
		res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
		if schemaResp.Diagnostics.HasError() {
			t.Fatalf("Schema: %v", schemaResp.Diagnostics)
		}
		tfType := schemaResp.Schema.Type().TerraformType(ctx)

		scopesType := tftypes.List{ElementType: tftypes.String}
		scopesVal := tftypes.NewValue(scopesType, []tftypes.Value{
			tftypes.NewValue(tftypes.String, "events:write"),
		})
		domainsVal := tftypes.NewValue(scopesType, []tftypes.Value{})

		planAttrs := map[string]tftypes.Value{
			"id":                   tftypes.NewValue(tftypes.String, nil),
			"project_id":           tftypes.NewValue(tftypes.String, "proj_1"),
			"name":                 tftypes.NewValue(tftypes.String, "sdk"),
			"key":                  tftypes.NewValue(tftypes.String, nil),
			"prefix":               tftypes.NewValue(tftypes.String, nil),
			"key_class":            tftypes.NewValue(tftypes.String, "secret"),
			"preset":               tftypes.NewValue(tftypes.String, nil),
			"scopes":               scopesVal,
			"allowed_domains":      domainsVal,
			"environment":          tftypes.NewValue(tftypes.String, "development"),
			"rate_limit_per_minute": tftypes.NewValue(tftypes.Number, 1000),
			"expires_at":           tftypes.NewValue(tftypes.String, nil),
			"last_used_at":         tftypes.NewValue(tftypes.String, nil),
			"created_at":           tftypes.NewValue(tftypes.String, nil),
			"updated_at":           tftypes.NewValue(tftypes.String, nil),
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
		gotSecret := createKeyReturnedSecret
		gotGet := getAfterCreateSeen
		mu.Unlock()
		if !gotSecret || !gotGet {
			t.Fatalf("create flow secret=%v get=%v", gotSecret, gotGet)
		}

		var state apiKeyResourceModel
		diags := createResp.State.Get(ctx, &state)
		if diags.HasError() {
			t.Fatalf("State.Get: %v", diags)
		}
		if state.ID.ValueString() != "key_1" ||
			state.ProjectID.ValueString() != "proj_1" ||
			state.Name.ValueString() != "sdk" ||
			state.Prefix.ValueString() != "tal_sk_" ||
			!state.Key.IsNull() {
			t.Fatalf("create state = %+v", state)
		}
		var scopes []string
		diags = state.Scopes.ElementsAs(ctx, &scopes, false)
		if diags.HasError() || strings.Join(scopes, ",") != "events:write" {
			t.Fatalf("scopes = %v diags=%v", scopes, diags)
		}

		readResp := resource.ReadResponse{
			State: tfsdk.State{Schema: schemaResp.Schema, Raw: createResp.State.Raw},
		}
		res.Read(ctx, resource.ReadRequest{State: createResp.State}, &readResp)
		if readResp.Diagnostics.HasError() {
			t.Fatalf("Read: %v", readResp.Diagnostics)
		}
		diags = readResp.State.Get(ctx, &state)
		if diags.HasError() {
			t.Fatalf("Read State.Get: %v", diags)
		}
		if !state.Key.IsNull() || state.Prefix.ValueString() != "tal_sk_" {
			t.Fatalf("read state key/prefix = %+v", state)
		}

		updatePlanAttrs := map[string]tftypes.Value{}
		for k, v := range planAttrs {
			updatePlanAttrs[k] = v
		}
		updatePlanAttrs["id"] = tftypes.NewValue(tftypes.String, "key_1")
		updatePlanAttrs["name"] = tftypes.NewValue(tftypes.String, "sdk-v2")
		updatePlanAttrs["prefix"] = tftypes.NewValue(tftypes.String, "tal_sk_")
		updatePlanAttrs["created_at"] = tftypes.NewValue(tftypes.String, "2026-01-09T00:00:00.000Z")
		updatePlanAttrs["updated_at"] = tftypes.NewValue(tftypes.String, "2026-01-10T00:00:00.000Z")
		updatePlanAttrs["last_used_at"] = tftypes.NewValue(tftypes.String, nil)

		updateReq := resource.UpdateRequest{
			Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, updatePlanAttrs)},
			Plan:   tfsdk.Plan{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, updatePlanAttrs)},
			State:  readResp.State,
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
		if gotMatch != "2026-01-10T00:00:00.000Z" {
			t.Fatalf("If-Match = %q", gotMatch)
		}
		diags = updateResp.State.Get(ctx, &state)
		if diags.HasError() {
			t.Fatalf("Update State.Get: %v", diags)
		}
		if state.Name.ValueString() != "sdk-v2" ||
			state.UpdatedAt.ValueString() != "2026-01-12T00:00:00.000Z" ||
			!state.Key.IsNull() {
			t.Fatalf("update state = %+v", state)
		}

		importResp := resource.ImportStateResponse{
			State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, nil)},
		}
		res.ImportState(ctx, resource.ImportStateRequest{ID: "proj_1/key_1"}, &importResp)
		if importResp.Diagnostics.HasError() {
			t.Fatalf("ImportState: %v", importResp.Diagnostics)
		}
		var importProjectID, importKeyID types.String
		diags = importResp.State.GetAttribute(ctx, path.Root("project_id"), &importProjectID)
		if diags.HasError() {
			t.Fatalf("import project_id: %v", diags)
		}
		diags = importResp.State.GetAttribute(ctx, path.Root("id"), &importKeyID)
		if diags.HasError() || importProjectID.ValueString() != "proj_1" || importKeyID.ValueString() != "key_1" {
			t.Fatalf("import state project=%v id=%v diags=%v", importProjectID, importKeyID, diags)
		}

		deleteReq := resource.DeleteRequest{State: updateResp.State}
		deleteResp := resource.DeleteResponse{}
		res.Delete(ctx, deleteReq, &deleteResp)
		if deleteResp.Diagnostics.HasError() {
			t.Fatalf("Delete: %v", deleteResp.Diagnostics)
		}
		mu.Lock()
		gotMatch = lastIfMatch
		mu.Unlock()
		if gotMatch != "2026-01-12T00:00:00.000Z" {
			t.Fatalf("delete If-Match = %q", gotMatch)
		}
	})
}
