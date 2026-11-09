package eaa

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/internal/text"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/date"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/framework/modifiers"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/ptr"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf/validators"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &customAppCertificateResource{}
	_ resource.ResourceWithConfigure   = &customAppCertificateResource{}
	_ resource.ResourceWithImportState = &customAppCertificateResource{}
	_ resource.ResourceWithModifyPlan  = &customAppCertificateResource{}
)

type customAppCertificateResource struct {
	meta.Resource
}

type customAppCertificateResourceModel struct {
	ContractID             types.String `tfsdk:"contract_id"`
	Name                   types.String `tfsdk:"name"`
	Cert                   types.String `tfsdk:"cert"`
	PrivateKey             types.String `tfsdk:"private_key"`
	Password               types.String `tfsdk:"password"`
	UUIDURL                types.String `tfsdk:"uuid_url"`
	CN                     types.String `tfsdk:"cn"`
	Subject                types.String `tfsdk:"subject"`
	Issuer                 types.String `tfsdk:"issuer"`
	IssuedAt               types.String `tfsdk:"issued_at"`
	ExpiredAt              types.String `tfsdk:"expired_at"`
	DaysLeft               types.String `tfsdk:"days_left"`
	Status                 types.String `tfsdk:"status"`
	AppCount               types.String `tfsdk:"app_count"`
	DirCount               types.String `tfsdk:"dir_count"`
	CertType               types.String `tfsdk:"cert_type"`
	CreatedAt              types.String `tfsdk:"created_at"`
	ModifiedAt             types.String `tfsdk:"modified_at"`
	Apps                   types.List   `tfsdk:"apps"`
	IDPs                   types.List   `tfsdk:"idps"`
	CertIDPs               types.List   `tfsdk:"cert_idps"`
	ClientCertIDPs         types.List   `tfsdk:"client_cert_idps"`
	SAMLCertIDPs           types.List   `tfsdk:"saml_cert_idps"`
	SAMLCustomSignCertIDPs types.List   `tfsdk:"saml_custom_sign_cert_idps"`
	DeployStatus           types.List   `tfsdk:"deploy_status"`
}

// certDeployStatusModel is the deployment status of a certificate on one POP.
type certDeployStatusModel struct {
	LogicalPopID types.String `tfsdk:"logical_pop_id"`
	PopName      types.String `tfsdk:"pop_name"`
	Status       types.Int64  `tfsdk:"status"`
}

var certDeployStatusObjectType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"logical_pop_id": types.StringType,
	"pop_name":       types.StringType,
	"status":         types.Int64Type,
}}

// noSurroundingWhitespace matches values that neither start nor end with whitespace. The API strips it from the name
// on create, which would make the stored name differ from the configured one.
var noSurroundingWhitespace = regexp.MustCompile(`^\S(.*\S)?$`)

// NewCustomAppCertificateResource returns a new EAA custom app certificate resource.
func NewCustomAppCertificateResource() resource.Resource {
	return &customAppCertificateResource{}
}

func (r *customAppCertificateResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "akamai_eaa_custom_app_certificate"
}

