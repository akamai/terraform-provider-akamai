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
	_ datasource.DataSource              = &connectorsDataSource{}
	_ datasource.DataSourceWithConfigure = &connectorsDataSource{}
)

type connectorsDataSource struct {
	meta.DataSource
}

type connectorsDataSourceModel struct {
	ContractID types.String     `tfsdk:"contract_id"`
	Connectors []connectorModel `tfsdk:"connectors"`
}

type connectorModel struct {
	Name      types.String `tfsdk:"name"`
	Reach     types.Int64  `tfsdk:"reach"`
	State     types.Int64  `tfsdk:"state"`
	OSVersion types.String `tfsdk:"os_version"`
	PublicIP  types.String `tfsdk:"public_ip"`
	PrivateIP types.String `tfsdk:"private_ip"`
	Type      types.Int64  `tfsdk:"type"`
	Region    types.String `tfsdk:"region"`
	UUID      types.String `tfsdk:"uuid"`
	UUIDURL   types.String `tfsdk:"uuid_url"`
}

// NewConnectorsDataSource returns a new connectors data source.
func NewConnectorsDataSource() datasource.DataSource {
	return &connectorsDataSource{}
}

func (d *connectorsDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_eaa_connectors"
}

func (d *connectorsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "List of EAA connectors.",
		Attributes: map[string]schema.Attribute{
			"contract_id": schema.StringAttribute{
				Description: "The unique identifier for the contract. Only connectors associated with this contract are returned.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(notBlank, "must not be blank"),
				},
			},
			"connectors": schema.ListNestedAttribute{
				Description: "List of connectors.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "The name of the connector.",
							Computed:    true,
						},
						"reach": schema.Int64Attribute{
							Description: "The connector's reachability, either `0` for unreachable or `1` for reachable.",
							Computed:    true,
						},
						"state": schema.Int64Attribute{
							Description: "The connector's provisioning state. Possible values are: `0` not created, `1` created, " +
								"`2` not installed, `3` not verified, `4` verified, `5` unenrolled, `6` enrolled, " +
								"`7` not configured, or `8` configured.",
							Computed: true,
						},
						"os_version": schema.StringAttribute{
							Description: "The operating system version of the connector.",
							Computed:    true,
						},
						"public_ip": schema.StringAttribute{
							Description: "The public IP address of the connector.",
							Computed:    true,
						},
						"private_ip": schema.StringAttribute{
							Description: "The private IP address of the connector.",
							Computed:    true,
						},
						"type": schema.Int64Attribute{
							Description: "The connector's deployment type, returned by the API as `agent_type`. " +
								"Possible values are: `1` for a virtual machine, `2` for IPsec, or `3` for GRE.",
							Computed: true,
						},
						"region": schema.StringAttribute{
							Description: "The region where the connector is located.",
							Computed:    true,
						},
						"uuid": schema.StringAttribute{
							Description: "The UUID of the connector.",
							Computed:    true,
						},
						"uuid_url": schema.StringAttribute{
							Description: "The connector's URL-safe identifier, used to reference it from other EAA resources.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (d *connectorsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "EAA Connectors DataSource Read")

	var config connectorsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	client := d.Client.GetEAA()

	var allConnectors []eaa.Connector
	var offset int64

	for {
		connResp, err := client.ListConnectors(ctx, eaa.ListConnectorsRequest{
			Offset:     offset,
			Limit:      maxPageSize,
			ContractID: config.ContractID.ValueString(),
		})
		if err != nil {
			resp.Diagnostics.AddError("Unable to list connectors",
				fmt.Sprintf("contract_id=%q: %s", config.ContractID.ValueString(), err.Error()))
			return
		}

		allConnectors = append(allConnectors, connResp.Connectors...)

		if connResp.Meta.Next == nil || len(connResp.Connectors) == 0 {
			break
		}

		offset += connResp.Meta.Limit
	}

	state := mapConnectorsResponseToModel(config.ContractID, allConnectors)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func mapConnectorsResponseToModel(contractID types.String, connectors []eaa.Connector) connectorsDataSourceModel {
	model := connectorsDataSourceModel{ContractID: contractID}

	model.Connectors = make([]connectorModel, 0, len(connectors))
	for _, c := range connectors {
		model.Connectors = append(model.Connectors, connectorModel{
			Name:      tf.StringValueOrNullIfEmpty(c.Name),
			Reach:     types.Int64Value(c.Reach),
			State:     types.Int64Value(c.State),
			OSVersion: tf.StringValueOrNullIfEmpty(types.StringPointerValue(c.OSVersion).ValueString()),
			PublicIP:  tf.StringValueOrNullIfEmpty(types.StringPointerValue(c.PublicIP).ValueString()),
			PrivateIP: tf.StringValueOrNullIfEmpty(types.StringPointerValue(c.PrivateIP).ValueString()),
			Type:      types.Int64Value(c.AgentType),
			Region:    tf.StringValueOrNullIfEmpty(types.StringPointerValue(c.Region).ValueString()),
			UUID:      tf.StringValueOrNullIfEmpty(c.UUID),
			UUIDURL:   tf.StringValueOrNullIfEmpty(c.UUIDURL),
		})
	}

	return model
}
