package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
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
		{"vm", &vmResource{}, []string{"desired_state", "ssh_node_port"}},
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

// Create must end with a fully known state: an error or an unknown value leaves the VM tainted or
// outside the state, and the next apply recreates it.
func TestVMCreate(t *testing.T) {
	for name, tc := range map[string]struct {
		desired   string
		expose    bool
		failPath  string // answers 500
		sshStatus int
		wantCalls string // writes, in order
		wantError bool
		warnings  int
	}{
		"running":             {"running", false, "", http.StatusOK, "/vms", false, 0},
		"stopped":             {"stopped", false, "", http.StatusOK, "/vms /vms/stop", false, 0},
		"ssh: no KubeVirt VM": {"running", false, "", http.StatusBadRequest, "/vms", false, 0},
		"ssh: API error":      {"running", false, "", http.StatusInternalServerError, "/vms", false, 1},
		"invalid power state": {"paused", false, "", http.StatusOK, "", true, 0},
		"expose":              {"running", true, "", http.StatusOK, "/vms /vms/web/ssh:30022", false, 0},
		"expose, stopped":     {"stopped", true, "", http.StatusOK, "/vms /vms/web/ssh:30022 /vms/stop", false, 0},
		"expose: API error":   {"running", true, "", http.StatusInternalServerError, "/vms /vms/web/ssh:30022", false, 1},
		"wait fails":          {"running", false, "/api/v1/vms/web", http.StatusOK, "/vms", true, 0},
		"stop fails":          {"stopped", false, "/api/v1/vms/stop", http.StatusOK, "/vms /vms/stop", true, 0},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			state, port, calls := "", 0, []string{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					var body struct {
						NodePort int `json:"node_port"`
					}
					_ = json.NewDecoder(r.Body).Decode(&body)
					call := strings.TrimPrefix(r.URL.Path, "/api/v1")
					if strings.HasSuffix(call, "/ssh") {
						port = body.NodePort
						call += ":" + strconv.Itoa(port)
					}
					calls = append(calls, call)
				}
				if r.URL.Path == tc.failPath {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				switch r.URL.Path {
				case "/api/v1/vms":
					state = "Running" // the API always starts a new VM
				case "/api/v1/vms/stop":
					state = "Stopped"
				case "/api/v1/vms/web/ssh":
					w.WriteHeader(tc.sshStatus)
					if tc.sshStatus != http.StatusOK {
						_, _ = w.Write([]byte(map[int]string{
							http.StatusBadRequest:          `{"error":"get VM: virtualmachines.kubevirt.io \"web\" not found"}`,
							http.StatusInternalServerError: `{"error":"get ssh service: timeout"}`,
						}[tc.sshStatus]))
						return
					}
					_, _ = w.Write([]byte(`{"exposed":` + strconv.FormatBool(port > 0) + `,"node_port":` + strconv.Itoa(port) + `}`))
					return
				}
				_, _ = w.Write([]byte(`{"vm":{"id":"vm-1","name":"web","display_name":"web","state":"` + state + `"}}`))
			}))
			defer srv.Close()
			r, sch, objType := newTestVMResource(ctx, t, srv.URL)
			values := map[string]tftypes.Value{}
			for attrName, typ := range objType.AttributeTypes {
				values[attrName] = tftypes.NewValue(typ, nil)
				if sch.Schema.Attributes[attrName].IsComputed() {
					values[attrName] = tftypes.NewValue(typ, tftypes.UnknownValue)
				}
			}
			values["name"] = tftypes.NewValue(tftypes.String, "web")
			values["desired_state"] = tftypes.NewValue(tftypes.String, tc.desired)
			if tc.expose {
				values["expose_ssh"] = tftypes.NewValue(tftypes.Bool, true)
				values["ssh_node_port"] = tftypes.NewValue(tftypes.Number, 30022)
			}
			resp := resource.CreateResponse{State: tfsdk.State{Schema: sch.Schema, Raw: tftypes.NewValue(objType, nil)}}
			r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: sch.Schema, Raw: tftypes.NewValue(objType, values)}}, &resp)

			if resp.Diagnostics.HasError() != tc.wantError || resp.Diagnostics.WarningsCount() != tc.warnings {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if got := strings.Join(calls, " "); got != tc.wantCalls {
				t.Fatalf("API writes = %q, want %q", got, tc.wantCalls)
			}
			// A VM that exists in the API must be in the state, also when a later step failed.
			if resp.State.Raw.IsNull() != (tc.wantCalls == "") || !resp.State.Raw.IsFullyKnown() {
				t.Fatalf("unexpected state: %s", resp.State.Raw)
			}
		})
	}
}

