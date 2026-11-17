package eaa

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/internal/text"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/framework/modifiers"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                   = &applicationResource{}
	_ resource.ResourceWithConfigure      = &applicationResource{}
	_ resource.ResourceWithModifyPlan     = &applicationResource{}
	_ resource.ResourceWithValidateConfig = &applicationResource{}
	_ resource.ResourceWithImportState    = &applicationResource{}
)

const (
	// deployNote is the note every deploy of a Terraform-managed application carries.
	deployNote = "deploying the app managed through terraform"

	// appStatusReady and appStatusFailed are the app_status values of an application with changes that aren't
	// deployed: ready to be deployed, or the last deploy failed.
	appStatusReady  = 2
	appStatusFailed = 5

	// importingKey is the private-state key ImportState sets so the following Read knows it reads an import.
	importingKey = "importing"

	// wappDomainID is the domain id of applications served on the Akamai domain.
	wappDomainID int64 = 2
)

type (
	applicationResource struct {
		meta.Resource
	}

	applicationResourceModel struct {
		ContractID                types.String          `tfsdk:"contract_id"`
		Name                      types.String          `tfsdk:"name"`
		Description               types.String          `tfsdk:"description"`
		AppProfile                types.String          `tfsdk:"app_profile"`
		AppType                   types.String          `tfsdk:"app_type"`
		ClientAppMode             types.String          `tfsdk:"client_app_mode"`
		Protocol                  types.String          `tfsdk:"protocol"`
		Host                      types.String          `tfsdk:"host"`
		BookmarkURL               types.String          `tfsdk:"bookmark_url"`
		TLSSuiteName              types.String          `tfsdk:"tls_suite_name"`
		Domain                    types.String          `tfsdk:"domain"`
		DomainSuffix              types.String          `tfsdk:"domain_suffix"`
		OriginHost                types.String          `tfsdk:"origin_host"`
		OrigTLS                   types.String          `tfsdk:"orig_tls"`
		OriginPort                types.Int64           `tfsdk:"origin_port"`
		POP                       types.String          `tfsdk:"pop"`
		POPName                   types.String          `tfsdk:"popname"`
		POPRegion                 types.String          `tfsdk:"popregion"`
		AuthEnabled               types.String          `tfsdk:"auth_enabled"`
		SAML                      types.Bool            `tfsdk:"saml"`
		OIDC                      types.Bool            `tfsdk:"oidc"`
		WSFed                     types.Bool            `tfsdk:"wsfed"`
		AppOperational            types.Int64           `tfsdk:"app_operational"`
		AppStatus                 types.Int64           `tfsdk:"app_status"`
		AppDeployed               types.Bool            `tfsdk:"app_deployed"`
		CName                     types.String          `tfsdk:"cname"`
		UUIDURL                   types.String          `tfsdk:"uuid_url"`
		Agents                    types.Set             `tfsdk:"agents"`
		AppCategory               types.String          `tfsdk:"app_category"`
		AppBundle                 types.String          `tfsdk:"app_bundle"`
		CertName                  types.String          `tfsdk:"cert_name"`
		CertType                  types.String          `tfsdk:"cert_type"`
		Cert                      types.String          `tfsdk:"cert"`
		CertBody                  types.String          `tfsdk:"cert_body"`
		AdvancedSettings          advancedSettingsValue `tfsdk:"advanced_settings"`
		AdvancedSettingsGenerated types.Object          `tfsdk:"advanced_settings_generated"`
		OIDCClients               types.List            `tfsdk:"oidcclients"`
		TunnelInternalHosts       types.List            `tfsdk:"tunnel_internal_hosts"`
		Servers                   types.Set             `tfsdk:"servers"`
		SAMLSettings              types.List            `tfsdk:"saml_settings"`
		WSFedSettings             types.List            `tfsdk:"wsfed_settings"`
		OIDCSettings              types.List            `tfsdk:"oidc_settings"`
		AppAuthentication         types.List            `tfsdk:"app_authentication"`
		Service                   types.List            `tfsdk:"service"`
	}

	tunnelHostModel struct {
		Host      types.String `tfsdk:"host"`
		PortRange types.String `tfsdk:"port_range"`
		ProtoType types.Int64  `tfsdk:"proto_type"`
	}

	serverModel struct {
		OriginHost     types.String `tfsdk:"origin_host"`
		OrigTLS        types.Bool   `tfsdk:"orig_tls"`
		OriginPort     types.Int64  `tfsdk:"origin_port"`
		OriginProtocol types.String `tfsdk:"origin_protocol"`
	}

	oidcClientRefModel struct {
		UUIDURL types.String `tfsdk:"uuid_url"`
		Name    types.String `tfsdk:"name"`
	}
)

func (tunnelHostModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{"host": types.StringType, "port_range": types.StringType, "proto_type": types.Int64Type}
}

func (serverModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"origin_host":     types.StringType,
		"orig_tls":        types.BoolType,
		"origin_port":     types.Int64Type,
		"origin_protocol": types.StringType,
	}
}

func (oidcClientRefModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{"uuid_url": types.StringType, "name": types.StringType}
}

// NewApplicationResource returns a new EAA application resource.
func NewApplicationResource() resource.Resource {
	return &applicationResource{}
}

// Metadata implements resource.Resource.
func (r *applicationResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "akamai_eaa_application"
}

// Schema implements resource.Resource.
func (r *applicationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = applicationSchema()
}

// noUppercase matches a value without uppercase letters.
var noUppercase = regexp.MustCompile(`^[^A-Z]*$`)

// enableMFAInherit is the enable_mfa value that applies the MFA setting of the parent (the default).
const enableMFAInherit = "inherit"

// enableMFAValues are the values of enable_mfa on directories and groups.
var enableMFAValues = []string{enableMFAInherit, "enable", "disable"}

