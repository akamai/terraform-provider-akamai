package eaa

import (
	"context"
	"fmt"
	"net"

	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/tf"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// cidrValidator checks that a string is a CIDR block, the format the API requires for a connector's networks.
type cidrValidator struct{}

var _ validator.String = cidrValidator{}

func (v cidrValidator) Description(_ context.Context) string {
	return "value must be a valid CIDR block"
}

func (v cidrValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v cidrValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !tf.IsKnown(req.ConfigValue) {
		return
	}
	if _, _, err := net.ParseCIDR(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid CIDR Block",
			fmt.Sprintf("%q must be a valid CIDR block, e.g. 10.0.0.0/16", req.ConfigValue.ValueString()))
	}
}
