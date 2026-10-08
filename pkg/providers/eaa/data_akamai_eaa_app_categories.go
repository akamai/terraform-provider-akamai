package eaa

import (
	"context"
	"fmt"
	"regexp"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource              = &appCategoriesDataSource{}
	_ datasource.DataSourceWithConfigure = &appCategoriesDataSource{}
)

type appCategoriesDataSource struct {
	meta.DataSource
}

type appCategoriesDataSourceModel struct {
	ContractID    types.String       `tfsdk:"contract_id"`
	AppCategories []appCategoryModel `tfsdk:"appcategories"`
}

type appCategoryModel struct {
	Name    types.String `tfsdk:"name"`
	UUIDURL types.String `tfsdk:"uuid_url"`
}

// NewAppCategoriesDataSource returns a new app categories data source.
func NewAppCategoriesDataSource() datasource.DataSource {
	return &appCategoriesDataSource{}
}

func (d *appCategoriesDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_eaa_app_categories"
}

func (d *appCategoriesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "List of EAA application categories.",
		Attributes: map[string]schema.Attribute{
			"contract_id": schema.StringAttribute{
				Description: "The unique identifier for the contract. Only application categories associated with this contract are returned.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(regexp.MustCompile(`\S`), "must not be blank"),
				},
			},
			"appcategories": schema.ListNestedAttribute{
				Description: "List of application categories.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "The name of the application category.",
							Computed:    true,
						},
						"uuid_url": schema.StringAttribute{
							Description: "The UUID URL of the application category.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (d *appCategoriesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "EAA App Categories DataSource Read")

	var config appCategoriesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	client := d.Client.GetEAA()

	// Unlike pops, no pagination: tenants have few categories, so all are expected in a single call.
	catResp, err := client.ListAppCategories(ctx, eaa.ListAppCategoriesRequest{
		ContractID: config.ContractID.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to list app categories",
			fmt.Sprintf("contract_id=%q: %s", config.ContractID.ValueString(), err.Error()))
		return
	}

	state := mapAppCategoriesResponseToModel(config.ContractID, catResp.Categories)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func mapAppCategoriesResponseToModel(contractID types.String, categories []eaa.AppCategory) appCategoriesDataSourceModel {
	model := appCategoriesDataSourceModel{ContractID: contractID}

	model.AppCategories = make([]appCategoryModel, 0, len(categories))
	for _, ac := range categories {
		model.AppCategories = append(model.AppCategories, appCategoryModel{
			Name:    tf.StringValueOrNullIfEmpty(ac.Name),
			UUIDURL: tf.StringValueOrNullIfEmpty(ac.UUIDURL),
		})
	}

	return model
}
