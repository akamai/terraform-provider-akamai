package eaa

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v11/internal/text"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/framework/modifiers"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &connectorResource{}
	_ resource.ResourceWithConfigure   = &connectorResource{}
	_ resource.ResourceWithImportState = &connectorResource{}
	_ resource.ResourceWithModifyPlan  = &connectorResource{}
)

const (
	connectorPackageAWS        = "aws"
	connectorPackageAWSClassic = "aws_classic"
	connectorStateCreated      = "created"
	connectorStateNotVerified  = "not_verified"
	// defaultNetworkInfo is the network sent when advanced_settings is omitted. It matches the API's own default.
	defaultNetworkInfo = "0.0.0.0/0"
	// connectorStatusEnabled is sent in create requests for parity with the legacy provider. The API ignores it.
	connectorStatusEnabled int64 = 1
)

// connectorPackages lists the connector package names in API order: package value n is connectorPackages[n-1].
var connectorPackages = []string{"vmware", "vbox", connectorPackageAWS, "kvm", "hyperv", "docker", connectorPackageAWSClassic, "azure", "google", "softlayer", "fujitsu_k5"}

// connectorStates lists the connector state names in API order: state value n is connectorStates[n].
var connectorStates = []string{"not_created", connectorStateCreated, "not_installed", connectorStateNotVerified, "verified",
	"unenrolled", "enrolled", "not_configured", "configured"}

