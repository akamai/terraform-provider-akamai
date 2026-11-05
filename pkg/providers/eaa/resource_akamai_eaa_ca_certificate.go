package eaa

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v11/internal/text"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/date"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/tf/validators"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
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
	_ resource.Resource                = &caCertificateResource{}
	_ resource.ResourceWithConfigure   = &caCertificateResource{}
	_ resource.ResourceWithImportState = &caCertificateResource{}
	_ resource.ResourceWithModifyPlan  = &caCertificateResource{}
)

type caCertificateResource struct {
	meta.Resource
}

type caCertificateResourceModel struct {
	ContractID             types.String `tfsdk:"contract_id"`
	Name                   types.String `tfsdk:"name"`
	Cert                   types.String `tfsdk:"cert"`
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
}

// errNotCACertificate is returned when a certificate exists but is not a CA certificate.
var errNotCACertificate = errors.New("not a CA certificate")

// NewCACertificateResource returns a new EAA CA certificate resource.
func NewCACertificateResource() resource.Resource {
	return &caCertificateResource{}
}

func (r *caCertificateResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "akamai_eaa_ca_certificate"
}

func (r *caCertificateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an EAA CA certificate.",
		Attributes: map[string]schema.Attribute{
			"contract_id": schema.StringAttribute{
				Description: "The unique identifier for the contract. The CA certificate is managed within this contract.",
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
				},
			},
			"cert": schema.StringAttribute{
				Description: "The PEM-encoded CA certificate content. Use `file()` to read it from disk.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(validators.ToolchainPEMRegex,
						fmt.Sprintf("must be in PEM format: '%s'", validators.ToolchainPEMRegex)),
				},
			},
			"password": schema.StringAttribute{
				Description:        "The certificate password. Defaults to an empty string. It has no effect: CA certificates have no private key, so the value is kept in state only and an empty string is always sent to the API.",
				Optional:           true,
				Computed:           true,
				Sensitive:          true,
				Default:            stringdefault.StaticString(""),
				DeprecationMessage: "The password attribute has no effect on CA certificates and will be removed in a future release. Remove it from your configuration.",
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
				Description:   "The certificate type. Always `6` for a CA certificate.",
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
		},
	}
}

func (r *caCertificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	tflog.Debug(ctx, "EAA CA Certificate Resource Create")

	var plan caCertificateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	contractID := plan.ContractID.ValueString()
	created, err := r.Client.GetEAA().CreateCertificate(ctx, eaa.CreateCertificateRequest{
		ContractID: contractID,
		Body: eaa.CreateCertificateBody{
			CertType: eaa.CertTypeCAInt,
			Name:     plan.Name.ValueString(),
			Cert:     plan.Cert.ValueString(),
			// password has no effect on CA certificates, so the configured value is ignored and the backend default "" is sent.
			Password: new(""),
		},
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to create CA certificate",
			fmt.Sprintf("Failed to create CA certificate %q for contract %q: %s", plan.Name.ValueString(), contractID, err.Error()))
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

	cert, err := r.getCACertificate(ctx, created.UUIDURL, contractID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read CA certificate",
			fmt.Sprintf("CA certificate %q was created for contract %q, but reading it back failed: %s. "+
				"It is marked as tainted and will be replaced on the next apply.", created.UUIDURL, contractID, err.Error()))
		return
	}

	data, diags := mapCACertificateToModel(ctx, cert, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *caCertificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	tflog.Debug(ctx, "EAA CA Certificate Resource Read")

	var state caCertificateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	uuidURL, contractID := state.UUIDURL.ValueString(), state.ContractID.ValueString()
	cert, err := r.getCACertificate(ctx, uuidURL, contractID)
	if errors.Is(err, eaa.ErrNotFound) {
		resp.Diagnostics.AddWarning("CA certificate not found",
			fmt.Sprintf("The API did not find CA certificate %q in contract %q (%s), so it has been removed from state. "+
				"If it still exists, for example after changing account_key, import it instead of creating it again.",
				uuidURL, contractID, err.Error()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read CA certificate",
			fmt.Sprintf("Failed to read CA certificate %q for contract %q: %s", uuidURL, contractID, err.Error()))
		return
	}

	data, diags := mapCACertificateToModel(ctx, cert, state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *caCertificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	tflog.Debug(ctx, "EAA CA Certificate Resource Delete")

	var state caCertificateResourceModel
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
		tflog.Warn(ctx, "CA certificate already absent; treating delete as successful",
			map[string]any{"uuid_url": uuidURL, "contract_id": contractID, "error": err.Error()})
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to delete CA certificate",
			fmt.Sprintf("Failed to delete CA certificate %q for contract %q: %s", uuidURL, contractID, err.Error()))
	}
}

func (r *caCertificateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	tflog.Debug(ctx, "EAA CA Certificate Resource Update")

	var plan, state caCertificateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if caCertificateChangeIsLocal(plan, state) {
		tflog.Debug(ctx, "Only password or whitespace around cert changed; saving to state without calling the API")
		state.Cert = plan.Cert
		state.Password = plan.Password
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}

	uuidURL, contractID := state.UUIDURL.ValueString(), state.ContractID.ValueString()
	_, err := r.Client.GetEAA().UpdateCertificate(ctx, eaa.UpdateCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
		Body: eaa.UpdateCertificateBody{
			CertType: eaa.CertTypeCAInt,
			Name:     plan.Name.ValueString(),
			Cert:     plan.Cert.ValueString(),
			// CA certificates have no private key, but the API reads private_key unconditionally on update and
			// fails if it is missing. Edgegrid always sends the field; it is set here to document that.
			PrivateKey: "",
			Password:   new(""),
		},
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to update CA certificate",
			fmt.Sprintf("Failed to update CA certificate %q for contract %q: %s", uuidURL, contractID, err.Error()))
		return
	}

	cert, err := r.getCACertificate(ctx, uuidURL, contractID)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read CA certificate",
			fmt.Sprintf("CA certificate %q for contract %q was updated, but reading it back failed: %s. "+
				"The next plan may show the same change again.", uuidURL, contractID, err.Error()))
		return
	}

	data, diags := mapCACertificateToModel(ctx, cert, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// ModifyPlan keeps the computed attributes at their current values when the update will not call the API.
func (r *caCertificateResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var plan, state caCertificateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !caCertificateChangeIsLocal(plan, state) {
		return
	}

	state.Cert = plan.Cert
	state.Password = plan.Password
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &state)...)
}

