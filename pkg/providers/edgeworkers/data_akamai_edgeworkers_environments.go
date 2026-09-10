package edgeworkers

import (
	"context"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/edgeworkers"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource              = &environmentsDataSource{}
	_ datasource.DataSourceWithConfigure = &environmentsDataSource{}
)

type (
	environmentsDataSource struct {
		meta.DataSource
	}

	environmentsDataSourceModel struct {
		// EdgeWorkerID is the identifier of the EdgeWorker.
		EdgeWorkerID types.Int64 `tfsdk:"edgeworker_id"`

		// ActiveOnly when true, filters results to include only environments where any version is currently active.
		ActiveOnly types.Bool `tfsdk:"active_only"`

		// LimitedAccessToEnvironments indicates whether the results are limited due to access restrictions.
		LimitedAccessToEnvironments types.Bool `tfsdk:"limited_access_to_environments"`

		// Environments is the list of environments where the EdgeWorker is attached.
		Environments []environmentModel `tfsdk:"environments"`
	}

	environmentModel struct {
		// EnvironmentName is the unique internal name of the environment.
		EnvironmentName types.String `tfsdk:"environment_name"`

		// EnvironmentDisplayName is the human-readable display name of the environment.
		EnvironmentDisplayName types.String `tfsdk:"environment_display_name"`

		// ProfileType is the type of the environment profile.
		ProfileType types.String `tfsdk:"profile_type"`

		// WorkspaceName is the unique internal name of the workspace in Edge Studio.
		WorkspaceName types.String `tfsdk:"workspace_name"`

		// WorkspaceDisplayName is the human-readable display name of the workspace.
		WorkspaceDisplayName types.String `tfsdk:"workspace_display_name"`

		// LatestVersion is the most recently created version of the environment.
		LatestVersion types.Int64 `tfsdk:"latest_version"`

		// StagingVersion is the version currently active on the staging network, or null if none is active.
		StagingVersion types.Int64 `tfsdk:"staging_version"`

		// StagingVersionLink is the link to the generated rule tree for the staging version, or null if none is active.
		StagingVersionLink types.String `tfsdk:"staging_version_link"`

		// ProductionVersion is the version currently active on the production network, or null if none is active.
		ProductionVersion types.Int64 `tfsdk:"production_version"`

		// ProductionVersionLink is the link to the generated rule tree for the production version, or null if none is active.
		ProductionVersionLink types.String `tfsdk:"production_version_link"`

		// DevTestVersion is the version currently active on the dev-test network, or null if none is active.
		DevTestVersion types.Int64 `tfsdk:"dev_test_version"`

		// DevTestVersionLink is the link to the generated rule tree for the dev-test version, or null if none is active.
		DevTestVersionLink types.String `tfsdk:"dev_test_version_link"`
	}
)

// NewEnvironmentsDataSource returns a new edgeworkers environments data source.
func NewEnvironmentsDataSource() datasource.DataSource {
	return &environmentsDataSource{}
}

// Metadata configures the data source's meta information.
func (d *environmentsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_edgeworkers_environments"
}

// Schema defines the schema for this data source.
func (d *environmentsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Retrieves all environments where an EdgeWorker is attached.",
		Attributes: map[string]schema.Attribute{
			"edgeworker_id": schema.Int64Attribute{
				Required:    true,
				Description: "Unique identifier of the EdgeWorker.",
			},
			"active_only": schema.BoolAttribute{
				Optional:    true,
				Description: "When true, filters results to include only environments where any version is currently active on Production, Staging, or Dev-Test.",
			},
			"limited_access_to_environments": schema.BoolAttribute{
				Computed:    true,
				Description: "Indicates whether the results are limited due to access restrictions.",
			},
			"environments": schema.ListNestedAttribute{
				Computed:    true,
				Description: "List of environments where the EdgeWorker is attached.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"environment_name": schema.StringAttribute{
							Computed:    true,
							Description: "Unique internal name of the environment.",
						},
						"environment_display_name": schema.StringAttribute{
							Computed:    true,
							Description: "Human-readable display name of the environment.",
						},
						"profile_type": schema.StringAttribute{
							Computed:    true,
							Description: "Type of the environment profile (e.g. Production, Dev-test, Load-test).",
						},
						"workspace_name": schema.StringAttribute{
							Computed:    true,
							Description: "Unique internal name of the workspace in Edge Studio.",
						},
						"workspace_display_name": schema.StringAttribute{
							Computed:    true,
							Description: "Human-readable display name of the workspace.",
						},
						"latest_version": schema.Int64Attribute{
							Computed:    true,
							Description: "Most recently created version of the environment.",
						},
						"staging_version": schema.Int64Attribute{
							Computed:    true,
							Description: "Version currently active on the staging network. Null if no version is active on staging.",
						},
						"staging_version_link": schema.StringAttribute{
							Computed:    true,
							Description: "Link to the generated rule tree for the staging version. Null if no version is active on staging.",
						},
						"production_version": schema.Int64Attribute{
							Computed:    true,
							Description: "Version currently active on the production network. Null if no version is active on production.",
						},
						"production_version_link": schema.StringAttribute{
							Computed:    true,
							Description: "Link to the generated rule tree for the production version. Null if no version is active on production.",
						},
						"dev_test_version": schema.Int64Attribute{
							Computed:    true,
							Description: "Version currently active on the dev-test network. Null if no version is active on dev-test.",
						},
						"dev_test_version_link": schema.StringAttribute{
							Computed:    true,
							Description: "Link to the generated rule tree for the dev-test version. Null if no version is active on dev-test.",
						},
					},
				},
			},
		},
	}
}

// Read reads data from the remote API and saves it into the Terraform state.
func (d *environmentsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "EdgeWorkers Environments DataSource Read")

	var data environmentsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	client := d.Client.GetEdgeWorkers()

	request := edgeworkers.ListEnvironmentsRequest{
		EdgeWorkerID: data.EdgeWorkerID.ValueInt64(),
	}
	if !data.ActiveOnly.IsNull() {
		request.ActiveOnly = data.ActiveOnly.ValueBool()
	}

	result, err := client.ListEnvironments(ctx, request)
	if err != nil {
		resp.Diagnostics.AddError("Read Environments failed", err.Error())
		return
	}

	data.LimitedAccessToEnvironments = types.BoolValue(result.LimitedAccessToEnvironments)
	data.Environments = environmentsToModels(result.Environments)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func environmentsToModels(envs []edgeworkers.Environment) []environmentModel {
	models := make([]environmentModel, 0, len(envs))
	for _, env := range envs {
		m := environmentModel{
			EnvironmentName:        types.StringValue(env.EnvironmentName),
			EnvironmentDisplayName: types.StringValue(env.EnvironmentDisplayName),
			ProfileType:            types.StringValue(env.ProfileType),
			WorkspaceName:          types.StringValue(env.WorkspaceName),
			WorkspaceDisplayName:   types.StringValue(env.WorkspaceDisplayName),
			LatestVersion:          types.Int64Value(env.LatestVersion),
			StagingVersion:         types.Int64PointerValue(env.StagingVersion),
			StagingVersionLink:     types.StringPointerValue(env.StagingVersionLink),
			ProductionVersion:      types.Int64PointerValue(env.ProductionVersion),
			ProductionVersionLink:  types.StringPointerValue(env.ProductionVersionLink),
			DevTestVersion:         types.Int64PointerValue(env.DevTestVersion),
			DevTestVersionLink:     types.StringPointerValue(env.DevTestVersionLink),
		}
		models = append(models, m)
	}
	return models
}