// connectorNamePattern is the character set the API accepts in connector names.
var connectorNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_ -]*$`)

// connectorAWSNamePattern matches names the API rejects for aws connectors: ones starting with a digit.
var connectorAWSNamePattern = regexp.MustCompile(`^[0-9]`)

// connectorPackageID returns the API value of a package name validated by the schema. It returns 0 for unknown
// names, so callers must rely on the schema validation.
func connectorPackageID(name string) int64 {
	return int64(slices.Index(connectorPackages, name) + 1)
}

func connectorPackageName(id int64) (string, error) {
	if id < 1 || id > int64(len(connectorPackages)) {
		return "", fmt.Errorf("unsupported package value %d", id)
	}
	return connectorPackages[id-1], nil
}

func connectorStateName(id int64) (string, error) {
	if id < 0 || id >= int64(len(connectorStates)) {
		return "", fmt.Errorf("unsupported state value %d", id)
	}
	return connectorStates[id], nil
}

// isConnectorApprovable reports whether the API accepts an approval for a connector in the given state. The API
// rejects approvals in every other state, including for connectors that are already approved.
func isConnectorApprovable(state string) bool {
	return state == connectorStateCreated || state == connectorStateNotVerified
}

type connectorResource struct {
	meta.Resource
}

type connectorResourceModel struct {
	ContractID            types.String `tfsdk:"contract_id"`
	Name                  types.String `tfsdk:"name"`
	Description           types.String `tfsdk:"description"`
	DebugChannelPermitted types.Bool   `tfsdk:"debug_channel_permitted"`
	Package               types.String `tfsdk:"package"`
	Approve               types.Bool   `tfsdk:"approve"`
	State                 types.String `tfsdk:"state"`
	UUIDURL               types.String `tfsdk:"uuid_url"`
	Type                  types.Int64  `tfsdk:"type"`
	Reach                 types.Int64  `tfsdk:"reach"`
	OSVersion             types.String `tfsdk:"os_version"`
	PublicIP              types.String `tfsdk:"public_ip"`
	PrivateIP             types.String `tfsdk:"private_ip"`
	Region                types.String `tfsdk:"region"`
	DownloadURL           types.String `tfsdk:"download_url"`
	AdvancedSettings      types.List   `tfsdk:"advanced_settings"`
}

type connectorAdvancedSettingsModel struct {
	NetworkInfo types.List `tfsdk:"network_info"`
}

func (connectorAdvancedSettingsModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{"network_info": types.ListType{ElemType: types.StringType}}
}

// networkInfo returns the networks to send to the API: the configured ones, or the API default when the
// advanced_settings block is absent.
func (m connectorResourceModel) networkInfo(ctx context.Context) ([]string, diag.Diagnostics) {
	if len(m.AdvancedSettings.Elements()) == 0 {
		return []string{defaultNetworkInfo}, nil
	}
	var settings []connectorAdvancedSettingsModel
	diags := m.AdvancedSettings.ElementsAs(ctx, &settings, false)
	if diags.HasError() {
		return nil, diags
	}
	var networkInfo []string
	diags.Append(settings[0].NetworkInfo.ElementsAs(ctx, &networkInfo, false)...)
	return networkInfo, diags
}

// setNetworkInfo sets the advanced_settings block, leaving it out of state when networkInfo is empty. A block
// absent from the configuration is planned as an empty list, so state stores an empty list (not null) to avoid a diff.
func (m *connectorResourceModel) setNetworkInfo(ctx context.Context, networkInfo []string) diag.Diagnostics {
	objectType := types.ObjectType{AttrTypes: connectorAdvancedSettingsModel{}.attrTypes()}
	if len(networkInfo) == 0 {
		m.AdvancedSettings = types.ListValueMust(objectType, []attr.Value{})
		return nil
	}
	networks, diags := types.ListValueFrom(ctx, types.StringType, networkInfo)
	if diags.HasError() {
		return diags
	}
	settings, d := types.ListValueFrom(ctx, objectType, []connectorAdvancedSettingsModel{{NetworkInfo: networks}})
	diags.Append(d...)
	m.AdvancedSettings = settings
	return diags
}

// NewConnectorResource returns a new EAA connector resource.
func NewConnectorResource() resource.Resource {
	return &connectorResource{}
}

func (r *connectorResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "akamai_eaa_connector"
}

func (r *connectorResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an EAA connector.",
		Attributes: map[string]schema.Attribute{
			"contract_id": schema.StringAttribute{
				Description: "The unique identifier for the contract. The connector is managed within this contract.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(notBlank, "must not be blank"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the connector. It can contain only letters, digits, spaces, hyphens, and underscores, and must be unique. " +
					"Names of `aws` connectors can't start with a digit.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(notBlank, "must not be blank"),
					stringvalidator.RegexMatches(connectorNamePattern, "must contain only letters, digits, spaces, hyphens, and underscores"),
				},
			},
			"description": schema.StringAttribute{
				Description: "The description of the connector, up to 128 characters.",
				Optional:    true,
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 128)},
			},
			"debug_channel_permitted": schema.BoolAttribute{
				Description: "Whether Akamai support can open a debug channel to the connector. Defaults to `false`.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"package": schema.StringAttribute{
				MarkdownDescription: "The environment the connector image is built for. Possible values are `vmware`, `vbox`, `aws`, `kvm`, `hyperv`, " +
					"`docker`, `aws_classic`, `azure`, `google`, `softlayer`, or `fujitsu_k5`.\n\n" +
					"`aws_classic` is accepted only for connectors that already exist, for example imported ones; use `aws` for new connectors. " +
					"The package can't be changed after creation, except when changing `contract_id` replaces the connector.",
				Required: true,
				Validators: []validator.String{
					stringvalidator.OneOf(connectorPackages...),
				},
			},
			"approve": schema.BoolAttribute{
				MarkdownDescription: "Whether to keep the connector approved. When `true`, every apply approves the connector if it is waiting for approval " +
					"(`state` is `created` or `not_verified`); in any other state it does nothing.\n\n" +
					"A connector whose virtual machine checks in after an apply is approved on the next apply. Setting it back to `false` doesn't revoke an approval. Defaults to `false`.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
			},
			"state": schema.StringAttribute{
				Description: "The provisioning state of the connector. Possible values are `not_created`, `created`, `not_installed`, `not_verified`, " +
					"`verified`, `unenrolled`, `enrolled`, `not_configured`, or `configured`.",
				Computed: true,
			},
			"uuid_url": schema.StringAttribute{
				Description:   "The connector's URL-safe identifier, used to reference it from other EAA resources.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"type": schema.Int64Attribute{
				Description:   "The connector's deployment type: `1` for a virtual machine, `2` for IPsec, or `3` for GRE.",
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"reach": schema.Int64Attribute{
				Description: "The connector's reachability: `0` for unreachable or `1` for reachable.",
				Computed:    true,
			},
			"os_version": schema.StringAttribute{
				Description: "The operating system version of the connector. Reported after the connector's virtual machine checks in.",
				Computed:    true,
			},
			"public_ip": schema.StringAttribute{
				Description: "The public IP address of the connector. Reported after the connector's virtual machine checks in.",
				Computed:    true,
			},
			"private_ip": schema.StringAttribute{
				Description: "The private IP address of the connector. Reported after the connector's virtual machine checks in.",
				Computed:    true,
			},
			"region": schema.StringAttribute{
				Description: "The region where the connector is located. Reported after the connector's virtual machine checks in.",
				Computed:    true,
			},
			"download_url": schema.StringAttribute{
				Description: "The URL to download the connector image from. Available once the image is built, and removed after the connector checks in.",
				Computed:    true,
			},
		},
		Blocks: map[string]schema.Block{
			"advanced_settings": schema.ListNestedBlock{
				Description: "Advanced connector settings. When omitted, the connector uses the default network `0.0.0.0/0`. Removing the block from an existing connector resets it to the default.",
				Validators:  []validator.List{listvalidator.SizeAtMost(1)},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"network_info": schema.ListAttribute{
							Description: "The networks the connector can reach, in CIDR notation, for example `10.0.0.0/16`.",
							ElementType: types.StringType,
							Required:    true,
							Validators: []validator.List{
								listvalidator.SizeAtLeast(1),
								listvalidator.ValueStringsAre(cidrValidator{}),
							},
						},
					},
				},
			},
		},
	}
}

func (r *connectorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	tflog.Debug(ctx, "EAA Connector Resource Create")

	var plan connectorResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	networkInfo, diags := plan.networkInfo(ctx)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	contractID := plan.ContractID.ValueString()
	created, err := r.Client.GetEAA().CreateConnector(ctx, eaa.CreateConnectorRequest{
		ContractID: contractID,
		Body: eaa.CreateConnectorBody{
			Name:                  plan.Name.ValueString(),
			Description:           plan.Description.ValueStringPointer(),
			Status:                connectorStatusEnabled,
			AdvancedSettings:      eaa.ConnAdvancedSettings{NetworkInfo: networkInfo},
			AuthService:           true,
			DataService:           true,
			DebugChannelPermitted: plan.DebugChannelPermitted.ValueBool(),
			Package:               connectorPackageID(plan.Package.ValueString()),
		},
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create connector",
			fmt.Sprintf("Failed to create connector %q for contract %q: %s", plan.Name.ValueString(), contractID, err.Error()))
		return
	}

	// Save the identifiers before reading the connector back, so a later failure leaves a tainted resource that
	// the next apply replaces instead of an orphaned connector.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("uuid_url"), created.UUIDURL)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("contract_id"), plan.ContractID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	connector, err := r.getConnector(ctx, created.UUIDURL, contractID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read connector",
			fmt.Sprintf("Connector %q was created for contract %q, but reading it back failed: %s. "+
				"It is marked as tainted and will be replaced on the next apply.", created.UUIDURL, contractID, err.Error()))
		return
	}
	data, diags := mapConnectorToModel(ctx, connector, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	const taintedNote = "It is marked as tainted and will be replaced on the next apply."
	data, diags = r.approveIfPending(ctx, data, taintedNote, taintedNote)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *connectorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	tflog.Debug(ctx, "EAA Connector Resource Read")

	var state connectorResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	uuidURL, contractID := state.UUIDURL.ValueString(), state.ContractID.ValueString()
	connector, err := r.getConnector(ctx, uuidURL, contractID)
	if errors.Is(err, eaa.ErrNotFound) {
		resp.Diagnostics.AddWarning("Connector not found",
			fmt.Sprintf("The API did not find connector %q in contract %q (%s), so it has been removed from state. "+
				"If it still exists, for example after changing account_key, import it instead of creating it again.",
				uuidURL, contractID, err.Error()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read connector",
			fmt.Sprintf("Failed to read connector %q for contract %q: %s", uuidURL, contractID, err.Error()))
		return
	}

	data, diags := mapConnectorToModel(ctx, connector, state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *connectorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	tflog.Debug(ctx, "EAA Connector Resource Update")

	var plan, state connectorResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	uuidURL, contractID := state.UUIDURL.ValueString(), state.ContractID.ValueString()
	if connectorSettingsChanged(plan, state) {
		networkInfo, diags := plan.networkInfo(ctx)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		if _, err := r.Client.GetEAA().UpdateConnector(ctx, eaa.UpdateConnectorRequest{
			ConnectorUUIDURL: uuidURL,
			ContractID:       contractID,
			Body: eaa.UpdateConnectorBody{
				Name:                  plan.Name.ValueString(),
				Description:           plan.Description.ValueStringPointer(),
				AdvancedSettings:      eaa.ConnAdvancedSettings{NetworkInfo: networkInfo},
				DebugChannelPermitted: plan.DebugChannelPermitted.ValueBool(),
				Package:               connectorPackageID(plan.Package.ValueString()),
				UUIDURL:               uuidURL,
			},
		}); err != nil {
			resp.Diagnostics.AddError("Unable to update connector",
				fmt.Sprintf("Failed to update connector %q for contract %q: %s", uuidURL, contractID, err.Error()))
			return
		}
	}

	connector, err := r.getConnector(ctx, uuidURL, contractID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read connector",
			fmt.Sprintf("Connector %q for contract %q was updated, but reading it back failed: %s. "+
				"The next refresh reads the updated connector.", uuidURL, contractID, err.Error()))
		return
	}
	data, diags := mapConnectorToModel(ctx, connector, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Save the state even if the approval fails, so a successful settings update is recorded. If the approval call
	// failed, the connector is still waiting for approval and the next apply retries it. If only the read after a
	// successful approval failed, the next refresh reads the approved connector.
	data, diags = r.approveIfPending(ctx, data, "The next apply retries the approval.", "The next refresh reads the approved connector.")
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *connectorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	tflog.Debug(ctx, "EAA Connector Resource Delete")

	var state connectorResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	uuidURL, contractID := state.UUIDURL.ValueString(), state.ContractID.ValueString()
	err := r.Client.GetEAA().DeleteConnector(ctx, eaa.DeleteConnectorRequest{
		ConnectorUUIDURL: uuidURL,
		ContractID:       contractID,
	})
	// A connector deleted outside Terraform is normally dropped by Read before Delete runs. The API currently
	// answers 400 rather than 404 for a missing connector, so only a 404 is treated as already deleted.
	if errors.Is(err, eaa.ErrNotFound) {
		tflog.Debug(ctx, "EAA connector already deleted", map[string]any{"uuid_url": uuidURL})
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete connector",
			fmt.Sprintf("Failed to delete connector %q for contract %q: %s", uuidURL, contractID, err.Error()))
	}
}

func (r *connectorResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if modifiers.IsDelete(req) {
		return
	}

	var plan connectorResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if modifiers.IsCreate(req) {
		validateNewConnectorPackage(plan, resp)
		validateConnectorName(plan, resp)
		return
	}

	var state connectorResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A contract_id change, including one not known yet, forces a replacement (RequiresReplace), so the package
	// must be valid for a new connector and may change along with it.
	if !plan.ContractID.Equal(state.ContractID) {
		validateNewConnectorPackage(plan, resp)
		validateConnectorName(plan, resp)
		return
	}

	// An unknown package is checked when Terraform plans the resource again at apply, once the package is known.
	if tf.IsKnown(plan.Package) && !plan.Package.Equal(state.Package) {
		resp.Diagnostics.AddAttributeError(path.Root("package"), "Update not Supported", "updating field `package` is not possible")
		return
	}

	// Only a name change is checked, so existing connectors with such names, for example imported ones, keep working.
	if !plan.Name.Equal(state.Name) {
		validateConnectorName(plan, resp)
	}

	if tf.IsKnown(plan.Approve) && plan.Approve.ValueBool() && isConnectorApprovable(state.State.ValueString()) {
		// The apply approves the connector. Mark everything the API may change along with it as unknown: on a
		// plan with no configuration change the framework keeps the prior values, and Terraform would reject
		// different values after apply. uuid_url and type never change, so they keep UseStateForUnknown.
		for _, attribute := range []string{"state", "os_version", "public_ip", "private_ip", "region", "download_url"} {
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(attribute), types.StringUnknown())...)
		}
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("reach"), types.Int64Unknown())...)
	}
}

// validateNewConnectorPackage rejects packages the API no longer accepts for new connectors.
func validateNewConnectorPackage(plan connectorResourceModel, resp *resource.ModifyPlanResponse) {
	if plan.Package.ValueString() == connectorPackageAWSClassic {
		resp.Diagnostics.AddAttributeError(path.Root("package"), "Unsupported package",
			`"aws_classic" is no longer supported for new connectors, please use "aws" instead`)
	}
}

// validateConnectorName rejects names the API doesn't accept for the planned package. Unknown values are left to
// the API.
func validateConnectorName(plan connectorResourceModel, resp *resource.ModifyPlanResponse) {
	if plan.Package.ValueString() == connectorPackageAWS && connectorAWSNamePattern.MatchString(plan.Name.ValueString()) {
		resp.Diagnostics.AddAttributeError(path.Root("name"), "Invalid Attribute Value",
			fmt.Sprintf("names of %q connectors can't start with a digit, got: %q", connectorPackageAWS, plan.Name.ValueString()))
	}
}

// connectorSettingsChanged reports whether the plan changes any setting sent in an update request.
func connectorSettingsChanged(plan, state connectorResourceModel) bool {
	return !plan.Name.Equal(state.Name) ||
		!plan.Description.Equal(state.Description) ||
		!plan.DebugChannelPermitted.Equal(state.DebugChannelPermitted) ||
		!plan.AdvancedSettings.Equal(state.AdvancedSettings)
}

// ImportState imports a connector by `uuid_url,contract_id`.
func (r *connectorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tflog.Debug(ctx, "EAA Connector Resource ImportState")

	parts, err := text.ImportIDSplitter("uuid_url,contract_id").AcceptLen(2).Split(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Incorrect Import ID", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("uuid_url"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("contract_id"), parts[1])...)
	// The API has no notion of approve; start from the schema default.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("approve"), false)...)
}

func (r *connectorResource) getConnector(ctx context.Context, uuidURL, contractID string) (*eaa.Connector, error) {
	return r.Client.GetEAA().GetConnector(ctx, eaa.GetConnectorRequest{
		ConnectorUUIDURL: uuidURL,
		ContractID:       contractID,
	})
}

// approveIfPending approves the connector when approve is set and the API accepts an approval in the connector's
// current state, and returns the connector as read after the approval. Otherwise, or on error, it returns data
// unchanged. approveFailureNote and readFailureNote tell the user what a failed approval, or a failed read after a
// successful approval, means for the caller's flow.
func (r *connectorResource) approveIfPending(ctx context.Context, data connectorResourceModel, approveFailureNote, readFailureNote string) (connectorResourceModel, diag.Diagnostics) {
	if !data.Approve.ValueBool() || !isConnectorApprovable(data.State.ValueString()) {
		return data, nil
	}

	var diags diag.Diagnostics
	uuidURL, contractID := data.UUIDURL.ValueString(), data.ContractID.ValueString()
	if _, err := r.Client.GetEAA().ApproveConnector(ctx, eaa.ApproveConnectorRequest{
		ConnectorUUIDURL: uuidURL,
		ContractID:       contractID,
	}); err != nil {
		diags.AddError("Unable to approve connector",
			fmt.Sprintf("Failed to approve connector %q for contract %q: %s. %s", uuidURL, contractID, err.Error(), approveFailureNote))
		return data, diags
	}

	connector, err := r.getConnector(ctx, uuidURL, contractID)
	if err != nil {
		diags.AddError("Unable to read connector",
			fmt.Sprintf("Connector %q for contract %q was approved, but reading it back failed: %s. %s", uuidURL, contractID, err.Error(), readFailureNote))
		return data, diags
	}
	return mapConnectorToModel(ctx, connector, data)
}

// mapConnectorToModel maps a connector returned by the API to the resource model. The API never returns
// contract_id or approve, so they are taken from prior. On error it returns prior unchanged.
func mapConnectorToModel(ctx context.Context, c *eaa.Connector, prior connectorResourceModel) (connectorResourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	packageName, err := connectorPackageName(c.Package)
	if err != nil {
		// package is required in the configuration, so a connector with an unknown package can't be managed.
		diags.AddError("Unsupported connector value", fmt.Sprintf("Connector %q has an %s. "+
			"Upgrade the provider to manage this connector.", c.UUIDURL, err))
		return prior, diags
	}
	// state is informational, so a state added to the API later only leaves it empty instead of failing every refresh.
	state := types.StringNull()
	if stateName, err := connectorStateName(c.State); err != nil {
		diags.AddWarning("Unsupported connector value", fmt.Sprintf("Connector %q has an %s, so its state is left empty "+
			"and it is never approved. Upgrade the provider to get the state name.", c.UUIDURL, err))
	} else {
		state = types.StringValue(stateName)
	}

	data := connectorResourceModel{
		ContractID:            prior.ContractID,
		Name:                  types.StringValue(c.Name),
		Description:           tf.StringValueOrNullIfEmpty(types.StringPointerValue(c.Description).ValueString()),
		DebugChannelPermitted: types.BoolValue(c.DebugChannelPermitted),
		Package:               types.StringValue(packageName),
		Approve:               prior.Approve,
		State:                 state,
		UUIDURL:               types.StringValue(c.UUIDURL),
		Type:                  types.Int64Value(c.AgentType),
		Reach:                 types.Int64Value(c.Reach),
		OSVersion:             tf.StringValueOrNullIfEmpty(types.StringPointerValue(c.OSVersion).ValueString()),
		PublicIP:              tf.StringValueOrNullIfEmpty(types.StringPointerValue(c.PublicIP).ValueString()),
		PrivateIP:             tf.StringValueOrNullIfEmpty(types.StringPointerValue(c.PrivateIP).ValueString()),
		Region:                tf.StringValueOrNullIfEmpty(types.StringPointerValue(c.Region).ValueString()),
		DownloadURL:           tf.StringValueOrNullIfEmpty(types.StringPointerValue(c.DownloadURL).ValueString()),
	}

	// The API assigns the default network to connectors created without advanced settings. Keep the block out of
	// state in that case unless it was configured, so omitting it doesn't show up as drift. prior has no block
	// after import (null) and when it isn't configured (empty list).
	networkInfo := c.AdvancedSettings.NetworkInfo
	if len(prior.AdvancedSettings.Elements()) == 0 && slices.Equal(networkInfo, []string{defaultNetworkInfo}) {
		networkInfo = nil
	}
	if d := data.setNetworkInfo(ctx, networkInfo); d.HasError() {
		diags.Append(d...)
		return prior, diags
	}
	return data, diags
}
