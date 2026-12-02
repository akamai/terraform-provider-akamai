package appsec

import (
	"context"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/appsec"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

type (
	behavioralDDoSActionsDataSource struct {
		meta.DataSource
	}

	behavioralDDoSActionsDataSourceModel struct {
		ConfigID              types.Int64                           `tfsdk:"config_id"`
		SecurityPolicyID      types.String                          `tfsdk:"security_policy_id"`
		BehavioralDDoSActions []behavioralDDoSActionDataSourceModel `tfsdk:"behavioral_ddos_actions"`
	}

	behavioralDDoSActionDataSourceModel struct {
		ProfileID     types.Int64  `tfsdk:"behavioral_ddos_profile_id"`
		Action        types.String `tfsdk:"action"`
		ProfileName   types.String `tfsdk:"profile_name"`
		Sensitivity   types.String `tfsdk:"sensitivity"`
		HostnameCount types.Int64  `tfsdk:"hostname_count"`
	}
)

var (
	_ datasource.DataSource              = &behavioralDDoSActionsDataSource{}
	_ datasource.DataSourceWithConfigure = &behavioralDDoSActionsDataSource{}
)

// NewBehavioralDDoSActionsDataSource returns a new Behavioral DDoS actions data source.
func NewBehavioralDDoSActionsDataSource() datasource.DataSource {
	return &behavioralDDoSActionsDataSource{}
}

func (d *behavioralDDoSActionsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_appsec_behavioral_ddos_actions"
}

func (d *behavioralDDoSActionsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Behavioral DDoS actions data source.",
		Attributes: map[string]schema.Attribute{
			"config_id": schema.Int64Attribute{
				Required:    true,
				Description: "Unique identifier of the security configuration.",
			},
			"security_policy_id": schema.StringAttribute{
				Required:    true,
				Description: "Unique identifier of the security policy.",
			},
			"behavioral_ddos_actions": schema.ListNestedAttribute{
				Computed:    true,
				Description: "List of Behavioral DDoS profile actions for the security policy.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"behavioral_ddos_profile_id": schema.Int64Attribute{
							Computed:    true,
							Description: "Unique identifier of the Behavioral DDoS profile.",
						},
						"action": schema.StringAttribute{
							Computed:    true,
							Description: "Action applied when the Behavioral DDoS profile is triggered.",
						},
						"profile_name": schema.StringAttribute{
							Computed:    true,
							Description: "Name of the Behavioral DDoS profile.",
						},
						"sensitivity": schema.StringAttribute{
							Computed:    true,
							Description: "Sensitivity level of the Behavioral DDoS profile.",
						},
						"hostname_count": schema.Int64Attribute{
							Computed:    true,
							Description: "Number of hostnames protected by the Behavioral DDoS profile.",
						},
					},
				},
			},
		},
	}
}

func (d *behavioralDDoSActionsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "reading behavioral DDoS actions")

	var data behavioralDDoSActionsDataSourceModel
	if resp.Diagnostics.Append(req.Config.Get(ctx, &data)...); resp.Diagnostics.HasError() {
		return
	}

	client := d.Client.GetAPPSEC()
	configID := data.ConfigID.ValueInt64()
	policyID := data.SecurityPolicyID.ValueString()

	version, err := getLatestConfigVersion(ctx, configID, client, d.Cache)
	if err != nil {
		resp.Diagnostics.AddError("getting latest config version", err.Error())
		return
	}

	actionsResp, err := client.ListBehavioralDDoSActions(ctx, appsec.ListBehavioralDDoSActionsRequest{
		ConfigID: configID,
		Version:  version,
		PolicyID: policyID,
	})
	if err != nil {
		resp.Diagnostics.AddError("listing behavioral DDoS actions", err.Error())
		return
	}

	// The collection GET only returns profileId + action. Call ListBehavioralDDoSProfiles
	// to enrich each action entry with name, sensitivity, and hostname_count.
	profilesResp, err := client.ListBehavioralDDoSProfiles(ctx, appsec.ListBehavioralDDoSProfilesRequest{
		ConfigID: configID,
		Version:  version,
	})
	if err != nil {
		resp.Diagnostics.AddError("listing behavioral DDoS profiles", err.Error())
		return
	}

	profileByID := make(map[int64]appsec.BehavioralDDoSProfileDetails)
	if profilesResp != nil {
		for _, p := range profilesResp.BehavioralDdosProfiles {
			profileByID[p.ProfileID] = p
		}
	}

	actions := make([]behavioralDDoSActionDataSourceModel, 0)
	if actionsResp != nil {
		for _, a := range actionsResp.BehavioralDdosActions {
			p := profileByID[a.ProfileID]
			actions = append(actions, behavioralDDoSActionDataSourceModel{
				ProfileID:     types.Int64Value(a.ProfileID),
				Action:        types.StringValue(a.Action),
				ProfileName:   types.StringValue(p.Name),
				Sensitivity:   types.StringValue(p.Sensitivity),
				HostnameCount: types.Int64Value(int64(len(p.Hostnames))),
			})
		}
	}
	data.BehavioralDDoSActions = actions

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
