package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &projectsDataSource{}

type projectsDataSource struct {
	config *Config
}

type projectsDataSourceModel struct {
	Search   types.String             `tfsdk:"search"`
	Projects []projectDataSourceModel `tfsdk:"projects"`
}

func NewProjectsDataSource() datasource.DataSource {
	return &projectsDataSource{}
}

func (d *projectsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_projects"
}

func (d *projectsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists Talaria projects visible to the configured API token, optionally filtered by search.",
		Attributes: map[string]schema.Attribute{
			"search": schema.StringAttribute{
				MarkdownDescription: "Optional search query matching the public API `search` query parameter.",
				Optional:            true,
			},
			"projects": schema.ListNestedAttribute{
				MarkdownDescription: "Projects returned by the API.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: "Project ID.",
							Computed:            true,
						},
						"organization_id": schema.StringAttribute{
							MarkdownDescription: "Organization ID that owns the project.",
							Computed:            true,
						},
						"name": schema.StringAttribute{
							MarkdownDescription: "Project display name.",
							Computed:            true,
						},
						"slug": schema.StringAttribute{
							MarkdownDescription: "Project slug.",
							Computed:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: "Project description.",
							Computed:            true,
						},
						"is_active": schema.BoolAttribute{
							MarkdownDescription: "Whether the project is active.",
							Computed:            true,
						},
						"created_at": schema.StringAttribute{
							MarkdownDescription: "Project creation timestamp (RFC 3339).",
							Computed:            true,
						},
						"updated_at": schema.StringAttribute{
							MarkdownDescription: "Project last-update timestamp (RFC 3339).",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (d *projectsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	cfg, ok := req.ProviderData.(*Config)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *Config, got: %T.", req.ProviderData),
		)
		return
	}
	d.config = cfg
}

func (d *projectsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.config == nil || d.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var data projectsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	search := ""
	if !data.Search.IsNull() && !data.Search.IsUnknown() {
		search = data.Search.ValueString()
	}

	projects, err := d.config.Client.ListProjects(ctx, search)
	if err != nil {
		resp.Diagnostics.AddError("Unable to List Projects", err.Error())
		return
	}

	data.Projects = make([]projectDataSourceModel, 0, len(projects))
	for _, project := range projects {
		data.Projects = append(data.Projects, projectDataSourceModel{
			ID:             types.StringValue(project.ID),
			OrganizationID: types.StringValue(project.OrganizationID),
			Name:           types.StringValue(project.Name),
			Slug:           types.StringValue(project.Slug),
			Description:    types.StringValue(project.Description),
			IsActive:       types.BoolValue(project.IsActive),
			CreatedAt:      types.StringValue(project.CreatedAt),
			UpdatedAt:      types.StringValue(project.UpdatedAt),
		})
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