func applicationSchema() schema.Schema {
	return schema.Schema{
		Description: "Manages an Enterprise Application Access (EAA) application.",
		Attributes: map[string]schema.Attribute{
			"contract_id": schema.StringAttribute{
				Description: "The contract the application belongs to.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.RegexMatches(notBlank, "must not be blank"),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Description: "The name of the application.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"description": schema.StringAttribute{
				Description: "The description of the application.",
				Optional:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"app_profile": schema.StringAttribute{
				Description:   "The application profile. It cannot be changed after the application is created.",
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("http"),
				Validators:    []validator.String{stringvalidator.OneOf(appProfileEnum.names()...)},
				PlanModifiers: []planmodifier.String{modifiers.PreventStringUpdate()},
			},
			"app_type": schema.StringAttribute{
				Description:   "The application type. It cannot be changed after the application is created.",
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("enterprise"),
				Validators:    []validator.String{stringvalidator.OneOf(appTypeEnum.names()...)},
				PlanModifiers: []planmodifier.String{modifiers.PreventStringUpdate()},
			},
			"client_app_mode": schema.StringAttribute{
				Description:   "The client application mode. It cannot be changed after the application is created.",
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("tcp"),
				Validators:    []validator.String{stringvalidator.OneOf(clientAppModeEnum.names()...)},
				PlanModifiers: []planmodifier.String{modifiers.PreventStringUpdate()},
			},
			"protocol": schema.StringAttribute{
				Description: "The authentication protocol of a SaaS application.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("SAML", "SAML2.0", "OIDC", "OpenID Connect 1.0", "WSFed", "WS-Federation"),
				},
			},
			"host": schema.StringAttribute{
				Description: "The external host name of the application, in lower case. Changing it, or `domain`, on a deployed application " +
					"revokes the application from deployment before the update and deploys it again after it.",
				Optional: true,
				Computed: true,
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					// The API stores the host in lower case, so an uppercase letter would never be read back.
					stringvalidator.RegexMatches(noUppercase, "must be lower case"),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"bookmark_url": schema.StringAttribute{
				Description: "The URL of a bookmark application.",
				Optional:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"tls_suite_name": schema.StringAttribute{
				Description:   "The name of the TLS cipher suite of the application.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				Description:   "The domain type of the application: `custom` or `wapp` (Akamai domain).",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{stringvalidator.OneOf(appDomainEnum.names()...)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain_suffix": schema.StringAttribute{
				Description:   "The domain suffix of the application.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"origin_host": schema.StringAttribute{
				Description:        "The origin host of the application.",
				Optional:           true,
				Computed:           true,
				Validators:         []validator.String{stringvalidator.LengthAtLeast(1)},
				DeprecationMessage: "This field is computed by the API from the servers block and cannot be set directly. Use servers.origin_host instead.",
			},
			"orig_tls": schema.StringAttribute{
				Description:        "Whether the origin uses TLS.",
				Optional:           true,
				Computed:           true,
				Validators:         []validator.String{stringvalidator.LengthAtLeast(1)},
				DeprecationMessage: "This field is computed by the API from the servers block and cannot be set directly. Use servers.orig_tls instead.",
			},
			"origin_port": schema.Int64Attribute{
				Description:        "The origin port of the application.",
				Optional:           true,
				Computed:           true,
				Validators:         []validator.Int64{int64validator.AtLeast(1)},
				DeprecationMessage: "This field is computed by the API from the servers block and cannot be set directly. Use servers.origin_port instead.",
			},
			"pop": schema.StringAttribute{
				Description:   "The UUID of the point of presence (POP) serving the application.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"popname": schema.StringAttribute{
				Description:   "The name of the point of presence (POP) serving the application.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"popregion": schema.StringAttribute{
				Description:   "The region of the point of presence (POP) serving the application.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"auth_enabled": schema.StringAttribute{
				Description: "Whether user authentication is enabled for the application: `true` or `false`.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("false"),
				Validators:  []validator.String{stringvalidator.OneOf("true", "false")},
			},
			"saml": schema.BoolAttribute{
				Description: "Whether SAML authentication is enabled for the application.",
				Computed:    true,
			},
			"oidc": schema.BoolAttribute{
				Description: "Whether OpenID Connect authentication is enabled for the application.",
				Computed:    true,
			},
			"wsfed": schema.BoolAttribute{
				Description: "Whether WS-Federation authentication is enabled for the application.",
				Computed:    true,
			},
			"app_operational": schema.Int64Attribute{
				Description: "The operational status of the application.",
				Computed:    true,
			},
			"app_status": schema.Int64Attribute{
				Description: "The deployment status of the application.",
				Computed:    true,
			},
			"app_deployed": schema.BoolAttribute{
				Description: "Whether the application is deployed.",
				Computed:    true,
			},
			"cname": schema.StringAttribute{
				Description:   "The CNAME of the application.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"uuid_url": schema.StringAttribute{
				Description:   "The UUID of the application.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"agents": schema.SetAttribute{
				Description: "The names of the connectors assigned to the application.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"app_category": schema.StringAttribute{
				Description: "The name of the application category.",
				Optional:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"app_bundle": schema.StringAttribute{
				Description: "The name of the application bundle that groups related applications.",
				Optional:    true,
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"cert_name": schema.StringAttribute{
				Description:   "The name of the certificate of a custom-domain application. Required when `cert_type` is `uploaded`.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"cert_type": schema.StringAttribute{
				Description:   "The certificate type of a custom-domain application: `self_signed` (default) or `uploaded`.",
				Optional:      true,
				Computed:      true,
				Validators:    []validator.String{stringvalidator.OneOf("self_signed", "uploaded")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"cert": schema.StringAttribute{
				Description: "The UUID of the certificate of the application.",
				Computed:    true,
			},
			"cert_body": schema.StringAttribute{
				Description: "The PEM body of the certificate of the application.",
				Computed:    true,
				Sensitive:   true,
			},
			"advanced_settings": schema.MapAttribute{
				MarkdownDescription: "Advanced settings of the application as a flat map of strings. The provider manages only the keys " +
					"you set and sends no defaults; removing a key stops managing it.\n\n" +
					"JSON-valued keys (`custom_headers`, `form_post_attributes`, `jwt_claim_mapping`, `rdp_remote_apps`, " +
					"`request_parameters`) take `jsonencode(...)` strings. `cookie_domain` takes one domain or a JSON list; " +
					"`\"[]\"` removes all domains.",
				Optional:      true,
				Computed:      true,
				CustomType:    newAdvancedSettingsType(),
				ElementType:   types.StringType,
				PlanModifiers: []planmodifier.Map{mapplanmodifier.UseStateForUnknown()},
			},
			"advanced_settings_generated": schema.SingleNestedAttribute{
				Description:   "Advanced settings the server generates.",
				Computed:      true,
				PlanModifiers: []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
				Attributes: map[string]schema.Attribute{
					"g2o_key": schema.StringAttribute{
						Description: "The G2O key.",
						Computed:    true,
						Sensitive:   true,
					},
					"g2o_nonce": schema.StringAttribute{
						Description: "The G2O nonce.",
						Computed:    true,
						Sensitive:   true,
					},
					"edge_cookie_key": schema.StringAttribute{
						Description: "The edge authentication cookie key.",
						Computed:    true,
						Sensitive:   true,
					},
					"sla_object_url": schema.StringAttribute{
						Description: "The SLA object URL.",
						Computed:    true,
					},
				},
			},
			"oidcclients": schema.ListNestedAttribute{
				Description: "The OpenID Connect clients of the application.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"uuid_url": schema.StringAttribute{
							Description: "The UUID of the OpenID Connect client.",
							Computed:    true,
						},
						"name": schema.StringAttribute{
							Description: "The name of the OpenID Connect client.",
							Computed:    true,
						},
					},
				},
			},
		},
		Blocks: map[string]schema.Block{
			"tunnel_internal_hosts": schema.ListNestedBlock{
				Description: "Internal hosts reachable through a tunnel application.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"host": schema.StringAttribute{
							Description: "The internal host.",
							Optional:    true,
							Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
						},
						"port_range": schema.StringAttribute{
							Description: "The port or port range, for example `22` or `80-443`.",
							Optional:    true,
							Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
						},
						"proto_type": schema.Int64Attribute{
							Description: "The protocol type.",
							Optional:    true,
							Validators:  []validator.Int64{int64validator.AtLeast(1)},
						},
					},
				},
			},
			"servers": schema.SetNestedBlock{
				Description: "The origin servers of the application.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"origin_host": schema.StringAttribute{
							Description: "The origin host.",
							Optional:    true,
							Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
						},
						"orig_tls": schema.BoolAttribute{
							Description:        "Whether the origin uses TLS.",
							Optional:           true,
							DeprecationMessage: "`orig_tls` is computed by the API and cannot be set directly. The API determines TLS settings based on the origin_protocol value.",
						},
						"origin_port": schema.Int64Attribute{
							Description: "The origin port.",
							Optional:    true,
							Validators:  []validator.Int64{int64validator.AtLeast(1)},
						},
						"origin_protocol": schema.StringAttribute{
							Description: "The origin protocol.",
							Optional:    true,
							Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
						},
					},
				},
			},
			"saml_settings":      samlSettingsBlock(),
			"wsfed_settings":     wsfedSettingsBlock(),
			"oidc_settings":      oidcSettingsBlock(),
			"app_authentication": appAuthenticationBlock(),
			"service":            serviceBlock(),
		},
	}
}

// optionalNonEmptyString is an optional string attribute the API reads back as absent when it's empty, so an empty
// value is rejected.
func optionalNonEmptyString(description string) schema.StringAttribute {
	return schema.StringAttribute{
		Description: description,
		Optional:    true,
		Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
	}
}

