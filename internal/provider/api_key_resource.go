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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/newtalaria/terraform-provider-talaria/internal/client"
)

var (
	_ resource.Resource                = &apiKeyResource{}
	_ resource.ResourceWithImportState = &apiKeyResource{}
)

type apiKeyResource struct {
	config *Config
}

func NewApiKeyResource() resource.Resource {
	return &apiKeyResource{}
}

func (r *apiKeyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_key"
}

func (r *apiKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Talaria client API key. The plaintext key is returned once on create (write-only/sensitive) and is never stored in state; state keeps id and prefix from the API response.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "API key ID.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project_id": schema.StringAttribute{
				MarkdownDescription: "Project ID that owns the API key.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "API key name (create identity among non-revoked keys).",
				Required:            true,
			},
			"key": schema.StringAttribute{
				// One-time create secret: Sensitive+WriteOnly so it is never stored in
				// state. Framework forbids WriteOnly+Computed; create response keyValue is
				// discarded and state keeps id/prefix from the post-create GET.
				MarkdownDescription: "Plaintext key value returned once on create (Sensitive/WriteOnly; never stored in state).",
				Optional:            true,
				Sensitive:           true,
				WriteOnly:           true,
			},
			"prefix": schema.StringAttribute{
				MarkdownDescription: "Key prefix returned by the API (no secret).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"key_class": schema.StringAttribute{
				MarkdownDescription: "Key class (e.g. secret, public).",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"preset": schema.StringAttribute{
				MarkdownDescription: "Optional scope preset on create.",
				Optional:            true,
			},
			"scopes": schema.ListAttribute{
				MarkdownDescription: "Explicit scopes (optional).",
				ElementType:         types.StringType,
				Optional:            true,
				Computed:            true,
			},
			"allowed_domains": schema.ListAttribute{
				MarkdownDescription: "Allowed domains for public keys.",
				ElementType:         types.StringType,
				Optional:            true,
				Computed:            true,
			},
			"environment": schema.StringAttribute{
				MarkdownDescription: "Environment label (e.g. development, production).",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"rate_limit_per_minute": schema.Int64Attribute{
				MarkdownDescription: "Optional rate limit per minute.",
				Optional:            true,
			},
			"expires_at": schema.StringAttribute{
				MarkdownDescription: "Optional expiration timestamp (RFC 3339).",
				Optional:            true,
			},
			"last_used_at": schema.StringAttribute{
				MarkdownDescription: "Last-used timestamp (RFC 3339), if any.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "API key creation timestamp (RFC 3339).",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_at": schema.StringAttribute{
				MarkdownDescription: "API key last-update timestamp (RFC 3339). Used as If-Match on update/delete.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

type apiKeyResourceModel struct {
	ID                 types.String `tfsdk:"id"`
	ProjectID          types.String `tfsdk:"project_id"`
	Name               types.String `tfsdk:"name"`
	Key                types.String `tfsdk:"key"`
	Prefix             types.String `tfsdk:"prefix"`
	KeyClass           types.String `tfsdk:"key_class"`
	Preset             types.String `tfsdk:"preset"`
	Scopes             types.List   `tfsdk:"scopes"`
	AllowedDomains     types.List   `tfsdk:"allowed_domains"`
	Environment        types.String `tfsdk:"environment"`
	RateLimitPerMinute types.Int64  `tfsdk:"rate_limit_per_minute"`
	ExpiresAt          types.String `tfsdk:"expires_at"`
	LastUsedAt         types.String `tfsdk:"last_used_at"`
	CreatedAt          types.String `tfsdk:"created_at"`
	UpdatedAt          types.String `tfsdk:"updated_at"`
}

func (r *apiKeyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *apiKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var plan apiKeyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in, diags := apiKeyInputFromModel(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.config.Client.CreateApiKey(ctx, plan.ProjectID.ValueString(), in)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create API Key", err.Error())
		return
	}

	// Re-GET so state keeps id/prefix (and other non-secret fields) without the
	// one-time plaintext keyValue from create.
	key, err := r.config.Client.GetApiKey(ctx, plan.ProjectID.ValueString(), created.ID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read API Key After Create", err.Error())
		return
	}

	resp.Diagnostics.Append(setApiKeyState(ctx, &plan, key)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.Key = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *apiKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var state apiKeyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	key, err := r.config.Client.GetApiKey(ctx, state.ProjectID.ValueString(), state.ID.ValueString())
	if err != nil {
		if problem, ok := err.(*client.ProblemError); ok && problem.Status == 404 {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to Read API Key", err.Error())
		return
	}

	resp.Diagnostics.Append(setApiKeyState(ctx, &state, key)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state.Key = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *apiKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var plan apiKeyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state apiKeyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in, diags := apiKeyInputFromModel(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	key, err := r.config.Client.UpdateApiKey(
		ctx,
		state.ProjectID.ValueString(),
		state.ID.ValueString(),
		state.UpdatedAt.ValueString(),
		in,
	)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update API Key", err.Error())
		return
	}

	resp.Diagnostics.Append(setApiKeyState(ctx, &plan, key)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.Key = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *apiKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.config == nil || r.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var state apiKeyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.config.Client.DeleteApiKey(
		ctx,
		state.ProjectID.ValueString(),
		state.ID.ValueString(),
		state.UpdatedAt.ValueString(),
	); err != nil {
		resp.Diagnostics.AddError("Unable to Revoke API Key", err.Error())
		return
	}
}

func (r *apiKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			`Expected import id of the form "project_id/api_key_id".`,
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func apiKeyInputFromModel(ctx context.Context, model apiKeyResourceModel) (*client.ApiKeyInput, diag.Diagnostics) {
	var diags diag.Diagnostics

	in := &client.ApiKeyInput{
		Name:        model.Name.ValueString(),
		KeyClass:    optionalString(model.KeyClass),
		Preset:      optionalString(model.Preset),
		Environment: optionalString(model.Environment),
		ExpiresAt:   optionalString(model.ExpiresAt),
	}

	if !model.Scopes.IsNull() && !model.Scopes.IsUnknown() {
		var scopes []string
		diags.Append(model.Scopes.ElementsAs(ctx, &scopes, false)...)
		if diags.HasError() {
			return nil, diags
		}
		in.Scopes = scopes
	}
	if !model.AllowedDomains.IsNull() && !model.AllowedDomains.IsUnknown() {
		var domains []string
		diags.Append(model.AllowedDomains.ElementsAs(ctx, &domains, false)...)
		if diags.HasError() {
			return nil, diags
		}
		in.AllowedDomains = domains
	}
	if !model.RateLimitPerMinute.IsNull() && !model.RateLimitPerMinute.IsUnknown() {
		v := int(model.RateLimitPerMinute.ValueInt64())
		in.RateLimitPerMinute = &v
	}

	return in, diags
}

func setApiKeyState(ctx context.Context, model *apiKeyResourceModel, key *client.ApiKey) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(key.ID)
	model.ProjectID = types.StringValue(key.ProjectID)
	model.Name = types.StringValue(key.Name)
	model.Prefix = types.StringValue(key.Prefix)
	if key.KeyClass == "" {
		model.KeyClass = types.StringNull()
	} else {
		model.KeyClass = types.StringValue(key.KeyClass)
	}
	if key.Environment == "" {
		model.Environment = types.StringNull()
	} else {
		model.Environment = types.StringValue(key.Environment)
	}

	scopeVals := make([]attr.Value, len(key.Scopes))
	for i, s := range key.Scopes {
		scopeVals[i] = types.StringValue(s)
	}
	scopes, d := types.ListValue(types.StringType, scopeVals)
	diags.Append(d...)
	model.Scopes = scopes

	domainVals := make([]attr.Value, len(key.AllowedDomains))
	for i, dmn := range key.AllowedDomains {
		domainVals[i] = types.StringValue(dmn)
	}
	domains, d := types.ListValue(types.StringType, domainVals)
	diags.Append(d...)
	model.AllowedDomains = domains

	if key.RateLimitPerMinute == nil {
		model.RateLimitPerMinute = types.Int64Null()
	} else {
		model.RateLimitPerMinute = types.Int64Value(int64(*key.RateLimitPerMinute))
	}
	if key.ExpiresAt == "" {
		model.ExpiresAt = types.StringNull()
	} else {
		model.ExpiresAt = types.StringValue(key.ExpiresAt)
	}
	if key.LastUsedAt == "" {
		model.LastUsedAt = types.StringNull()
	} else {
		model.LastUsedAt = types.StringValue(key.LastUsedAt)
	}
	model.CreatedAt = types.StringValue(key.CreatedAt)
	model.UpdatedAt = types.StringValue(key.UpdatedAt)

	_ = ctx
	return diags
}
