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
	behavioralDDoSProfilesDataSource struct {
		meta.DataSource
	}

	behavioralDDoSProfilesDataSourceModel struct {
		ConfigID               types.Int64                    `tfsdk:"config_id"`
		BehavioralDDoSProfiles []behavioralDDoSProfileDSModel `tfsdk:"behavioral_ddos_profiles"`
	}
)

var (
	_ datasource.DataSource              = &behavioralDDoSProfilesDataSource{}
	_ datasource.DataSourceWithConfigure = &behavioralDDoSProfilesDataSource{}
)

// NewBehavioralDDoSProfilesDataSource returns a new Behavioral DDoS profiles data source.
func NewBehavioralDDoSProfilesDataSource() datasource.DataSource {
	return &behavioralDDoSProfilesDataSource{}
}

func (d *behavioralDDoSProfilesDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_appsec_behavioral_ddos_profiles"
}

func (d *behavioralDDoSProfilesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Behavioral DDoS profiles data source.",
		Attributes: map[string]schema.Attribute{
			"config_id": schema.Int64Attribute{
				Required:    true,
				Description: "Unique identifier of the security configuration.",
			},
			"behavioral_ddos_profiles": schema.ListNestedAttribute{
				Computed:    true,
				Description: "List of Behavioral DDoS profiles with full details.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: behavioralDDoSProfileDSAttributes(false),
				},
			},
		},
	}
}

func (d *behavioralDDoSProfilesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "reading behavioral DDoS profiles")

	var data behavioralDDoSProfilesDataSourceModel
	if resp.Diagnostics.Append(req.Config.Get(ctx, &data)...); resp.Diagnostics.HasError() {
		return
	}

	client := d.Client.GetAPPSEC()
	configID := data.ConfigID.ValueInt64()

	version, err := getLatestConfigVersion(ctx, configID, client, d.Cache)
	if err != nil {
		resp.Diagnostics.AddError("getting latest config version", err.Error())
		return
	}

	profilesResp, err := client.ListBehavioralDDoSProfiles(ctx, appsec.ListBehavioralDDoSProfilesRequest{
		ConfigID: configID,
		Version:  version,
	})
	if err != nil {
		resp.Diagnostics.AddError("listing behavioral DDoS profiles", err.Error())
		return
	}

	profiles := make([]behavioralDDoSProfileDSModel, 0, len(profilesResp.BehavioralDdosProfiles))
	for i := range profilesResp.BehavioralDdosProfiles {
		model, diags := createBehavioralDDoSProfileModel(ctx, configID, &profilesResp.BehavioralDdosProfiles[i])
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		profiles = append(profiles, model)
	}
	data.BehavioralDDoSProfiles = profiles

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