func samlSettingsBlock() schema.ListNestedBlock {
	return schema.ListNestedBlock{
		Description: "SAML settings of the application.",
		Validators:  []validator.List{listvalidator.SizeAtMost(1)},
		NestedObject: schema.NestedBlockObject{
			Blocks: map[string]schema.Block{
				"sp": schema.ListNestedBlock{
					Description: "The SAML service provider.",
					Validators:  []validator.List{listvalidator.SizeAtMost(1)},
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"entity_id": optionalNonEmptyString("The service provider entity ID."),
							"acs_url":   optionalNonEmptyString("The assertion consumer service URL."),
							"slo_url":   optionalNonEmptyString("The single logout URL."),
							"dst_url":   optionalNonEmptyString("The destination URL."),
							"resp_bind": schema.StringAttribute{
								Description: "The request binding of the service provider: `post` or `redirect`.",
								Optional:    true,
								Computed:    true,
								Default:     stringdefault.StaticString("post"),
								Validators:  []validator.String{stringvalidator.OneOf("post", "redirect")},
							},
							"token_life": schema.Int64Attribute{
								Description: "The token lifetime in seconds. It has no effect: the API does not support it for SAML.",
								Optional:    true,
								Computed:    true,
								Default:     int64default.StaticInt64(3600),
							},
							"encr_algo": schema.StringAttribute{
								Description: "The encryption algorithm.",
								Optional:    true,
								Computed:    true,
								Default:     stringdefault.StaticString("aes256-cbc"),
								Validators:  []validator.String{stringvalidator.OneOf("aes128-cbc", "aes256-cbc")},
							},
						},
					},
				},
				"idp": schema.ListNestedBlock{
					Description: "The SAML identity provider.",
					Validators:  []validator.List{listvalidator.SizeAtMost(1)},
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"entity_id": schema.StringAttribute{
								Description:   "The identity provider entity ID. The server generates it when it isn't set.",
								Optional:      true,
								Computed:      true,
								Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
								PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
							},
							"sign_algo": schema.StringAttribute{
								Description: "The signing algorithm.",
								Optional:    true,
								Computed:    true,
								Default:     stringdefault.StaticString("SHA256"),
								Validators:  []validator.String{stringvalidator.OneOf("SHA1", "SHA256")},
							},
							"sign_cert": schema.StringAttribute{
								Description:   "The signing certificate. The server generates it when `self_signed` is true.",
								Optional:      true,
								Computed:      true,
								Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
								PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
							},
							"sign_key": schema.StringAttribute{
								Description: "The signing key, used when `self_signed` is false. It is never read back.",
								Optional:    true,
								Sensitive:   true,
							},
							"self_signed": schema.BoolAttribute{
								Description: "Whether the identity provider uses a self-signed certificate.",
								Optional:    true,
								Computed:    true,
								Default:     booldefault.StaticBool(true),
							},
						},
					},
				},
				"subject": schema.ListNestedBlock{
					Description: "The SAML subject.",
					Validators:  []validator.List{listvalidator.SizeAtMost(1)},
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"fmt": schema.StringAttribute{
								Description: "The subject format.",
								Optional:    true,
								Computed:    true,
								Default:     stringdefault.StaticString("email"),
								Validators:  []validator.String{stringvalidator.OneOf("email", "persistent", "unspecified", "transient")},
							},
							"src": schema.StringAttribute{
								Description: "The subject source.",
								Optional:    true,
								Computed:    true,
								Default:     stringdefault.StaticString("user.email"),
								Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
							},
						},
					},
				},
				"attrmap": schema.ListNestedBlock{
					Description: "SAML attribute mappings.",
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"name":  schema.StringAttribute{Description: "The attribute name.", Required: true},
							"fname": optionalNonEmptyString("The attribute friendly name."),
							"fmt":   optionalNonEmptyString("The attribute format."),
							"val":   optionalNonEmptyString("The attribute value."),
							"src":   schema.StringAttribute{Description: "The attribute source.", Required: true},
							"rule":  optionalNonEmptyString("The attribute rule."),
						},
					},
				},
			},
		},
	}
}

func wsfedSettingsBlock() schema.ListNestedBlock {
	return schema.ListNestedBlock{
		Description: "WS-Federation settings of the application.",
		Validators:  []validator.List{listvalidator.SizeAtMost(1)},
		NestedObject: schema.NestedBlockObject{
			Blocks: map[string]schema.Block{
				"sp": schema.ListNestedBlock{
					Description: "The WS-Federation service provider.",
					Validators:  []validator.List{listvalidator.SizeAtMost(1)},
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"entity_id": optionalNonEmptyString("The service provider entity ID."),
							"slo_url":   optionalNonEmptyString("The single logout URL."),
							"dst_url":   optionalNonEmptyString("The destination URL."),
							"resp_bind": schema.StringAttribute{
								Description: "The response binding.",
								Optional:    true,
								Computed:    true,
								Default:     stringdefault.StaticString("post"),
								Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
							},
							"token_life": schema.Int64Attribute{
								Description: "The token lifetime in seconds.",
								Optional:    true,
								Computed:    true,
								Default:     int64default.StaticInt64(3600),
							},
							"encr_algo": schema.StringAttribute{
								Description: "The encryption algorithm.",
								Optional:    true,
								Computed:    true,
								Default:     stringdefault.StaticString("aes256-cbc"),
								Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
							},
						},
					},
				},
				"idp": schema.ListNestedBlock{
					Description: "The WS-Federation identity provider.",
					Validators:  []validator.List{listvalidator.SizeAtMost(1)},
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"entity_id": schema.StringAttribute{
								Description:   "The identity provider entity ID. The server generates it when it isn't set.",
								Optional:      true,
								Computed:      true,
								Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
								PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
							},
							"sign_algo": schema.StringAttribute{
								Description: "The signing algorithm.",
								Optional:    true,
								Computed:    true,
								Default:     stringdefault.StaticString("SHA256"),
								Validators:  []validator.String{stringvalidator.OneOf("SHA1", "SHA256")},
							},
							"sign_cert": schema.StringAttribute{
								Description:   "The signing certificate. The server generates it when `self_signed` is true.",
								Optional:      true,
								Computed:      true,
								Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
								PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
							},
							"sign_key": schema.StringAttribute{
								Description: "The signing key, used when `self_signed` is false. It is never read back.",
								Optional:    true,
								Sensitive:   true,
							},
							"self_signed": schema.BoolAttribute{
								Description: "Whether the identity provider uses a self-signed certificate.",
								Optional:    true,
								Computed:    true,
								Default:     booldefault.StaticBool(true),
							},
						},
					},
				},
				"subject": schema.ListNestedBlock{
					Description: "The WS-Federation subject.",
					Validators:  []validator.List{listvalidator.SizeAtMost(1)},
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"fmt": schema.StringAttribute{
								Description: "The subject name ID format.",
								Optional:    true,
								Computed:    true,
								Default:     stringdefault.StaticString("email"),
								Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
							},
							"custom_fmt": optionalNonEmptyString("The custom subject format."),
							"src": schema.StringAttribute{
								Description: "The subject source attribute.",
								Optional:    true,
								Computed:    true,
								Default:     stringdefault.StaticString("user.email"),
								Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
							},
							"val":  optionalNonEmptyString("The subject value."),
							"rule": optionalNonEmptyString("The subject rule."),
						},
					},
				},
				"attrmap": schema.ListNestedBlock{
					Description: "WS-Federation attribute mappings.",
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"name":       optionalNonEmptyString("The attribute name."),
							"fmt":        optionalNonEmptyString("The attribute format."),
							"custom_fmt": optionalNonEmptyString("The custom attribute format."),
							"val":        optionalNonEmptyString("The attribute value."),
							"src":        optionalNonEmptyString("The attribute source."),
							"rule":       optionalNonEmptyString("The attribute rule."),
						},
					},
				},
			},
		},
	}
}

