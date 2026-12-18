package resource_audience

import (
	"context"
	"testing"

	"github.com/aroma-zone/terraform-provider-az-segment/internal/segfake"
	"github.com/aroma-zone/terraform-provider-az-segment/internal/segment"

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
	(&audienceResource{}).Schema(ctx, resource.SchemaRequest{}, resp)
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

func planOf(t *testing.T, m Model) tfsdk.Plan {
	s := testSchema(t)
	p := tfsdk.Plan{Schema: s, Raw: empty(s)}
	mustOK(t, p.Set(ctx, m))
	return p
}

func stateOf(t *testing.T, m Model) tfsdk.State {
	s := testSchema(t)
	st := tfsdk.State{Schema: s, Raw: empty(s)}
	mustOK(t, st.Set(ctx, m))
	return st
}

func planned() Model {
	return Model{
		ID: types.StringUnknown(), SpaceID: types.StringValue("spa_1"),
		Name: types.StringValue("PO Free shipping W1 19"), Description: types.StringValue("cohort 1"),
		Enabled: types.BoolValue(false), Query: types.StringValue("trait('aov_incl_taxes') < 18"),
		AudienceType: types.StringValue("USERS"), TargetEntity: types.StringNull(),
		IncludeHistoricalData: types.BoolUnknown(), FilterByExternalIDs: types.ListUnknown(types.StringType),
		BackfillEventDataDays: types.Int64Unknown(), Key: types.StringUnknown(), Status: types.StringUnknown(),
	}
}

func setup(t *testing.T) (*segfake.Segment, *audienceResource) {
	f := segfake.New(t)
	return f, &audienceResource{c: segment.New(f.URL, "token", "test")}
}

func create(t *testing.T, r *audienceResource, m Model) Model {
	t.Helper()
	s := testSchema(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: empty(s)}}
	r.Create(ctx, resource.CreateRequest{Plan: planOf(t, m)}, resp)
	mustOK(t, resp.Diagnostics)
	var got Model
	mustOK(t, resp.State.Get(ctx, &got))
	return got
}

func TestCreate_KeyFromNameAndSegmentDefaults(t *testing.T) {
	f, r := setup(t)
	got := create(t, r, planned())

	if got.Key.ValueString() != "po_free_shipping_w_1_19" {
		t.Errorf("key = %s", got.Key)
	}
	if got.Status.ValueString() != "Disabled" || got.Query.ValueString() != "trait('aov_incl_taxes') < 18" {
		t.Errorf("status/query = %s / %s", got.Status, got.Query)
	}
	if got.IncludeHistoricalData.IsUnknown() || got.FilterByExternalIDs.IsUnknown() {
		t.Errorf("Segment's option defaults were not read back: %v %v", got.IncludeHistoricalData, got.FilterByExternalIDs)
	}
	body := f.Bodies[0]
	if body["enabled"] != false || body["audienceType"] != "USERS" {
		t.Errorf("create body = %v", body)
	}
	if _, sent := body["options"]; sent {
		t.Errorf("no option configured, but options were sent: %v", body["options"])
	}
}

func TestUpdate_RenameKeepsKeyAndClearsDescription(t *testing.T) {
	f, r := setup(t)
	prior := create(t, r, planned())

	next := prior
	next.Name = types.StringValue("PO Free shipping W1 19 renamed")
	next.Description = types.StringNull()
	next.Status = types.StringUnknown()
	s := testSchema(t)
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: empty(s)}}
	r.Update(ctx, resource.UpdateRequest{Plan: planOf(t, next), State: stateOf(t, prior)}, resp)
	mustOK(t, resp.Diagnostics)

	var got Model
	mustOK(t, resp.State.Get(ctx, &got))
	if got.Key.ValueString() != "po_free_shipping_w_1_19" || got.Name.ValueString() != "PO Free shipping W1 19 renamed" {
		t.Errorf("key/name = %s / %s", got.Key, got.Name)
	}
	if !got.Description.IsNull() {
		t.Errorf("description = %s, want null", got.Description)
	}
	if patch := f.Bodies[len(f.Bodies)-1]; patch["description"] != "" {
		t.Errorf("a removed description must be sent as \"\", PATCH body = %v", patch)
	}
}

func TestRead_GoneAudienceLeavesState(t *testing.T) {
	f, r := setup(t)
	got := create(t, r, planned())
	delete(f.Audiences, got.ID.ValueString())

	resp := &resource.ReadResponse{State: stateOf(t, got)}
	r.Read(ctx, resource.ReadRequest{State: stateOf(t, got)}, resp)
	mustOK(t, resp.Diagnostics)
	if !resp.State.Raw.IsNull() {
		t.Errorf("state kept for a deleted audience")
	}
}

func TestDelete_ToleratesGoneAudience(t *testing.T) {
	_, r := setup(t)
	gone := planned()
	gone.ID = types.StringValue("aud_missing")
	resp := &resource.DeleteResponse{}
	r.Delete(ctx, resource.DeleteRequest{State: stateOf(t, gone)}, resp)
	mustOK(t, resp.Diagnostics)
}
