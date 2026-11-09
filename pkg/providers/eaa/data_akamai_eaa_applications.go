package eaa

import (
	"context"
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
	_ datasource.DataSource              = &applicationsDataSource{}
	_ datasource.DataSourceWithConfigure = &applicationsDataSource{}
)

type applicationsDataSource struct {
	meta.DataSource
}

type applicationsDataSourceModel struct {
	ContractID types.String       `tfsdk:"contract_id"`
	Apps       []applicationModel `tfsdk:"apps"`
}

type applicationModel struct {
	Name    types.String `tfsdk:"name"`
	UUIDURL types.String `tfsdk:"uuid_url"`
}

// NewApplicationsDataSource returns a new applications data source.
func NewApplicationsDataSource() datasource.DataSource {
	return &applicationsDataSource{}
}

func (d *applicationsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_eaa_applications"
}

func (d *applicationsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "List of EAA applications.",
		Attributes: map[string]schema.Attribute{
			"contract_id": schema.StringAttribute{
				Description: "The unique identifier for the contract. Only applications associated with this contract are returned.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(notBlank, "must not be blank"),
				},
			},
			"apps": schema.ListNestedAttribute{
				Description: "List of applications, ordered by name.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "The name of the application.",
							Computed:    true,
						},
						"uuid_url": schema.StringAttribute{
							Description: "The application's URL-safe identifier, used to reference it from other EAA resources.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (d *applicationsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "EAA Applications DataSource Read")

	var config applicationsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	client := d.Client.GetEAA()

	var allApps []eaa.App
	var offset int64

	for {
		appsResp, err := client.ListApplications(ctx, eaa.ListApplicationsRequest{
			ContractID: config.ContractID.ValueString(),
			Limit:      maxPageSize,
			Offset:     offset,
		})
		if err != nil {
			resp.Diagnostics.AddError("Unable to list applications",
				fmt.Sprintf("contract_id=%q: %s", config.ContractID.ValueString(), err.Error()))
			return
		}

		allApps = append(allApps, appsResp.Objects...)

		if appsResp.Meta.Next == nil || len(appsResp.Objects) == 0 {
			break
		}

		offset += appsResp.Meta.Limit
	}

	state := mapApplicationsResponseToModel(config.ContractID, allApps)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func mapApplicationsResponseToModel(contractID types.String, apps []eaa.App) applicationsDataSourceModel {
	model := applicationsDataSourceModel{ContractID: contractID}

	model.Apps = make([]applicationModel, 0, len(apps))
	for _, a := range apps {
		model.Apps = append(model.Apps, applicationModel{
			Name:    tf.StringValueOrNullIfEmpty(a.Name),
			UUIDURL: tf.StringValueOrNullIfEmpty(a.UUIDURL),
		})
	}

	return model
}
