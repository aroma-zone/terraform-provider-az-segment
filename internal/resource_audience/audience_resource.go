// Package resource_audience implements azsegment_audience: an Engage
// audience of a Segment space (Public API /spaces/{spaceId}/audiences).
package resource_audience

import (
	"context"
	"net/http"

	"github.com/aroma-zone/terraform-provider-az-segment/internal/segment"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	api "github.com/segmentio/public-api-sdk-go/api"
)

var (
	_ resource.Resource                = (*audienceResource)(nil)
	_ resource.ResourceWithConfigure   = (*audienceResource)(nil)
	_ resource.ResourceWithImportState = (*audienceResource)(nil)
)

// New returns the azsegment_audience resource.
func New() resource.Resource { return &audienceResource{} }

type audienceResource struct {
	c *segment.Client
}

type Model struct {
	ID                    types.String `tfsdk:"id"`
	SpaceID               types.String `tfsdk:"space_id"`
	Name                  types.String `tfsdk:"name"`
	Description           types.String `tfsdk:"description"`
	Enabled               types.Bool   `tfsdk:"enabled"`
	Query                 types.String `tfsdk:"query"`
	AudienceType          types.String `tfsdk:"audience_type"`
	TargetEntity          types.String `tfsdk:"target_entity"`
	IncludeHistoricalData types.Bool   `tfsdk:"include_historical_data"`
	FilterByExternalIDs   types.List   `tfsdk:"filter_by_external_ids"`
	BackfillEventDataDays types.Int64  `tfsdk:"backfill_event_data_days"`
	Key                   types.String `tfsdk:"key"`
	Status                types.String `tfsdk:"status"`
}

func (r *audienceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_audience"
}

func (r *audienceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: "An Engage audience of a Segment space. Segment derives the audience key from the name " +
			"at creation and never changes it, so renaming an audience keeps its key.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true, PlanModifiers: keep,
				Description: "Audience id (aud_...).",
			},
			"space_id": schema.StringAttribute{
				Required: true, PlanModifiers: replace,
				Description: "Engage space id (spa_...).",
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Audience name. The key is derived from the name at creation.",
			},
			"description": schema.StringAttribute{
				Optional: true,
			},
			"enabled": schema.BoolAttribute{
				Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				Description: "Whether Segment computes the audience (and sends it to its activations). Defaults to false.",
			},
			"query": schema.StringAttribute{
				Required:    true,
				Description: "Audience definition in Segment's query language, e.g. `trait('aov_incl_taxes') < 18`.",
			},
			"audience_type": schema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString("USERS"),
				PlanModifiers: replace,
				Validators:    []validator.String{stringvalidator.OneOf("USERS", "ACCOUNTS", "LINKED")},
				Description:   "USERS (default), ACCOUNTS or LINKED. Changing it replaces the audience.",
			},
			"target_entity": schema.StringAttribute{
				Optional: true, PlanModifiers: replace,
				Description: "Target entity of a linked audience. Changing it replaces the audience.",
			},
			"include_historical_data": schema.BoolAttribute{
				Optional: true, Computed: true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
				Description: "Include data from before the audience was created. Segment sets it to true itself " +
					"when the definition needs it.",
			},
			"filter_by_external_ids": schema.ListAttribute{
				ElementType: types.StringType, Optional: true, Computed: true,
				PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
				Description: "External id types a profile needs to be considered. Segment's default: " +
					"user_id, email, android.idfa, ios.idfa.",
			},
			"backfill_event_data_days": schema.Int64Attribute{
				Optional: true, Computed: true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
				Description:   "Days of event data before the creation date used to compute membership.",
			},
			"key": schema.StringAttribute{
				Computed: true, PlanModifiers: keep,
				Description: "Audience key, derived from the name at creation (letters and digits split: `PO Free shipping W1 19` gives `po_free_shipping_w_1_19`). " +
					"Destinations receive it as `audience_key`.",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "Computation status reported by Segment (e.g. Disabled, Computing, Live).",
			},
		},
	}
}