func (r *customAppCertificateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an EAA custom app certificate, a server certificate with its private key that applications and identity providers present to users.",
		Attributes: map[string]schema.Attribute{
			"contract_id": schema.StringAttribute{
				Description: "The unique identifier for the contract. The certificate is managed within this contract.",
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
				Description: "The name of the certificate.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(notBlank, "must not be blank"),
					stringvalidator.RegexMatches(noSurroundingWhitespace, "must not have leading or trailing whitespace"),
				},
			},
			"cert": schema.StringAttribute{
				Description: "The PEM-encoded certificate content, optionally followed by its chain. Use `file()` to read it from disk.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(validators.ToolchainPEMRegex,
						fmt.Sprintf("must be in PEM format: '%s'", validators.ToolchainPEMRegex)),
				},
			},
			"private_key": schema.StringAttribute{
				Description: "The PEM-encoded private key of the certificate. Required to create the certificate and to apply any change to it. " +
					"The API doesn't return it, so after an import leave it unset until you rotate the certificate together with `cert`.",
				Optional:   true,
				Sensitive:  true,
				Validators: []validator.String{pemPrivateKeyValidator{}},
			},
			"password": schema.StringAttribute{
				Description: "The password that decrypts `private_key` when the key is encrypted. Defaults to an empty string. " +
					"The API doesn't return the value, so after an import leave it unset until you rotate the certificate together with `cert` and `private_key`.",
				Optional:  true,
				Computed:  true,
				Sensitive: true,
				Default:   stringdefault.StaticString(""),
			},
			"uuid_url": schema.StringAttribute{
				Description:   "The UUID URL of the certificate.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"cn": schema.StringAttribute{
				Description: "The common name of the certificate subject.",
				Computed:    true,
			},
			"subject": schema.StringAttribute{
				Description: "The distinguished name of the certificate subject.",
				Computed:    true,
			},
			"issuer": schema.StringAttribute{
				Description: "The distinguished name of the certificate issuer.",
				Computed:    true,
			},
			"issued_at": schema.StringAttribute{
				Description: "The date and time the certificate was issued, in RFC 3339 format.",
				Computed:    true,
			},
			"expired_at": schema.StringAttribute{
				Description: "The date and time the certificate expires, in RFC 3339 format.",
				Computed:    true,
			},
			"days_left": schema.StringAttribute{
				Description: "The number of days until the certificate expires.",
				Computed:    true,
			},
			"status": schema.StringAttribute{
				Description: "The administrative status of the certificate, as a numeric code.",
				Computed:    true,
			},
			"app_count": schema.StringAttribute{
				Description: "The number of applications and identity providers that use the certificate.",
				Computed:    true,
			},
			"dir_count": schema.StringAttribute{
				Description: "The number of directories that use the certificate to verify their server's TLS certificate.",
				Computed:    true,
			},
			"cert_type": schema.StringAttribute{
				Description:   "The certificate type. Always `1` for a custom app certificate.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_at": schema.StringAttribute{
				Description:   "The date and time the certificate was created, in RFC 3339 format.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"modified_at": schema.StringAttribute{
				Description: "The date and time the certificate was last modified, in RFC 3339 format.",
				Computed:    true,
			},
			"apps": certAssociationsAttribute("The applications that use the certificate as their server certificate. " +
				"Applications that use it only to verify the origin server's TLS certificate aren't listed, but are counted in `app_count`."),
			"idps": certAssociationsAttribute("The identity providers that use the certificate in any role. " +
				"This is the combination of `cert_idps`, `client_cert_idps`, `saml_cert_idps`, and `saml_custom_sign_cert_idps`."),
			"cert_idps":                  certAssociationsAttribute("The identity providers that use the certificate as their login server certificate."),
			"client_cert_idps":           certAssociationsAttribute("The identity providers that use the certificate as their client certificate."),
			"saml_cert_idps":             certAssociationsAttribute("The identity providers that use the certificate as their SAML certificate."),
			"saml_custom_sign_cert_idps": certAssociationsAttribute("The identity providers that use the certificate as their SAML custom signing certificate."),
			"deploy_status": schema.ListNestedAttribute{
				Description: "The deployment status of the certificate on each POP that serves it, from its most recent deployment. " +
					"Deployment runs in the background and can take a moment to start, so right after an apply this can still " +
					"show the result of the previous deployment; refresh the state to follow the new one. Empty when the " +
					"certificate has never been deployed. Null when the API doesn't report the status or reading it failed.",
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"logical_pop_id": schema.StringAttribute{
							Description: "The UUID URL of the logical POP. Null when the logical POP was removed.",
							Computed:    true,
						},
						"pop_name": schema.StringAttribute{
							Description: "The region of the POP. Null when the logical POP was removed.",
							Computed:    true,
						},
						"status": schema.Int64Attribute{
							Description: "The deployment status on the POP: `1` (in progress), `2` (completed), or `3` (failed).",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

// ModifyPlan requires private_key whenever the certificate is created or changed. The API needs the key for both but
// never returns it, so an imported certificate can be managed without the key until its next change. It plans no
// change when only the whitespace around cert differs from state, and warns when an update keeps the same cert, which
// the API rejects.
func (r *customAppCertificateResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	isUpdate := modifiers.IsUpdate(req)
	changed := modifiers.IsCreate(req) || (isUpdate && !req.Plan.Raw.Equal(req.State.Raw))
	if !changed {
		return
	}

	var plan, state customAppCertificateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if isUpdate {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	if isUpdate {
		if onlyCertWhitespaceChanged(plan, state) {
			// Terraform accepts the prior value in place of the configured one. Planning the whole prior state also
			// keeps the computed attributes known, so the plan is empty.
			resp.Plan.Raw = req.State.Raw
			return
		}
		resp.Diagnostics.Append(unchangedCertWarning(plan, state)...)
	}
	if !plan.PrivateKey.IsNull() {
		return
	}
	resp.Diagnostics.AddAttributeError(path.Root("private_key"), "Missing private key",
		"`private_key` is required to create or update a custom app certificate.")
}

// unchangedCertWarning warns when an update changes name, password or private_key but keeps the same cert. The API
// compares the cert exactly against every stored certificate, itself included, so it rejects such an update. A
// contract_id change replaces the certificate instead, so it isn't affected.
func unchangedCertWarning(plan, state customAppCertificateResourceModel) diag.Diagnostics {
	if !plan.ContractID.Equal(state.ContractID) || !tf.IsKnown(plan.Cert) ||
		strings.TrimSpace(plan.Cert.ValueString()) != strings.TrimSpace(state.Cert.ValueString()) {
		return nil
	}

	for _, attr := range []struct{ plan, state types.String }{
		{plan.Name, state.Name},
		{plan.Password, state.Password},
		{plan.PrivateKey, state.PrivateKey},
	} {
		if tf.IsKnown(attr.plan) && !attr.plan.Equal(attr.state) {
			var diags diag.Diagnostics
			diags.AddWarning("Certificate Unchanged",
				"Changing `name`, `password` or `private_key` requires a new `cert`. The API rejects updates that keep the same certificate.")
			return diags
		}
	}
	return nil
}

// onlyCertWhitespaceChanged reports whether plan differs from state in nothing but the whitespace around cert. The
// API strips that whitespace on create, so an imported certificate read with file() differs from its configuration
// only by a trailing newline. That change needs neither the private key nor an API call: the API compares the cert
// exactly against every stored certificate, itself included, so sending the stripped value fails as a duplicate.
// A cert unknown at plan time counts as changed; when it turns out to differ only by whitespace, the plan made again
// at apply is empty, which Terraform accepts.
func onlyCertWhitespaceChanged(plan, state customAppCertificateResourceModel) bool {
	return plan.ContractID.Equal(state.ContractID) &&
		plan.Name.Equal(state.Name) &&
		plan.Password.Equal(state.Password) &&
		plan.PrivateKey.Equal(state.PrivateKey) &&
		tf.IsKnown(plan.Cert) &&
		strings.TrimSpace(plan.Cert.ValueString()) == strings.TrimSpace(state.Cert.ValueString())
}

func (r *customAppCertificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	tflog.Debug(ctx, "EAA Custom App Certificate Resource Create")

	var plan customAppCertificateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	contractID := plan.ContractID.ValueString()
	created, err := r.Client.GetEAA().CreateCertificate(ctx, eaa.CreateCertificateRequest{
		ContractID: contractID,
		Body: eaa.CreateCertificateBody{
			CertType:   eaa.CertTypeAppInt,
			Name:       plan.Name.ValueString(),
			Cert:       plan.Cert.ValueString(),
			PrivateKey: plan.PrivateKey.ValueString(),
			Password:   ptr.To(plan.Password.ValueString()),
		},
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create custom app certificate",
			fmt.Sprintf("Failed to create custom app certificate %q for contract %q: %s", plan.Name.ValueString(), contractID, err.Error()))
		return
	}

	// Save the identifiers before reading the certificate back, so a failed read leaves a tainted resource that
	// the next apply replaces instead of an orphaned certificate.
	plan.UUIDURL = types.StringValue(created.UUIDURL)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("uuid_url"), plan.UUIDURL)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("contract_id"), plan.ContractID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	cert, err := r.getCustomAppCertificate(ctx, created.UUIDURL, contractID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read custom app certificate",
			fmt.Sprintf("Custom app certificate %q was created for contract %q, but reading it back failed: %s. "+
				"It is marked as tainted and will be replaced on the next apply.", created.UUIDURL, contractID, err.Error()))
		return
	}

	data, diags := mapCustomAppCertificateToModel(ctx, cert, plan)
	resp.Diagnostics.Append(diags...)
	data.DeployStatus, diags = r.readDeployStatus(ctx, cert, contractID, types.ListNull(certDeployStatusObjectType))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *customAppCertificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	tflog.Debug(ctx, "EAA Custom App Certificate Resource Read")

	var state customAppCertificateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	uuidURL, contractID := state.UUIDURL.ValueString(), state.ContractID.ValueString()
	cert, err := r.getCustomAppCertificate(ctx, uuidURL, contractID)
	if errors.Is(err, eaa.ErrNotFound) {
		resp.Diagnostics.AddWarning("Custom app certificate not found",
			fmt.Sprintf("The API did not find custom app certificate %q in contract %q (%s), so it has been removed from state. "+
				"If it still exists, for example after changing account_key, import it instead of creating it again.",
				uuidURL, contractID, err.Error()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read custom app certificate",
			fmt.Sprintf("Failed to read custom app certificate %q for contract %q: %s", uuidURL, contractID, err.Error()))
		return
	}

	data, diags := mapCustomAppCertificateToModel(ctx, cert, state)
	resp.Diagnostics.Append(diags...)
	data.DeployStatus, diags = r.readDeployStatus(ctx, cert, contractID, state.DeployStatus)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *customAppCertificateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	tflog.Debug(ctx, "EAA Custom App Certificate Resource Update")

	var plan, state customAppCertificateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	uuidURL, contractID := state.UUIDURL.ValueString(), state.ContractID.ValueString()
	_, err := r.Client.GetEAA().UpdateCertificate(ctx, eaa.UpdateCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
		Body: eaa.UpdateCertificateBody{
			CertType:   eaa.CertTypeAppInt,
			Name:       plan.Name.ValueString(),
			Cert:       plan.Cert.ValueString(),
			PrivateKey: plan.PrivateKey.ValueString(),
			Password:   ptr.To(plan.Password.ValueString()),
		},
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to update custom app certificate",
			fmt.Sprintf("Failed to update custom app certificate %q for contract %q: %s", uuidURL, contractID, err.Error()))
		return
	}

	// The update is already applied, so a failed deployment only produces warnings.
	deployed, deployErr := r.deployIfAssociated(ctx, uuidURL, contractID, plan.Name.ValueString())
	if deployErr != nil {
		tflog.Warn(ctx, "Automatic deployment of the custom app certificate failed",
			map[string]any{"uuid_url": uuidURL, "contract_id": contractID, "error": deployErr.Error()})
	}

	cert, err := r.getCustomAppCertificate(ctx, uuidURL, contractID)
	if err != nil {
		// State starts from the prior values. Save the ones just sent, so the next refresh doesn't pair the new
		// cert with the old private_key and plan an update the API rejects as a duplicate.
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), plan.Name)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("cert"), plan.Cert)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("private_key"), plan.PrivateKey)...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("password"), plan.Password)...)
		// The update may have started a deployment, so the prior status is out of date.
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("deploy_status"), types.ListNull(certDeployStatusObjectType))...)
		if deployErr != nil {
			resp.Diagnostics.AddWarning("Automatic deployment of custom app certificate failed",
				fmt.Sprintf("Custom app certificate %q was updated, but deploying it failed: %s. "+
					"Re-deploy the applications and identity providers that use it for the new certificate to take effect.",
					uuidURL, strings.TrimSuffix(deployErr.Error(), ".")))
		}
		resp.Diagnostics.AddError("Unable to read custom app certificate",
			fmt.Sprintf("Custom app certificate %q for contract %q was updated, but reading it back failed: %s. "+
				"The new values are saved; the next refresh reads the rest.", uuidURL, contractID, err.Error()))
		return
	}

	if !deployed {
		resp.Diagnostics.Append(redeployWarnings(cert, deployErr)...)
	}
	data, diags := mapCustomAppCertificateToModel(ctx, cert, plan)
	resp.Diagnostics.Append(diags...)
	// Read the status after the deployment started; the one in state describes the previous certificate.
	data.DeployStatus, diags = r.readDeployStatus(ctx, cert, contractID, types.ListNull(certDeployStatusObjectType))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// deployIfAssociated deploys the certificate when an application or identity provider uses it as its server
