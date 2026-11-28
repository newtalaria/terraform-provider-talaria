package provider

import (
	"context"
	"encoding/json"
	"io"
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

func TestProjectAlertResources(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	project := map[string]any{
		"id":             "proj_1",
		"organizationId": "org_1",
		"name":           "Dashboard",
		"slug":           "dashboard",
		"description":    "web",
		"isActive":       true,
		"createdAt":      "2026-01-01T00:00:00.000Z",
		"updatedAt":      "2026-01-02T00:00:00.000Z",
	}
	alert := map[string]any{
		"id":                   "alert_1",
		"projectId":            "proj_1",
		"name":                 "error-rate",
		"description":          "high errors",
		"kind":                 "metric",
		"query":                "count:error",
		"threshold":            10.0,
		"gaugeOperator":        "gte",
		"noDataAfterSeconds":   nil,
		"forSeconds":           nil,
		"thresholdMode":        "value",
		"timeWindowSeconds":    300,
		"notificationChannels": []string{"email", "slack"},
		"enabled":              true,
		"lastFiredAt":          "",
		"createdAt":            "2026-01-03T00:00:00.000Z",
		"updatedAt":            "2026-01-04T00:00:00.000Z",
	}
	var lastIfMatch string
	var createBody map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects":
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &createBody)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(project)

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/proj_1":
			_ = json.NewEncoder(w).Encode(project)

		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/projects/proj_1":
			lastIfMatch = r.Header.Get("If-Match")
			var patch map[string]any
			_ = json.NewDecoder(r.Body).Decode(&patch)
			if name, ok := patch["name"].(string); ok {
				project["name"] = name
			}
			project["updatedAt"] = "2026-01-05T00:00:00.000Z"
			_ = json.NewEncoder(w).Encode(project)

		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/projects/proj_1":
			lastIfMatch = r.Header.Get("If-Match")
			w.WriteHeader(http.StatusNoContent)

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/projects/proj_1/alerts":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(alert)

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects/proj_1/alerts/alert_1":
			_ = json.NewEncoder(w).Encode(alert)

		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/projects/proj_1/alerts/alert_1":
			lastIfMatch = r.Header.Get("If-Match")
			var patch map[string]any
			_ = json.NewDecoder(r.Body).Decode(&patch)
			if name, ok := patch["name"].(string); ok {
				alert["name"] = name
			}
			alert["updatedAt"] = "2026-01-06T00:00:00.000Z"
			_ = json.NewEncoder(w).Encode(alert)

		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/projects/proj_1/alerts/alert_1":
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

	t.Run("project", func(t *testing.T) {
		res := NewProjectResource().(*projectResource)
		res.config = cfg

		var schemaResp resource.SchemaResponse
		res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
		if schemaResp.Diagnostics.HasError() {
			t.Fatalf("Schema: %v", schemaResp.Diagnostics)
		}
		tfType := schemaResp.Schema.Type().TerraformType(ctx)

		nullSinks := map[string]tftypes.Value{
			"slack_webhook_url":     tftypes.NewValue(tftypes.String, nil),
			"alert_webhook_url":     tftypes.NewValue(tftypes.String, nil),
			"alert_webhook_secret":  tftypes.NewValue(tftypes.String, nil),
			"pagerduty_routing_key": tftypes.NewValue(tftypes.String, nil),
			"teams_webhook_url":     tftypes.NewValue(tftypes.String, nil),
		}

		configAttrs := map[string]tftypes.Value{
			"id":              tftypes.NewValue(tftypes.String, nil),
			"organization_id": tftypes.NewValue(tftypes.String, nil),
			"name":            tftypes.NewValue(tftypes.String, "Dashboard"),
			"slug":            tftypes.NewValue(tftypes.String, "dashboard"),
			"description":     tftypes.NewValue(tftypes.String, "web"),
			"is_active":       tftypes.NewValue(tftypes.Bool, nil),
			"created_at":      tftypes.NewValue(tftypes.String, nil),
			"updated_at":      tftypes.NewValue(tftypes.String, nil),
		}
		for k, v := range nullSinks {
			configAttrs[k] = v
		}
		configAttrs["slack_webhook_url"] = tftypes.NewValue(tftypes.String, "https://hooks.example/slack")

		planAttrs := map[string]tftypes.Value{}
		for k, v := range configAttrs {
			planAttrs[k] = v
		}
		planAttrs["slack_webhook_url"] = tftypes.NewValue(tftypes.String, nil)

		createReq := resource.CreateRequest{
			Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, configAttrs)},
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
		gotSink := createBody["slackWebhookUrl"]
		mu.Unlock()
		if gotSink != "https://hooks.example/slack" {
			t.Fatalf("create body slackWebhookUrl = %v", gotSink)
		}

		var state projectResourceModel
		diags := createResp.State.Get(ctx, &state)
		if diags.HasError() {
			t.Fatalf("State.Get: %v", diags)
		}
		if state.ID.ValueString() != "proj_1" ||
			state.Slug.ValueString() != "dashboard" ||
			state.UpdatedAt.ValueString() != "2026-01-02T00:00:00.000Z" ||
			!state.SlackWebhookURL.IsNull() {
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
		updatePlanAttrs["id"] = tftypes.NewValue(tftypes.String, "proj_1")
		updatePlanAttrs["organization_id"] = tftypes.NewValue(tftypes.String, "org_1")
		updatePlanAttrs["name"] = tftypes.NewValue(tftypes.String, "Dashboard v2")
		updatePlanAttrs["is_active"] = tftypes.NewValue(tftypes.Bool, true)
		updatePlanAttrs["created_at"] = tftypes.NewValue(tftypes.String, "2026-01-01T00:00:00.000Z")
		updatePlanAttrs["updated_at"] = tftypes.NewValue(tftypes.String, "2026-01-02T00:00:00.000Z")

		updateConfigAttrs := map[string]tftypes.Value{}
		for k, v := range updatePlanAttrs {
			updateConfigAttrs[k] = v
		}

		updateReq := resource.UpdateRequest{
			Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, updateConfigAttrs)},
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
		if gotMatch != "2026-01-02T00:00:00.000Z" {
			t.Fatalf("If-Match = %q", gotMatch)
		}
		diags = updateResp.State.Get(ctx, &state)
		if diags.HasError() {
			t.Fatalf("Update State.Get: %v", diags)
		}
		if state.Name.ValueString() != "Dashboard v2" || state.UpdatedAt.ValueString() != "2026-01-05T00:00:00.000Z" {
			t.Fatalf("update state = %+v", state)
		}

		importResp := resource.ImportStateResponse{
			State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, nil)},
		}
		res.ImportState(ctx, resource.ImportStateRequest{ID: "proj_1"}, &importResp)
		if importResp.Diagnostics.HasError() {
			t.Fatalf("ImportState: %v", importResp.Diagnostics)
		}
		var importID types.String
		diags = importResp.State.GetAttribute(ctx, path.Root("id"), &importID)
		if diags.HasError() || importID.ValueString() != "proj_1" {
			t.Fatalf("import id = %v diags=%v", importID, diags)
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
		if gotMatch != "2026-01-05T00:00:00.000Z" {
			t.Fatalf("delete If-Match = %q", gotMatch)
		}
	})

	t.Run("alert", func(t *testing.T) {
		res := NewAlertResource().(*alertResource)
		res.config = cfg

		var schemaResp resource.SchemaResponse
		res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
		if schemaResp.Diagnostics.HasError() {
			t.Fatalf("Schema: %v", schemaResp.Diagnostics)
		}
		tfType := schemaResp.Schema.Type().TerraformType(ctx)

		channelsType := tftypes.List{ElementType: tftypes.String}
		channelsVal := tftypes.NewValue(channelsType, []tftypes.Value{
			tftypes.NewValue(tftypes.String, "email"),
			tftypes.NewValue(tftypes.String, "slack"),
		})

		planAttrs := map[string]tftypes.Value{
			"id":                     tftypes.NewValue(tftypes.String, nil),
			"project_id":             tftypes.NewValue(tftypes.String, "proj_1"),
			"name":                   tftypes.NewValue(tftypes.String, "error-rate"),
			"description":            tftypes.NewValue(tftypes.String, "high errors"),
			"kind":                   tftypes.NewValue(tftypes.String, "metric"),
			"query":                  tftypes.NewValue(tftypes.String, "count:error"),
			"threshold":              tftypes.NewValue(tftypes.Number, 10.0),
			"gauge_operator":         tftypes.NewValue(tftypes.String, "gte"),
			"no_data_after_seconds":  tftypes.NewValue(tftypes.Number, nil),
			"for_seconds":            tftypes.NewValue(tftypes.Number, nil),
			"threshold_mode":         tftypes.NewValue(tftypes.String, "value"),
			"time_window_seconds":    tftypes.NewValue(tftypes.Number, 300),
			"notification_channels":  channelsVal,
			"enabled":                tftypes.NewValue(tftypes.Bool, true),
			"last_fired_at":          tftypes.NewValue(tftypes.String, nil),
			"created_at":             tftypes.NewValue(tftypes.String, nil),
			"updated_at":             tftypes.NewValue(tftypes.String, nil),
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

		var state alertResourceModel
		diags := createResp.State.Get(ctx, &state)
		if diags.HasError() {
			t.Fatalf("State.Get: %v", diags)
		}
		if state.ID.ValueString() != "alert_1" ||
			state.ProjectID.ValueString() != "proj_1" ||
			state.Name.ValueString() != "error-rate" ||
			state.TimeWindowSeconds.ValueInt64() != 300 {
			t.Fatalf("create state = %+v", state)
		}
		var channels []string
		diags = state.NotificationChannels.ElementsAs(ctx, &channels, false)
		if diags.HasError() || strings.Join(channels, ",") != "email,slack" {
			t.Fatalf("channels = %v diags=%v", channels, diags)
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
		updatePlanAttrs["id"] = tftypes.NewValue(tftypes.String, "alert_1")
		updatePlanAttrs["name"] = tftypes.NewValue(tftypes.String, "error-rate-v2")
		updatePlanAttrs["created_at"] = tftypes.NewValue(tftypes.String, "2026-01-03T00:00:00.000Z")
		updatePlanAttrs["updated_at"] = tftypes.NewValue(tftypes.String, "2026-01-04T00:00:00.000Z")
		updatePlanAttrs["last_fired_at"] = tftypes.NewValue(tftypes.String, nil)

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
		if gotMatch != "2026-01-04T00:00:00.000Z" {
			t.Fatalf("If-Match = %q", gotMatch)
		}

		importResp := resource.ImportStateResponse{
			State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, nil)},
		}
		res.ImportState(ctx, resource.ImportStateRequest{ID: "proj_1/alert_1"}, &importResp)
		if importResp.Diagnostics.HasError() {
			t.Fatalf("ImportState: %v", importResp.Diagnostics)
		}
		var importProjectID, importAlertID types.String
		diags = importResp.State.GetAttribute(ctx, path.Root("project_id"), &importProjectID)
		if diags.HasError() {
			t.Fatalf("import project_id: %v", diags)
		}
		diags = importResp.State.GetAttribute(ctx, path.Root("id"), &importAlertID)
		if diags.HasError() || importProjectID.ValueString() != "proj_1" || importAlertID.ValueString() != "alert_1" {
			t.Fatalf("import state project=%v id=%v diags=%v", importProjectID, importAlertID, diags)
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
		if gotMatch != "2026-01-06T00:00:00.000Z" {
			t.Fatalf("delete If-Match = %q", gotMatch)
		}
	})
}
