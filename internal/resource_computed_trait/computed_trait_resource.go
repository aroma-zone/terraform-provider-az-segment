// Package resource_computed_trait implements azsegment_computed_trait: a
// computed trait of a Segment space (Public API, alpha:
// /spaces/{spaceId}/computed-traits).
//
// Not tested against the live API: the Aroma-Zone workspace answers 403
// "Not authorized to perform this operation" on every computed-traits call
// (feature gate on Segment's side, 2026-12). Built from the SDK's models and
// tested against internal/segfake only.
package resource_computed_trait

import (
	"context"
	"net/http"

	"github.com/aroma-zone/terraform-provider-az-segment/internal/segment"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	api "github.com/segmentio/public-api-sdk-go/api"
)

var (
	_ resource.Resource                = (*traitResource)(nil)
	_ resource.ResourceWithConfigure   = (*traitResource)(nil)
	_ resource.ResourceWithImportState = (*traitResource)(nil)
)

// New returns the azsegment_computed_trait resource.
func New() resource.Resource { return &traitResource{} }

type traitResource struct {
	c *segment.Client
}

// Model is the state of a computed trait (shared with the data source).
type Model struct {
	ID                    types.String `tfsdk:"id"`
	SpaceID               types.String `tfsdk:"space_id"`
	Name                  types.String `tfsdk:"name"`
	Description           types.String `tfsdk:"description"`
	Enabled               types.Bool   `tfsdk:"enabled"`
	Query                 types.String `tfsdk:"query"`
	Type                  types.String `tfsdk:"type"`
	IncludeHistoricalData types.Bool   `tfsdk:"include_historical_data"`
	IncludeAnonymousUsers types.Bool   `tfsdk:"include_anonymous_users"`
	BackfillDurationDays  types.Int64  `tfsdk:"backfill_duration_days"`
	Key                   types.String `tfsdk:"key"`
	Status                types.String `tfsdk:"status"`
}

func (r *traitResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_computed_trait"
}

func (r *traitResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "A computed trait of a Segment space (Public API, alpha). The options can only be set at " +
			"creation: changing one replaces the trait. Not tested against the live API yet: the endpoints " +
			"answer 403 until Segment enables computed traits for the workspace's API.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true, PlanModifiers: keep,
				Description: "Computed trait id.",
			},
			"space_id": schema.StringAttribute{
				Required: true, PlanModifiers: replace,
				Description: "Engage space id (spa_...).",
			},
			"name": schema.StringAttribute{
				Required: true,
			},
			"description": schema.StringAttribute{
				Optional: true,
			},
			"enabled": schema.BoolAttribute{
				Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				Description: "Whether Segment computes the trait. Defaults to false.",
			},
			"query": schema.StringAttribute{
				Required: true,
				Description: "Definition in Segment's query language, e.g. " +
					"`event('Order Completed').within(365 days).avg(property('total'))`.",
			},
			"type": schema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString("USERS"),
				PlanModifiers: replace,
				Validators:    []validator.String{stringvalidator.OneOf("USERS", "ACCOUNTS")},
				Description:   "What is aggregated: USERS (default) or ACCOUNTS. Changing it replaces the trait.",
			},
			"include_historical_data": schema.BoolAttribute{
				Optional: true, Computed: true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown(), boolplanmodifier.RequiresReplaceIfConfigured()},
				Description: "Include data from before the trait was created. Set at creation only. " +
					"Segment sets it to true itself when the definition needs it.",
			},
			"include_anonymous_users": schema.BoolAttribute{
				Optional: true, Computed: true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown(), boolplanmodifier.RequiresReplaceIfConfigured()},
				Description:   "Include anonymous users. Set at creation only.",
			},
			"backfill_duration_days": schema.Int64Attribute{
				Optional: true, Computed: true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown(), int64planmodifier.RequiresReplaceIfConfigured()},
				Description:   "Days of event data before the creation date to include. Set at creation only.",
			},
			"key": schema.StringAttribute{
				Computed: true, PlanModifiers: keep,
				Description: "Trait key, the name profiles carry it under.",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "Backfilling, Computing, Failed, Live, Awaiting Destinations or Disabled.",
			},
		},
	}
}