func (r *audienceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.c = segment.FromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *audienceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var plan Model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	def := api.NewAudienceDefinition(plan.Query.ValueString())
	if s := plan.TargetEntity; !s.IsNull() && !s.IsUnknown() {
		def.SetTargetEntity(s.ValueString())
	}
	in := api.NewCreateAudienceInput(plan.Name.ValueString(), *def, plan.AudienceType.ValueString())
	in.SetEnabled(plan.Enabled.ValueBool())
	if !plan.Description.IsNull() && !plan.Description.IsUnknown() {
		in.SetDescription(plan.Description.ValueString())
	}
	opts, diags := optionsFrom(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if opts != nil {
		in.SetOptions(*opts)
	}

	out, hr, err := r.c.API.AudiencesAPI.CreateAudience(r.c.Ctx(ctx), plan.SpaceID.ValueString()).
		CreateAudienceInput(*in).Execute()
	if err != nil {
		resp.Diagnostics.AddError("Creating the Segment audience failed", segment.Error(err, hr))
		return
	}
	id := out.GetData().Audience.Id

	// Read it back: the create answer has no compute details or defaults.
	state, found, msg := r.read(ctx, plan.SpaceID.ValueString(), id)
	if msg != "" || !found {
		if msg == "" {
			msg = "the audience was created (" + id + ") but could not be read back"
		}
		resp.Diagnostics.AddError("Reading the created Segment audience failed", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *audienceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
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
		resp.Diagnostics.AddError("Reading the Segment audience failed", msg)
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, got)...)
}

func (r *audienceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var plan, prior Model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := api.NewUpdateAudienceForSpaceInput()
	in.SetName(plan.Name.ValueString())
	in.SetEnabled(plan.Enabled.ValueBool())
	if !plan.Description.IsNull() {
		in.SetDescription(plan.Description.ValueString())
	} else if !prior.Description.IsNull() {
		in.SetDescription("")
	}
	in.SetDefinition(*api.NewAudienceDefinitionWithoutTargetEntity(plan.Query.ValueString()))
	opts, diags := optionsFrom(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if opts != nil {
		in.SetOptions(*opts)
	}

	space, id := prior.SpaceID.ValueString(), prior.ID.ValueString()
	err := segment.WithLockRetry(ctx, func() (*http.Response, error) {
		_, hr, err := r.c.API.AudiencesAPI.UpdateAudienceForSpace(r.c.Ctx(ctx), space, id).
			UpdateAudienceForSpaceInput(*in).Execute()
		return hr, err
	})
	if err != nil {
		resp.Diagnostics.AddError("Updating the Segment audience failed", err.Error())
		return
	}

	got, found, msg := r.read(ctx, space, id)
	if msg != "" || !found {
		if msg == "" {
			msg = "the audience " + id + " disappeared after its update"
		}
		resp.Diagnostics.AddError("Reading the updated Segment audience failed", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, got)...)
}

func (r *audienceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var st Model
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, hr, err := r.c.API.AudiencesAPI.RemoveAudienceFromSpace(r.c.Ctx(ctx), st.SpaceID.ValueString(), st.ID.ValueString()).Execute()
	if err != nil && !segment.IsNotFound(hr) {
		resp.Diagnostics.AddError("Deleting the Segment audience failed", segment.Error(err, hr))
	}
}

// ImportState takes <space_id>:<audience_id>.
func (r *audienceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := segment.SplitID(req.ID, 2, "<space_id>:<audience_id>", &resp.Diagnostics)
	if parts == nil {
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}

// read fetches an audience. found is false when it no longer exists; msg is
// set when the call failed for another reason.
func (r *audienceResource) read(ctx context.Context, space, id string) (Model, bool, string) {
	out, hr, err := r.c.API.AudiencesAPI.GetAudience(r.c.Ctx(ctx), space, id).Execute()
	if err != nil {
		if segment.IsNotFound(hr) {
			return Model{}, false, ""
		}
		return Model{}, false, segment.Error(err, hr)
	}
	return FromAPI(out.GetData().Audience), true, ""
}

// FromAPI maps an audience of the Public API to the resource model (also
// used by the azsegment_audience data source).
func FromAPI(a api.AudienceSummaryWithAudienceTypeAndLookback) Model {
	m := Model{
		ID:           types.StringValue(a.Id),
		SpaceID:      types.StringValue(a.SpaceId),
		Name:         types.StringValue(a.Name),
		Description:  nonEmpty(a.Description),
		Enabled:      types.BoolValue(a.Enabled),
		AudienceType: types.StringValue(a.AudienceType),
		Key:          types.StringValue(a.Key),
		Status:       nonEmpty(a.Status),
		Query:        types.StringNull(),
		TargetEntity: types.StringNull(),

		IncludeHistoricalData: types.BoolNull(),
		FilterByExternalIDs:   types.ListNull(types.StringType),
		BackfillEventDataDays: types.Int64Null(),
	}
	if def := a.Definition.Get(); def != nil {
		m.Query = types.StringValue(def.Query)
		m.TargetEntity = nonEmpty(def.TargetEntity.Get())
	}
	if o := a.Options; o != nil {
		if o.IncludeHistoricalData != nil {
			m.IncludeHistoricalData = types.BoolValue(*o.IncludeHistoricalData)
		}
		ids := make([]types.String, 0, len(o.FilterByExternalIds))
		for _, s := range o.FilterByExternalIds {
			ids = append(ids, types.StringValue(s))
		}
		m.FilterByExternalIDs, _ = types.ListValueFrom(context.Background(), types.StringType, ids)
		if o.BackfillEventDataDays != nil {
			m.BackfillEventDataDays = types.Int64Value(int64(*o.BackfillEventDataDays))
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

// optionsFrom builds the audience options from the configured values only:
// an option left out keeps Segment's own value.
func optionsFrom(ctx context.Context, m Model) (*api.AudienceOptions, diag.Diagnostics) {
	var diags diag.Diagnostics
	o := api.NewAudienceOptions()
	set := false
	if v := m.IncludeHistoricalData; !v.IsNull() && !v.IsUnknown() {
		o.SetIncludeHistoricalData(v.ValueBool())
		set = true
	}
	if v := m.FilterByExternalIDs; !v.IsNull() && !v.IsUnknown() {
		var ids []string
		diags.Append(v.ElementsAs(ctx, &ids, false)...)
		o.SetFilterByExternalIds(ids)
		set = true
	}
	if v := m.BackfillEventDataDays; !v.IsNull() && !v.IsUnknown() {
		o.SetBackfillEventDataDays(float32(v.ValueInt64()))
		set = true
	}
	if !set {
		return nil, diags
	}
	return o, diags
}
