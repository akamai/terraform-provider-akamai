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
	behavioralDDoSActionDataSource struct {
		meta.DataSource
	}

	behavioralDDoSActionDSModel struct {
		ConfigID                types.Int64  `tfsdk:"config_id"`
		SecurityPolicyID        types.String `tfsdk:"security_policy_id"`
		BehavioralDDoSProfileID types.Int64  `tfsdk:"behavioral_ddos_profile_id"`
		Action                  types.String `tfsdk:"action"`
		ProfileName             types.String `tfsdk:"profile_name"`
		Sensitivity             types.String `tfsdk:"sensitivity"`
		HostnameCount           types.Int64  `tfsdk:"hostname_count"`
	}
)

var (
	_ datasource.DataSource              = &behavioralDDoSActionDataSource{}
	_ datasource.DataSourceWithConfigure = &behavioralDDoSActionDataSource{}
)

// NewBehavioralDDoSActionDataSource returns a new Behavioral DDoS single-profile action data source.
func NewBehavioralDDoSActionDataSource() datasource.DataSource {
	return &behavioralDDoSActionDataSource{}
}

func (d *behavioralDDoSActionDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_appsec_behavioral_ddos_action"
}

func (d *behavioralDDoSActionDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Behavioral DDoS action data source.",
		Attributes: map[string]schema.Attribute{
			"config_id": schema.Int64Attribute{
				Required:    true,
				Description: "Unique identifier of the security configuration.",
			},
			"security_policy_id": schema.StringAttribute{
				Required:    true,
				Description: "Unique identifier of the security policy.",
			},
			"behavioral_ddos_profile_id": schema.Int64Attribute{
				Required:    true,
				Description: "Unique identifier of the Behavioral DDoS profile for which to return action information.",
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
				Description: "Sensitivity level of the Behavioral DDoS profile (CONSERVATIVE, MODERATE, STRICT).",
			},
			"hostname_count": schema.Int64Attribute{
				Computed:    true,
				Description: "Number of hostnames the Behavioral DDoS profile applies to.",
			},
		},
	}
}

func (d *behavioralDDoSActionDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "reading behavioral DDoS action")

	var data behavioralDDoSActionDSModel
	if resp.Diagnostics.Append(req.Config.Get(ctx, &data)...); resp.Diagnostics.HasError() {
		return
	}

	client := d.Client.GetAPPSEC()
	configID := data.ConfigID.ValueInt64()
	policyID := data.SecurityPolicyID.ValueString()
	profileID := data.BehavioralDDoSProfileID.ValueInt64()

	version, err := getLatestConfigVersion(ctx, configID, client, d.Cache)
	if err != nil {
		resp.Diagnostics.AddError("getting latest config version", err.Error())
		return
	}

	actionResp, err := client.GetBehavioralDDoSAction(ctx, appsec.GetBehavioralDDoSActionRequest{
		ConfigID:  configID,
		Version:   version,
		PolicyID:  policyID,
		ProfileID: profileID,
	})
	if err != nil {
		resp.Diagnostics.AddError("calling 'GetBehavioralDDoSAction'", err.Error())
		return
	}

	data.Action = types.StringValue(actionResp.Action)

	profileResp, err := client.GetBehavioralDDoSProfile(ctx, appsec.GetBehavioralDDoSProfileRequest{
		ConfigID:  configID,
		Version:   version,
		ProfileID: profileID,
	})
	if err != nil {
		resp.Diagnostics.AddError("reading behavioral DDoS profile", err.Error())
		return
	}

	data.ProfileName = types.StringValue(profileResp.Name)
	data.Sensitivity = types.StringValue(profileResp.Sensitivity)
	data.HostnameCount = types.Int64Value(int64(len(profileResp.Hostnames)))

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
