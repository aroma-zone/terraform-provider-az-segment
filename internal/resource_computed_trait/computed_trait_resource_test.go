package resource_computed_trait

import (
	"context"
	"testing"
	"time"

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
	(&traitResource{}).Schema(ctx, resource.SchemaRequest{}, resp)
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
		Name: types.StringValue("AOV incl taxes"), Description: types.StringNull(),
		Enabled: types.BoolValue(false), Query: types.StringValue("event('Order Completed').within(365 days).avg(property('total'))"),
		Type: types.StringValue("USERS"), IncludeHistoricalData: types.BoolValue(true),
		IncludeAnonymousUsers: types.BoolUnknown(), BackfillDurationDays: types.Int64Unknown(),
		Key: types.StringUnknown(), Status: types.StringUnknown(),
	}
}

func setup(t *testing.T) (*segfake.Segment, *traitResource) {
	f := segfake.New(t)
	return f, &traitResource{c: segment.New(f.URL, "token", "test")}
}

func create(t *testing.T, r *traitResource) Model {
	t.Helper()
	s := testSchema(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s, Raw: empty(s)}}
	r.Create(ctx, resource.CreateRequest{Plan: planOf(t, planned())}, resp)
	mustOK(t, resp.Diagnostics)
	var got Model
	mustOK(t, resp.State.Get(ctx, &got))
	return got
}

func TestCreate_SendsDefinitionAndOnlyConfiguredOptions(t *testing.T) {
	f, r := setup(t)
	got := create(t, r)

	if got.Key.ValueString() != "aov_incl_taxes" || got.Type.ValueString() != "USERS" || got.Status.ValueString() != "Disabled" {
		t.Errorf("key/type/status = %s / %s / %s", got.Key, got.Type, got.Status)
	}
	if got.IncludeAnonymousUsers.IsUnknown() || got.IncludeAnonymousUsers.ValueBool() {
		t.Errorf("include_anonymous_users = %v, want Segment's false read back", got.IncludeAnonymousUsers)
	}
	body := f.Bodies[0]
	if def := body["definition"].(map[string]any); def["type"] != "USERS" || def["query"] != planned().Query.ValueString() {
		t.Errorf("definition sent = %v", def)
	}
	opts := body["options"].(map[string]any)
	if len(opts) != 1 || opts["includeHistoricalData"] != true {
		t.Errorf("options sent = %v, want only includeHistoricalData", opts)
	}
}

func TestUpdate_RetriesWhileLockedAndNeverSendsOptions(t *testing.T) {
	f, r := setup(t)
	prior := create(t, r)
	defer func(w time.Duration) { segment.LockWait = w }(segment.LockWait)
	segment.LockWait = time.Millisecond
	f.Locked = 2

	next := prior
	next.Name = types.StringValue("AOV incl taxes renamed")
	next.Enabled = types.BoolValue(true)
	next.Status = types.StringUnknown()
	s := testSchema(t)
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s, Raw: empty(s)}}
	r.Update(ctx, resource.UpdateRequest{Plan: planOf(t, next), State: stateOf(t, prior)}, resp)
	mustOK(t, resp.Diagnostics) // the fake refuses options on PATCH

	var got Model
	mustOK(t, resp.State.Get(ctx, &got))
	if got.Key.ValueString() != "aov_incl_taxes" || got.Name.ValueString() != "AOV incl taxes renamed" || !got.Enabled.ValueBool() {
		t.Errorf("after update: key=%s name=%s enabled=%v", got.Key, got.Name, got.Enabled)
	}
	patches := 0
	for _, req := range f.Requests {
		if req == "PATCH /spaces/spa_1/computed-traits/"+prior.ID.ValueString() {
			patches++
		}
	}
	if patches != 3 {
		t.Errorf("%d PATCH calls, want 3 (two locked, one through)", patches)
	}
}

func TestRead_GoneTraitLeavesState(t *testing.T) {
	f, r := setup(t)
	got := create(t, r)
	delete(f.Traits, got.ID.ValueString())

	resp := &resource.ReadResponse{State: stateOf(t, got)}
	r.Read(ctx, resource.ReadRequest{State: stateOf(t, got)}, resp)
	mustOK(t, resp.Diagnostics)
	if !resp.State.Raw.IsNull() {
		t.Errorf("state kept for a deleted computed trait")
	}
}

func TestDelete_ToleratesGoneTrait(t *testing.T) {
	_, r := setup(t)
	gone := planned()
	gone.ID = types.StringValue("ct_missing")
	gone.IncludeAnonymousUsers = types.BoolNull()
	gone.BackfillDurationDays = types.Int64Null()
	resp := &resource.DeleteResponse{}
	r.Delete(ctx, resource.DeleteRequest{State: stateOf(t, gone)}, resp)
	mustOK(t, resp.Diagnostics)
}
