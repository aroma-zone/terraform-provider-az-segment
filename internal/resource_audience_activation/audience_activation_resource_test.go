package resource_audience_activation

import (
	"context"
	"testing"

	"github.com/aroma-zone/terraform-provider-az-segment/internal/segfake"
	"github.com/aroma-zone/terraform-provider-az-segment/internal/segment"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var ctx = context.Background()

func testSchema(t *testing.T) schema.Schema {
	t.Helper()
	resp := &resource.SchemaResponse{}
	(&activationResource{}).Schema(ctx, resource.SchemaRequest{}, resp)
	mustOK(t, resp.Diagnostics)
	return resp.Schema
}

func mustOK(t *testing.T, d diag.Diagnostics) {
	t.Helper()
	if d.HasError() {
		t.Fatalf("diagnostics: %v", d)
	}
}

func empty(s schema.Schema) tftypes.Value { return tftypes.NewValue(s.Type().TerraformType(ctx), nil) }

func planOf(t *testing.T, m model) tfsdk.Plan {
	s := testSchema(t)
	p := tfsdk.Plan{Schema: s, Raw: empty(s)}
	mustOK(t, p.Set(ctx, m))
	return p
}

func stateOf(t *testing.T, m model) tfsdk.State {
	s := testSchema(t)
	st := tfsdk.State{Schema: s, Raw: empty(s)}
	mustOK(t, st.Set(ctx, m))
	return st
}

func props(t *testing.T, p ...string) types.Set {
	s, d := types.SetValueFrom(ctx, types.StringType, p)
	mustOK(t, d)
	return s
}

func planned(t *testing.T) model {
	return model{
		ID: types.StringUnknown(), SpaceID: types.StringValue("spa_1"), AudienceID: types.StringValue("aud_1"),
		ConnectionID: types.StringValue("ii_1"), ActivationType: types.StringValue("Audience Entered"),
		ActivationName: types.StringValue("Audience Entered"), DisplayName: types.StringNull(),
		Enabled: types.BoolValue(true), PerformResync: types.BoolValue(false),
		ProfileProperties:  props(t, "az_loyalty_id", "aov_incl_taxes", "locale"),
		ProfileMapping:     types.MapNull(types.StringType),
		DestinationMapping: jsontypes.NewNormalizedNull(),
	}
}

func setup(t *testing.T) (*segfake.Segment, *activationResource) {
	f := segfake.New(t)
	return f, &activationResource{c: segment.New(f.URL, "token", "test")}
}

func create(t *testing.T, r *activationResource) model {
	t.Helper()
	s := testSchema(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: empty(s)}}
	r.Create(ctx, resource.CreateRequest{Plan: planOf(t, planned(t))}, resp)
	mustOK(t, resp.Diagnostics)
	var got model
	mustOK(t, resp.State.Get(ctx, &got))
	return got
}

func TestCreate_SendsTheTraitEnrichment(t *testing.T) {
	f, r := setup(t)
	got := create(t, r)

	if got.ID.ValueString() == "" || got.ConnectionID.ValueString() != "ii_1" {
		t.Errorf("id/connection = %s / %s", got.ID, got.ConnectionID)
	}
	if !got.ProfileProperties.Equal(planned(t).ProfileProperties) {
		t.Errorf("profile_properties = %s", got.ProfileProperties)
	}
	if want := "POST /spaces/spa_1/audiences/aud_1/destination-connections/ii_1/activations"; f.Requests[0] != want {
		t.Errorf("create went to %s, want %s", f.Requests[0], want)
	}
	profile := f.Bodies[0]["personalization"].(map[string]any)["profile"].(map[string]any)
	if n := len(profile["properties"].([]any)); n != 3 {
		t.Errorf("sent %d profile properties, want 3", n)
	}
}

func TestUpdate_ChangesPropertiesInPlace(t *testing.T) {
	_, r := setup(t)
	prior := create(t, r)
	next := prior
	next.ProfileProperties = props(t, "az_loyalty_id")
	next.Enabled = types.BoolValue(false)

	s := testSchema(t)
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: empty(s)}}
	r.Update(ctx, resource.UpdateRequest{Plan: planOf(t, next), State: stateOf(t, prior)}, resp)
	mustOK(t, resp.Diagnostics)
	var got model
	mustOK(t, resp.State.Get(ctx, &got))
	if got.ID != prior.ID || got.Enabled.ValueBool() || len(got.ProfileProperties.Elements()) != 1 {
		t.Errorf("after update: id=%s enabled=%v properties=%s", got.ID, got.Enabled, got.ProfileProperties)
	}
}

func TestRead_GoneActivationLeavesState(t *testing.T) {
	f, r := setup(t)
	got := create(t, r)
	delete(f.Activations, got.ID.ValueString())

	resp := &resource.ReadResponse{State: stateOf(t, got)}
	r.Read(ctx, resource.ReadRequest{State: stateOf(t, got)}, resp)
	mustOK(t, resp.Diagnostics)
	if !resp.State.Raw.IsNull() {
		t.Errorf("state kept for a deleted activation")
	}
}
