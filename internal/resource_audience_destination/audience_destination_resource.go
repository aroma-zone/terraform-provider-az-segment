// Package resource_audience_destination implements
// azsegment_audience_destination: the connection of an Engage audience to a
// destination of its space (Public API, Activations, alpha).
//
// Segment addresses the connection by the destination id. The connection
// does nothing on its own: activations (azsegment_audience_activation) say
// which audience events reach the destination.
package resource_audience_destination

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/aroma-zone/terraform-provider-az-segment/internal/segment"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	api "github.com/segmentio/public-api-sdk-go/api"
)

var (
	_ resource.Resource                = (*connectionResource)(nil)
	_ resource.ResourceWithConfigure   = (*connectionResource)(nil)
	_ resource.ResourceWithImportState = (*connectionResource)(nil)
)

// New returns the azsegment_audience_destination resource.
func New() resource.Resource { return &connectionResource{} }

type connectionResource struct {
	c *segment.Client
}

type model struct {
	ID                 types.String         `tfsdk:"id"`
	SpaceID            types.String         `tfsdk:"space_id"`
	AudienceID         types.String         `tfsdk:"audience_id"`
	DestinationID      types.String         `tfsdk:"destination_id"`
	DestinationType    types.String         `tfsdk:"destination_type"`
	IDSync             types.List           `tfsdk:"id_sync"`
	ConnectionSettings jsontypes.Normalized `tfsdk:"connection_settings"`
	Name               types.String         `tfsdk:"name"`
	Enabled            types.Bool           `tfsdk:"enabled"`
}

type idSyncModel struct {
	ExternalID types.String `tfsdk:"external_id"`
	Strategy   types.String `tfsdk:"strategy"`
	MapTo      types.String `tfsdk:"map_to"`
}

var idSyncType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"external_id": types.StringType,
	"strategy":    types.StringType,
	"map_to":      types.StringType,
}}

func (r *connectionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_audience_destination"
}

func (r *connectionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	replace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		Description: "Connects an Engage audience to a destination of its space (the destination must already " +
			"be connected to the space's Engage source). Nothing reaches the destination until an " +
			"azsegment_audience_activation is added to the connection.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Description:   "Connection id (ii_...): the connection_id of the activations.",
			},
			"space_id": schema.StringAttribute{
				Required: true, PlanModifiers: replace,
			},
			"audience_id": schema.StringAttribute{
				Required: true, PlanModifiers: replace,
			},
			"destination_id": schema.StringAttribute{
				Required: true, PlanModifiers: replace,
				Description: "Destination instance id, as in segment_destination.id.",
			},
			"destination_type": schema.StringAttribute{
				Optional: true, Computed: true, Default: stringdefault.StaticString("destination"),
				PlanModifiers: replace,
				Validators:    []validator.String{stringvalidator.OneOf("destination", "warehouse")},
			},
			"id_sync": schema.ListNestedAttribute{
				Optional: true, Computed: true,
				PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
				Description:   "Identifiers sent with the audience events, in order.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"external_id": schema.StringAttribute{
						Required:    true,
						Description: "Identifier type, e.g. user_id, email or a custom one such as az_loyalty_id.",
					},
					"strategy": schema.StringAttribute{
						Required:    true,
						Validators:  []validator.String{stringvalidator.OneOf("first", "last", "all")},
						Description: "first (oldest value), last (most recent) or all (one event per value).",
					},
					"map_to": schema.StringAttribute{
						Optional:    true,
						Description: "Destination-specific identifier to map to.",
					},
				}},
			},
			"connection_settings": schema.StringAttribute{
				CustomType: jsontypes.NormalizedType{},
				Optional:   true, Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplaceIfConfigured(),
				},
				Description: "Connection settings as JSON (jsonencode), e.g. send_track, send_identify and the " +
					"audience_entered_event / audience_exited_event names. Segment only accepts them when " +
					"the connection is created: changing them replaces the connection (and its activations).",
			},
			"name": schema.StringAttribute{
				Computed: true, Description: "Destination name.",
			},
			"enabled": schema.BoolAttribute{
				Computed: true, Description: "Whether the destination is enabled.",
			},
		},
	}
}