// certificate, and reports whether a deployment was started. Tenants without decoupled certificate deployment can't
// deploy a certificate; their applications and identity providers are re-deployed instead.
func (r *customAppCertificateResource) deployIfAssociated(ctx context.Context, uuidURL, contractID, name string) (bool, error) {
	cert, err := r.findThinCertificate(ctx, uuidURL, contractID, name)
	if err != nil {
		return false, err
	}
	if cert.Associated == nil || !*cert.Associated {
		return false, nil
	}

	err = r.Client.GetEAA().DeployCertificate(ctx, eaa.DeployCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
	})
	if errors.Is(err, eaa.ErrCertDeploymentNotEnabled) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// findThinCertificate finds the certificate in the thin certificate list, the only API that reports whether the
// certificate is in use and how its deployment went. The API's search matches names and common names by substring,
// so the certificate is picked out of the results by its UUID URL.
func (r *customAppCertificateResource) findThinCertificate(ctx context.Context, uuidURL, contractID, name string) (*eaa.ThinCertificateResponse, error) {
	client := r.Client.GetEAA()

	var offset int64
	for {
		page, err := client.ListThinCertificates(ctx, eaa.ListThinCertificatesRequest{
			ContractID: contractID,
			CertType:   eaa.CertTypeAppInt,
			Search:     name,
			Limit:      maxPageSize,
			Offset:     offset,
		})
		if err != nil {
			return nil, err
		}

		for i := range page.Objects {
			if page.Objects[i].UUIDURL == uuidURL {
				return &page.Objects[i], nil
			}
		}

		if page.Meta.Next == nil || len(page.Objects) == 0 {
			return nil, fmt.Errorf("certificate %q not found when searching certificates by name %q", uuidURL, name)
		}
		offset += page.Meta.Limit
	}
}

