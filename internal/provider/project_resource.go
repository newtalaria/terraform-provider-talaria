package provider

import (
	"context"
	"fmt"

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
	_ resource.Resource                = &projectResource{}
	_ resource.ResourceWithImportState = &projectResource{}
)

type projectResource struct {
	config *Config
}

func NewProjectResource() resource.Resource {
	return &projectResource{}
}

func (r *projectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (r *projectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Talaria project. Slug is the create identity (idempotent). Sink/webhook attributes are write-only secrets and are never stored in state.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Project ID.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"organization_id": schema.StringAttribute{
				MarkdownDescription: "Organization ID that owns the project.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Project display name.",
				Required:            true,
			},
			"slug": schema.StringAttribute{
				MarkdownDescription: "Project slug (create identity within the organization).",
				Required:            true,
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Project description.",
				Optional:            true,
			},
			"is_active": schema.BoolAttribute{
				MarkdownDescription: "Whether the project is active.",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"slack_webhook_url": schema.StringAttribute{
				MarkdownDescription: "Slack incoming webhook URL (write-only; never returned on read).",
				Optional:            true,
				Sensitive:           true,
				WriteOnly:           true,
			},
			"alert_webhook_url": schema.StringAttribute{
				MarkdownDescription: "Generic alert webhook URL (write-only; never returned on read).",
				Optional:            true,
				Sensitive:           true,
				WriteOnly:           true,
			},
			"alert_webhook_secret": schema.StringAttribute{
				MarkdownDescription: "HMAC secret for alert webhooks (write-only; never returned on read).",
				Optional:            true,
				Sensitive:           true,
				WriteOnly:           true,
			},
			"pagerduty_routing_key": schema.StringAttribute{
				MarkdownDescription: "PagerDuty routing key (write-only; never returned on read).",
				Optional:            true,
				Sensitive:           true,
				WriteOnly:           true,
			},
			"teams_webhook_url": schema.StringAttribute{
				MarkdownDescription: "Microsoft Teams webhook URL (write-only; never returned on read).",
				Optional:            true,
				Sensitive:           true,
				WriteOnly:           true,
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "Project creation timestamp (RFC 3339).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "Project last-update timestamp (RFC 3339). Used as If-Match on update/delete.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

type projectResourceModel struct {
	ID                  types.String `tfsdk:"id"`
	OrganizationID      types.String `tfsdk:"organization_id"`
	Name                types.String `tfsdk:"name"`
	Slug                types.String `tfsdk:"slug"`
	Description         types.String `tfsdk:"description"`
	IsActive            types.Bool   `tfsdk:"is_active"`
	SlackWebhookURL     types.String `tfsdk:"slack_webhook_url"`
	AlertWebhookURL     types.String `tfsdk:"alert_webhook_url"`
	AlertWebhookSecret  types.String `tfsdk:"alert_webhook_secret"`
	PagerDutyRoutingKey types.String `tfsdk:"pagerduty_routing_key"`
	TeamsWebhookURL     types.String `tfsdk:"teams_webhook_url"`
	CreatedAt           types.String `tfsdk:"created_at"`
	UpdatedAt           types.String `tfsdk:"updated_at"`
}

func (r *projectResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *projectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var plan projectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var config projectResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := &client.ProjectInput{
		Name:        plan.Name.ValueString(),
		Slug:        plan.Slug.ValueString(),
		Description: optionalString(plan.Description),
	}
	applyProjectSinks(in, config)

	project, err := r.config.Client.CreateProject(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Project", err.Error())
		return
	}

	setProjectState(&plan, project)
	nullifyProjectSinks(&plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *projectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var state projectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	project, err := r.config.Client.GetProject(ctx, state.ID.ValueString())
	if err != nil {
		if problem, ok := err.(*client.ProblemError); ok && problem.Status == 404 {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to Read Project", err.Error())
		return
	}

	setProjectState(&state, project)
	nullifyProjectSinks(&state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *projectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var plan projectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state projectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var config projectResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := &client.ProjectInput{
		Name:        plan.Name.ValueString(),
		Slug:        plan.Slug.ValueString(),
		Description: optionalString(plan.Description),
	}
	if !plan.IsActive.IsNull() && !plan.IsActive.IsUnknown() {
		v := plan.IsActive.ValueBool()
		in.IsActive = &v
	}
	applyProjectSinks(in, config)

	project, err := r.config.Client.UpdateProject(ctx, state.ID.ValueString(), state.UpdatedAt.ValueString(), in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update Project", err.Error())
		return
	}

	setProjectState(&plan, project)
	nullifyProjectSinks(&plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *projectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var state projectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.config.Client.DeleteProject(ctx, state.ID.ValueString(), state.UpdatedAt.ValueString()); err != nil {
		resp.Diagnostics.AddError("Unable to Delete Project", err.Error())
		return
	}
}

func (r *projectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func setProjectState(model *projectResourceModel, project *client.Project) {
	model.ID = types.StringValue(project.ID)
	model.OrganizationID = types.StringValue(project.OrganizationID)
	model.Name = types.StringValue(project.Name)
	model.Slug = types.StringValue(project.Slug)
	if project.Description == "" {
		model.Description = types.StringNull()
	} else {
		model.Description = types.StringValue(project.Description)
	}
	model.IsActive = types.BoolValue(project.IsActive)
	model.CreatedAt = types.StringValue(project.CreatedAt)
	model.UpdatedAt = types.StringValue(project.UpdatedAt)
}

func nullifyProjectSinks(model *projectResourceModel) {
	model.SlackWebhookURL = types.StringNull()
	model.AlertWebhookURL = types.StringNull()
	model.AlertWebhookSecret = types.StringNull()
	model.PagerDutyRoutingKey = types.StringNull()
	model.TeamsWebhookURL = types.StringNull()
}

func applyProjectSinks(in *client.ProjectInput, config projectResourceModel) {
	if !config.SlackWebhookURL.IsNull() && !config.SlackWebhookURL.IsUnknown() {
		in.SlackWebhookURL = config.SlackWebhookURL.ValueString()
	}
	if !config.AlertWebhookURL.IsNull() && !config.AlertWebhookURL.IsUnknown() {
		in.AlertWebhookURL = config.AlertWebhookURL.ValueString()
	}
	if !config.AlertWebhookSecret.IsNull() && !config.AlertWebhookSecret.IsUnknown() {
		in.AlertWebhookSecret = config.AlertWebhookSecret.ValueString()
	}
	if !config.PagerDutyRoutingKey.IsNull() && !config.PagerDutyRoutingKey.IsUnknown() {
		in.PagerDutyRoutingKey = config.PagerDutyRoutingKey.ValueString()
	}
	if !config.TeamsWebhookURL.IsNull() && !config.TeamsWebhookURL.IsUnknown() {
		in.TeamsWebhookURL = config.TeamsWebhookURL.ValueString()
	}
}

func optionalString(v types.String) string {
	if v.IsNull() || v.IsUnknown() {
		return ""
	}
	return v.ValueString()
}
