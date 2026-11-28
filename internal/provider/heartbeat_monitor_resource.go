package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/newtalaria/terraform-provider-talaria/internal/client"
)

var (
	_ resource.Resource                = &heartbeatMonitorResource{}
	_ resource.ResourceWithImportState = &heartbeatMonitorResource{}
)

type heartbeatMonitorResource struct {
	config *Config
}

func NewHeartbeatMonitorResource() resource.Resource {
	return &heartbeatMonitorResource{}
}

func (r *heartbeatMonitorResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_heartbeat_monitor"
}

func (r *heartbeatMonitorResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Talaria heartbeat check-in monitor. Slug is the create identity within a project. The monitor ping token is returned once on create (write-only) and is never stored in state.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Monitor ID.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project_id": schema.StringAttribute{
				MarkdownDescription: "Project ID that owns the monitor.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"slug": schema.StringAttribute{
				MarkdownDescription: "Monitor slug (create identity within the project).",
				Required:            true,
			},
			"kind": schema.StringAttribute{
				MarkdownDescription: "Monitor kind (always heartbeat).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"status": schema.StringAttribute{
				MarkdownDescription: "Current monitor status.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"interval_seconds": schema.Int64Attribute{
				MarkdownDescription: "Expected check-in interval in seconds (minimum 60).",
				Required:            true,
			},
			"margin_seconds": schema.Int64Attribute{
				MarkdownDescription: "Allowed lateness margin in seconds (API default 60).",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"max_runtime_seconds": schema.Int64Attribute{
				MarkdownDescription: "Optional maximum runtime in seconds before a check-in is considered overdue.",
				Optional:            true,
			},
			"monitor_token": schema.StringAttribute{
				MarkdownDescription: "Ping token returned once on create (Sensitive/WriteOnly; never stored in state).",
				Optional:            true,
				Sensitive:           true,
				WriteOnly:           true,
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "Monitor creation timestamp (RFC 3339).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "Monitor last-update timestamp (RFC 3339). Used as If-Match on update/delete.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

type heartbeatMonitorResourceModel struct {
	ID                types.String `tfsdk:"id"`
	ProjectID         types.String `tfsdk:"project_id"`
	Slug              types.String `tfsdk:"slug"`
	Kind              types.String `tfsdk:"kind"`
	Status            types.String `tfsdk:"status"`
	IntervalSeconds   types.Int64  `tfsdk:"interval_seconds"`
	MarginSeconds     types.Int64  `tfsdk:"margin_seconds"`
	MaxRuntimeSeconds types.Int64  `tfsdk:"max_runtime_seconds"`
	MonitorToken      types.String `tfsdk:"monitor_token"`
	CreatedAt         types.String `tfsdk:"created_at"`
	UpdatedAt         types.String `tfsdk:"updated_at"`
}

func (r *heartbeatMonitorResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	cfg, ok := req.ProviderData.(*Config)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *Config, got: %T.", req.ProviderData),
		)
		return
	}
	r.config = cfg
}

func (r *heartbeatMonitorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var plan heartbeatMonitorResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.config.Client.CreateMonitor(ctx, plan.ProjectID.ValueString(), heartbeatMonitorInputFromModel(plan))
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Heartbeat Monitor", err.Error())
		return
	}

	// Re-GET so state keeps non-secret fields without the one-time monitorToken.
	monitor, err := r.config.Client.GetMonitor(ctx, plan.ProjectID.ValueString(), created.ID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Heartbeat Monitor After Create", err.Error())
		return
	}

	setHeartbeatMonitorState(&plan, monitor)
	plan.MonitorToken = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *heartbeatMonitorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var state heartbeatMonitorResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	monitor, err := r.config.Client.GetMonitor(ctx, state.ProjectID.ValueString(), state.ID.ValueString())
	if err != nil {
		if problem, ok := err.(*client.ProblemError); ok && problem.Status == 404 {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to Read Heartbeat Monitor", err.Error())
		return
	}

	if monitor.Kind != "heartbeat" {
		resp.Diagnostics.AddError(
			"Unexpected Monitor Kind",
			fmt.Sprintf("Expected kind %q, got %q. Import a heartbeat monitor or use the matching resource type.", "heartbeat", monitor.Kind),
		)
		return
	}

	setHeartbeatMonitorState(&state, monitor)
	state.MonitorToken = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *heartbeatMonitorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var plan heartbeatMonitorResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state heartbeatMonitorResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	monitor, err := r.config.Client.UpdateMonitor(
		ctx,
		state.ProjectID.ValueString(),
		state.ID.ValueString(),
		state.UpdatedAt.ValueString(),
		heartbeatMonitorInputFromModel(plan),
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update Heartbeat Monitor", err.Error())
		return
	}

	setHeartbeatMonitorState(&plan, monitor)
	plan.MonitorToken = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *heartbeatMonitorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var state heartbeatMonitorResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.config.Client.DeleteMonitor(
		ctx,
		state.ProjectID.ValueString(),
		state.ID.ValueString(),
		state.UpdatedAt.ValueString(),
	); err != nil {
		resp.Diagnostics.AddError("Unable to Delete Heartbeat Monitor", err.Error())
		return
	}
}

func (r *heartbeatMonitorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			`Expected import id of the form "project_id/monitor_id".`,
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func heartbeatMonitorInputFromModel(model heartbeatMonitorResourceModel) *client.MonitorInput {
	interval := int(model.IntervalSeconds.ValueInt64())
	in := &client.MonitorInput{
		Slug:            model.Slug.ValueString(),
		Kind:            "heartbeat",
		IntervalSeconds: &interval,
	}
	if !model.MarginSeconds.IsNull() && !model.MarginSeconds.IsUnknown() {
		v := int(model.MarginSeconds.ValueInt64())
		in.MarginSeconds = &v
	}
	if !model.MaxRuntimeSeconds.IsNull() && !model.MaxRuntimeSeconds.IsUnknown() {
		v := int(model.MaxRuntimeSeconds.ValueInt64())
		in.MaxRuntimeSeconds = &v
	}
	return in
}

func setHeartbeatMonitorState(model *heartbeatMonitorResourceModel, monitor *client.Monitor) {
	model.ID = types.StringValue(monitor.ID)
	model.ProjectID = types.StringValue(monitor.ProjectID)
	model.Slug = types.StringValue(monitor.Slug)
	model.Kind = types.StringValue(monitor.Kind)
	model.Status = types.StringValue(monitor.Status)
	if monitor.IntervalSeconds == nil {
		model.IntervalSeconds = types.Int64Null()
	} else {
		model.IntervalSeconds = types.Int64Value(int64(*monitor.IntervalSeconds))
	}
	if monitor.MarginSeconds == nil {
		model.MarginSeconds = types.Int64Null()
	} else {
		model.MarginSeconds = types.Int64Value(int64(*monitor.MarginSeconds))
	}
	if monitor.MaxRuntimeSeconds == nil {
		model.MaxRuntimeSeconds = types.Int64Null()
	} else {
		model.MaxRuntimeSeconds = types.Int64Value(int64(*monitor.MaxRuntimeSeconds))
	}
	model.CreatedAt = types.StringValue(monitor.CreatedAt)
	model.UpdatedAt = types.StringValue(monitor.UpdatedAt)
}