// readDeployStatus reads the deployment status of cert. The certificate itself was already read, so failing to read
// its status only produces a warning and returns fallback instead.
func (r *customAppCertificateResource) readDeployStatus(ctx context.Context, cert *eaa.CertificateResponse, contractID string, fallback types.List) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	thin, err := r.findThinCertificate(ctx, cert.UUIDURL, contractID, cert.Name)
	if err != nil {
		diags.AddWarning("Unable to read custom app certificate deployment status",
			fmt.Sprintf("Failed to read the deployment status of custom app certificate %q for contract %q: %s. "+
				"The next refresh reads it again.", cert.UUIDURL, contractID, strings.TrimSuffix(err.Error(), ".")))
		return fallback, diags
	}
	return mapCertDeployStatusToList(ctx, thin.DeployStatus)
}

// mapCertDeployStatusToList converts the per-POP deployment status of a certificate into a list. A status the API
// omits becomes null, and an empty one, of a certificate never deployed, an empty list. The API returns no logical
// POP ID or POP name once the logical POP is removed, so they become null.
func mapCertDeployStatusToList(ctx context.Context, statuses []eaa.CertificateDeployStatus) (types.List, diag.Diagnostics) {
	if statuses == nil {
		return types.ListNull(certDeployStatusObjectType), nil
	}
	items := make([]certDeployStatusModel, 0, len(statuses))
	for _, status := range statuses {
		items = append(items, certDeployStatusModel{
			LogicalPopID: tf.StringValueOrNullIfEmpty(status.LogicalPopID),
			PopName:      tf.StringValueOrNullIfEmpty(status.PopName),
			Status:       types.Int64Value(status.Status),
		})
	}
	return types.ListValueFrom(ctx, certDeployStatusObjectType, items)
}

