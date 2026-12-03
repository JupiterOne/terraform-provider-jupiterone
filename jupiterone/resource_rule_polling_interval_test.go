package jupiterone

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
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

func TestRulePollingIntervalThirtyDays(t *testing.T) {
	assert.True(t, pollingIntervalAccepted(t, NewQuestionRuleResource(), "THIRTY_DAYS"))
	assert.True(t, pollingIntervalAccepted(t, NewQuestionRuleResource(), "ONE_WEEK"))
	assert.False(t, pollingIntervalAccepted(t, NewQuestionRuleResource(), "TWO_WEEKS"))
}
