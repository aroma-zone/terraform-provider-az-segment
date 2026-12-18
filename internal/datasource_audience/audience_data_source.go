// Package datasource_audience implements the azsegment_audience data source:
// an existing Engage audience, looked up by key or id.
package datasource_audience

import (
	"context"

	"github.com/aroma-zone/terraform-provider-az-segment/internal/resource_audience"
	"github.com/aroma-zone/terraform-provider-az-segment/internal/segment"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	api "github.com/segmentio/public-api-sdk-go/api"
)

var (
	_ datasource.DataSource                     = (*audienceDataSource)(nil)
	_ datasource.DataSourceWithConfigure        = (*audienceDataSource)(nil)
	_ datasource.DataSourceWithConfigValidators = (*audienceDataSource)(nil)
)

// New returns the azsegment_audience data source.
func New() datasource.DataSource { return &audienceDataSource{} }

type audienceDataSource struct {
	c *segment.Client
}

func (d *audienceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_audience"
}

func (d *audienceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	computed := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, Description: desc}
	}
	resp.Schema = schema.Schema{
		Description: "An existing Engage audience, looked up by key or id.",
		Attributes: map[string]schema.Attribute{
			"space_id": schema.StringAttribute{Required: true, Description: "Engage space id (spa_...)."},
			"id":       schema.StringAttribute{Optional: true, Computed: true, Description: "Audience id. Set id or key."},
			"key":      schema.StringAttribute{Optional: true, Computed: true, Description: "Audience key. Set id or key."},

			"name":          computed(""),
			"description":   computed(""),
			"enabled":       schema.BoolAttribute{Computed: true},
			"query":         computed("Audience definition."),
			"audience_type": computed(""),
			"target_entity": computed(""),
			"status":        computed(""),

			"include_historical_data":  schema.BoolAttribute{Computed: true},
			"filter_by_external_ids":   schema.ListAttribute{ElementType: types.StringType, Computed: true},
			"backfill_event_data_days": schema.Int64Attribute{Computed: true},
		},
	}
}

func (d *audienceDataSource) ConfigValidators(context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("key")),
	}
}

func (d *audienceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.c = segment.FromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (d *audienceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if !segment.Ready(d.c, &resp.Diagnostics) {
		return
	}
	var cfg resource_audience.Model
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	space := cfg.SpaceID.ValueString()

	if id := cfg.ID.ValueString(); id != "" {
		out, hr, err := d.c.API.AudiencesAPI.GetAudience(d.c.Ctx(ctx), space, id).Execute()
		if err != nil {
			resp.Diagnostics.AddError("Reading the Segment audience failed", segment.Error(err, hr))
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, resource_audience.FromAPI(out.GetData().Audience))...)
		return
	}

	key := cfg.Key.ValueString()
	var cursor *string
	for {
		out, hr, err := d.c.API.AudiencesAPI.ListAudiences(d.c.Ctx(ctx), space).
			Pagination(api.ListAudiencesPaginationInput{Count: 200, Cursor: cursor}).Execute()
		if err != nil {
			resp.Diagnostics.AddError("Listing the Segment audiences failed", segment.Error(err, hr))
			return
		}
		data := out.GetData()
		for _, a := range data.Audiences {
			if a.Key == key {
				resp.Diagnostics.Append(resp.State.Set(ctx, resource_audience.FromAPI(a))...)
				return
			}
		}
		next := data.Pagination.Next.Get()
		if next == nil || *next == "" {
			break
		}
		cursor = next
	}
	resp.Diagnostics.AddAttributeError(path.Root("key"), "Audience not found",
		"No audience with the key "+key+" in the space "+space+".")
}