func (r *connectionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.c = segment.FromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *connectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := api.NewAddDestinationToAudienceAlphaInput(
		*api.NewDestinationInput(plan.DestinationID.ValueString(), plan.DestinationType.ValueString()))
	ids, diags := idSyncFrom(ctx, plan.IDSync)
	resp.Diagnostics.Append(diags...)
	if ids != nil {
		in.SetIdSyncConfiguration(ids)
	}
	if s := plan.ConnectionSettings; !s.IsNull() && !s.IsUnknown() {
		var settings map[string]any
		if err := json.Unmarshal([]byte(s.ValueString()), &settings); err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("connection_settings"), "Invalid JSON", err.Error())
		}
		in.SetConnectionSettings(settings)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	space, audience := plan.SpaceID.ValueString(), plan.AudienceID.ValueString()
	_, hr, err := r.c.API.ActivationsAPI.AddDestinationToAudience(r.c.Ctx(ctx), space, audience).
		AddDestinationToAudienceAlphaInput(*in).Execute()
	if err != nil {
		resp.Diagnostics.AddError("Connecting the destination to the Segment audience failed", segment.Error(err, hr))
		return
	}

	got, found, msg := r.read(ctx, plan)
	if msg != "" || !found {
		if msg == "" {
			msg = "the connection was created but is not listed on the audience"
		}
		resp.Diagnostics.AddError("Reading the created audience connection failed", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, got)...)
}

func (r *connectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var st model
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	got, found, msg := r.read(ctx, st)
	if msg != "" {
		resp.Diagnostics.AddError("Reading the audience connection failed", msg)
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, got)...)
}

func (r *connectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var plan model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Only id_sync can change in place (everything else replaces).
	in := api.NewUpdateDestinationForAudienceAlphaInput()
	ids, diags := idSyncFrom(ctx, plan.IDSync)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	in.SetIdSyncConfiguration(ids)
	_, hr, err := r.c.API.ActivationsAPI.UpdateDestinationForAudience(r.c.Ctx(ctx),
		plan.SpaceID.ValueString(), plan.AudienceID.ValueString(), plan.DestinationID.ValueString()).
		UpdateDestinationForAudienceAlphaInput(*in).Execute()
	if err != nil {
		resp.Diagnostics.AddError("Updating the audience connection failed", segment.Error(err, hr))
		return
	}
	got, found, msg := r.read(ctx, plan)
	if msg != "" || !found {
		if msg == "" {
			msg = "the connection is no longer listed on the audience"
		}
		resp.Diagnostics.AddError("Reading the updated audience connection failed", msg)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, got)...)
}

func (r *connectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if !segment.Ready(r.c, &resp.Diagnostics) {
		return
	}
	var st model
	resp.Diagnostics.Append(req.State.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, hr, err := r.c.API.ActivationsAPI.RemoveDestinationFromAudience(r.c.Ctx(ctx),
		st.SpaceID.ValueString(), st.AudienceID.ValueString(), st.DestinationID.ValueString()).Execute()
	if err == nil || segment.IsNotFound(hr) {
		return
	}
	// A connection already removed answers 400 "... is not connected to this audience".
	if msg := segment.Error(err, hr); !strings.Contains(msg, "not connected") {
		resp.Diagnostics.AddError("Removing the destination from the Segment audience failed", msg)
	}
}

// ImportState takes <space_id>:<audience_id>:<destination_id>.
func (r *connectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := segment.SplitID(req.ID, 3, "<space_id>:<audience_id>:<destination_id>", &resp.Diagnostics)
	if parts == nil {
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("space_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("audience_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("destination_id"), parts[2])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("destination_type"), "destination")...)
}

