package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/newtalaria/terraform-provider-talaria/internal/client"
)

var (
	_ resource.Resource                = &alertResource{}
	_ resource.ResourceWithImportState = &alertResource{}
)

type alertResource struct {
	config *Config
}

func NewAlertResource() resource.Resource {
	return &alertResource{}
}

func (r *alertResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_alert"
}

func (r *alertResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Talaria alert. Name is the create identity within a project. notification_channels are channel types only (email, webhook, slack, pagerduty, teams); destination secrets live on the project.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Alert ID.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project_id": schema.StringAttribute{
				MarkdownDescription: "Project ID that owns the alert.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Alert name (create identity within the project).",
				Required:            true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Alert description.",
				Optional:            true,
			},
			"kind": schema.StringAttribute{
				MarkdownDescription: "Alert kind (metric, issue, performance, gauge, logRate).",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"query": schema.StringAttribute{
				MarkdownDescription: "Alert query string.",
				Required:            true,
			},
			"threshold": schema.Float64Attribute{
				MarkdownDescription: "Numeric threshold for the alert.",
				Optional:            true,
			},
			"gauge_operator": schema.StringAttribute{
				MarkdownDescription: "Gauge comparison operator (gte, lte).",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"no_data_after_seconds": schema.Int64Attribute{
				MarkdownDescription: "Seconds without data before no-data firing.",
				Optional:            true,
			},
			"for_seconds": schema.Int64Attribute{
				MarkdownDescription: "Duration the condition must hold before firing.",
				Optional:            true,
			},
			"threshold_mode": schema.StringAttribute{
				MarkdownDescription: "Threshold mode (value, rate_per_minute).",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"time_window_seconds": schema.Int64Attribute{
				MarkdownDescription: "Evaluation time window in seconds.",
				Required:            true,
			},
			"notification_channels": schema.ListAttribute{
				MarkdownDescription: "Notification channel types only (email, webhook, slack, pagerduty, teams).",
				ElementType:         types.StringType,
				Required:            true,
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the alert is enabled.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"last_fired_at": schema.StringAttribute{
				MarkdownDescription: "Last fire timestamp (RFC 3339), if any.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "Alert creation timestamp (RFC 3339).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "Alert last-update timestamp (RFC 3339). Used as If-Match on update/delete.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

type alertResourceModel struct {
	ID                   types.String  `tfsdk:"id"`
	ProjectID            types.String  `tfsdk:"project_id"`
	Name                 types.String  `tfsdk:"name"`
	Description          types.String  `tfsdk:"description"`
	Kind                 types.String  `tfsdk:"kind"`
	Query                types.String  `tfsdk:"query"`
	Threshold            types.Float64 `tfsdk:"threshold"`
	GaugeOperator        types.String  `tfsdk:"gauge_operator"`
	NoDataAfterSeconds   types.Int64   `tfsdk:"no_data_after_seconds"`
	ForSeconds           types.Int64   `tfsdk:"for_seconds"`
	ThresholdMode        types.String  `tfsdk:"threshold_mode"`
	TimeWindowSeconds    types.Int64   `tfsdk:"time_window_seconds"`
	NotificationChannels types.List    `tfsdk:"notification_channels"`
	Enabled              types.Bool    `tfsdk:"enabled"`
	LastFiredAt          types.String  `tfsdk:"last_fired_at"`
	CreatedAt            types.String  `tfsdk:"created_at"`
	UpdatedAt            types.String  `tfsdk:"updated_at"`
}

func (r *alertResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *alertResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var plan alertResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in, diags := alertInputFromModel(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	alert, err := r.config.Client.CreateAlert(ctx, plan.ProjectID.ValueString(), in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Alert", err.Error())
		return
	}

	resp.Diagnostics.Append(setAlertState(ctx, &plan, alert)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *alertResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var state alertResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	alert, err := r.config.Client.GetAlert(ctx, state.ProjectID.ValueString(), state.ID.ValueString())
	if err != nil {
		if problem, ok := err.(*client.ProblemError); ok && problem.Status == 404 {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to Read Alert", err.Error())
		return
	}

	resp.Diagnostics.Append(setAlertState(ctx, &state, alert)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *alertResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var plan alertResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state alertResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in, diags := alertInputFromModel(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	alert, err := r.config.Client.UpdateAlert(
		ctx,
		state.ProjectID.ValueString(),
		state.ID.ValueString(),
		state.UpdatedAt.ValueString(),
		in,
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update Alert", err.Error())
		return
	}

	resp.Diagnostics.Append(setAlertState(ctx, &plan, alert)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *alertResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var state alertResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.config.Client.DeleteAlert(
		ctx,
		state.ProjectID.ValueString(),
		state.ID.ValueString(),
		state.UpdatedAt.ValueString(),
	); err != nil {
		resp.Diagnostics.AddError("Unable to Delete Alert", err.Error())
		return
	}
}

func (r *alertResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			`Expected import id of the form "project_id/alert_id".`,
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func alertInputFromModel(ctx context.Context, model alertResourceModel) (*client.AlertInput, diag.Diagnostics) {
	var diags diag.Diagnostics

	var channels []string
	diags.Append(model.NotificationChannels.ElementsAs(ctx, &channels, false)...)
	if diags.HasError() {
		return nil, diags
	}

	in := &client.AlertInput{
		Name:                 model.Name.ValueString(),
		Description:          optionalString(model.Description),
		Kind:                 optionalString(model.Kind),
		Query:                model.Query.ValueString(),
		GaugeOperator:        optionalString(model.GaugeOperator),
		ThresholdMode:        optionalString(model.ThresholdMode),
		NotificationChannels: channels,
	}

	tw := int(model.TimeWindowSeconds.ValueInt64())
	in.TimeWindowSeconds = &tw

	if !model.Threshold.IsNull() && !model.Threshold.IsUnknown() {
		v := model.Threshold.ValueFloat64()
		in.Threshold = &v
	}
	if !model.NoDataAfterSeconds.IsNull() && !model.NoDataAfterSeconds.IsUnknown() {
		v := int(model.NoDataAfterSeconds.ValueInt64())
		in.NoDataAfterSeconds = &v
	}
	if !model.ForSeconds.IsNull() && !model.ForSeconds.IsUnknown() {
		v := int(model.ForSeconds.ValueInt64())
		in.ForSeconds = &v
	}
	if !model.Enabled.IsNull() && !model.Enabled.IsUnknown() {
		v := model.Enabled.ValueBool()
		in.Enabled = &v
	}

	return in, diags
}

func setAlertState(ctx context.Context, model *alertResourceModel, alert *client.Alert) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(alert.ID)
	model.ProjectID = types.StringValue(alert.ProjectID)
	model.Name = types.StringValue(alert.Name)
	if alert.Description == "" {
		model.Description = types.StringNull()
	} else {
		model.Description = types.StringValue(alert.Description)
	}
	model.Kind = types.StringValue(alert.Kind)
	model.Query = types.StringValue(alert.Query)
	if alert.Threshold == nil {
		model.Threshold = types.Float64Null()
	} else {
		model.Threshold = types.Float64Value(*alert.Threshold)
	}
	if alert.GaugeOperator == "" {
		model.GaugeOperator = types.StringNull()
	} else {
		model.GaugeOperator = types.StringValue(alert.GaugeOperator)
	}
	if alert.NoDataAfterSeconds == nil {
		model.NoDataAfterSeconds = types.Int64Null()
	} else {
		model.NoDataAfterSeconds = types.Int64Value(int64(*alert.NoDataAfterSeconds))
	}
	if alert.ForSeconds == nil {
		model.ForSeconds = types.Int64Null()
	} else {
		model.ForSeconds = types.Int64Value(int64(*alert.ForSeconds))
	}
	if alert.ThresholdMode == "" {
		model.ThresholdMode = types.StringNull()
	} else {
		model.ThresholdMode = types.StringValue(alert.ThresholdMode)
	}
	model.TimeWindowSeconds = types.Int64Value(int64(alert.TimeWindowSeconds))

	channelVals := make([]attr.Value, len(alert.NotificationChannels))
	for i, ch := range alert.NotificationChannels {
		channelVals[i] = types.StringValue(ch)
	}
	channels, d := types.ListValue(types.StringType, channelVals)
	diags.Append(d...)
	model.NotificationChannels = channels

	model.Enabled = types.BoolValue(alert.Enabled)
	if alert.LastFiredAt == "" {
		model.LastFiredAt = types.StringNull()
	} else {
		model.LastFiredAt = types.StringValue(alert.LastFiredAt)
	}
	model.CreatedAt = types.StringValue(alert.CreatedAt)
	model.UpdatedAt = types.StringValue(alert.UpdatedAt)

	return diags
}
