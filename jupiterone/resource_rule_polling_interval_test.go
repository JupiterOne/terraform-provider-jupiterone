package jupiterone

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pollingIntervalAccepted(t *testing.T, r resource.Resource, value string) bool {
	ctx := context.Background()
	resp := &resource.SchemaResponse{}
	r.Schema(ctx, resource.SchemaRequest{}, resp)
	require.False(t, resp.Diagnostics.HasError(), "schema produced errors: %v", resp.Diagnostics)

	attr, ok := resp.Schema.Attributes["polling_interval"].(schema.StringAttribute)
	require.True(t, ok)

	vresp := &validator.StringResponse{}
	for _, v := range attr.Validators {
		v.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue(value)}, vresp)
	}
	return !vresp.Diagnostics.HasError()
}

func TestPollingIntervalThirtyDays(t *testing.T) {
	assert.True(t, pollingIntervalAccepted(t, NewQuestionRuleResource(), "THIRTY_DAYS"))
	assert.True(t, pollingIntervalAccepted(t, NewQuestionRuleResource(), "ONE_WEEK"))
	assert.False(t, pollingIntervalAccepted(t, NewQuestionResource(), "THIRTY_DAYS"))
	assert.True(t, pollingIntervalAccepted(t, NewQuestionResource(), "ONE_WEEK"))
}

func TestReferencedQuestionPollingIntervalValidator(t *testing.T) {
	ctx := context.Background()
	resp := &resource.SchemaResponse{}
	NewQuestionRuleResource().Schema(ctx, resource.SchemaRequest{}, resp)
	require.False(t, resp.Diagnostics.HasError(), "schema produced errors: %v", resp.Diagnostics)

	objType, ok := resp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	require.True(t, ok)

	config := func(questionId, pollingInterval tftypes.Value) tfsdk.Config {
		vals := map[string]tftypes.Value{}
		for name, typ := range objType.AttributeTypes {
			vals[name] = tftypes.NewValue(typ, nil)
		}
		vals["question_id"] = questionId
		vals["polling_interval"] = pollingInterval
		return tfsdk.Config{Schema: resp.Schema, Raw: tftypes.NewValue(objType, vals)}
	}

	str := func(s string) tftypes.Value { return tftypes.NewValue(tftypes.String, s) }
	null := tftypes.NewValue(tftypes.String, nil)
	unknown := tftypes.NewValue(tftypes.String, tftypes.UnknownValue)

	cases := []struct {
		name            string
		questionId      tftypes.Value
		pollingInterval tftypes.Value
		wantErr         bool
	}{
		{name: "inline question, thirty days", questionId: null, pollingInterval: str("THIRTY_DAYS")},
		{name: "question_id, one week", questionId: str("q-1"), pollingInterval: str("ONE_WEEK")},
		{name: "question_id, default", questionId: str("q-1"), pollingInterval: null},
		{name: "question_id, unknown interval", questionId: str("q-1"), pollingInterval: unknown},
		{name: "question_id, thirty days", questionId: str("q-1"), pollingInterval: str("THIRTY_DAYS"), wantErr: true},
		{name: "unknown question_id, thirty days", questionId: unknown, pollingInterval: str("THIRTY_DAYS"), wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			vresp := &resource.ValidateConfigResponse{}
			referencedQuestionPollingIntervalValidator{}.ValidateResource(ctx, resource.ValidateConfigRequest{Config: config(tc.questionId, tc.pollingInterval)}, vresp)
			assert.Equal(t, tc.wantErr, vresp.Diagnostics.HasError(), "diagnostics: %v", vresp.Diagnostics)
		})
	}
}
