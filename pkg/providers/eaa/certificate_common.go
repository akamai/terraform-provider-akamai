package eaa

import (
	"context"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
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
