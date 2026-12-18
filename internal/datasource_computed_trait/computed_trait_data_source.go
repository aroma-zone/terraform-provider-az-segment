// Package datasource_computed_trait implements the azsegment_computed_trait
// data source: an existing computed trait, looked up by key or id. Not tested
// against the live API (403, see resource_computed_trait).
package datasource_computed_trait

import (
	"context"

	"github.com/aroma-zone/terraform-provider-az-segment/internal/resource_computed_trait"
	"github.com/aroma-zone/terraform-provider-az-segment/internal/segment"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	api "github.com/segmentio/public-api-sdk-go/api"
)

var (
	_ datasource.DataSource                     = (*traitDataSource)(nil)
	_ datasource.DataSourceWithConfigure        = (*traitDataSource)(nil)
	_ datasource.DataSourceWithConfigValidators = (*traitDataSource)(nil)
)

// New returns the azsegment_computed_trait data source.
func New() datasource.DataSource { return &traitDataSource{} }

type traitDataSource struct {
	c *segment.Client
}

func (d *traitDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_computed_trait"
}

func (d *traitDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	computed := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{Computed: true, Description: desc}
	}
	resp.Schema = schema.Schema{
		Description: "An existing computed trait, looked up by key or id. Not tested against the live API yet " +
			"(the computed-traits endpoints answer 403 until Segment enables them for the workspace).",
		Attributes: map[string]schema.Attribute{
			"space_id": schema.StringAttribute{Required: true, Description: "Engage space id (spa_...)."},
			"id":       schema.StringAttribute{Optional: true, Computed: true, Description: "Computed trait id. Set id or key."},
			"key":      schema.StringAttribute{Optional: true, Computed: true, Description: "Trait key. Set id or key."},

			"name":        computed(""),
			"description": computed(""),
			"enabled":     schema.BoolAttribute{Computed: true},
			"query":       computed("Trait definition."),
			"type":        computed("USERS or ACCOUNTS."),
			"status":      computed(""),

			"include_historical_data": schema.BoolAttribute{Computed: true},
			"include_anonymous_users": schema.BoolAttribute{Computed: true},
			"backfill_duration_days":  schema.Int64Attribute{Computed: true},
		},
	}
}

func (d *traitDataSource) ConfigValidators(context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("key")),
	}
}

func (d *traitDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.c = segment.FromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (d *traitDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if !segment.Ready(d.c, &resp.Diagnostics) {
		return
	}
	var cfg resource_computed_trait.Model
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	space := cfg.SpaceID.ValueString()

	if id := cfg.ID.ValueString(); id != "" {
		out, hr, err := d.c.API.ComputedTraitsAPI.GetComputedTrait(d.c.Ctx(ctx), space, id).Execute()
		if err != nil {
			resp.Diagnostics.AddError("Reading the Segment computed trait failed", segment.Error(err, hr))
			return
		}
		resp.Diagnostics.Append(resp.State.Set(ctx, resource_computed_trait.FromAPI(out.GetData().ComputedTrait))...)
		return
	}

	key := cfg.Key.ValueString()
	var cursor *string
	for {
		out, hr, err := d.c.API.ComputedTraitsAPI.ListComputedTraits(d.c.Ctx(ctx), space).
			Pagination(api.PaginationInput{Count: 200, Cursor: cursor}).Execute()
		if err != nil {
			resp.Diagnostics.AddError("Listing the Segment computed traits failed", segment.Error(err, hr))
			return
		}
		data := out.GetData()
		for _, a := range data.ComputedTraits {
			if a.Key == key {
				resp.Diagnostics.Append(resp.State.Set(ctx, resource_computed_trait.FromAPI(a))...)
				return
			}
		}
		next := data.Pagination.Next.Get()
		if next == nil || *next == "" {
			break
		}
		cursor = next
	}
	resp.Diagnostics.AddAttributeError(path.Root("key"), "Computed trait not found",
		"No computed trait with the key "+key+" in the space "+space+".")
}
