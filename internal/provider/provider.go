package provider

import (
	"context"
	"os"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/newtalaria/terraform-provider-talaria/internal/client"
)

const (
	defaultEndpoint             = "https://api.newtalaria.com"
	defaultMaxRequestsPerMinute = 50
)

// Ensure talariaProvider satisfies the provider.Provider interface.
var _ provider.Provider = &talariaProvider{}

// talariaProvider implements the Terraform provider for Talaria.
type talariaProvider struct{}

// talariaProviderModel maps provider configuration schema data.
type talariaProviderModel struct {
	Endpoint             types.String `tfsdk:"endpoint"`
	Token                types.String `tfsdk:"token"`
	MaxRequestsPerMinute types.Int64  `tfsdk:"max_requests_per_minute"`
}

// Config holds resolved provider settings for data sources and resources.
type Config struct {
	Endpoint string
	Token    string
	Client   *client.Client
}

// New returns a factory that constructs a talaria provider.
func New() func() provider.Provider {
	return func() provider.Provider {
		return &talariaProvider{}
	}
}

func (p *talariaProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "talaria"
}

func (p *talariaProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage and query Talaria organizations, projects, and reports via the public REST API.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				MarkdownDescription: "Talaria API base URL. Defaults to https://api.newtalaria.com. May also be set via TALARIA_ENDPOINT.",
				Optional:            true,
			},
			"token": schema.StringAttribute{
				MarkdownDescription: "Org API token (Bearer). Required unless TALARIA_TOKEN is set.",
				Optional:            true,
				Sensitive:           true,
			},
			"max_requests_per_minute": schema.Int64Attribute{
				MarkdownDescription: "Client-side API request rate limit. Defaults to 50 (under the server limit of 60). May also be set via TALARIA_MAX_REQUESTS_PER_MINUTE.",
				Optional:            true,
			},
		},
	}
}

func (p *talariaProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data talariaProviderModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	endpoint := os.Getenv("TALARIA_ENDPOINT")
	token := os.Getenv("TALARIA_TOKEN")
	maxRPM := defaultMaxRequestsPerMinute

	if !data.Endpoint.IsNull() && !data.Endpoint.IsUnknown() && data.Endpoint.ValueString() != "" {
		endpoint = data.Endpoint.ValueString()
	}
	if !data.Token.IsNull() && !data.Token.IsUnknown() && data.Token.ValueString() != "" {
		token = data.Token.ValueString()
	}
	if envRPM := os.Getenv("TALARIA_MAX_REQUESTS_PER_MINUTE"); envRPM != "" {
		if v, err := strconv.Atoi(envRPM); err == nil && v > 0 {
			maxRPM = v
		}
	}
	if !data.MaxRequestsPerMinute.IsNull() && !data.MaxRequestsPerMinute.IsUnknown() {
		maxRPM = int(data.MaxRequestsPerMinute.ValueInt64())
	}

	if endpoint == "" {
		endpoint = defaultEndpoint
	}

	if token == "" {
		resp.Diagnostics.AddError(
			"Missing token",
			"The provider requires a token via the token attribute or the TALARIA_TOKEN environment variable.",
		)
		return
	}

	apiClient := client.New(endpoint, token, client.WithRateLimit(maxRPM))
	cfg := &Config{
		Endpoint: endpoint,
		Token:    token,
		Client:   apiClient,
	}
	resp.DataSourceData = cfg
	resp.ResourceData = cfg
}

func (p *talariaProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewOrganizationDataSource,
		NewProjectDataSource,
		NewProjectsDataSource,
		NewReportDataSource,
		NewReportsDataSource,
	}
}

func (p *talariaProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewProjectResource,
		NewAlertResource,
		NewMonitorResource,
		NewCronMonitorResource,
		NewHeartbeatMonitorResource,
		NewApiKeyResource,
	}
}