func newTestVMResource(ctx context.Context, t *testing.T, url string) (*vmResource, resource.SchemaResponse, tftypes.Object) {
	t.Helper()
	client, err := virtfoundry.NewClient(ctx, url, true)
	if err != nil {
		t.Fatal(err)
	}
	client.SetAPIKey("test")
	client.SetTenantID("t1")
	r := &vmResource{client: client}
	var sch resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sch)
	return r, sch, sch.Schema.Type().TerraformType(ctx).(tftypes.Object)
}

// The API returns names, the configuration uses IDs. A value that import leaves out plans a
// replacement of the VM.
func TestVMImportThenRead(t *testing.T) {
	ctx := context.Background()
	answers := map[string]string{
		"/api/v1/vms/web":           `{"vm":{"id":"vm-1","name":"web","state":"Running","template_ref":"ubuntu","service_offering_id":"small","ssh_key_refs":["admin"]}}`,
		"/api/v1/vm-templates":      `{"vm_templates":[{"id":"shared","name":"ubuntu"},{"id":"own","tenant_id":"t1","name":"ubuntu"},{"id":"x","tenant_id":"t1","name":"other"}]}`,
		"/api/v1/service-offerings": `{"service_offerings":[{"id":"off-1","name":"small"},{"id":"off-2","name":"large"}]}`,
		"/api/v1/ssh-keys":          `{"ssh_keys":[{"id":"key-1","name":"admin"}]}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if answers[r.URL.Path] == "" {
			w.WriteHeader(http.StatusForbidden)
		}
		_, _ = w.Write([]byte(answers[r.URL.Path]))
	}))
	defer srv.Close()
	r, sch, objType := newTestVMResource(ctx, t, srv.URL)
	importVM := func() (vmModel, resource.ImportStateResponse) {
		values := map[string]tftypes.Value{}
		for name, typ := range objType.AttributeTypes {
			values[name] = tftypes.NewValue(typ, nil)
		}
		resp := resource.ImportStateResponse{State: tfsdk.State{Schema: sch.Schema, Raw: tftypes.NewValue(objType, values)}}
		r.ImportState(ctx, resource.ImportStateRequest{ID: "web"}, &resp)
		var m vmModel
		resp.Diagnostics.Append(resp.State.Get(ctx, &m)...)
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		return m, resp
	}

	m, resp := importVM()
	if m.TemplateID.ValueString() != "own" || m.ServiceOfferingID.ValueString() != "off-1" || m.SSHKeyID.ValueString() != "key-1" || resp.Diagnostics.WarningsCount() != 0 {
		t.Fatalf("imported %+v, diagnostics %v", m, resp.Diagnostics)
	}

	delete(answers, "/api/v1/ssh-keys")
	if m, resp := importVM(); !m.SSHKeyID.IsNull() || resp.Diagnostics.WarningsCount() != 1 {
		t.Fatalf("ssh_key_id = %s, diagnostics %v", m.SSHKeyID, resp.Diagnostics)
	}

	// expose_ssh is planned again only when the API can expose SSH, which needs the VM IP.
	for ssh, want := range map[string]bool{
		`{"exposed":false,"vm_ip":"10.0.0.5"}`: false,
		`{"exposed":false}`:                    true,
		`{"exposed":true,"node_port":30022}`:   true,
	} {
		answers["/api/v1/vms/web/ssh"] = ssh
		state := resp.State
		if diags := state.SetAttribute(ctx, path.Root("expose_ssh"), true); diags.HasError() {
			t.Fatal(diags)
		}
		read := resource.ReadResponse{State: state}
		r.Read(ctx, resource.ReadRequest{State: state}, &read)
		var got vmModel
		read.Diagnostics.Append(read.State.Get(ctx, &got)...)
		if read.Diagnostics.HasError() || got.ExposeSSH.ValueBool() != want || got.TemplateID.ValueString() != "own" {
			t.Errorf("%s: expose_ssh = %s, want %v (%v)", ssh, got.ExposeSSH, want, read.Diagnostics)
		}
	}
}