func (r *traitResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.c = segment.FromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *traitResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var plan Model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := api.NewCreateComputedTraitAlphaInput(plan.Name.ValueString(),
		*api.NewTraitDefinition(plan.Type.ValueString(), plan.Query.ValueString()))
	in.SetEnabled(plan.Enabled.ValueBool())
	if v := plan.Description; !v.IsNull() && !v.IsUnknown() {
		in.SetDescription(v.ValueString())
	}
	if o := optionsFrom(plan); o != nil {
		in.SetOptions(*o)
	}

	out, hr, err := r.c.API.ComputedTraitsAPI.CreateComputedTrait(r.c.Ctx(ctx), plan.SpaceID.ValueString()).
		CreateComputedTraitAlphaInput(*in).Execute()
	if err != nil {
		resp.Diagnostics.AddError("Creating the Segment computed trait failed", segment.Error(err, hr)+gateHint(hr))
		return
	}
	id := out.GetData().ComputedTrait.Id

	state, found, msg := r.read(ctx, plan.SpaceID.ValueString(), id)
	if msg != "" || !found {
		if msg == "" {
			msg = "the computed trait was created (" + id + ") but could not be read back"
		}
		resp.Diagnostics.AddError("Reading the created Segment computed trait failed", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *traitResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var st Model
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	got, found, msg := r.read(ctx, st.SpaceID.ValueString(), st.ID.ValueString())
	if msg != "" {
		resp.Diagnostics.AddError("Reading the Segment computed trait failed", msg)
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, got)...)
}

func (r *traitResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var plan, prior Model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := api.NewUpdateComputedTraitForSpaceAlphaInput()
	in.SetName(plan.Name.ValueString())
	in.SetEnabled(plan.Enabled.ValueBool())
	if !plan.Description.IsNull() {
		in.SetDescription(plan.Description.ValueString())
	} else if !prior.Description.IsNull() {
		in.SetDescription("")
	}
	in.SetDefinition(*api.NewTraitDefinition(plan.Type.ValueString(), plan.Query.ValueString()))

	space, id := prior.SpaceID.ValueString(), prior.ID.ValueString()
	err := segment.WithLockRetry(ctx, func() (*http.Response, error) {
		_, hr, err := r.c.API.ComputedTraitsAPI.UpdateComputedTraitForSpace(r.c.Ctx(ctx), space, id).
			UpdateComputedTraitForSpaceAlphaInput(*in).Execute()
		return hr, err
	})
	if err != nil {
		resp.Diagnostics.AddError("Updating the Segment computed trait failed", err.Error())
		return
	}

	got, found, msg := r.read(ctx, space, id)
	if msg != "" || !found {
		if msg == "" {
			msg = "the computed trait " + id + " disappeared after its update"
		}
		resp.Diagnostics.AddError("Reading the updated Segment computed trait failed", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, got)...)
}

func (r *traitResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var st Model
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, hr, err := r.c.API.ComputedTraitsAPI.RemoveComputedTraitFromSpace(r.c.Ctx(ctx), st.SpaceID.ValueString(), st.ID.ValueString()).Execute()
	if err != nil && !segment.IsNotFound(hr) {
		resp.Diagnostics.AddError("Deleting the Segment computed trait failed", segment.Error(err, hr))
	}
}

// ImportState takes <space_id>:<computed_trait_id>.
func (r *traitResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := segment.SplitID(req.ID, 2, "<space_id>:<computed_trait_id>", &resp.Diagnostics)
	if parts == nil {
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

func (r *traitResource) read(ctx context.Context, space, id string) (Model, bool, string) {
	out, hr, err := r.c.API.ComputedTraitsAPI.GetComputedTrait(r.c.Ctx(ctx), space, id).Execute()
	if err != nil {
		if segment.IsNotFound(hr) {
			return Model{}, false, ""
		}
		return Model{}, false, segment.Error(err, hr) + gateHint(hr)
	}
	return FromAPI(out.GetData().ComputedTrait), true, ""
}

// FromAPI maps a computed trait of the Public API to the model.
func FromAPI(t api.ComputedTraitSummary) Model {
	m := Model{
		ID:          types.StringValue(t.Id),
		SpaceID:     types.StringValue(t.SpaceId),
		Name:        types.StringValue(t.Name),
		Description: nonEmpty(t.Description),
		Enabled:     types.BoolValue(t.Enabled),
		Key:         types.StringValue(t.Key),
		Status:      nonEmpty(t.Status),
		Query:       types.StringNull(),
		Type:        types.StringNull(),

		IncludeHistoricalData: types.BoolNull(),
		IncludeAnonymousUsers: types.BoolNull(),
		BackfillDurationDays:  types.Int64Null(),
	}
	if def := t.Definition.Get(); def != nil {
		m.Query = types.StringValue(def.Query)
		m.Type = types.StringValue(def.Type)
	}
	if o := t.Options; o != nil {
		if o.IncludeHistoricalData != nil {
			m.IncludeHistoricalData = types.BoolValue(*o.IncludeHistoricalData)
		}
		if o.IncludeAnonymousUsers != nil {
			m.IncludeAnonymousUsers = types.BoolValue(*o.IncludeAnonymousUsers)
		}
		if o.BackfillDurationDays != nil {
			m.BackfillDurationDays = types.Int64Value(int64(*o.BackfillDurationDays))
		}
	}
	return m
}

func nonEmpty(s *string) types.String {
	if s == nil || *s == "" {
		return types.StringNull()
	}
	return types.StringValue(*s)
}

// optionsFrom builds the options from the configured values only: an option
// left out keeps Segment's own value.
func optionsFrom(m Model) *api.TraitOptions {
	o := api.NewTraitOptions()
	set := false
	if v := m.IncludeHistoricalData; !v.IsNull() && !v.IsUnknown() {
		o.SetIncludeHistoricalData(v.ValueBool())
		set = true
	}
	if v := m.IncludeAnonymousUsers; !v.IsNull() && !v.IsUnknown() {
		o.SetIncludeAnonymousUsers(v.ValueBool())
		set = true
	}
	if v := m.BackfillDurationDays; !v.IsNull() && !v.IsUnknown() {
		o.SetBackfillDurationDays(float32(v.ValueInt64()))
		set = true
	}
	if !set {
		return nil
	}
	return o
}

// gateHint explains a 403: Segment answers it on every computed-traits call
// until it enables computed traits for the workspace's Public API, whatever
// the token's role.
func gateHint(hr *http.Response) string {
	if segment.Status(hr) != http.StatusForbidden {
		return ""
	}
	return " (Segment refuses the computed-traits API until it enables computed traits for the workspace: " +
		"ask Segment support or the CSM. A Workspace Owner token gets this 403 too.)"
}
