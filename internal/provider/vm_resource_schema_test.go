package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The API defaults display_name to the VM name, so a configuration that omits it still gets a
// value back after apply. A non-computed attribute turns that into "inconsistent result after apply".
func TestVMDisplayNameIsOptionalAndComputed(t *testing.T) {
	var resp resource.SchemaResponse
	(&vmResource{}).Schema(context.Background(), resource.SchemaRequest{}, &resp)

	attr, ok := resp.Schema.Attributes["display_name"].(schema.StringAttribute)
	if !ok {
		t.Fatal("display_name is not a string attribute")
	}
	if !attr.Optional || !attr.Computed {
		t.Fatalf("display_name must be Optional and Computed, got optional=%v computed=%v", attr.Optional, attr.Computed)
	}
}

// VirtFoundry refuses security_group_ids it does not enforce. Removing the attribute from an
// existing VM must not destroy it.
func TestVMRemovingSecurityGroupsKeepsTheVM(t *testing.T) {
	ctx := context.Background()
	var resp resource.SchemaResponse
	(&vmResource{}).Schema(ctx, resource.SchemaRequest{}, &resp)
	attribute := resp.Schema.Attributes["security_group_ids"].(schema.ListAttribute)
	objType := resp.Schema.Type().TerraformType(ctx)
	raw := tftypes.NewValue(objType, func() map[string]tftypes.Value {
		values := map[string]tftypes.Value{}
		for name, typ := range objType.(tftypes.Object).AttributeTypes {
			values[name] = tftypes.NewValue(typ, nil)
		}
		values["name"] = tftypes.NewValue(tftypes.String, "web")
		return values
	}())
	list := func(ids ...string) types.List {
		l, _ := types.ListValueFrom(ctx, types.StringType, ids)
		return l
	}

	for name, tc := range map[string]struct {
		plan    types.List
		replace bool
	}{
		"removed": {types.ListNull(types.StringType), false},
		"emptied": {list([]string{}...), false},
		"changed": {list("sg-2"), true},
	} {
		req := planmodifier.ListRequest{
			State: tfsdk.State{Schema: resp.Schema, Raw: raw}, Plan: tfsdk.Plan{Schema: resp.Schema, Raw: raw},
			StateValue: list("sg-1"), PlanValue: tc.plan, ConfigValue: tc.plan,
		}
		var got planmodifier.ListResponse
		for _, m := range attribute.PlanModifiers {
			m.PlanModifyList(ctx, req, &got)
		}
		if got.RequiresReplace != tc.replace {
			t.Errorf("%s: RequiresReplace = %v, want %v", name, got.RequiresReplace, tc.replace)
		}
	}
}