func oidcSettingsBlock() schema.ListNestedBlock {
	endpoint := func(description string) schema.StringAttribute {
		return schema.StringAttribute{
			Description:   description + " The server generates it from the identity provider.",
			Computed:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		}
	}
	optionalString := func(description string) schema.StringAttribute {
		return schema.StringAttribute{Description: description, Optional: true}
	}
	optionalStrings := func(description string) schema.ListAttribute {
		return schema.ListAttribute{Description: description, Optional: true, ElementType: types.StringType}
	}
	return schema.ListNestedBlock{
		Description: "OpenID Connect settings of the application.",
		Validators:  []validator.List{listvalidator.SizeAtMost(1)},
		NestedObject: schema.NestedBlockObject{
			Attributes: map[string]schema.Attribute{
				"authorization_endpoint": endpoint("The authorization endpoint URL."),
				"token_endpoint":         endpoint("The token endpoint URL."),
				"userinfo_endpoint":      endpoint("The user info endpoint URL."),
				"jwks_uri":               endpoint("The JSON Web Key Set URI."),
				"discovery_url":          endpoint("The discovery URL."),
				"certs_uri":              endpoint("The certificates URI."),
				"check_session_iframe":   endpoint("The check session iframe URL."),
				"end_session_endpoint":   endpoint("The end session endpoint URL."),
				"openid_metadata":        endpoint("The OpenID metadata URL."),
			},
			Blocks: map[string]schema.Block{
				"oidc_clients": schema.ListNestedBlock{
					Description: "OpenID Connect client configurations. They have no effect.",
					DeprecationMessage: "This block has no effect: the EAA API manages OpenID Connect clients separately. " +
						"Use the computed oidcclients attribute to see the application's clients.",
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"client_name": optionalString("The client name."),
							"client_id":   optionalString("The client ID."),
							"response_type": schema.ListAttribute{
								Description: "The response types.",
								Optional:    true,
								ElementType: types.StringType,
								Validators: []validator.List{listvalidator.ValueStringsAre(stringvalidator.OneOf(
									"code", "id_token", "token", "code id_token", "code token", "id_token token", "code id_token token"))},
							},
							"implicit_grant": schema.BoolAttribute{
								Description: "Whether the implicit grant is enabled.",
								Optional:    true,
								Computed:    true,
								Default:     booldefault.StaticBool(false),
							},
							"type": schema.StringAttribute{
								Description: "The client type.",
								Optional:    true,
								Computed:    true,
								Default:     stringdefault.StaticString("standard"),
								Validators:  []validator.String{stringvalidator.OneOf("standard", "confidential", "public")},
							},
							"redirect_uris":      optionalStrings("The redirect URIs."),
							"javascript_origins": optionalStrings("The JavaScript origins."),
							"logout_url":         optionalString("The logout URL."),
							"logout_session_required": schema.BoolAttribute{
								Description: "Whether the logout session is required.",
								Optional:    true,
								Computed:    true,
								Default:     booldefault.StaticBool(false),
							},
							"post_logout_redirect_uri": optionalStrings("The post-logout redirect URIs."),
							"metadata":                 optionalString("The client metadata."),
						},
						Blocks: map[string]schema.Block{
							"claims": schema.ListNestedBlock{
								Description: "The claims of the client.",
								NestedObject: schema.NestedBlockObject{
									Attributes: map[string]schema.Attribute{
										"name":  optionalString("The claim name."),
										"scope": optionalString("The claim scope."),
										"val":   optionalString("The claim value."),
										"src":   optionalString("The claim source."),
										"rule":  optionalString("The claim rule."),
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func appAuthenticationBlock() schema.ListNestedBlock {
	enableMFA := schema.StringAttribute{
		Description: "Whether multi-factor authentication is enforced: `inherit`, `enable` or `disable`.",
		Optional:    true,
		Computed:    true,
		Default:     stringdefault.StaticString(enableMFAInherit),
		Validators:  []validator.String{stringvalidator.OneOf(enableMFAValues...)},
	}
	return schema.ListNestedBlock{
		Description: "The identity provider, directories and groups that authenticate users of the application. " +
			"Used when `auth_enabled` is `true`.",
		Validators: []validator.List{listvalidator.SizeAtMost(1)},
		NestedObject: schema.NestedBlockObject{
			Attributes: map[string]schema.Attribute{
				"app_idp": optionalNonEmptyString("The name of the identity provider."),
			},
			Blocks: map[string]schema.Block{
				"app_directories": schema.ListNestedBlock{
					Description: "The directories of the identity provider assigned to the application.",
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"name":       schema.StringAttribute{Description: "The name of the directory.", Required: true},
							"enable_mfa": enableMFA,
						},
						Blocks: map[string]schema.Block{
							"app_groups": schema.ListNestedBlock{
								Description: "The groups of the directory assigned to the application. When it's empty, all groups of the directory are " +
									"assigned with `enable_mfa` `inherit`.",
								NestedObject: schema.NestedBlockObject{
									Attributes: map[string]schema.Attribute{
										"name":       schema.StringAttribute{Description: "The name of the group.", Required: true},
										"enable_mfa": enableMFA,
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func serviceBlock() schema.ListNestedBlock {
	onOff := []validator.String{stringvalidator.OneOf("on", "off")}
	return schema.ListNestedBlock{
		Description: "The access control service of the application.",
		Validators:  []validator.List{listvalidator.SizeAtMost(1)},
		NestedObject: schema.NestedBlockObject{
			Attributes: map[string]schema.Attribute{
				"service_type": schema.StringAttribute{
					Description: "The service type. Only `access` is supported.",
					Required:    true,
					Validators:  []validator.String{stringvalidator.OneOf("access")},
				},
				"status": schema.StringAttribute{
					Description: "The status of the service: `on` or `off`.",
					Required:    true,
					Validators:  onOff,
				},
			},
			Blocks: map[string]schema.Block{
				"access_rule": schema.ListNestedBlock{
					Description: "The access control rules of the service.",
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"name":   schema.StringAttribute{Description: "The name of the rule.", Required: true},
							"status": schema.StringAttribute{Description: "The status of the rule: `on` or `off`.", Required: true, Validators: onOff},
						},
						Blocks: map[string]schema.Block{
							"rule": schema.ListNestedBlock{
								Description: "The conditions of the rule.",
								NestedObject: schema.NestedBlockObject{
									Attributes: map[string]schema.Attribute{
										"operator": schema.StringAttribute{
											Description: "The operator: `==` or `!=`.",
											Required:    true,
											Validators:  []validator.String{stringvalidator.OneOf(eaa.OperatorIs, eaa.OperatorIsNot)},
										},
										"type": schema.StringAttribute{
											Description: "The condition type.",
											Required:    true,
											Validators: []validator.String{stringvalidator.OneOf(
												eaa.AccessRuleSettingURL, eaa.AccessRuleSettingGroup, eaa.AccessRuleSettingUser,
												eaa.AccessRuleSettingClientIP, eaa.AccessRuleSettingCountry, eaa.AccessRuleSettingTime,
												eaa.AccessRuleSettingMethod)},
										},
										"value": schema.StringAttribute{Description: "The value to compare.", Required: true},
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

// Create creates the application with a minimal POST, then applies the rest of the configuration and deploys it.
func (r *applicationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	tflog.Debug(ctx, "EAA Application Resource Create")

	var plan, config applicationResourceModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...); resp.Diagnostics.HasError() {
		return
	}
	if resp.Diagnostics.Append(req.Config.Get(ctx, &config)...); resp.Diagnostics.HasError() {
		return
	}

	created, err := r.Client.GetEAA().CreateApplication(ctx, createApplicationRequest(plan))
	if err != nil {
		resp.Diagnostics.AddError("Failed to Create Application", fmt.Sprintf("application %q: %s", plan.Name.ValueString(), err))
		return
	}

	plan.UUIDURL = types.StringValue(created.UUIDURL)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("uuid_url"), plan.UUIDURL)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("contract_id"), plan.ContractID)...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(r.applyApplication(ctx, plan, config, nil)...)
	if resp.Diagnostics.HasError() {
		return
	}

	state, diags := r.readAfterApply(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Read refreshes the state from the API. An application that no longer exists is removed from the state.
func (r *applicationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	tflog.Debug(ctx, "EAA Application Resource Read")

	var state applicationResourceModel
	if resp.Diagnostics.Append(req.State.Get(ctx, &state)...); resp.Diagnostics.HasError() {
		return
	}
	importing, diags := req.Private.GetKey(ctx, importingKey)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState, notFound, diags := readApplication(ctx, r.Client.GetEAA(), state, len(importing) > 0)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if notFound {
		resp.Diagnostics.AddWarning("Application Not Found",
			fmt.Sprintf("Removing application %s from state because it no longer exists.", state.UUIDURL.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
	if len(importing) > 0 {
		resp.Diagnostics.Append(resp.Private.SetKey(ctx, importingKey, nil)...)
	}
}

// Update applies the configuration to the existing application and deploys it.
func (r *applicationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	tflog.Debug(ctx, "EAA Application Resource Update")

	var plan, config, state applicationResourceModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...); resp.Diagnostics.HasError() {
		return
	}
	if resp.Diagnostics.Append(req.Config.Get(ctx, &config)...); resp.Diagnostics.HasError() {
		return
	}
	if resp.Diagnostics.Append(req.State.Get(ctx, &state)...); resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(r.applyApplication(ctx, plan, config, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	newState, diags := r.readAfterApply(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
}

// ModifyPlan marks computed attributes that keep their state value (UseStateForUnknown) unknown when a planned
// change drives them. Computed attributes without UseStateForUnknown (app_status, saml, cert, …) are
// already unknown on any change. Values set in the configuration are never marked unknown.
func (r *applicationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if !modifiers.IsUpdate(req) {
		return
	}
	if req.Plan.Raw.Equal(req.State.Raw) {
		resp.Diagnostics.Append(planUndeployedChanges(ctx, req, resp)...)
		return
	}

	var plan, state, config applicationResourceModel
	if resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...); resp.Diagnostics.HasError() {
		return
	}
	if resp.Diagnostics.Append(req.State.Get(ctx, &state)...); resp.Diagnostics.HasError() {
		return
	}
	if resp.Diagnostics.Append(req.Config.Get(ctx, &config)...); resp.Diagnostics.HasError() {
		return
	}

	// The API keeps the hosts when it gets none, so they would be read back.
	if !plan.TunnelInternalHosts.IsUnknown() && len(plan.TunnelInternalHosts.Elements()) == 0 && len(state.TunnelInternalHosts.Elements()) > 0 {
		resp.Diagnostics.AddAttributeError(path.Root("tunnel_internal_hosts"), "Invalid Tunnel Hosts",
			"The API doesn't remove every tunnel_internal_hosts block of an application; keep at least one, or recreate the application")
		return
	}

	// The domain may come from the state, so ValidateConfig can't check it.
	if resp.Diagnostics.Append(validateWappHost(plan.Domain, config.Host)...); resp.Diagnostics.HasError() {
		return
	}

	if !plan.POPRegion.Equal(state.POPRegion) {
		plan.POP = types.StringUnknown()
		plan.POPName = types.StringUnknown()
	}
	hostChanged := hostChanged(plan, state)
	if hostChanged {
		resp.Diagnostics.Append(planHostChange(&plan, state, config)...)
	}
	if resp.Diagnostics.Append(planGeneratedSettings(ctx, &plan, state, hostChanged)...); resp.Diagnostics.HasError() {
		return
	}
	if resp.Diagnostics.Append(planIDPRegeneration(ctx, &plan, state, config)...); resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

// planHostChange marks unknown what a host or domain change regenerates, and warns that the apply may redeploy the
// application.
func planHostChange(plan *applicationResourceModel, state, config applicationResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	// The apply revokes the application before the update when the application it reads then is deployed
	// (applyApplication); state is the latest refresh, so this can only warn that it may happen.
	if state.AppDeployed.ValueBool() {
		diags.AddAttributeWarning(path.Root("host"), "Application May Be Redeployed",
			"The API doesn't allow changing the host of a deployed application. If the application is still "+
				"deployed when this plan is applied, it's revoked from deployment before the update and deployed again "+
				"after it, and it's unavailable until the deployment completes.")
	}
	// The API stores the host of an application on the Akamai domain as a label with dashes for dots, so the
	// host kept from a custom domain may change.
	if config.Host.IsNull() && (plan.Domain.IsUnknown() || plan.Domain.ValueString() == "wapp") {
		plan.Host = types.StringUnknown()
	}
	plan.CName = types.StringUnknown()
	plan.DomainSuffix = types.StringUnknown()
	// A custom-domain application gets the certificate of its host.
	if config.CertName.IsNull() {
		plan.CertName = types.StringUnknown()
	}
	if config.CertType.IsNull() {
		plan.CertType = types.StringUnknown()
	}
	return diags
}

// planGeneratedSettings marks unknown the advanced_settings_generated values the apply regenerates.
func planGeneratedSettings(ctx context.Context, plan *applicationResourceModel, state applicationResourceModel, hostChanged bool) diag.Diagnostics {
	// The server generates the G2O key and nonce, and the edge cookie key and SLA object URL, when those settings
	// are switched on. A value unknown at plan time may turn out to switch them on. A host or domain
	// change also regenerates the SLA object URL, which holds the host, and the edge cookie key when it's empty.
	stateSettings := state.AdvancedSettings.knownElements()
	g2oEnabled := plan.AdvancedSettings.mayBeTrue("g2o_enabled") && stateSettings["g2o_enabled"] != "true"
	edgeAuthEnabled := plan.AdvancedSettings.mayBeTrue("edge_authentication_enabled") && stateSettings["edge_authentication_enabled"] != "true"
	if (!g2oEnabled && !edgeAuthEnabled && !hostChanged) || plan.AdvancedSettingsGenerated.IsUnknown() {
		return nil
	}
	var generated advancedSettingsGeneratedModel
	diags := plan.AdvancedSettingsGenerated.As(ctx, &generated, basetypes.ObjectAsOptions{UnhandledNullAsEmpty: true})
	if diags.HasError() {
		return diags
	}
	if g2oEnabled {
		generated.G2OKey, generated.G2ONonce = types.StringUnknown(), types.StringUnknown()
	}
	if edgeAuthEnabled || hostChanged {
		generated.EdgeCookieKey, generated.SLAObjectURL = types.StringUnknown(), types.StringUnknown()
	}
	var d diag.Diagnostics
	plan.AdvancedSettingsGenerated, d = types.ObjectValueFrom(ctx, advancedSettingsGeneratedModel{}.attrTypes(), generated)
	diags.Append(d...)
	return diags
}

// planIDPRegeneration marks unknown the identity provider values the apply regenerates. Assigning an identity
// provider (another app_idp, auth_enabled turning "true", or a directory or group change that needs the identity
// provider to be assigned again) regenerates the SAML and WS-Federation entity IDs, the self-signed signing
// certificates and the OpenID Connect endpoints; turning self_signed true regenerates the signing certificate.
func planIDPRegeneration(ctx context.Context, plan *applicationResourceModel, state, config applicationResourceModel) diag.Diagnostics {
	newIDP, diags := idpMayBeReassigned(ctx, *plan, &state)
	if diags.HasError() {
		return diags
	}
	var d diag.Diagnostics
	plan.SAMLSettings, d = planRegeneratedIDP(ctx, plan.SAMLSettings, state.SAMLSettings, config.SAMLSettings,
		samlSettingsModel{}.attrTypes(), func(m *samlSettingsModel) *types.List { return &m.IDP }, newIDP)
	if diags.Append(d...); diags.HasError() {
		return diags
	}
	plan.WSFedSettings, d = planRegeneratedIDP(ctx, plan.WSFedSettings, state.WSFedSettings, config.WSFedSettings,
		wsfedSettingsModel{}.attrTypes(), func(m *wsfedSettingsModel) *types.List { return &m.IDP }, newIDP)
	if diags.Append(d...); diags.HasError() {
		return diags
	}
	if newIDP {
		plan.OIDCSettings, d = planRegeneratedOIDCEndpoints(ctx, plan.OIDCSettings)
		diags.Append(d...)
	}
	return diags
}

// planUndeployedChanges plans a deploy when app_status is ready (2) or failed (5), e.g. after a failed deploy.
// app_deployed can't tell: it stays true while the previous version is live.
func planUndeployedChanges(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) diag.Diagnostics {
	var appStatus types.Int64
	var uuidURL types.String
	diags := req.State.GetAttribute(ctx, path.Root("app_status"), &appStatus)
	diags.Append(req.State.GetAttribute(ctx, path.Root("uuid_url"), &uuidURL)...)
	if diags.HasError() {
		return diags
	}
	status := appStatus.ValueInt64()
	if status != appStatusReady && status != appStatusFailed {
		return diags
	}
	diags.Append(resp.Plan.SetAttribute(ctx, path.Root("app_status"), types.Int64Unknown())...)
	diags.Append(resp.Plan.SetAttribute(ctx, path.Root("app_deployed"), types.BoolUnknown())...)
	diags.AddWarning("Application Changes Not Deployed", fmt.Sprintf("Application %s has changes that aren't "+
		"deployed (app_status %d), for example because a previous deploy failed. Applying this plan deploys it.",
		uuidURL.ValueString(), status))
	return diags
}

// ValidateConfig checks the advanced_settings keys and values, servers and tunnel hosts the API would ignore,
// connector names that differ only in case, and settings blocks of a protocol other than the selected one. Unknown
// values are skipped.
func (r *applicationResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config applicationResourceModel
	if resp.Diagnostics.Append(req.Config.Get(ctx, &config)...); resp.Diagnostics.HasError() {
		return
	}
	for _, problem := range validateAdvancedSettings(config.AdvancedSettings.knownElements()) {
		resp.Diagnostics.AddAttributeError(path.Root("advanced_settings").AtMapKey(problem.key), "Invalid Advanced Setting", problem.err.Error())
	}
	resp.Diagnostics.Append(validateServers(ctx, config.Servers)...)
	resp.Diagnostics.Append(validateTunnelHosts(config)...)
	resp.Diagnostics.Append(validateAgents(ctx, config.Agents)...)
	resp.Diagnostics.Append(validateAuthSettingsBlocks(config)...)
	resp.Diagnostics.Append(validateWappHost(config.Domain, config.Host)...)
}

// validateWappHost returns an error when host has a dot on an application on the Akamai domain: the API replaces
// the dots with dashes, so the host would never be read back. Unknown values are skipped.
func validateWappHost(domain, host types.String) diag.Diagnostics {
	var diags diag.Diagnostics
	if !tf.IsKnown(domain) || !tf.IsKnown(host) || domain.ValueString() != "wapp" || !strings.Contains(host.ValueString(), ".") {
		return diags
	}
	diags.AddAttributeError(path.Root("host"), "Invalid Host", fmt.Sprintf(
		"On the Akamai domain (wapp) the host is a label without dots, which the API replaces with dashes; "+
			"set host to %q, or set domain to custom", strings.ReplaceAll(host.ValueString(), ".", "-")))
	return diags
}

// validateServers returns an error for each server that sets no origin_host, origin_port or origin_protocol: the API
// silently drops such a server, so it would never be read back. Unknown values are skipped.
func validateServers(ctx context.Context, servers types.Set) diag.Diagnostics {
	var diags diag.Diagnostics
	if !tf.IsKnown(servers) {
		return diags
	}
	var models []serverModel
	if diags.Append(servers.ElementsAs(ctx, &models, false)...); diags.HasError() {
		return diags
	}
	for _, s := range models {
		var missing []string
		for name, value := range map[string]attr.Value{"origin_host": s.OriginHost, "origin_port": s.OriginPort, "origin_protocol": s.OriginProtocol} {
			if value.IsNull() {
				missing = append(missing, "no "+name)
			}
		}
		if len(missing) == 0 {
			continue
		}
		slices.Sort(missing)
		server := "a server"
		if tf.IsKnown(s.OriginHost) {
			server = "server " + s.OriginHost.ValueString()
		}
		diags.AddAttributeError(path.Root("servers"), "Incomplete Server", fmt.Sprintf(
			"%s sets %s; the API ignores a server unless origin_host, origin_port and origin_protocol are all set",
			server, strings.Join(missing, " and ")))
	}
	return diags
}

// validateTunnelHosts returns an error when tunnel_internal_hosts is set on an application that isn't a tunnel
// application in tunnel mode: the API ignores the hosts, so they would never be read back. client_app_mode must be
// set, because it defaults to tcp. Unknown values are skipped.
func validateTunnelHosts(config applicationResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if len(config.TunnelInternalHosts.Elements()) == 0 {
		return diags
	}
	if !config.AppType.IsUnknown() {
		appType := config.AppType.ValueString()
		if appType == "" {
			appType = "enterprise"
		}
		if appType != "tunnel" {
			diags.AddAttributeError(path.Root("tunnel_internal_hosts"), "Invalid Tunnel Hosts", fmt.Sprintf(
				"tunnel_internal_hosts applies only to tunnel applications, but app_type is %q; the API ignores the hosts of other applications",
				appType))
			return diags
		}
	}
	if !config.ClientAppMode.IsUnknown() && config.ClientAppMode.ValueString() != "tunnel" {
		diags.AddAttributeError(path.Root("tunnel_internal_hosts"), "Invalid Tunnel Hosts",
			"tunnel_internal_hosts applies only to applications with client_app_mode \"tunnel\"; the API ignores the hosts of other applications")
	}
	return diags
}

// Delete deletes the application.
func (r *applicationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	tflog.Debug(ctx, "EAA Application Resource Delete")

	var state applicationResourceModel
	if resp.Diagnostics.Append(req.State.Get(ctx, &state)...); resp.Diagnostics.HasError() {
		return
	}

	appUUID := state.UUIDURL.ValueString()
	err := r.Client.GetEAA().DeleteApplication(ctx, eaa.DeleteApplicationRequest{AppUUIDURL: appUUID, ContractID: state.ContractID.ValueString()})
	if err == nil || isNotFound(err) {
		return
	}
	resp.Diagnostics.AddError("Failed to Delete Application", fmt.Sprintf("application %s: %s", appUUID, err))
}

// ImportState imports an application by `uuid_url,contract_id`.
func (r *applicationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	tflog.Debug(ctx, "EAA Application Resource ImportState")

	parts, err := text.ImportIDSplitter("uuid_url,contract_id").AcceptLen(2).Split(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Incorrect Import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("uuid_url"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("contract_id"), parts[1])...)
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importingKey, []byte("true"))...)
}

// createApplicationRequest builds the minimal POST, no advanced settings, so the backend applies
// its profile-aware defaults.
func createApplicationRequest(plan applicationResourceModel) eaa.CreateApplicationRequest {
	appProfile, _ := appProfileEnum.toID(plan.AppProfile.ValueString())
	appType, _ := appTypeEnum.toID(plan.AppType.ValueString())
	clientAppMode, _ := clientAppModeEnum.toID(plan.ClientAppMode.ValueString())
	return eaa.CreateApplicationRequest{
		Name:          plan.Name.ValueString(),
		Description:   plan.Description.ValueStringPointer(),
		AppProfile:    appProfile,
		AppType:       appType,
		ClientAppMode: clientAppMode,
	}
}

// applyApplication runs every step after the application exists: the full PUT built from the current application,
// the agents, the app authentication, the access control service and the deploy. state is nil on create.
// The server generates the WS-Federation idp entity_id and self-signed sign_cert in the PUT, from the identity
// provider assigned at that moment, so the PUT is sent again when this apply assigned an identity provider.
func (r *applicationResource) applyApplication(ctx context.Context, plan, config applicationResourceModel, state *applicationResourceModel) (diags diag.Diagnostics) {
	client := r.Client.GetEAA()
	appUUID := plan.UUIDURL.ValueString()
	contractID := plan.ContractID.ValueString()

	app, err := client.GetApplication(ctx, eaa.GetApplicationRequest{AppUUIDURL: appUUID, ContractID: contractID})
	if err != nil {
		diags.AddError("Failed to Read Application", fmt.Sprintf("application %s: %s", appUUID, err))
		return diags
	}

	body, d := buildUpdateBody(ctx, client, plan, config, app)
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}

	// The API rejects a host change on a deployed application, so it's revoked from deployment before the first PUT;
	// the deploy at the end of the apply deploys it again with the new host.
	if state != nil && hostChanged(plan, *state) && app.AppDeployed {
		if _, err := client.RevokeApplication(ctx, eaa.RevokeApplicationRequest{AppUUIDURL: appUUID, ContractID: contractID}); err != nil {
			diags.AddError("Failed to Revoke Application",
				fmt.Sprintf("application %s must be revoked from deployment to change its host: %s", appUUID, err))
			return diags
		}
		diags.AddWarning("Application Redeployed", fmt.Sprintf("The API doesn't allow changing the host of a deployed "+
			"application, so application %s was revoked from deployment before the update and is deployed again after "+
			"it. It's unavailable until the deployment completes.", appUUID))
		defer func() {
			if diags.HasError() {
				diags.AddWarning("Application Not Deployed", fmt.Sprintf("Application %s was revoked from deployment to "+
					"change its host and stays undeployed until it's deployed again. The next plan deploys it unless "+
					"the API reports it isn't ready to be deployed.", appUUID))
			}
		}()
	}

	body, d = updateApplicationSettings(ctx, client, appUUID, body, app.AdvancedSettings)
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}

	if state == nil || !plan.Agents.Equal(state.Agents) {
		diags.Append(reconcileAgents(ctx, client, appUUID, contractID, plan.Agents, state == nil)...)
		if diags.HasError() {
			return diags
		}
	}

	idpAssigned, d := reconcileAppAuthentication(ctx, client, plan, state)
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}
	if idpAssigned && selectAuthProtocol(config) == authWSFed {
		if putApplication(ctx, client, appUUID, body, body, &diags); diags.HasError() {
			return diags
		}
	}

	diags.Append(reconcileService(ctx, client, plan, state)...)
	if diags.HasError() {
		return diags
	}

	diags.Append(deployApplication(ctx, client, appUUID, contractID)...)
	return diags
}

// hostChanged reports whether the plan changes the external host of the application, which the host or the domain
// make up.
func hostChanged(plan, state applicationResourceModel) bool {
	return !plan.Host.Equal(state.Host) || !plan.Domain.Equal(state.Domain)
}

// readAfterApply reads the application at the end of Create and Update.
func (r *applicationResource) readAfterApply(ctx context.Context, plan applicationResourceModel) (applicationResourceModel, diag.Diagnostics) {
	state, notFound, diags := readApplication(ctx, r.Client.GetEAA(), plan, false)
	if diags.HasError() {
		return state, diags
	}
	if notFound {
		diags.AddError("Failed to Read Application", fmt.Sprintf("application %s was not found after it was applied", plan.UUIDURL.ValueString()))
		return state, diags
	}
	if tf.IsKnown(plan.AdvancedSettings) {
		// The backend may drop or rewrite a key it gets. Keeping the planned map avoids failing the apply with
		// an inconsistent result; the next refresh shows the difference as drift.
		state.AdvancedSettings = plan.AdvancedSettings
	}
	return state, diags
}

// buildUpdateBody builds the PUT body. The PUT replaces the whole application, so the body starts from the current
// application and only the values the configuration manages are changed (SDK contract on UpdateApplicationBody).
func buildUpdateBody(ctx context.Context, client eaa.EAA, plan, config applicationResourceModel, app *eaa.ApplicationResponse) (eaa.UpdateApplicationBody, diag.Diagnostics) {
	var diags diag.Diagnostics

	body := eaa.UpdateApplicationBody{
		Name:                   plan.Name.ValueString(),
		Description:            plan.Description.ValueStringPointer(),
		AppProfile:             app.AppProfile,
		AppType:                app.AppType,
		ClientAppMode:          app.ClientAppMode,
		Host:                   app.Host,
		BookmarkURL:            plan.BookmarkURL.ValueString(),
		AppLogo:                app.AppLogo,
		OrigTLS:                app.OrigTLS,
		OriginHost:             app.OriginHost,
		OriginPort:             app.OriginPort,
		POP:                    app.POP,
		AuthType:               app.AuthType,
		Cert:                   app.Cert,
		AuthEnabled:            plan.AuthEnabled.ValueString(),
		SSLCACert:              app.SSLCACert,
		TLSSuiteName:           app.TLSSuiteName,
		AppProfileID:           app.AppProfileID,
		RDPVersion:             app.RDPVersion,
		SupportedClientVersion: app.SupportedClientVersion,
		SAML:                   app.SAML,
		SAMLSettings:           app.SAMLSettings,
		OIDC:                   app.OIDC,
		FQDNBridgeEnabled:      app.FQDNBridgeEnabled,
		WSFED:                  app.WSFED,
		WSFEDSettings:          app.WSFEDSettings,
		AdvancedSettings:       app.AdvancedSettings,
		Domain:                 domainWire(plan.Domain, app.Domain),
	}
	if tf.IsKnown(plan.Host) {
		body.Host = plan.Host.ValueStringPointer()
	}
	if tf.IsKnown(plan.TLSSuiteName) {
		body.TLSSuiteName = plan.TLSSuiteName.ValueStringPointer()
	}
	if tf.IsKnown(plan.OriginHost) {
		body.OriginHost = plan.OriginHost.ValueStringPointer()
	}
	if tf.IsKnown(plan.OrigTLS) {
		body.OrigTLS = plan.OrigTLS.ValueString()
	}
	if tf.IsKnown(plan.OriginPort) {
		body.OriginPort = plan.OriginPort.ValueInt64()
	}

	var servers []serverModel
	diags.Append(plan.Servers.ElementsAs(ctx, &servers, false)...)
	body.Servers = make([]eaa.Server, 0, len(servers))
	for _, s := range servers {
		body.Servers = append(body.Servers, eaa.Server{
			OriginHost:     s.OriginHost.ValueString(),
			OrigTLS:        s.OrigTLS.ValueBool(),
			OriginPort:     s.OriginPort.ValueInt64(),
			OriginProtocol: s.OriginProtocol.ValueString(),
		})
	}

	var hosts []tunnelHostModel
	diags.Append(plan.TunnelInternalHosts.ElementsAs(ctx, &hosts, false)...)
	body.TunnelInternalHosts = make([]eaa.TunnelInternalHost, 0, len(hosts))
	for _, h := range hosts {
		body.TunnelInternalHosts = append(body.TunnelInternalHosts, eaa.TunnelInternalHost{
			Host:      h.Host.ValueString(),
			PortRange: h.PortRange.ValueString(),
			ProtoType: h.ProtoType.ValueInt64(),
		})
	}

	contractID := plan.ContractID.ValueString()

	category, err := resolveAppCategory(ctx, client, contractID, plan.AppCategory)
	if err != nil {
		diags.AddError("Failed to Find App Category", fmt.Sprintf("application %s: %s", app.UUIDURL, err))
		return body, diags
	}
	body.AppCategory = category

	// Without app_bundle the key is omitted from the body, which clears the bundle.
	if tf.IsKnown(plan.AppBundle) {
		if body.AppBundle, err = resolveAppBundle(ctx, client, contractID, plan.AppBundle.ValueString()); err != nil {
			diags.AddError("Failed to Find App Bundle", fmt.Sprintf("application %s: %s", app.UUIDURL, err))
			return body, diags
		}
	}

	if tf.IsKnown(plan.POPRegion) && plan.POPRegion.ValueString() != app.POPRegion {
		if body.POP, err = resolvePOP(ctx, client, plan.POPRegion.ValueString()); err != nil {
			diags.AddError("Failed to Find POP", fmt.Sprintf("application %s: %s", app.UUIDURL, err))
			return body, diags
		}
	}

	if plan.Domain.ValueString() == "custom" {
		cert, err := customDomainCert(ctx, client, contractID, plan, types.StringPointerValue(body.Host).ValueString())
		if err != nil {
			diags.AddError("Failed to Find Certificate", fmt.Sprintf("application %s: %s", app.UUIDURL, err))
			return body, diags
		}
		if cert != nil {
			body.Cert = cert
		}
	}

	// Only the keys in the configuration are sent: with advanced_settings removed from the configuration, the
	// state's keys aren't managed any more.
	protocol := selectAuthProtocol(config)
	settings, err := overlayAdvancedSettings(app.AdvancedSettings, config.AdvancedSettings.knownElements(), protocol)
	if err != nil {
		diags.AddError("Invalid Advanced Settings", err.Error())
		return body, diags
	}
	body.AdvancedSettings = settings

	diags.Append(applyAuthSettings(ctx, &body, plan, protocol, app)...)
	return body, diags
}

// domainWire returns the domain id the PUT sends: the configured one, else the current one, else the Akamai domain.
func domainWire(planned types.String, current int64) string {
	if id, ok := appDomainEnum.toID(planned.ValueString()); tf.IsKnown(planned) && ok {
		return strconv.FormatInt(id, 10)
	}
	if current != 0 {
		return strconv.FormatInt(current, 10)
	}
	return strconv.FormatInt(wappDomainID, 10)
}

// deployApplication deploys the application. A response without a command id means the application
// wasn't ready to deploy; that's a warning, not an error.
func deployApplication(ctx context.Context, client eaa.EAA, appUUID, contractID string) diag.Diagnostics {
	var diags diag.Diagnostics
	deployed, err := client.DeployApplication(ctx, eaa.DeployApplicationRequest{
		AppUUIDURL: appUUID,
		ContractID: contractID,
		Body:       eaa.DeployApplicationBody{DeployNote: deployNote},
	})
	if err != nil {
		diags.AddError("Failed to Deploy Application", fmt.Sprintf("application %s: %s", appUUID, err))
		return diags
	}
	if deployed.CMDID == "" {
		diags.AddWarning("Application Not Deployed", "Application was not deployed because it is not ready. Check the EAA portal for details.")
	}
	return diags
}

// readApplication reads the application and everything the resource manages for it. prior is the plan (after
// create/update) or the prior state (on refresh and import): it supplies contract_id, the values the API doesn't
// return and the list order to keep. The returned bool is true when the application no longer exists.
func readApplication(ctx context.Context, client eaa.EAA, prior applicationResourceModel, importing bool) (applicationResourceModel, bool, diag.Diagnostics) {
	var diags diag.Diagnostics
	appUUID := prior.UUIDURL.ValueString()
	contractID := prior.ContractID.ValueString()

	app, err := client.GetApplication(ctx, eaa.GetApplicationRequest{AppUUIDURL: appUUID, ContractID: contractID})
	if err != nil {
		if isNotFound(err) {
			return prior, true, diags
		}
		diags.AddError("Failed to Read Application", fmt.Sprintf("application %s: %s", appUUID, err))
		return prior, false, diags
	}

	model := prior
	// Imported state starts with null blocks; the state holds empty lists for blocks the configuration doesn't have.
	for _, block := range []struct {
		value    *types.List
		elemType attr.Type
	}{
		{&model.SAMLSettings, types.ObjectType{AttrTypes: samlSettingsModel{}.attrTypes()}},
		{&model.WSFedSettings, types.ObjectType{AttrTypes: wsfedSettingsModel{}.attrTypes()}},
		{&model.OIDCSettings, types.ObjectType{AttrTypes: oidcSettingsModel{}.attrTypes()}},
		{&model.AppAuthentication, types.ObjectType{AttrTypes: appAuthenticationModel{}.attrTypes()}},
		{&model.Service, types.ObjectType{AttrTypes: serviceModel{}.attrTypes()}},
	} {
		if block.value.IsNull() {
			*block.value = types.ListValueMust(block.elemType, []attr.Value{})
		}
	}

	diags.Append(mapApplicationResponse(ctx, &model, app)...)
	if diags.HasError() {
		return model, false, diags
	}

	model.AppBundle = types.StringNull()
	if app.AppBundle != "" {
		bundles, err := listAppBundles(ctx, client, contractID)
		if err != nil {
			diags.AddError("Failed to Read App Bundle", fmt.Sprintf("app bundle %s of application %s: %s", app.AppBundle, appUUID, err))
			return model, false, diags
		}
		for _, bundle := range bundles {
			if bundle.UUIDURL == app.AppBundle {
				model.AppBundle = types.StringValue(bundle.Name)
			}
		}
		if model.AppBundle.IsNull() {
			diags.AddWarning("App Bundle Not Found",
				fmt.Sprintf("App bundle %s of application %s was not found, so app_bundle is null.", app.AppBundle, appUUID))
		}
	}

	if app.Cert != nil && *app.Cert != "" {
		cert, err := client.GetCertificate(ctx, eaa.GetCertificateRequest{CertUUIDURL: *app.Cert, ContractID: contractID})
		if err != nil {
			diags.AddError("Failed to Read Certificate", fmt.Sprintf("certificate %s of application %s: %s", *app.Cert, appUUID, err))
			return model, false, diags
		}
		model.CertBody = tf.StringValueOrNullIfEmpty(cert.Cert)
		model.CertName = tf.StringValueOrNullIfEmpty(cert.Name)
		model.CertType = types.StringValue(certTypeName(cert.CertType))
	}

	model.AdvancedSettings = newAdvancedSettingsNull()
	if importing || tf.IsKnown(prior.AdvancedSettings) {
		settings, err := extractAdvancedSettings(app.AdvancedSettings, prior.AdvancedSettings.knownElements(), importing, protocolFromFlags(app))
		if err != nil {
			diags.AddError("Failed to Read Advanced Settings", fmt.Sprintf("application %s: %s", appUUID, err))
			return model, false, diags
		}
		model.AdvancedSettings = newAdvancedSettingsValue(settings)
	}

	var d diag.Diagnostics
	model.Agents, d = readAgents(ctx, client, appUUID, contractID, prior.Agents)
	diags.Append(d...)
	if diags.HasError() {
		return model, false, diags
	}

	model.AppAuthentication, d = readAppAuthentication(ctx, client, appUUID, contractID, model.AuthEnabled.ValueString(), prior.AppAuthentication, importing)
	diags.Append(d...)
	if diags.HasError() {
		return model, false, diags
	}

	model.Service, d = readService(ctx, client, appUUID, contractID, prior.Service, importing)
	diags.Append(d...)
	if diags.HasError() {
		return model, false, diags
	}

	model.SAMLSettings, d = readSAMLSettings(ctx, prior.SAMLSettings, app, importing)
	diags.Append(d...)
	model.WSFedSettings, d = readWSFedSettings(ctx, prior.WSFedSettings, app, importing)
	diags.Append(d...)
	model.OIDCSettings, d = readOIDCSettings(ctx, prior.OIDCSettings, app, importing)
	diags.Append(d...)

	return model, false, diags
}

// mapApplicationResponse maps the application response onto m. Values the API doesn't return (protocol, the
// assignment blocks, …) are left as they are in m.
func mapApplicationResponse(ctx context.Context, m *applicationResourceModel, app *eaa.ApplicationResponse) diag.Diagnostics {
	var diags diag.Diagnostics

	m.UUIDURL = types.StringValue(app.UUIDURL)
	m.Name = types.StringValue(app.Name)
	m.Description = stringOrNull(app.Description)
	m.AppProfile = types.StringValue(appProfileEnum.toName(app.AppProfile))
	m.AppType = types.StringValue(appTypeEnum.toName(app.AppType))
	m.ClientAppMode = types.StringValue(clientAppModeEnum.toName(app.ClientAppMode))
	m.Host = stringOrNull(app.Host)
	m.BookmarkURL = tf.StringValueOrNullIfEmpty(app.BookmarkURL)
	m.TLSSuiteName = stringOrNull(app.TLSSuiteName)
	m.Domain = types.StringNull()
	if app.Domain != 0 {
		m.Domain = types.StringValue(appDomainEnum.toName(app.Domain))
	}
	m.DomainSuffix = tf.StringValueOrNullIfEmpty(app.DomainSuffix)
	m.OriginHost = stringOrNull(app.OriginHost)
	m.OrigTLS = tf.StringValueOrNullIfEmpty(app.OrigTLS)
	m.OriginPort = int64OrNull(app.OriginPort)
	m.POP = tf.StringValueOrNullIfEmpty(app.POP)
	m.POPName = tf.StringValueOrNullIfEmpty(app.POPName)
	m.POPRegion = tf.StringValueOrNullIfEmpty(app.POPRegion)
	m.AuthEnabled = types.StringValue("false")
	if app.AuthEnabled != "" {
		m.AuthEnabled = types.StringValue(app.AuthEnabled)
	}
	m.SAML = types.BoolValue(app.SAML)
	m.OIDC = types.BoolValue(app.OIDC)
	m.WSFed = types.BoolValue(app.WSFED)
	m.AppOperational = types.Int64Value(app.AppOperational)
	m.AppStatus = types.Int64Value(app.AppStatus)
	m.AppDeployed = types.BoolValue(app.AppDeployed)
	m.CName = stringOrNull(app.CName)
	m.AppCategory = tf.StringValueOrNullIfEmpty(app.AppCategory.Name)
	m.Cert = stringOrNull(app.Cert)
	m.CertName = knownOrNull(m.CertName)
	m.CertType = knownOrNull(m.CertType)
	m.CertBody = knownOrNull(m.CertBody)

	var d diag.Diagnostics
	m.AdvancedSettingsGenerated, d = advancedSettingsGeneratedValue(ctx, app.AdvancedSettings)
	diags.Append(d...)

	refs := make([]oidcClientRefModel, 0, len(app.OIDCClients))
	for _, c := range app.OIDCClients {
		refs = append(refs, oidcClientRefModel{UUIDURL: tf.StringValueOrNullIfEmpty(c.UUIDURL), Name: tf.StringValueOrNullIfEmpty(c.Name)})
	}
	m.OIDCClients, d = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: oidcClientRefModel{}.attrTypes()}, refs)
	diags.Append(d...)

	m.Servers, d = readServers(ctx, m.Servers, app.Servers)
	diags.Append(d...)
	m.TunnelInternalHosts, d = readTunnelHosts(ctx, m.TunnelInternalHosts, app.TunnelInternalHosts)
	diags.Append(d...)

	return diags
}

// readServers maps the API servers. orig_tls is never read from the API: it's carried over from the prior
// server with the same host, port and protocol, and is null when there's none.
func readServers(ctx context.Context, prior types.Set, api []eaa.Server) (types.Set, diag.Diagnostics) {
	var diags diag.Diagnostics
	key := func(host string, port int64, protocol string) string {
		return fmt.Sprintf("%s|%d|%s", host, port, protocol)
	}

	var priorServers []serverModel
	if tf.IsKnown(prior) {
		diags.Append(prior.ElementsAs(ctx, &priorServers, false)...)
	}
	origTLS := make(map[string]types.Bool, len(priorServers))
	for _, s := range priorServers {
		origTLS[key(s.OriginHost.ValueString(), s.OriginPort.ValueInt64(), s.OriginProtocol.ValueString())] = s.OrigTLS
	}

	servers := make([]serverModel, 0, len(api))
	for _, s := range api {
		tls, ok := origTLS[key(s.OriginHost, s.OriginPort, s.OriginProtocol)]
		if !ok {
			tls = types.BoolNull()
		}
		servers = append(servers, serverModel{
			OriginHost:     tf.StringValueOrNullIfEmpty(s.OriginHost),
			OrigTLS:        tls,
			OriginPort:     int64OrNull(s.OriginPort),
			OriginProtocol: tf.StringValueOrNullIfEmpty(s.OriginProtocol),
		})
	}
	set, d := types.SetValueFrom(ctx, types.ObjectType{AttrTypes: serverModel{}.attrTypes()}, servers)
	diags.Append(d...)
	return set, diags
}

// readTunnelHosts maps the API tunnel hosts, in the prior order. The API returns a placeholder host with an
// empty name when the application has none; a stored host always has a name, so hosts without one are left out.
func readTunnelHosts(ctx context.Context, prior types.List, api []eaa.TunnelInternalHost) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics
	api = slices.DeleteFunc(slices.Clone(api), func(h eaa.TunnelInternalHost) bool { return h.Host == "" })
	key := func(host, portRange string, protoType int64) string {
		return fmt.Sprintf("%s|%s|%d", host, portRange, protoType)
	}

	var priorHosts []tunnelHostModel
	if tf.IsKnown(prior) {
		diags.Append(prior.ElementsAs(ctx, &priorHosts, false)...)
	}
	priorKeys := make([]string, 0, len(priorHosts))
	for _, h := range priorHosts {
		priorKeys = append(priorKeys, key(h.Host.ValueString(), h.PortRange.ValueString(), h.ProtoType.ValueInt64()))
	}

	ordered := orderLike(api, priorKeys, func(h eaa.TunnelInternalHost) string { return key(h.Host, h.PortRange, h.ProtoType) })
	hosts := make([]tunnelHostModel, 0, len(ordered))
	for _, h := range ordered {
		hosts = append(hosts, tunnelHostModel{
			Host:      tf.StringValueOrNullIfEmpty(h.Host),
			PortRange: tf.StringValueOrNullIfEmpty(h.PortRange),
			ProtoType: int64OrNull(h.ProtoType),
		})
	}
	list, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: tunnelHostModel{}.attrTypes()}, hosts)
	diags.Append(d...)
	return list, diags
}
