package edgeworkers

import (
	"context"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/edgeworkers"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource              = &environmentEdgeworkerLocationsDataSource{}
	_ datasource.DataSourceWithConfigure = &environmentEdgeworkerLocationsDataSource{}
)

type (
	environmentEdgeworkerLocationsDataSource struct {
		meta.DataSource
	}

	environmentEdgeworkerLocationsDataSourceModel struct {
		// EdgeWorkerID is the identifier of the EdgeWorker.
		EdgeWorkerID types.Int64 `tfsdk:"edgeworker_id"`

		// WorkspaceName is the name of the workspace in Edge Studio.
		WorkspaceName types.String `tfsdk:"workspace_name"`

		// EnvironmentName is the name of the environment within the workspace.
		EnvironmentName types.String `tfsdk:"environment_name"`

		// EnvironmentVersion is the version number of the environment.
		EnvironmentVersion types.Int64 `tfsdk:"environment_version"`

		// Locations is the list of ruleset locations where the EdgeWorker is referenced.
		Locations []edgeworkerLocationModel `tfsdk:"locations"`
	}

	edgeworkerLocationModel struct {
		// Location is the JSON pointer path within the ruleset where the EdgeWorker behavior appears.
		Location types.String `tfsdk:"location"`

		// ContinueOnError indicates whether the EdgeWorker behavior has continue-on-error enabled.
		ContinueOnError types.Bool `tfsdk:"continue_on_error"`
	}
)

// NewEnvironmentEdgeworkerLocationsDataSource returns a new edgeworkers environment EdgeWorker locations data source.
func NewEnvironmentEdgeworkerLocationsDataSource() datasource.DataSource {
	return &environmentEdgeworkerLocationsDataSource{}
}

// Metadata configures the data source's meta information.
func (d *environmentEdgeworkerLocationsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_edgeworkers_environment_edgeworker_locations"
}

// Schema defines the schema for this data source.
func (d *environmentEdgeworkerLocationsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists all locations in rulesets where an EdgeWorker is configured within a specific environment version.",
		Attributes: map[string]schema.Attribute{
			"edgeworker_id": schema.Int64Attribute{
				Required:    true,
				Description: "Unique identifier of the EdgeWorker.",
			},
			"workspace_name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the workspace in Edge Studio.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"environment_name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the environment within the workspace.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"environment_version": schema.Int64Attribute{
				Required:    true,
				Description: "Version number of the environment.",
			},
			"locations": schema.ListNestedAttribute{
				Computed:    true,
				Description: "List of ruleset locations where the EdgeWorker is referenced.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"location": schema.StringAttribute{
							Computed:    true,
							Description: "JSON pointer path within the ruleset where the EdgeWorker behavior appears.",
						},
						"continue_on_error": schema.BoolAttribute{
							Computed:    true,
							Description: "Indicates whether the EdgeWorker behavior has continue-on-error enabled.",
						},
					},
				},
			},
		},
	}
}

// Read reads data from the remote API and saves it into the Terraform state.
func (d *environmentEdgeworkerLocationsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "EdgeWorkers Environment EdgeWorker Locations DataSource Read")

	var data environmentEdgeworkerLocationsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	client := d.Client.GetEdgeWorkers()

	result, err := client.ListEdgeWorkerLocationsForEnvironment(ctx, edgeworkers.ListEdgeWorkerLocationsForEnvironmentRequest{
		EdgeWorkerID:       data.EdgeWorkerID.ValueInt64(),
		WorkspaceName:      data.WorkspaceName.ValueString(),
		EnvironmentName:    data.EnvironmentName.ValueString(),
		EnvironmentVersion: data.EnvironmentVersion.ValueInt64(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Read EdgeWorker Locations in Environment failed", err.Error())
		return
	}

	data.Locations = edgeworkerLocationsToModels(result.Locations)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func edgeworkerLocationsToModels(locations []edgeworkers.EdgeWorkerLocation) []edgeworkerLocationModel {
	models := make([]edgeworkerLocationModel, 0, len(locations))
	for _, loc := range locations {
		models = append(models, edgeworkerLocationModel{
			Location:        types.StringValue(loc.Location),
			ContinueOnError: types.BoolValue(loc.ContinueOnError),
		})
	}
	return models
}