// redeployWarnings lists the applications and identity providers that keep using the previous certificate until
// they are deployed again. deployErr is the reason automatic deployment failed, if it was attempted.
func redeployWarnings(cert *eaa.CertificateResponse, deployErr error) diag.Diagnostics {
	var reason string
	if deployErr != nil {
		// API messages often end with a period already.
		reason = fmt.Sprintf(" Automatic deployment failed: %s.", strings.TrimSuffix(deployErr.Error(), "."))
	}

	var diags diag.Diagnostics
	if names := associationNames(cert.Apps); len(names) > 0 {
		diags.AddWarning("Applications need to be re-deployed",
			fmt.Sprintf("The following applications need to be re-deployed for the new certificate to take effect: [%s].%s",
				strings.Join(names, ", "), reason))
	}
	if names := associationNames(cert.IDPs); len(names) > 0 {
		diags.AddWarning("Identity providers need to be re-deployed",
			fmt.Sprintf("The following IDPs need to be re-deployed for the new certificate to take effect: [%s].%s",
				strings.Join(names, ", "), reason))
	}
	return diags
}

// associationNames returns the names of the applications or identity providers that use a certificate.
func associationNames(objects []eaa.AssociatedCertificateObject) []string {
	names := make([]string, 0, len(objects))
	for _, object := range objects {
		names = append(names, object.Name)
	}
	return names
}

