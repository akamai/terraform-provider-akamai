package eaa

import (
	"context"
	"strings"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/tf"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// certAssociationModel is an application or identity provider that uses a certificate.
type certAssociationModel struct {
	Name    types.String `tfsdk:"name"`
	UUIDURL types.String `tfsdk:"uuid_url"`
	Status  types.Int64  `tfsdk:"status"`
}

func (certAssociationModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":     types.StringType,
		"uuid_url": types.StringType,
		"status":   types.Int64Type,
	}
}

// certAssociationsAttribute returns the schema of a computed list of applications or identity providers
// that use a certificate.
func certAssociationsAttribute(description string) schema.ListNestedAttribute {
	return schema.ListNestedAttribute{
		Description: description,
		Computed:    true,
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"name": schema.StringAttribute{
					Description: "The name of the application or identity provider.",
					Computed:    true,
				},
				"uuid_url": schema.StringAttribute{
					Description: "The UUID URL of the application or identity provider.",
					Computed:    true,
				},
				"status": schema.Int64Attribute{
					Description: "The status of the application or identity provider.",
					Computed:    true,
				},
			},
		},
	}
}

// certAssociationsValue converts the applications or identity providers that use a certificate into a list.
// An empty or missing API list becomes an empty list, never null.
func certAssociationsValue(ctx context.Context, objects []eaa.AssociatedCertificateObject,
	status func(eaa.AssociatedCertificateObject) int64) (types.List, diag.Diagnostics) {
	items := make([]certAssociationModel, 0, len(objects))
	for _, object := range objects {
		items = append(items, certAssociationModel{
			Name:    tf.StringValueOrNullIfEmpty(object.Name),
			UUIDURL: tf.StringValueOrNullIfEmpty(object.UUIDURL),
			Status:  types.Int64Value(status(object)),
		})
	}
	return types.ListValueFrom(ctx, types.ObjectType{AttrTypes: certAssociationModel{}.attrTypes()}, items)
}

// certAppStatus returns the status of an application that uses a certificate.
func certAppStatus(object eaa.AssociatedCertificateObject) int64 {
	return object.AppStatus
}

// certIDPStatus returns the status of an identity provider that uses a certificate.
func certIDPStatus(object eaa.AssociatedCertificateObject) int64 {
	return object.IDPStatus
}

// pemCertificateValidator checks that a value is PEM certificate content. DER and PKCS#12 uploads aren't supported.
type pemCertificateValidator struct{}

var _ validator.String = pemCertificateValidator{}

func (v pemCertificateValidator) Description(_ context.Context) string {
	return "value must be PEM-encoded certificate content (-----BEGIN CERTIFICATE----- ... -----END CERTIFICATE-----)"
}

func (v pemCertificateValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v pemCertificateValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !tf.IsKnown(req.ConfigValue) {
		return
	}

	content := strings.TrimSpace(req.ConfigValue.ValueString())
	switch {
	case strings.HasPrefix(content, "-----BEGIN CERTIFICATE-----"):
		if !strings.HasSuffix(content, "-----END CERTIFICATE-----") {
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid Certificate",
				"certificate content must end with -----END CERTIFICATE-----")
		}
	case strings.HasPrefix(content, "-----BEGIN "):
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Certificate",
			"unsupported PEM type; only -----BEGIN CERTIFICATE----- is accepted")
	default:
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Certificate",
			"certificate content must be PEM-encoded (-----BEGIN CERTIFICATE-----); binary formats such as DER, PKCS12, and PFX are not supported")
	}
}