// read finds the connection of m's destination among the audience's
// connections (the API has no single-connection GET).
func (r *connectionResource) read(ctx context.Context, m model) (model, bool, string) {
	space, audience, dest := m.SpaceID.ValueString(), m.AudienceID.ValueString(), m.DestinationID.ValueString()
	var cursor *string
	for {
		req := r.c.API.ActivationsAPI.ListDestinationsFromAudience(r.c.Ctx(ctx), space, audience)
		page := api.PaginationInput{Count: 200, Cursor: cursor}
		out, hr, err := req.Pagination(page).Execute()
		if err != nil {
			if segment.IsNotFound(hr) {
				return model{}, false, ""
			}
			return model{}, false, segment.Error(err, hr)
		}
		data := out.GetData()
		for _, c := range data.Connections {
			if c.DestinationId == dest {
				got, msg := fromAPI(ctx, m, c)
				return got, msg == "", msg
			}
		}
		next := ""
		if data.Pagination != nil && data.Pagination.Next.Get() != nil {
			next = *data.Pagination.Next.Get()
		}
		if next == "" {
			return model{}, false, ""
		}
		cursor = &next
	}
}

func fromAPI(ctx context.Context, prior model, c api.SimpleDestination) (model, string) {
	m := model{
		ID:              types.StringValue(c.Id),
		SpaceID:         prior.SpaceID,
		AudienceID:      prior.AudienceID,
		DestinationID:   types.StringValue(c.DestinationId),
		DestinationType: prior.DestinationType,
		Name:            types.StringNull(),
		Enabled:         types.BoolValue(c.Enabled),
	}
	if m.DestinationType.IsNull() || m.DestinationType.IsUnknown() {
		m.DestinationType = types.StringValue("destination")
	}
	if c.Name != nil {
		m.Name = types.StringValue(strings.TrimSpace(*c.Name))
	}

	ids := make([]idSyncModel, 0, len(c.IdSyncConfiguration))
	for _, s := range c.IdSyncConfiguration {
		ids = append(ids, idSyncModel{
			ExternalID: types.StringValue(s.ExternalId),
			Strategy:   types.StringValue(s.Strategy),
			MapTo:      nonEmpty(s.MapTo),
		})
	}
	list, diags := types.ListValueFrom(ctx, idSyncType, ids)
	if diags.HasError() {
		return model{}, "id_sync: " + diagString(diags)
	}
	m.IDSync = list

	m.ConnectionSettings = jsontypes.NewNormalizedNull()
	if c.ConnectionSettings != nil {
		b, err := json.Marshal(c.ConnectionSettings)
		if err != nil {
			return model{}, "connection_settings: " + err.Error()
		}
		m.ConnectionSettings = jsontypes.NewNormalizedValue(string(b))
	}
	return m, ""
}

func idSyncFrom(ctx context.Context, l types.List) ([]api.IDSyncConfigurationInput, diag.Diagnostics) {
	if l.IsNull() || l.IsUnknown() {
		return nil, nil
	}
	var items []idSyncModel
	diags := l.ElementsAs(ctx, &items, false)
	out := make([]api.IDSyncConfigurationInput, 0, len(items))
	for _, it := range items {
		in := api.NewIDSyncConfigurationInput(it.ExternalID.ValueString(), it.Strategy.ValueString())
		if !it.MapTo.IsNull() && !it.MapTo.IsUnknown() && it.MapTo.ValueString() != "" {
			in.SetMapTo(it.MapTo.ValueString())
		}
		out = append(out, *in)
	}
	return out, diags
}

func nonEmpty(s *string) types.String {
	if s == nil || *s == "" {
		return types.StringNull()
	}
	return types.StringValue(*s)
}

func diagString(d diag.Diagnostics) string {
	var parts []string
	for _, e := range d.Errors() {
		parts = append(parts, e.Summary()+": "+e.Detail())
	}
	return strings.Join(parts, "; ")
}