func (r *customAppCertificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	tflog.Debug(ctx, "EAA Custom App Certificate Resource Delete")

	var state customAppCertificateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	uuidURL, contractID := state.UUIDURL.ValueString(), state.ContractID.ValueString()
	err := r.Client.GetEAA().DeleteCertificate(ctx, eaa.DeleteCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
	})
	if errors.Is(err, eaa.ErrNotFound) {
		tflog.Warn(ctx, "Custom app certificate already absent; treating delete as successful",
			map[string]any{"uuid_url": uuidURL, "contract_id": contractID, "error": err.Error()})
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete custom app certificate",
			fmt.Sprintf("Failed to delete custom app certificate %q for contract %q: %s", uuidURL, contractID, err.Error()))
	}
}

// getCustomAppCertificate fetches a certificate together with the applications and identity providers that use it.
// API errors are returned unchanged so callers can check for eaa.ErrNotFound.
func (r *customAppCertificateResource) getCustomAppCertificate(ctx context.Context, uuidURL, contractID string) (*eaa.CertificateResponse, error) {
	return r.Client.GetEAA().GetCertificate(ctx, eaa.GetCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
		Expand:      true,
	})
}

// mapCustomAppCertificateToModel maps a certificate returned by the API to the resource model. The API never
// returns contract_id, private_key or password, so they are taken from prior. deploy_status comes from another API,
// so the caller sets it.
func mapCustomAppCertificateToModel(ctx context.Context, cert *eaa.CertificateResponse, prior customAppCertificateResourceModel) (customAppCertificateResourceModel, diag.Diagnostics) {
	data := customAppCertificateResourceModel{
		ContractID: prior.ContractID,
		Name:       types.StringValue(cert.Name),
		Cert:       types.StringValue(cert.Cert),
		PrivateKey: prior.PrivateKey,
		Password:   prior.Password,
		UUIDURL:    types.StringValue(cert.UUIDURL),
		CN:         types.StringValue(cert.CN),
		Subject:    types.StringValue(cert.Subject),
		Issuer:     types.StringValue(cert.Issuer),
		IssuedAt:   types.StringValue(date.FormatRFC3339Nano(cert.IssuedAt.Time)),
		ExpiredAt:  types.StringValue(date.FormatRFC3339Nano(cert.ExpiredAt.Time)),
		DaysLeft:   types.StringValue(strconv.FormatInt(cert.DaysLeft, 10)),
		Status:     types.StringValue(strconv.FormatInt(cert.Status, 10)),
		AppCount:   types.StringValue(strconv.FormatInt(cert.AppCount, 10)),
		DirCount:   types.StringValue(strconv.FormatInt(cert.DirCount, 10)),
		CertType:   types.StringValue(strconv.FormatInt(cert.CertType, 10)),
		CreatedAt:  types.StringValue(date.FormatRFC3339Nano(cert.CreatedAt.Time)),
		ModifiedAt: types.StringValue(date.FormatRFC3339Nano(cert.ModifiedAt.Time)),
	}
	// Keep the prior value when the API's copy differs only by surrounding whitespace: the API strips it on create,
	// so a certificate read with file() would otherwise show as drift.
	if tf.IsKnown(prior.Cert) && strings.TrimSpace(prior.Cert.ValueString()) == strings.TrimSpace(cert.Cert) {
		data.Cert = prior.Cert
	}

	var diags diag.Diagnostics
	for _, list := range []struct {
		target  *types.List
		objects []eaa.AssociatedCertificateObject
		status  func(eaa.AssociatedCertificateObject) int64
	}{
		{&data.Apps, cert.Apps, certAppStatus},
		{&data.IDPs, cert.IDPs, certIDPStatus},
		{&data.CertIDPs, cert.CertIDPs, certIDPStatus},
		{&data.ClientCertIDPs, cert.ClientCertIDPs, certIDPStatus},
		{&data.SAMLCertIDPs, cert.SAMLCertIDPs, certIDPStatus},
		{&data.SAMLCustomSignCertIDPs, cert.SAMLCustomSignCertIDPs, certIDPStatus},
	} {
		value, d := certAssociationsValue(ctx, list.objects, list.status)
		diags.Append(d...)
		*list.target = value
	}
	return data, diags
}

