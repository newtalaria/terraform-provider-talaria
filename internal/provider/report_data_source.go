package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &reportDataSource{}

type reportDataSource struct {
	config *Config
}

type reportDataSourceModel struct {
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	Kind       types.String `tfsdk:"kind"`
	Filters    types.Map    `tfsdk:"filters"`
	Visibility types.String `tfsdk:"visibility"`
	UpdatedAt  types.String `tfsdk:"updated_at"`
}

func NewReportDataSource() datasource.DataSource {
	return &reportDataSource{}
}

func (d *reportDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_report"
}

func (d *reportDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Fetches a single Talaria saved report by ID.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Saved report ID.",
				Required:            true,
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
	}
}

func (d *reportDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *reportDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.config == nil || d.config.Client == nil {
		resp.Diagnostics.AddError("Client Not Configured", "The provider client is not configured.")
		return
	}

	var data reportDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	report, err := d.config.Client.GetReport(ctx, data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Report", err.Error())
		return
	}

	data.ID = types.StringValue(report.ID)
	data.Name = types.StringValue(report.Name)
	data.Kind = types.StringValue(report.Kind)
	data.Visibility = types.StringValue(report.Visibility)
	data.UpdatedAt = types.StringValue(report.UpdatedAt)

	filters, diags := filtersMapValue(ctx, report.Filters)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	data.Filters = filters

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
