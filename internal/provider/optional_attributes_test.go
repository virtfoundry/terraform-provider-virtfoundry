package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/virtfoundry/terraform-provider-virtfoundry/internal/virtfoundry"
)

// The API fills these when they are omitted, or keeps them when they are removed. If they are
// not computed, Terraform fails with "inconsistent result after apply".
func TestAttributesFilledByAPIAreComputed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		res   resource.Resource
		attrs []string
	}{
		{"user", &userResource{}, []string{"email", "role_id", "state"}},
		{"role", &roleResource{}, []string{"description"}},
		{"vm_template", &vmTemplateResource{}, []string{"display_name", "source_type", "os_type"}},
	} {
		var resp resource.SchemaResponse
		tc.res.Schema(context.Background(), resource.SchemaRequest{}, &resp)
		for _, name := range tc.attrs {
			a := resp.Schema.Attributes[name]
			if a == nil || !a.IsOptional() || !a.IsComputed() {
				t.Errorf("%s.%s must be Optional and Computed", tc.name, name)
			}
		}
	}
}

func TestUserToModelHasNoUnknownValues(t *testing.T) {
	m := userToModel(&virtfoundry.User{ID: "u1", Username: "alice", State: "active"}, userModel{
		Email: types.StringUnknown(), RoleID: types.StringUnknown(), State: types.StringUnknown(),
	})
	if m.Email.IsUnknown() || m.RoleID.IsUnknown() || m.State.ValueString() != "active" {
		t.Fatalf("unexpected model: %+v", m)
	}
}

func TestSecurityGroupUnsetPortsStayNull(t *testing.T) {
	rule := func(port attr.Value) attr.Value {
		return types.ObjectValueMust(sgRuleAttrTypes, map[string]attr.Value{
			"direction": types.StringValue("ingress"), "protocol": types.StringValue("icmp"),
			"port_from": port, "port_to": port, "cidr": types.StringValue("10.0.0.0/8"),
		})
	}
	want := types.ListValueMust(types.ObjectType{AttrTypes: sgRuleAttrTypes},
		[]attr.Value{rule(types.Int64Null()), rule(types.Int64Value(0))})
	api := virtfoundry.SecurityGroupRule{Direction: "ingress", Protocol: "icmp", CIDR: "10.0.0.0/8"}

	got := sgToModel(&virtfoundry.SecurityGroup{Rules: []virtfoundry.SecurityGroupRule{api, api}}, securityGroupModel{Rules: want})
	if !got.Rules.Equal(want) {
		t.Fatalf("rules = %s, want %s", got.Rules, want)
	}
}

func TestRoleIDByName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"roles":[{"id":"r1","name":"tenant.viewer"},{"id":"r2","name":"vm-viewer"}]}`))
	}))
	defer srv.Close()
	client, err := virtfoundry.NewClient(context.Background(), srv.URL, true)
	if err != nil {
		t.Fatal(err)
	}
	client.SetAPIKey("test")
	r := &userResource{client: client}
	if id, err := r.roleIDByName(context.Background(), "t1", "vm-viewer"); err != nil || id != "r2" {
		t.Fatalf("id=%q err=%v", id, err)
	}
	if _, err := r.roleIDByName(context.Background(), "t1", "missing"); err == nil {
		t.Fatal("expected an error for an unknown role")
	}
}

func TestNoRuleBlocksClearsRules(t *testing.T) {
	rules, diags := sgRulesFromModel(context.Background(), types.ListNull(types.ObjectType{AttrTypes: sgRuleAttrTypes}))
	if diags.HasError() || rules == nil || len(rules) != 0 {
		t.Fatalf("rules = %#v, want an empty non-nil slice", rules)
	}
}