// ImportState imports a custom app certificate by `uuid_url,contract_id`. The API never returns private_key, so it
// stays unset; leave it out of the configuration until the certificate is rotated.
func (r *customAppCertificateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tflog.Debug(ctx, "EAA Custom App Certificate Resource ImportState")

	parts, err := text.ImportIDSplitter("uuid_url,contract_id").AcceptLen(2).Split(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Incorrect Import ID", err.Error())
		return
	}

	// Only an import can point the resource at another type of certificate: create always makes a custom app
	// certificate, and its type doesn't change.
	uuidURL, contractID := parts[0], parts[1]
	cert, err := r.getCustomAppCertificate(ctx, uuidURL, contractID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to import custom app certificate",
			fmt.Sprintf("Failed to read custom app certificate %q for contract %q: %s", uuidURL, contractID, err.Error()))
		return
	}
	if cert.CertType != eaa.CertTypeAppInt {
		resp.Diagnostics.AddError("Unable to import custom app certificate",
			fmt.Sprintf("Certificate %q in contract %q is not a custom app certificate: cert_type=%d, expected=%d",
				uuidURL, contractID, cert.CertType, eaa.CertTypeAppInt))
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("uuid_url"), uuidURL)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("contract_id"), contractID)...)
	// The API never returns the password; start from the schema default.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("password"), "")...)
}

// pemPrivateKeyValidator checks that a value is a PEM-encoded private key, the only key format the API reads.
// DER and PKCS#12 uploads aren't supported.
type pemPrivateKeyValidator struct{}

var _ validator.String = pemPrivateKeyValidator{}

func (v pemPrivateKeyValidator) Description(_ context.Context) string {
	return "value must be a PEM-encoded private key (-----BEGIN ... PRIVATE KEY-----)"
}

func (v pemPrivateKeyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v pemPrivateKeyValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !tf.IsKnown(req.ConfigValue) {
		return
	}

	content := strings.TrimSpace(req.ConfigValue.ValueString())
	if !strings.HasPrefix(content, "-----BEGIN ") {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Private Key",
			"private key must be PEM-encoded (-----BEGIN ... PRIVATE KEY-----); binary formats such as DER, PKCS12, and PFX are not supported")
		return
	}
	// The PEM type is on the first line, e.g. "-----BEGIN RSA PRIVATE KEY-----" or "-----BEGIN ENCRYPTED PRIVATE KEY-----".
	header, _, _ := strings.Cut(content, "\n")
	if !strings.HasSuffix(strings.TrimSpace(header), "PRIVATE KEY-----") {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Private Key",
			"unsupported PEM type; only private keys (-----BEGIN ... PRIVATE KEY-----) are accepted")
	}
}
