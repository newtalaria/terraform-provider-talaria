package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &reportsDataSource{}

type reportsDataSource struct {
	config *Config
}

type reportsDataSourceModel struct {
	Reports []reportDataSourceModel `tfsdk:"reports"`
}

func NewReportsDataSource() datasource.DataSource {
	return &reportsDataSource{}
}

func (d *reportsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_reports"
}

func (d *reportsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists Talaria saved reports visible to the configured API token.",
		Attributes: map[string]schema.Attribute{
			"reports": schema.ListNestedAttribute{
				MarkdownDescription: "Saved reports returned by the API.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: "Saved report ID.",
							Computed:            true,
						},
						"name": schema.StringAttribute{
							MarkdownDescription: "Report display name.",
							Computed:            true,
						},
						"kind": schema.StringAttribute{
							MarkdownDescription: "Report kind (for example issues).",
							Computed:            true,
						},
						"filters": schema.MapAttribute{
							MarkdownDescription: "Report filter key/value pairs.",
							Computed:            true,
							ElementType:         types.StringType,
						},
						"visibility": schema.StringAttribute{
							MarkdownDescription: "Report visibility (for example organization).",
							Computed:            true,
						},
						"updated_at": schema.StringAttribute{
							MarkdownDescription: "Report last-update timestamp (RFC 3339).",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (d *reportsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *reportsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.config == nil || d.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var data reportsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	reports, err := d.config.Client.ListReports(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to List Reports", err.Error())
		return
	}

	data.Reports = make([]reportDataSourceModel, 0, len(reports))
	for _, report := range reports {
		filters, diags := filtersMapValue(ctx, report.Filters)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		data.Reports = append(data.Reports, reportDataSourceModel{
			ID:         types.StringValue(report.ID),
			Name:       types.StringValue(report.Name),
			Kind:       types.StringValue(report.Kind),
			Filters:    filters,
			Visibility: types.StringValue(report.Visibility),
			UpdatedAt:  types.StringValue(report.UpdatedAt),
		})
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func filtersMapValue(ctx context.Context, filters map[string]any) (types.Map, diag.Diagnostics) {
	if filters == nil {
		return types.MapValueMust(types.StringType, map[string]attr.Value{}), nil
	}
	strMap := make(map[string]string, len(filters))
	for k, v := range filters {
		strMap[k] = fmt.Sprint(v)
	}
	return types.MapValueFrom(ctx, types.StringType, strMap)
}
