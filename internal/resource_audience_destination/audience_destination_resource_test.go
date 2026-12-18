package resource_audience_destination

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
	(&connectionResource{}).Schema(ctx, resource.SchemaRequest{}, resp)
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

func idSync(t *testing.T, ids ...string) types.List {
	var items []idSyncModel
	for _, id := range ids {
		items = append(items, idSyncModel{ExternalID: types.StringValue(id), Strategy: types.StringValue("last"), MapTo: types.StringNull()})
	}
	l, d := types.ListValueFrom(ctx, idSyncType, items)
	mustOK(t, d)
	return l
}

func planned(t *testing.T) model {
	return model{
		ID: types.StringUnknown(), SpaceID: types.StringValue("spa_1"), AudienceID: types.StringValue("aud_1"),
		DestinationID: types.StringValue("dest_talon"), DestinationType: types.StringValue("destination"),
		IDSync:             idSync(t, "az_loyalty_id"),
		ConnectionSettings: jsontypes.NewNormalizedValue(`{"send_track":true,"audience_entered_event":"Audience Entered"}`),
		Name:               types.StringUnknown(), Enabled: types.BoolUnknown(),
	}
}

func setup(t *testing.T) (*segfake.Segment, *connectionResource) {
	f := segfake.New(t)
	return f, &connectionResource{c: segment.New(f.URL, "token", "test")}
}

func create(t *testing.T, r *connectionResource) model {
	t.Helper()
	s := testSchema(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: empty(s)}}
	r.Create(ctx, resource.CreateRequest{Plan: planOf(t, planned(t))}, resp)
	mustOK(t, resp.Diagnostics)
	var got model
	mustOK(t, resp.State.Get(ctx, &got))
	return got
}

func TestCreate_ReadsTheConnectionBackFromTheList(t *testing.T) {
	f, r := setup(t)
	got := create(t, r)

	if got.ID.ValueString() == "" || got.Name.ValueString() != "Dest" || !got.Enabled.ValueBool() {
		t.Errorf("id/name/enabled = %s / %q / %v", got.ID, got.Name, got.Enabled)
	}
	eq, d := got.ConnectionSettings.StringSemanticEquals(ctx, planned(t).ConnectionSettings)
	mustOK(t, d)
	if !eq {
		t.Errorf("connection_settings = %s", got.ConnectionSettings)
	}
	body := f.Bodies[0]
	if dest := body["destination"].(map[string]any); dest["id"] != "dest_talon" || dest["type"] != "destination" {
		t.Errorf("create body = %v", body)
	}
}

func TestUpdate_SendsOnlyIdSync(t *testing.T) {
	f, r := setup(t)
	prior := create(t, r)
	next := prior
	next.IDSync = idSync(t, "az_loyalty_id", "email")

	s := testSchema(t)
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: empty(s)}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  planOf(t, next),
		State: stateOf(t, prior),
	}, resp)
	mustOK(t, resp.Diagnostics) // the fake refuses connectionSettings on PATCH, like Segment
	var got model
	mustOK(t, resp.State.Get(ctx, &got))
	if n := len(got.IDSync.Elements()); n != 2 {
		t.Errorf("id_sync has %d entries, want 2", n)
	}
	if last := f.Requests[len(f.Requests)-2]; last != "PATCH /spaces/spa_1/audiences/aud_1/destination-connections/dest_talon" {
		t.Errorf("update went to %s, want the destination id in the path", last)
	}
}

func TestDelete_ToleratesARemovedConnection(t *testing.T) {
	_, r := setup(t)
	gone := planned(t)
	gone.ID = types.StringValue("ii_gone")
	resp := &resource.DeleteResponse{}
	r.Delete(ctx, resource.DeleteRequest{State: stateOf(t, gone)}, resp)
	mustOK(t, resp.Diagnostics)
}

func TestRead_RemovedConnectionLeavesState(t *testing.T) {
	f, r := setup(t)
	got := create(t, r)
	f.Connections["aud_1"] = nil

	st := stateOf(t, got)
	resp := &resource.ReadResponse{State: st}
	r.Read(ctx, resource.ReadRequest{State: st}, resp)
	mustOK(t, resp.Diagnostics)
	if !resp.State.Raw.IsNull() {
		t.Errorf("state kept for a removed connection")
	}
}