// caCertificateChangeIsLocal reports whether only password or whitespace around cert changed, so the API isn't called.
func caCertificateChangeIsLocal(plan, state caCertificateResourceModel) bool {
	return plan.ContractID.Equal(state.ContractID) &&
		plan.Name.Equal(state.Name) &&
		tf.IsKnown(plan.Cert) && tf.IsKnown(state.Cert) &&
		strings.TrimSpace(plan.Cert.ValueString()) == strings.TrimSpace(state.Cert.ValueString())
}

// ImportState imports a CA certificate by `uuid_url,contract_id`.
func (r *caCertificateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tflog.Debug(ctx, "EAA CA Certificate Resource ImportState")

	parts, err := text.ImportIDSplitter("uuid_url,contract_id").AcceptLen(2).Split(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Incorrect Import ID", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("uuid_url"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("contract_id"), parts[1])...)
	// The API never returns the password; start from the schema default.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("password"), "")...)
}

// getCACertificate fetches a certificate together with the applications and identity providers that use it.
// API errors are returned unchanged so callers can check for eaa.ErrNotFound; a certificate that isn't a CA
// certificate is reported as errNotCACertificate.
func (r *caCertificateResource) getCACertificate(ctx context.Context, uuidURL, contractID string) (*eaa.CertificateResponse, error) {
	cert, err := r.Client.GetEAA().GetCertificate(ctx, eaa.GetCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
		Expand:      true,
	})
	if err != nil {
		return nil, err
	}
	if cert.CertType != eaa.CertTypeCAInt {
		return nil, fmt.Errorf("%w: certificate %q has cert_type=%d, expected=%d", errNotCACertificate, uuidURL, cert.CertType, eaa.CertTypeCAInt)
	}
	return cert, nil
}

// mapCACertificateToModel maps a certificate returned by the API to the resource model. contract_id and password
// aren't returned by the API, so they are taken from prior.
func mapCACertificateToModel(ctx context.Context, cert *eaa.CertificateResponse, prior caCertificateResourceModel) (caCertificateResourceModel, diag.Diagnostics) {
	data := caCertificateResourceModel{
		ContractID: prior.ContractID,
		Name:       types.StringValue(cert.Name),
		Cert:       types.StringValue(cert.Cert),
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
	// Keep the prior value when the API's copy differs only by surrounding whitespace, so normalization on the
	// server side doesn't show up as drift. A whitespace-only change in configuration never reaches the API; see
	// caCertificateChangeIsLocal.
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
