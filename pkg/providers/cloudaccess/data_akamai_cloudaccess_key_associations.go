package cloudaccess

import (
	"context"
	"fmt"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v13/pkg/cloudaccess"
	"github.com/akamai/terraform-provider-akamai/v10/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource              = &keyAssociationsDataSource{}
	_ datasource.DataSourceWithConfigure = &keyAssociationsDataSource{}
)

type (
	keyAssociationsDataSource struct {
		meta.DataSource
	}

	keyAssociationsDataSourceModel struct {
		AccessKeyUID int64              `tfsdk:"access_key_uid"`
		Version      int64              `tfsdk:"version"`
		Associations []associationModel `tfsdk:"associations"`
	}

	associationModel struct {
		Properties   []associationPropertyModel    `tfsdk:"properties"`
		Environments []associationEnvironmentModel `tfsdk:"environments"`
	}

	associationPropertyModel struct {
		PropertyID        types.String `tfsdk:"property_id"`
		PropertyName      types.String `tfsdk:"property_name"`
		StagingVersion    types.Int64  `tfsdk:"staging_version"`
		ProductionVersion types.Int64  `tfsdk:"production_version"`
	}

	associationEnvironmentModel struct {
		WorkspaceName          types.String `tfsdk:"workspace_name"`
		WorkspaceDisplayName   types.String `tfsdk:"workspace_display_name"`
		EnvironmentName        types.String `tfsdk:"environment_name"`
		EnvironmentDisplayName types.String `tfsdk:"environment_display_name"`
		StagingVersion         types.Int64  `tfsdk:"staging_version"`
		ProductionVersion      types.Int64  `tfsdk:"production_version"`
	}
)

// NewKeyAssociationsDataSource returns a new cloud access key version associations data source
func NewKeyAssociationsDataSource() datasource.DataSource {
	return &keyAssociationsDataSource{}
}

// Metadata configures data source's meta information
func (d *keyAssociationsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_cloudaccess_key_version_associations"
}

// Schema is used to define data source's terraform schema
func (d *keyAssociationsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Cloud Access key version associations — returns usage across Property Manager and Delivery Manager.",
		Attributes: map[string]schema.Attribute{
			"access_key_uid": schema.Int64Attribute{
				Description: "Uniquely identifies the access key",
				Required:    true,
			},
			"version": schema.Int64Attribute{
				Description: "Version of the access key.",
				Required:    true,
			},
			"associations": schema.ListNestedAttribute{
				Computed:    true,
				Description: "Usage associations for the access key version.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"properties": schema.ListNestedAttribute{
							Computed:    true,
							Description: "Property Manager properties using this access key version.",
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"property_id": schema.StringAttribute{
										Computed:    true,
										Description: "The unique identifier Akamai assigned to the matching property.",
									},
									"property_name": schema.StringAttribute{
										Computed:    true,
										Description: "Identifies the specific property name whose Origin Characteristics behavior uses the access key version.",
									},
									"staging_version": schema.Int64Attribute{
										Computed:    true,
										Description: "Identifies the specific property version whose staging status is either active or activating.",
									},
									"production_version": schema.Int64Attribute{
										Computed:    true,
										Description: "Identifies the specific property version whose production status is either active or activating.",
									},
								},
							},
						},
						"environments": schema.ListNestedAttribute{
							Computed:    true,
							Description: "Delivery Manager environment lookup results, one per environment.",
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"workspace_name": schema.StringAttribute{
										Computed:    true,
										Description: "The workspace name.",
									},
									"workspace_display_name": schema.StringAttribute{
										Computed:    true,
										Description: "The human-readable workspace name.",
									},
									"environment_name": schema.StringAttribute{
										Computed:    true,
										Description: "The environment name.",
									},
									"environment_display_name": schema.StringAttribute{
										Computed:    true,
										Description: "The human-readable environment name.",
									},
									"staging_version": schema.Int64Attribute{
										Computed:    true,
										Description: "Identifies the specific environment version whose staging status is either active or activating.",
									},
									"production_version": schema.Int64Attribute{
										Computed:    true,
										Description: "Identifies the specific environment version whose production status is either active or activating.",
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

// Read is called when the provider must read data source values in order to update state
func (d *keyAssociationsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "CloudAccess Key Version Associations DataSource Read")

	var data keyAssociationsDataSourceModel
	if resp.Diagnostics.Append(req.Config.Get(ctx, &data)...); resp.Diagnostics.HasError() {
		return
	}
	client := d.Client.GetCloudAccess()

	result, err := client.GetAccessKeyVersionAssociations(ctx, cloudaccess.GetAccessKeyVersionAssociationsRequest{
		AccessKeyUID: data.AccessKeyUID,
		Version:      data.Version,
	})
	if err != nil {
		resp.Diagnostics.AddError(fmt.Sprintf("%s: GetAccessKeyVersionAssociations failed:", ErrCloudAccessKeyAssociations), err.Error())
		return
	}

	data.Associations = toAssociationModels(result.Associations)
	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}

func toAssociationModels(assocs []cloudaccess.UsageAssociations) []associationModel {
	models := make([]associationModel, 0, len(assocs))
	for _, a := range assocs {
		model := associationModel{
			Properties:   toAssociationPropertyModels(a.Properties),
			Environments: toAssociationEnvironmentModels(a.Environments),
		}
		models = append(models, model)
	}
	return models
}

func toAssociationPropertyModels(props []cloudaccess.AssociatedProperty) []associationPropertyModel {
	models := make([]associationPropertyModel, 0, len(props))
	for _, p := range props {
		model := associationPropertyModel{
			PropertyID:   types.StringValue(p.PropertyID),
			PropertyName: types.StringValue(p.PropertyName),
		}
		if p.StagingVersion != nil {
			model.StagingVersion = types.Int64Value(*p.StagingVersion)
		}
		if p.ProductionVersion != nil {
			model.ProductionVersion = types.Int64Value(*p.ProductionVersion)
		}
		models = append(models, model)
	}
	return models
}

func toAssociationEnvironmentModels(envs []cloudaccess.AssociatedEnvironment) []associationEnvironmentModel {
	models := make([]associationEnvironmentModel, 0, len(envs))
	for _, e := range envs {
		model := associationEnvironmentModel{
			WorkspaceName:          types.StringValue(e.WorkspaceName),
			WorkspaceDisplayName:   types.StringValue(e.WorkspaceDisplayName),
			EnvironmentName:        types.StringValue(e.EnvironmentName),
			EnvironmentDisplayName: types.StringValue(e.EnvironmentDisplayName),
		}
		if e.StagingVersion != nil {
			model.StagingVersion = types.Int64Value(*e.StagingVersion)
		}
		if e.ProductionVersion != nil {
			model.ProductionVersion = types.Int64Value(*e.ProductionVersion)
		}
		models = append(models, model)
	}
	return models
}
