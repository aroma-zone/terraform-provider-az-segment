// Package resource_audience_activation implements
// azsegment_audience_activation: what an audience sends to a destination it
// is connected to (Public API, Activations, alpha): the event type, and the
// profile traits added to it (trait enrichment).
package resource_audience_activation

import (
	"context"
	"encoding/json"

	"github.com/aroma-zone/terraform-provider-az-segment/internal/segment"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	api "github.com/segmentio/public-api-sdk-go/api"
)

var (
	_ resource.Resource                = (*activationResource)(nil)
	_ resource.ResourceWithConfigure   = (*activationResource)(nil)
	_ resource.ResourceWithImportState = (*activationResource)(nil)
)

// New returns the azsegment_audience_activation resource.
func New() resource.Resource { return &activationResource{} }

type activationResource struct {
	c *segment.Client
}

type model struct {
	ID                 types.String         `tfsdk:"id"`
	SpaceID            types.String         `tfsdk:"space_id"`
	AudienceID         types.String         `tfsdk:"audience_id"`
	ConnectionID       types.String         `tfsdk:"connection_id"`
	ActivationType     types.String         `tfsdk:"activation_type"`
	ActivationName     types.String         `tfsdk:"activation_name"`
	DisplayName        types.String         `tfsdk:"display_name"`
	Enabled            types.Bool           `tfsdk:"enabled"`
	PerformResync      types.Bool           `tfsdk:"perform_resync"`
	ProfileProperties  types.Set            `tfsdk:"profile_properties"`
	ProfileMapping     types.Map            `tfsdk:"profile_mapping"`
	DestinationMapping jsontypes.Normalized `tfsdk:"destination_mapping"`
}

func (r *activationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_audience_activation"
}

func (r *activationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "An activation of an audience connection: which audience events Segment sends to the " +
			"destination (activation_type) and which profile traits it adds to them (profile_properties).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Description:   "Activation id (act_...).",
			},
			"space_id": schema.StringAttribute{
				Required: true, PlanModifiers: replace,
			},
			"audience_id": schema.StringAttribute{
				Required: true, PlanModifiers: replace,
			},
			"connection_id": schema.StringAttribute{
				Required: true, PlanModifiers: replace,
				Description: "azsegment_audience_destination.id.",
			},
			"activation_type": schema.StringAttribute{
				Required: true, PlanModifiers: replace,
				Description: "Audience Entered, Audience Exited or Audience Membership Changed. Changing it " +
					"replaces the activation.",
			},
			"activation_name": schema.StringAttribute{
				Required:    true,
				Description: "Activation name (the Engage UI shows it).",
			},
			"display_name": schema.StringAttribute{
				Optional: true,
			},
			"enabled": schema.BoolAttribute{
				Optional: true, Computed: true, Default: booldefault.StaticBool(true),
				Description: "Defaults to true.",
			},
			"perform_resync": schema.BoolAttribute{
				Optional: true, Computed: true, Default: booldefault.StaticBool(false),
				Description: "Resend the current members when the activation is created or changed. " +
					"Defaults to false.",
			},
			"profile_properties": schema.SetAttribute{
				ElementType: types.StringType, Optional: true,
				Description: "Profile traits and identifiers added to the events (trait enrichment), e.g. " +
					"aov_incl_taxes, locale, az_loyalty_id.",
			},
			"profile_mapping": schema.MapAttribute{
				ElementType: types.StringType, Optional: true,
				Description: "Destination field => profile property, for destinations that map identifiers.",
			},
			"destination_mapping": schema.StringAttribute{
				CustomType: jsontypes.NormalizedType{}, Optional: true,
				Description: "For Actions destinations: the action and its settings as JSON " +
					"(jsonencode({actionId = ..., settings = {...}})).",
			},
		},
	}
}

