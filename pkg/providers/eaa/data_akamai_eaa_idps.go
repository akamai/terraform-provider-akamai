package eaa

import (
	"context"
	"errors"
	"fmt"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource              = &idpsDataSource{}
	_ datasource.DataSourceWithConfigure = &idpsDataSource{}
)

type idpsDataSource struct {
	meta.DataSource
}

type idpsDataSourceModel struct {
	ContractID types.String `tfsdk:"contract_id"`
	IDPs       []idpModel   `tfsdk:"idps"`
}

type idpModel struct {
	Name        types.String     `tfsdk:"name"`
	UUIDURL     types.String     `tfsdk:"uuid_url"`
	Directories []directoryModel `tfsdk:"directories"`
}

type directoryModel struct {
	Name   types.String `tfsdk:"name"`
	UUID   types.String `tfsdk:"uuid"`
	Groups []groupModel `tfsdk:"groups"`
}

type groupModel struct {
	Name    types.String `tfsdk:"name"`
	UUIDURL types.String `tfsdk:"uuid_url"`
}

type idpWithDirectories struct {
	idp         eaa.IDPData
	directories []eaa.DirectoryData
}

// NewIDPsDataSource returns a new IDPs data source.
func NewIDPsDataSource() datasource.DataSource {
	return &idpsDataSource{}
}

func (d *idpsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_eaa_idps"
}

func (d *idpsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "List of EAA identity providers with their directories and groups.",
		Attributes: map[string]schema.Attribute{
			"contract_id": schema.StringAttribute{
				Description: "The unique identifier for the contract. Only identity providers associated with this contract are returned.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(notBlank, "must not be blank"),
				},
			},
			"idps": schema.ListNestedAttribute{
				Description: "List of identity providers.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "The name of the identity provider.",
							Computed:    true,
						},
						"uuid_url": schema.StringAttribute{
							Description: "The UUID URL of the identity provider.",
							Computed:    true,
						},
						"directories": schema.ListNestedAttribute{
							Description: "List of directories associated with this identity provider.",
							Computed:    true,
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"name": schema.StringAttribute{
										Description: "The name of the directory.",
										Computed:    true,
									},
									"uuid": schema.StringAttribute{
										Description: "The UUID of the directory.",
										Computed:    true,
									},
									"groups": schema.ListNestedAttribute{
										Description: "List of groups within this directory.",
										Computed:    true,
										NestedObject: schema.NestedAttributeObject{
											Attributes: map[string]schema.Attribute{
												"name": schema.StringAttribute{
													Description: "The name of the group.",
													Computed:    true,
												},
												"uuid_url": schema.StringAttribute{
													Description: "The UUID URL of the group.",
													Computed:    true,
												},
											},
										},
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

func (d *idpsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "EAA IDPs DataSource Read")

	var config idpsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	contractID := config.ContractID.ValueString()

	idps, err := d.listAllIDPs(ctx, contractID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to list IDPs",
			fmt.Sprintf("Failed to list identity providers for contract %q: %s", contractID, err.Error()))
		return
	}

	allIDPs := make([]idpWithDirectories, 0, len(idps))
	for _, idp := range idps {
		directories, err := d.listAllIDPDirectories(ctx, idp.UUIDURL, contractID)
		if err != nil {
			if errors.Is(err, eaa.ErrNotFound) {
				resp.Diagnostics.AddError(
					"IDP No Longer Exists",
					fmt.Sprintf("IDP %q (uuid: %q) was deleted while its directories were being read. Re-run the operation to refresh the list.", idp.Name, idp.UUIDURL),
				)
				return
			}

			resp.Diagnostics.AddError(
				"Unable to list IDP directories",
				fmt.Sprintf("Failed to retrieve directories for IDP %q (uuid: %q): %s", idp.Name, idp.UUIDURL, err.Error()),
			)
			return
		}

		allIDPs = append(allIDPs, idpWithDirectories{idp: idp, directories: directories})
	}

	state := mapIDPsResponseToModel(config.ContractID, allIDPs)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (d *idpsDataSource) listAllIDPs(ctx context.Context, contractID string) ([]eaa.IDPData, error) {
	client := d.Client.GetEAA()

	var allIDPs []eaa.IDPData
	var offset int64
	for {
		res, err := client.ListIDPs(ctx, eaa.ListIDPsRequest{
			ContractID: contractID,
			Limit:      maxPageSize,
			Offset:     offset,
		})
		if err != nil {
			return nil, err
		}

		allIDPs = append(allIDPs, res.IDPs...)
		if res.Meta.Next == nil || len(res.IDPs) == 0 {
			break
		}

		offset += res.Meta.Limit
	}

	return allIDPs, nil
}

func (d *idpsDataSource) listAllIDPDirectories(ctx context.Context, idpUUID, contractID string) ([]eaa.DirectoryData, error) {
	client := d.Client.GetEAA()

	var allDirectories []eaa.DirectoryData
	var offset int64
	for {
		res, err := client.ListIDPDirectories(ctx, eaa.ListIDPDirectoriesRequest{
			IDPUUID:    idpUUID,
			ContractID: contractID,
			Limit:      maxPageSize,
			Offset:     offset,
		})
		if err != nil {
			return nil, err
		}

		allDirectories = append(allDirectories, res.Directories...)
		if res.Meta.Next == nil || len(res.Directories) == 0 {
			break
		}

		offset += res.Meta.Limit
	}

	return allDirectories, nil
}

func mapIDPsResponseToModel(contractID types.String, idps []idpWithDirectories) idpsDataSourceModel {
	model := idpsDataSourceModel{ContractID: contractID}

	model.IDPs = make([]idpModel, 0, len(idps))
	for _, entry := range idps {
		idpItem := idpModel{
			Name:        tf.StringValueOrNullIfEmpty(entry.idp.Name),
			UUIDURL:     tf.StringValueOrNullIfEmpty(entry.idp.UUIDURL),
			Directories: make([]directoryModel, 0, len(entry.directories)),
		}

		for _, dir := range entry.directories {
			dirItem := directoryModel{
				Name:   tf.StringValueOrNullIfEmpty(dir.Name),
				UUID:   tf.StringValueOrNullIfEmpty(dir.UUID),
				Groups: make([]groupModel, 0, len(dir.Groups)),
			}

			for _, group := range dir.Groups {
				dirItem.Groups = append(dirItem.Groups, groupModel{
					Name:    tf.StringValueOrNullIfEmpty(group.Name),
					UUIDURL: tf.StringValueOrNullIfEmpty(group.UUIDURL),
				})
			}

			idpItem.Directories = append(idpItem.Directories, dirItem)
		}

		model.IDPs = append(model.IDPs, idpItem)
	}

	return model
}
