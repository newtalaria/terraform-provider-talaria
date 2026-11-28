package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/newtalaria/terraform-provider-talaria/internal/client"
)

var (
	_ resource.Resource                = &monitorResource{}
	_ resource.ResourceWithImportState = &monitorResource{}
)

type monitorResource struct {
	config *Config
}

func NewMonitorResource() resource.Resource {
	return &monitorResource{}
}

func (r *monitorResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_monitor"
}

func (r *monitorResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Talaria uptime monitor. Slug is the create identity within a project.",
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
				MarkdownDescription: "Monitor kind (e.g. uptime).",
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
			"url": schema.StringAttribute{
				MarkdownDescription: "URL to probe.",
				Required:            true,
			},
			"method": schema.StringAttribute{
				MarkdownDescription: "HTTP method for the probe (e.g. GET).",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"interval_seconds": schema.Int64Attribute{
				MarkdownDescription: "Probe interval in seconds.",
				Optional:            true,
			},
			"timeout_seconds": schema.Int64Attribute{
				MarkdownDescription: "Probe timeout in seconds.",
				Optional:            true,
			},
			"expected_status": schema.Int64Attribute{
				MarkdownDescription: "Expected HTTP status code.",
				Optional:            true,
			},
			"expected_keyword": schema.StringAttribute{
				MarkdownDescription: "Optional keyword that must appear in the response body.",
				Optional:            true,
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

type monitorResourceModel struct {
	ID              types.String `tfsdk:"id"`
	ProjectID       types.String `tfsdk:"project_id"`
	Slug            types.String `tfsdk:"slug"`
	Kind            types.String `tfsdk:"kind"`
	Status          types.String `tfsdk:"status"`
	URL             types.String `tfsdk:"url"`
	Method          types.String `tfsdk:"method"`
	IntervalSeconds types.Int64  `tfsdk:"interval_seconds"`
	TimeoutSeconds  types.Int64  `tfsdk:"timeout_seconds"`
	ExpectedStatus  types.Int64  `tfsdk:"expected_status"`
	ExpectedKeyword types.String `tfsdk:"expected_keyword"`
	CreatedAt       types.String `tfsdk:"created_at"`
	UpdatedAt       types.String `tfsdk:"updated_at"`
}

func (r *monitorResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *monitorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var plan monitorResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := monitorInputFromModel(plan)
	monitor, err := r.config.Client.CreateMonitor(ctx, plan.ProjectID.ValueString(), in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Monitor", err.Error())
		return
	}

	setMonitorState(&plan, monitor)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *monitorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var state monitorResourceModel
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
		resp.Diagnostics.AddError("Unable to Read Monitor", err.Error())
		return
	}

	setMonitorState(&state, monitor)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *monitorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var plan monitorResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state monitorResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := monitorInputFromModel(plan)
	monitor, err := r.config.Client.UpdateMonitor(
		ctx,
		state.ProjectID.ValueString(),
		state.ID.ValueString(),
		state.UpdatedAt.ValueString(),
		in,
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update Monitor", err.Error())
		return
	}

	setMonitorState(&plan, monitor)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *monitorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var state monitorResourceModel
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
		resp.Diagnostics.AddError("Unable to Delete Monitor", err.Error())
		return
	}
}

func (r *monitorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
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

func monitorInputFromModel(model monitorResourceModel) *client.MonitorInput {
	in := &client.MonitorInput{
		Slug:            model.Slug.ValueString(),
		URL:             model.URL.ValueString(),
		Method:          optionalString(model.Method),
		ExpectedKeyword: optionalString(model.ExpectedKeyword),
	}
	if !model.IntervalSeconds.IsNull() && !model.IntervalSeconds.IsUnknown() {
		v := int(model.IntervalSeconds.ValueInt64())
		in.IntervalSeconds = &v
	}
	if !model.TimeoutSeconds.IsNull() && !model.TimeoutSeconds.IsUnknown() {
		v := int(model.TimeoutSeconds.ValueInt64())
		in.TimeoutSeconds = &v
	}
	if !model.ExpectedStatus.IsNull() && !model.ExpectedStatus.IsUnknown() {
		v := int(model.ExpectedStatus.ValueInt64())
		in.ExpectedStatus = &v
	}
	return in
}

func setMonitorState(model *monitorResourceModel, monitor *client.Monitor) {
	model.ID = types.StringValue(monitor.ID)
	model.ProjectID = types.StringValue(monitor.ProjectID)
	model.Slug = types.StringValue(monitor.Slug)
	model.Kind = types.StringValue(monitor.Kind)
	model.Status = types.StringValue(monitor.Status)
	model.URL = types.StringValue(monitor.URL)
	if monitor.Method == "" {
		model.Method = types.StringNull()
	} else {
		model.Method = types.StringValue(monitor.Method)
	}
	if monitor.IntervalSeconds == nil {
		model.IntervalSeconds = types.Int64Null()
	} else {
		model.IntervalSeconds = types.Int64Value(int64(*monitor.IntervalSeconds))
	}
	if monitor.TimeoutSeconds == nil {
		model.TimeoutSeconds = types.Int64Null()
	} else {
		model.TimeoutSeconds = types.Int64Value(int64(*monitor.TimeoutSeconds))
	}
	if monitor.ExpectedStatus == nil {
		model.ExpectedStatus = types.Int64Null()
	} else {
		model.ExpectedStatus = types.Int64Value(int64(*monitor.ExpectedStatus))
	}
	if monitor.ExpectedKeyword == "" {
		model.ExpectedKeyword = types.StringNull()
	} else {
		model.ExpectedKeyword = types.StringValue(monitor.ExpectedKeyword)
	}
	model.CreatedAt = types.StringValue(monitor.CreatedAt)
	model.UpdatedAt = types.StringValue(monitor.UpdatedAt)
}
