// Package provider defines the az-segment provider: the Segment Public API
// resources that the official segmentio/segment provider does not manage
// (Engage audiences, their destination connections and activations).
package provider

import (
	"context"
	"os"

	"github.com/aroma-zone/terraform-provider-az-segment/internal/datasource_audience"
	"github.com/aroma-zone/terraform-provider-az-segment/internal/datasource_computed_trait"
	"github.com/aroma-zone/terraform-provider-az-segment/internal/resource_audience"
	"github.com/aroma-zone/terraform-provider-az-segment/internal/resource_audience_activation"
	"github.com/aroma-zone/terraform-provider-az-segment/internal/resource_audience_destination"
	"github.com/aroma-zone/terraform-provider-az-segment/internal/resource_computed_trait"
	"github.com/aroma-zone/terraform-provider-az-segment/internal/segment"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ provider.Provider = (*azSegmentProvider)(nil)

type azSegmentProvider struct {
	version string
}

type providerModel struct {
	URL   types.String `tfsdk:"url"`
	Token types.String `tfsdk:"token"`
}

// New returns the provider factory providerserver.Serve expects.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &azSegmentProvider{version: version} }
}

func (p *azSegmentProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	// No separator: Terraform reads a resource's provider from the prefix
	// before the first underscore, so the type cannot be az_segment.
	resp.TypeName = "azsegment"
	resp.Version = p.version
}

func (p *azSegmentProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Segment Public API resources that the official segmentio/segment provider does not " +
			"manage: Engage audiences, their destination connections and their activations. Configure it " +
			"with the same Public API token and URL as the segment provider.",
		Attributes: map[string]schema.Attribute{
			"url": schema.StringAttribute{
				Optional: true,
				Description: "Public API URL. Defaults to the PUBLIC_API_URL environment variable, then to " +
					segment.DefaultURL + ". A workspace hosted in the EU uses https://eu1.api.segmentapis.com.",
			},
			"token": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "Public API token. Defaults to the PUBLIC_API_TOKEN environment variable.",
			},
		},
	}
}

func (p *azSegmentProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if cfg.URL.IsUnknown() || cfg.Token.IsUnknown() {
		// Not known until apply (e.g. read from another resource): the
		// resources get no client during this plan and say so if used.
		return
	}

	url := os.Getenv("PUBLIC_API_URL")
	if !cfg.URL.IsNull() && cfg.URL.ValueString() != "" {
		url = cfg.URL.ValueString()
	}
	if url == "" {
		url = segment.DefaultURL
	}
	token := os.Getenv("PUBLIC_API_TOKEN")
	if !cfg.Token.IsNull() && cfg.Token.ValueString() != "" {
		token = cfg.Token.ValueString()
	}
	if token == "" {
		resp.Diagnostics.AddAttributeError(path.Root("token"), "Missing Segment Public API token",
			"Set token in the provider configuration or the PUBLIC_API_TOKEN environment variable.")
		return
	}

	c := segment.New(url, token, p.version)
	resp.ResourceData = c
	resp.DataSourceData = c
}

func (p *azSegmentProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		resource_audience.New,
		resource_audience_destination.New,
		resource_audience_activation.New,
		resource_computed_trait.New,
	}
}

func (p *azSegmentProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		datasource_audience.New,
		datasource_computed_trait.New,
	}
}