func (r *activationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.c = segment.FromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *activationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := api.NewAddActivationToAudienceAlphaInput(plan.PerformResync.ValueBool(),
		plan.ActivationType.ValueString(), plan.ActivationName.ValueString())
	in.SetEnabled(plan.Enabled.ValueBool())
	if v := plan.DisplayName; !v.IsNull() && !v.IsUnknown() {
		in.SetDisplayName(v.ValueString())
	}
	p, mapping, diags := personalizationFrom(ctx, plan)
	resp.Diagnostics.Append(diags...)
	in.SetPersonalization(p)
	if mapping != nil {
		in.SetDestinationMapping(*mapping)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	space, audience := plan.SpaceID.ValueString(), plan.AudienceID.ValueString()
	out, hr, err := r.c.API.ActivationsAPI.AddActivationToAudience(r.c.Ctx(ctx), space, audience,
		plan.ConnectionID.ValueString()).AddActivationToAudienceAlphaInput(*in).Execute()
	if err != nil {
		resp.Diagnostics.AddError("Adding the activation to the Segment audience failed", segment.Error(err, hr))
		return
	}
	got, msg := fromAPI(ctx, plan, out.GetData().Activation)
	if msg != "" {
		resp.Diagnostics.AddError("Reading the created activation failed", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, got)...)
}

func (r *activationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var st model
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	out, hr, err := r.c.API.ActivationsAPI.GetActivationFromAudience(r.c.Ctx(ctx),
		st.SpaceID.ValueString(), st.AudienceID.ValueString(), st.ID.ValueString()).Execute()
	if err != nil {
		if segment.IsNotFound(hr) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Reading the activation failed", segment.Error(err, hr))
		return
	}
	got, msg := fromAPI(ctx, st, out.GetData().Activation)
	if msg != "" {
		resp.Diagnostics.AddError("Reading the activation failed", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, got)...)
}

func (r *activationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var plan, prior model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	in := api.NewUpdateActivationForAudienceAlphaInput()
	in.SetEnabled(plan.Enabled.ValueBool())
	in.SetActivationName(plan.ActivationName.ValueString())
	in.SetPerformResync(plan.PerformResync.ValueBool())
	if v := plan.DisplayName; !v.IsNull() && !v.IsUnknown() {
		in.SetDisplayName(v.ValueString())
	} else if !prior.DisplayName.IsNull() {
		in.SetDisplayNameNil()
	}
	p, mapping, diags := personalizationFrom(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	in.SetPersonalization(p)
	if mapping != nil {
		in.SetDestinationMapping(*mapping)
	}

	out, hr, err := r.c.API.ActivationsAPI.UpdateActivationForAudience(r.c.Ctx(ctx),
		prior.SpaceID.ValueString(), prior.AudienceID.ValueString(), prior.ID.ValueString()).
		UpdateActivationForAudienceAlphaInput(*in).Execute()
	if err != nil {
		resp.Diagnostics.AddError("Updating the activation failed", segment.Error(err, hr))
		return
	}
	got, msg := fromAPI(ctx, plan, out.GetData().Activation)
	if msg != "" {
		resp.Diagnostics.AddError("Reading the updated activation failed", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, got)...)
}

func (r *activationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var st model
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, hr, err := r.c.API.ActivationsAPI.RemoveActivationFromAudience(r.c.Ctx(ctx),
		st.SpaceID.ValueString(), st.AudienceID.ValueString(), st.ID.ValueString()).Execute()
	if err != nil && !segment.IsNotFound(hr) {
		resp.Diagnostics.AddError("Removing the activation failed", segment.Error(err, hr))
	}
}

// ImportState takes <space_id>:<audience_id>:<activation_id>.
func (r *activationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := segment.SplitID(req.ID, 3, "<space_id>:<audience_id>:<activation_id>", &resp.Diagnostics)
	if parts == nil {
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("audience_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[2])...)
}

func personalizationFrom(ctx context.Context, m model) (api.PersonalizationInput, *api.DestinationSubscriptionConfiguration, diag.Diagnostics) {
	var diags diag.Diagnostics
	profile := api.NewProfile()
	props := []string{}
	if v := m.ProfileProperties; !v.IsNull() && !v.IsUnknown() {
		diags.Append(v.ElementsAs(ctx, &props, false)...)
	}
	profile.SetProperties(props)
	if v := m.ProfileMapping; !v.IsNull() && !v.IsUnknown() {
		mapping := map[string]string{}
		diags.Append(v.ElementsAs(ctx, &mapping, false)...)
		profile.SetMapping(mapping)
	}
	p := api.NewPersonalizationInput()
	p.SetProfile(*profile)

	var dm *api.DestinationSubscriptionConfiguration
	if v := m.DestinationMapping; !v.IsNull() && !v.IsUnknown() {
		dm = &api.DestinationSubscriptionConfiguration{}
		if err := json.Unmarshal([]byte(v.ValueString()), dm); err != nil {
			diags.AddAttributeError(path.Root("destination_mapping"), "Invalid destination_mapping", err.Error())
		}
	}
	return *p, dm, diags
}

func fromAPI(ctx context.Context, prior model, a api.ActivationOutput) (model, string) {
	m := model{
		ID:             types.StringValue(a.Id),
		SpaceID:        types.StringValue(a.SpaceId),
		AudienceID:     types.StringValue(a.AudienceId),
		ConnectionID:   types.StringValue(a.ConnectionId),
		ActivationType: types.StringValue(a.ActivationType),
		ActivationName: types.StringValue(a.ActivationName),
		DisplayName:    types.StringNull(),
		Enabled:        types.BoolValue(a.Enabled),
		PerformResync:  prior.PerformResync,

		ProfileProperties:  types.SetNull(types.StringType),
		ProfileMapping:     types.MapNull(types.StringType),
		DestinationMapping: jsontypes.NewNormalizedNull(),
	}
	if s := a.DisplayName.Get(); s != nil && *s != "" {
		m.DisplayName = types.StringValue(*s)
	}
	if a.PerformResync != nil {
		m.PerformResync = types.BoolValue(*a.PerformResync)
	}
	if m.PerformResync.IsNull() || m.PerformResync.IsUnknown() {
		m.PerformResync = types.BoolValue(false)
	}
	if props := a.Personalization.Profile.Properties; len(props) > 0 {
		set, d := types.SetValueFrom(ctx, types.StringType, props)
		if d.HasError() {
			return model{}, "profile_properties: invalid value"
		}
		m.ProfileProperties = set
	}
	if mp := a.Personalization.Profile.Mapping; mp != nil && len(*mp) > 0 {
		v, d := types.MapValueFrom(ctx, types.StringType, *mp)
		if d.HasError() {
			return model{}, "profile_mapping: invalid value"
		}
		m.ProfileMapping = v
	}
	if dm := a.DestinationMapping; dm != nil {
		b, err := json.Marshal(dm)
		if err != nil {
			return model{}, "destination_mapping: " + err.Error()
		}
		m.DestinationMapping = jsontypes.NewNormalizedValue(string(b))
	}
	return m, ""
}
