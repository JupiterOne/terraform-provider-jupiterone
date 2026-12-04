package jupiterone

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/jupiterone/terraform-provider-jupiterone/jupiterone/internal/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestControlOwnerEmails(t *testing.T) {
	user := func(v string) client.ControlOwner {
		return client.ControlOwner{Type: client.ControlOwnerTypeUser, Value: v}
	}

	assert.Equal(t, []string{"a@x.com", "b@x.com"}, controlOwnerEmails([]client.ControlOwner{user("a@x.com"), user("b@x.com")}, "a@x.com"))
	assert.Equal(t, []string{"a@x.com"}, controlOwnerEmails(nil, "a@x.com"))
	assert.Equal(t, []string{}, controlOwnerEmails([]client.ControlOwner{}, ""))
	assert.Equal(t, []string{}, controlOwnerEmails(nil, ""))
}

func TestControlModifyPlanOwners(t *testing.T) {
	ctx := context.Background()
	r := &ControlResource{}
	schemaResp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, schemaResp)
	s := schemaResp.Schema
	objType := s.Type().TerraformType(ctx).(tftypes.Object)
	listType := tftypes.List{ElementType: tftypes.String}

	value := func(attrs map[string]tftypes.Value) tftypes.Value {
		vals := map[string]tftypes.Value{}
		for name, typ := range objType.AttributeTypes {
			vals[name] = tftypes.NewValue(typ, nil)
		}
		vals["name"] = tftypes.NewValue(tftypes.String, "control")
		for k, v := range attrs {
			vals[k] = v
		}
		return tftypes.NewValue(objType, vals)
	}
	emails := func(vs ...string) tftypes.Value {
		elems := make([]tftypes.Value, 0, len(vs))
		for _, v := range vs {
			elems = append(elems, tftypes.NewValue(tftypes.String, v))
		}
		return tftypes.NewValue(listType, elems)
	}
	unknownOwner := tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	unknownOwners := tftypes.NewValue(listType, tftypes.UnknownValue)

	tests := []struct {
		name       string
		config     map[string]tftypes.Value
		plan       map[string]tftypes.Value
		wantOwner  types.String
		wantOwners types.List
	}{
		{
			name:       "owners sets owner to its first entry",
			config:     map[string]tftypes.Value{"owners": emails("a@x.com", "b@x.com")},
			plan:       map[string]tftypes.Value{"owners": emails("a@x.com", "b@x.com"), "owner": tftypes.NewValue(tftypes.String, "old@x.com")},
			wantOwner:  types.StringValue("a@x.com"),
			wantOwners: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a@x.com"), types.StringValue("b@x.com")}),
		},
		{
			name:       "empty owners clears owner",
			config:     map[string]tftypes.Value{"owners": emails()},
			plan:       map[string]tftypes.Value{"owners": emails(), "owner": tftypes.NewValue(tftypes.String, "old@x.com")},
			wantOwner:  types.StringNull(),
			wantOwners: types.ListValueMust(types.StringType, []attr.Value{}),
		},
		{
			name:       "owner alone plans owners as just that user",
			config:     map[string]tftypes.Value{"owner": tftypes.NewValue(tftypes.String, "a@x.com")},
			plan:       map[string]tftypes.Value{"owner": tftypes.NewValue(tftypes.String, "a@x.com"), "owners": emails("a@x.com", "b@x.com")},
			wantOwner:  types.StringValue("a@x.com"),
			wantOwners: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a@x.com")}),
		},
		{
			name:       "unknown owners leaves owner unknown",
			config:     map[string]tftypes.Value{"owners": unknownOwners},
			plan:       map[string]tftypes.Value{"owners": unknownOwners, "owner": tftypes.NewValue(tftypes.String, "old@x.com")},
			wantOwner:  types.StringUnknown(),
			wantOwners: types.ListUnknown(types.StringType),
		},
		{
			name:       "neither keeps the planned values",
			config:     map[string]tftypes.Value{},
			plan:       map[string]tftypes.Value{"owner": unknownOwner, "owners": unknownOwners},
			wantOwner:  types.StringUnknown(),
			wantOwners: types.ListUnknown(types.StringType),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := tfsdk.Plan{Schema: s, Raw: value(tt.plan)}
			req := resource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: s, Raw: value(tt.config)},
				Plan:   plan,
			}
			resp := &resource.ModifyPlanResponse{Plan: plan}

			r.ModifyPlan(ctx, req, resp)
			require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

			var owner types.String
			var owners types.List
			resp.Plan.GetAttribute(ctx, path.Root("owner"), &owner)
			resp.Plan.GetAttribute(ctx, path.Root("owners"), &owners)
			assert.Equal(t, tt.wantOwner, owner)
			assert.Equal(t, tt.wantOwners, owners)
		})
	}
}

func TestUniqueIgnoringCase(t *testing.T) {
	ctx := context.Background()
	validate := func(vs ...string) bool {
		elems := make([]attr.Value, 0, len(vs))
		for _, v := range vs {
			elems = append(elems, types.StringValue(v))
		}
		resp := &validator.ListResponse{}
		uniqueIgnoringCase{}.ValidateList(ctx, validator.ListRequest{
			Path:        path.Root("owners"),
			ConfigValue: types.ListValueMust(types.StringType, elems),
		}, resp)
		return resp.Diagnostics.HasError()
	}

	assert.False(t, validate("a@x.com", "b@x.com"))
	assert.True(t, validate("A@x.com", "a@x.com"))
	assert.True(t, validate("a@x.com", "a@x.com"))
}
