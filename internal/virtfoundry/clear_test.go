package virtfoundry

import (
	"encoding/json"
	"strings"
	"testing"
)

// The API reads a missing field as "keep", so an empty list must be sent or access is never revoked.
func TestEmptyListsAreSentOnUpdate(t *testing.T) {
	for want, in := range map[string]any{
		`"permissions":[]`: UpdateRoleInput{Permissions: []string{}},
		`"rules":[]`:       CreateSecurityGroupInput{Rules: []SecurityGroupRule{}},
	} {
		b, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), want) {
			t.Errorf("%s does not contain %s", b, want)
		}
	}
}
