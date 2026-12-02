package eaa

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCIDRValidator(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		value         types.String
		expectedError string
	}{
		"IPv4 network":             {value: types.StringValue("10.0.0.0/16")},
		"all networks":             {value: types.StringValue("0.0.0.0/0")},
		"IPv6 network":             {value: types.StringValue("2001:db8::/32")},
		"null value is skipped":    {value: types.StringNull()},
		"unknown value is skipped": {value: types.StringUnknown()},
		"address without prefix length": {
			value:         types.StringValue("10.0.0.1"),
			expectedError: `"10.0.0.1" must be a valid CIDR block, e.g. 10.0.0.0/16`,
		},
		"prefix length out of range": {
			value:         types.StringValue("10.0.0.0/33"),
			expectedError: `"10.0.0.0/33" must be a valid CIDR block, e.g. 10.0.0.0/16`,
		},
		"empty value": {
			value:         types.StringValue(""),
			expectedError: `"" must be a valid CIDR block, e.g. 10.0.0.0/16`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			req := validator.StringRequest{Path: path.Root("network_info"), ConfigValue: tc.value}
			resp := &validator.StringResponse{}
			cidrValidator{}.ValidateString(context.Background(), req, resp)

			if tc.expectedError == "" {
				assert.False(t, resp.Diagnostics.HasError(), "unexpected diagnostics: %v", resp.Diagnostics)
				return
			}
			require.Equal(t, 1, resp.Diagnostics.ErrorsCount())
			assert.Equal(t, "Invalid CIDR Block", resp.Diagnostics.Errors()[0].Summary())
			assert.Equal(t, tc.expectedError, resp.Diagnostics.Errors()[0].Detail())
		})
	}
}
