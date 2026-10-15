package eaa

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ datasource.DataSource              = &tlsCipherSuitesDataSource{}
	_ datasource.DataSourceWithConfigure = &tlsCipherSuitesDataSource{}
)

type tlsCipherSuitesDataSource struct {
	meta.DataSource
}

type tlsCipherSuitesDataSourceModel struct {
	AppUUIDURL       types.String       `tfsdk:"app_uuid_url"`
	ContractID       types.String       `tfsdk:"contract_id"`
	CipherSuites     []cipherSuiteModel `tfsdk:"cipher_suites"`
	CipherSuiteNames types.List         `tfsdk:"cipher_suite_names"`
	DefaultSuiteName types.String       `tfsdk:"default_suite_name"`
}

type cipherSuiteModel struct {
	Name         types.String `tfsdk:"name"`
	Default      types.Bool   `tfsdk:"default"`
	Selected     types.Bool   `tfsdk:"selected"`
	SSLCipher    types.String `tfsdk:"ssl_cipher"`
	SSLProtocols types.String `tfsdk:"ssl_protocols"`
	WeakCipher   types.Bool   `tfsdk:"weak_cipher"`
}

// NewTLSCipherSuitesDataSource returns a new TLS cipher suites data source.
func NewTLSCipherSuitesDataSource() datasource.DataSource {
	return &tlsCipherSuitesDataSource{}
}

func (d *tlsCipherSuitesDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "akamai_eaa_tls_cipher_suites"
}

func (d *tlsCipherSuitesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "TLS cipher suites configured on an EAA application.",
		Attributes: map[string]schema.Attribute{
			"app_uuid_url": schema.StringAttribute{
				Description: "The UUID URL of the application to get TLS cipher suites for.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(notBlank, "must not be blank"),
				},
			},
			"contract_id": schema.StringAttribute{
				Description: "The unique identifier for the contract. The application is looked up within this contract.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(notBlank, "must not be blank"),
				},
			},
			"cipher_suites": schema.ListNestedAttribute{
				Description: "The TLS cipher suites configured on the application, sorted by name.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "The name of the cipher suite.",
							Computed:    true,
						},
						"default": schema.BoolAttribute{
							Description: "Whether this is the default cipher suite.",
							Computed:    true,
						},
						"selected": schema.BoolAttribute{
							Description: "Whether this cipher suite is currently selected.",
							Computed:    true,
						},
						"ssl_cipher": schema.StringAttribute{
							Description: "The cipher algorithm name.",
							Computed:    true,
						},
						"ssl_protocols": schema.StringAttribute{
							Description: "The supported SSL/TLS protocol versions, as a single API-formatted string, for example `TLSv1.3 TLSv1.2;`.",
							Computed:    true,
						},
						"weak_cipher": schema.BoolAttribute{
							Description: "Whether this cipher is considered weak.",
							Computed:    true,
						},
					},
				},
			},
			"cipher_suite_names": schema.ListAttribute{
				Description: "The names of the cipher suites in `cipher_suites`, in the same order.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"default_suite_name": schema.StringAttribute{
				Description: "The name of the cipher suite marked as default.",
				Computed:    true,
			},
		},
	}
}

func (d *tlsCipherSuitesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	tflog.Debug(ctx, "EAA TLS Cipher Suites DataSource Read")

	var config tlsCipherSuitesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	client := d.Client.GetEAA()

	appUUIDURL, contractID := config.AppUUIDURL.ValueString(), config.ContractID.ValueString()

	app, err := client.GetApplication(ctx, eaa.GetApplicationRequest{
		AppUUIDURL: appUUIDURL,
		ContractID: contractID,
	})
	if err != nil {
		if errors.Is(err, eaa.ErrNotFound) {
			resp.Diagnostics.AddError(
				"Application Not Found",
				fmt.Sprintf("No EAA application with uuid %q exists under contract %q.", appUUIDURL, contractID),
			)
			return
		}

		resp.Diagnostics.AddError("Unable to get TLS cipher suites",
			fmt.Sprintf("Failed to retrieve TLS cipher suites for application %q (contract %q): %s", appUUIDURL, contractID, err.Error()))
		return
	}

	state, diags := mapTLSCipherSuitesResponseToModel(ctx, config.AppUUIDURL, config.ContractID, app.TLSCipherSuite)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func mapTLSCipherSuitesResponseToModel(ctx context.Context, appUUIDURL, contractID types.String, suites map[string]eaa.TLSCipherSuite) (tlsCipherSuitesDataSourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics

	model := tlsCipherSuitesDataSourceModel{
		AppUUIDURL:   appUUIDURL,
		ContractID:   contractID,
		CipherSuites: make([]cipherSuiteModel, 0, len(suites)),
	}

	// The API returns the suites as a map, so sort the names to give
	// `cipher_suites` stable indices across refreshes.
	names := make([]string, 0, len(suites))
	for name := range suites {
		names = append(names, name)
	}
	sort.Strings(names)

	var defaultSuiteName string
	for _, name := range names {
		suite := suites[name]
		if suite.Default {
			defaultSuiteName = name
		}

		model.CipherSuites = append(model.CipherSuites, cipherSuiteModel{
			Name:         types.StringValue(name),
			Default:      types.BoolValue(suite.Default),
			Selected:     types.BoolValue(suite.Selected),
			SSLCipher:    types.StringValue(suite.SSLCipher),
			SSLProtocols: types.StringValue(suite.SSLProtocols),
			WeakCipher:   types.BoolValue(suite.WeakCipher),
		})
	}
	model.DefaultSuiteName = tf.StringValueOrNullIfEmpty(defaultSuiteName)

	cipherSuiteNames, d := types.ListValueFrom(ctx, types.StringType, names)
	diags.Append(d...)
	if diags.HasError() {
		return model, diags
	}
	model.CipherSuiteNames = cipherSuiteNames

	return model, diags
}
