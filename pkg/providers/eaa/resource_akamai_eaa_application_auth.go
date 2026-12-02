package eaa

import (
	"context"
	"fmt"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type (
	samlSettingsModel struct {
		SP      types.List `tfsdk:"sp"`
		IDP     types.List `tfsdk:"idp"`
		Subject types.List `tfsdk:"subject"`
		Attrmap types.List `tfsdk:"attrmap"`
	}

	samlSPModel struct {
		EntityID  types.String `tfsdk:"entity_id"`
		ACSURL    types.String `tfsdk:"acs_url"`
		SLOURL    types.String `tfsdk:"slo_url"`
		DSTURL    types.String `tfsdk:"dst_url"`
		RespBind  types.String `tfsdk:"resp_bind"`
		TokenLife types.Int64  `tfsdk:"token_life"`
		EncrAlgo  types.String `tfsdk:"encr_algo"`
	}

	samlIDPModel struct {
		EntityID   types.String `tfsdk:"entity_id"`
		SignAlgo   types.String `tfsdk:"sign_algo"`
		SignCert   types.String `tfsdk:"sign_cert"`
		SignKey    types.String `tfsdk:"sign_key"`
		SelfSigned types.Bool   `tfsdk:"self_signed"`
	}

	samlSubjectModel struct {
		Fmt types.String `tfsdk:"fmt"`
		Src types.String `tfsdk:"src"`
	}

	samlAttrMapModel struct {
		Name  types.String `tfsdk:"name"`
		Fname types.String `tfsdk:"fname"`
		Fmt   types.String `tfsdk:"fmt"`
		Val   types.String `tfsdk:"val"`
		Src   types.String `tfsdk:"src"`
		Rule  types.String `tfsdk:"rule"`
	}

	wsfedSettingsModel struct {
		SP      types.List `tfsdk:"sp"`
		IDP     types.List `tfsdk:"idp"`
		Subject types.List `tfsdk:"subject"`
		Attrmap types.List `tfsdk:"attrmap"`
	}

	wsfedSPModel struct {
		EntityID  types.String `tfsdk:"entity_id"`
		SLOURL    types.String `tfsdk:"slo_url"`
		DSTURL    types.String `tfsdk:"dst_url"`
		RespBind  types.String `tfsdk:"resp_bind"`
		TokenLife types.Int64  `tfsdk:"token_life"`
		EncrAlgo  types.String `tfsdk:"encr_algo"`
	}

	wsfedIDPModel struct {
		EntityID   types.String `tfsdk:"entity_id"`
		SignAlgo   types.String `tfsdk:"sign_algo"`
		SignCert   types.String `tfsdk:"sign_cert"`
		SignKey    types.String `tfsdk:"sign_key"`
		SelfSigned types.Bool   `tfsdk:"self_signed"`
	}

	wsfedSubjectModel struct {
		Fmt       types.String `tfsdk:"fmt"`
		CustomFmt types.String `tfsdk:"custom_fmt"`
		Src       types.String `tfsdk:"src"`
		Val       types.String `tfsdk:"val"`
		Rule      types.String `tfsdk:"rule"`
	}

	wsfedAttrMapModel struct {
		Name      types.String `tfsdk:"name"`
		Fmt       types.String `tfsdk:"fmt"`
		CustomFmt types.String `tfsdk:"custom_fmt"`
		Val       types.String `tfsdk:"val"`
		Src       types.String `tfsdk:"src"`
		Rule      types.String `tfsdk:"rule"`
	}

	oidcSettingsModel struct {
		AuthorizationEndpoint types.String `tfsdk:"authorization_endpoint"`
		TokenEndpoint         types.String `tfsdk:"token_endpoint"`
		UserinfoEndpoint      types.String `tfsdk:"userinfo_endpoint"`
		JWKSURI               types.String `tfsdk:"jwks_uri"`
		DiscoveryURL          types.String `tfsdk:"discovery_url"`
		CertsURI              types.String `tfsdk:"certs_uri"`
		CheckSessionIframe    types.String `tfsdk:"check_session_iframe"`
		EndSessionEndpoint    types.String `tfsdk:"end_session_endpoint"`
		OpenIDMetadata        types.String `tfsdk:"openid_metadata"`
		OIDCClients           types.List   `tfsdk:"oidc_clients"`
	}

	oidcClientModel struct {
		ClientName            types.String `tfsdk:"client_name"`
		ClientID              types.String `tfsdk:"client_id"`
		ResponseType          types.List   `tfsdk:"response_type"`
		ImplicitGrant         types.Bool   `tfsdk:"implicit_grant"`
		Type                  types.String `tfsdk:"type"`
		RedirectURIs          types.List   `tfsdk:"redirect_uris"`
		JavaScriptOrigins     types.List   `tfsdk:"javascript_origins"`
		LogoutURL             types.String `tfsdk:"logout_url"`
		LogoutSessionRequired types.Bool   `tfsdk:"logout_session_required"`
		PostLogoutRedirectURI types.List   `tfsdk:"post_logout_redirect_uri"`
		Metadata              types.String `tfsdk:"metadata"`
		Claims                types.List   `tfsdk:"claims"`
	}

	oidcClaimModel struct {
		Name  types.String `tfsdk:"name"`
		Scope types.String `tfsdk:"scope"`
		Val   types.String `tfsdk:"val"`
		Src   types.String `tfsdk:"src"`
		Rule  types.String `tfsdk:"rule"`
	}
)

func (samlSettingsModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"sp":      types.ListType{ElemType: types.ObjectType{AttrTypes: samlSPModel{}.attrTypes()}},
		"idp":     types.ListType{ElemType: types.ObjectType{AttrTypes: samlIDPModel{}.attrTypes()}},
		"subject": types.ListType{ElemType: types.ObjectType{AttrTypes: samlSubjectModel{}.attrTypes()}},
		"attrmap": types.ListType{ElemType: types.ObjectType{AttrTypes: samlAttrMapModel{}.attrTypes()}},
	}
}

func (samlSPModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"entity_id":  types.StringType,
		"acs_url":    types.StringType,
		"slo_url":    types.StringType,
		"dst_url":    types.StringType,
		"resp_bind":  types.StringType,
		"token_life": types.Int64Type,
		"encr_algo":  types.StringType,
	}
}

func (samlIDPModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"entity_id":   types.StringType,
		"sign_algo":   types.StringType,
		"sign_cert":   types.StringType,
		"sign_key":    types.StringType,
		"self_signed": types.BoolType,
	}
}

func (samlSubjectModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{"fmt": types.StringType, "src": types.StringType}
}

func (samlAttrMapModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name": types.StringType, "fname": types.StringType, "fmt": types.StringType,
		"val": types.StringType, "src": types.StringType, "rule": types.StringType,
	}
}

func (wsfedSettingsModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"sp":      types.ListType{ElemType: types.ObjectType{AttrTypes: wsfedSPModel{}.attrTypes()}},
		"idp":     types.ListType{ElemType: types.ObjectType{AttrTypes: wsfedIDPModel{}.attrTypes()}},
		"subject": types.ListType{ElemType: types.ObjectType{AttrTypes: wsfedSubjectModel{}.attrTypes()}},
		"attrmap": types.ListType{ElemType: types.ObjectType{AttrTypes: wsfedAttrMapModel{}.attrTypes()}},
	}
}

func (wsfedSPModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"entity_id":  types.StringType,
		"slo_url":    types.StringType,
		"dst_url":    types.StringType,
		"resp_bind":  types.StringType,
		"token_life": types.Int64Type,
		"encr_algo":  types.StringType,
	}
}

func (wsfedIDPModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"entity_id":   types.StringType,
		"sign_algo":   types.StringType,
		"sign_cert":   types.StringType,
		"sign_key":    types.StringType,
		"self_signed": types.BoolType,
	}
}

func (wsfedSubjectModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"fmt": types.StringType, "custom_fmt": types.StringType, "src": types.StringType,
		"val": types.StringType, "rule": types.StringType,
	}
}

func (wsfedAttrMapModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name": types.StringType, "fmt": types.StringType, "custom_fmt": types.StringType,
		"val": types.StringType, "src": types.StringType, "rule": types.StringType,
	}
}

func (oidcSettingsModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"authorization_endpoint": types.StringType,
		"token_endpoint":         types.StringType,
		"userinfo_endpoint":      types.StringType,
		"jwks_uri":               types.StringType,
		"discovery_url":          types.StringType,
		"certs_uri":              types.StringType,
		"check_session_iframe":   types.StringType,
		"end_session_endpoint":   types.StringType,
		"openid_metadata":        types.StringType,
		"oidc_clients":           types.ListType{ElemType: types.ObjectType{AttrTypes: oidcClientModel{}.attrTypes()}},
	}
}

func (oidcClientModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"client_name":              types.StringType,
		"client_id":                types.StringType,
		"response_type":            types.ListType{ElemType: types.StringType},
		"implicit_grant":           types.BoolType,
		"type":                     types.StringType,
		"redirect_uris":            types.ListType{ElemType: types.StringType},
		"javascript_origins":       types.ListType{ElemType: types.StringType},
		"logout_url":               types.StringType,
		"logout_session_required":  types.BoolType,
		"post_logout_redirect_uri": types.ListType{ElemType: types.StringType},
		"metadata":                 types.StringType,
		"claims":                   types.ListType{ElemType: types.ObjectType{AttrTypes: oidcClaimModel{}.attrTypes()}},
	}
}

func (oidcClaimModel) attrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name": types.StringType, "scope": types.StringType, "val": types.StringType,
		"src": types.StringType, "rule": types.StringType,
	}
}

var (
	// protocolNames maps the protocol values of a SaaS application to the protocol they select.
	protocolNames = map[string]authProtocol{
		"SAML": authSAML, "SAML2.0": authSAML,
		"OIDC": authOIDC, "OpenID Connect 1.0": authOIDC,
		"WSFed": authWSFed, "WS-Federation": authWSFed,
	}

	// appAuthProtocols maps the advanced_settings.app_auth values that select a protocol.
	appAuthProtocols = map[string]authProtocol{
		"saml": authSAML, "SAML2.0": authSAML,
		"oidc": authOIDC, "OpenID Connect 1.0": authOIDC,
		"wsfed": authWSFed, "WS-Federation": authWSFed,
	}
)

// selectAuthProtocol returns the protocol the configuration selects, from the configuration only: the protocol
// of a SaaS application, else advanced_settings.app_auth, else the settings block present (SAML before OpenID
// Connect before WS-Federation).
func selectAuthProtocol(config applicationResourceModel) authProtocol {
	protocol, _ := resolveAuthProtocol(config)
	return protocol
}

// resolveAuthProtocol returns the protocol selectAuthProtocol selects. known is false when a value read before the
// deciding one is unknown, so the protocol may turn out to be another; unknown values select nothing.
func resolveAuthProtocol(config applicationResourceModel) (protocol authProtocol, known bool) {
	known = !config.AppType.IsUnknown()
	if config.AppType.ValueString() == "saas" {
		known = known && !config.Protocol.IsUnknown()
		if protocol, ok := protocolNames[config.Protocol.ValueString()]; ok {
			return protocol, known
		}
	}
	known = known && !config.AdvancedSettings.isUnknown("app_auth")
	if protocol, ok := appAuthProtocols[config.AdvancedSettings.knownElements()["app_auth"]]; ok {
		return protocol, known
	}
	for _, block := range authSettingsBlocks {
		settings := block.settings(config)
		known = known && !settings.IsUnknown()
		if len(settings.Elements()) > 0 {
			return block.protocol, known
		}
	}
	return authNone, known
}

// authSettingsBlock is a protocol settings block, in the order the blocks select a protocol.
type authSettingsBlock struct {
	name     string
	protocol authProtocol
	settings func(applicationResourceModel) types.List
}

var (
	authSettingsBlocks = []authSettingsBlock{
		{name: "saml_settings", protocol: authSAML, settings: func(m applicationResourceModel) types.List { return m.SAMLSettings }},
		{name: "oidc_settings", protocol: authOIDC, settings: func(m applicationResourceModel) types.List { return m.OIDCSettings }},
		{name: "wsfed_settings", protocol: authWSFed, settings: func(m applicationResourceModel) types.List { return m.WSFedSettings }},
	}

	authProtocolTitles = map[authProtocol]string{authSAML: "SAML", authOIDC: "OpenID Connect", authWSFed: "WS-Federation"}
)

// validateAuthSettingsBlocks returns an error for each settings block of a protocol other than the one the
// configuration selects: the PUT sends only the settings of the selected protocol, so the block wouldn't be applied.
// Nothing is checked while the selected protocol is unknown.
func validateAuthSettingsBlocks(config applicationResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	protocol, known := resolveAuthProtocol(config)
	if !known || protocol == authNone {
		return diags
	}
	for _, block := range authSettingsBlocks {
		if block.protocol == protocol || len(block.settings(config).Elements()) == 0 {
			continue
		}
		diags.AddAttributeError(path.Root(block.name), "Conflicting Authentication Settings",
			fmt.Sprintf("%s configures %s, but the configuration selects %s; remove %s or select %s",
				block.name, authProtocolTitles[block.protocol], authProtocolTitles[protocol], block.name, authProtocolTitles[block.protocol]))
	}
	return diags
}

// protocolFromFlags returns the protocol the API flags of the application enable.
func protocolFromFlags(app *eaa.ApplicationResponse) authProtocol {
	switch {
	case app.SAML:
		return authSAML
	case app.OIDC:
		return authOIDC
	case app.WSFED:
		return authWSFed
	}
	return authNone
}

// applyAuthSettings sets the protocol flags and settings of the PUT body. Exactly one flag is true when a
// protocol is selected, and all three are always sent: leaving out oidc deletes the OpenID Connect clients. With no
// protocol selected the flags and settings of the current application are kept.
func applyAuthSettings(ctx context.Context, body *eaa.UpdateApplicationBody, plan applicationResourceModel, protocol authProtocol, app *eaa.ApplicationResponse) diag.Diagnostics {
	var diags diag.Diagnostics
	switch protocol {
	case authSAML:
		body.SAML, body.OIDC, body.WSFED = true, false, false
		var d diag.Diagnostics
		body.SAMLSettings, d = samlSettingsBody(ctx, plan.SAMLSettings, app.SAMLSettings)
		diags.Append(d...)
	case authOIDC:
		body.SAML, body.OIDC, body.WSFED = false, true, false
	case authWSFed:
		body.SAML, body.OIDC, body.WSFED = false, false, true
		var d diag.Diagnostics
		body.WSFEDSettings, d = wsfedSettingsBody(ctx, plan.WSFedSettings, app.WSFEDSettings)
		diags.Append(d...)
	}
	return diags
}

// defaultSAMLConfig returns the SAML settings the PUT starts from when the application has none, as on a new
// application: the backend rejects the empty bindings of a zero-value configuration.
func defaultSAMLConfig() eaa.SAMLConfig {
	return eaa.SAMLConfig{
		SP:      eaa.SPConfig{ReqBind: "redirect", EncrAlgo: "aes256-cbc", SLOReqVerify: true, SLOBind: "post"},
		IDP:     eaa.IDPConfig{SelfSigned: true, SignAlgo: "SHA256", RespBind: "post"},
		Subject: eaa.SubjectConfig{Fmt: "email", Src: "user.email"},
		Attrmap: []eaa.AttrMapping{},
	}
}

// defaultWSFedConfig returns the WS-Federation settings the PUT starts from when the application has none, like
// defaultSAMLConfig.
func defaultWSFedConfig() eaa.WSFEDConfig {
	return eaa.WSFEDConfig{
		SP:      eaa.WSFEDSPConfig{RespBind: "post", TokenLife: 3600, EncrAlgo: "aes256-cbc"},
		IDP:     eaa.WSFEDIDPConfig{SignAlgo: "SHA256", SelfSigned: true},
		Subject: eaa.WSFEDSubjectConfig{Fmt: "email", Src: "user.email"},
		Attrmap: []eaa.WSFEDAttrMapping{},
	}
}

// samlSettingsBody returns the SAML settings the PUT sends: the current settings with the configured values
// applied, so settings HCL doesn't model keep their values. Server-generated values are sent only when they're known,
// the signing certificate and key only for a certificate that isn't self-signed, and token_life never.
func samlSettingsBody(ctx context.Context, block types.List, current []eaa.SAMLConfig) ([]eaa.SAMLConfig, diag.Diagnostics) {
	cfg := defaultSAMLConfig()
	if len(current) > 0 {
		cfg = current[0]
	}
	settings, diags := elementsOf[samlSettingsModel](ctx, block)
	if diags.HasError() || len(settings) == 0 {
		return []eaa.SAMLConfig{cfg}, diags
	}

	sps, d := elementsOf[samlSPModel](ctx, settings[0].SP)
	diags.Append(d...)
	if len(sps) > 0 {
		sp := sps[0]
		cfg.SP.EntityID = sp.EntityID.ValueString()
		cfg.SP.ACSURL = sp.ACSURL.ValueString()
		cfg.SP.SLOURL = sp.SLOURL.ValueString()
		cfg.SP.DSTURL = sp.DSTURL.ValueString()
		cfg.SP.ReqBind = sp.RespBind.ValueString()
		cfg.SP.EncrAlgo = sp.EncrAlgo.ValueString()
	}

	idps, d := elementsOf[samlIDPModel](ctx, settings[0].IDP)
	diags.Append(d...)
	if len(idps) > 0 {
		idp := idps[0]
		if tf.IsKnown(idp.EntityID) {
			cfg.IDP.EntityID = idp.EntityID.ValueString()
		}
		cfg.IDP.SignAlgo = idp.SignAlgo.ValueString()
		cfg.IDP.SelfSigned = idp.SelfSigned.ValueBool()
		if !cfg.IDP.SelfSigned {
			if tf.IsKnown(idp.SignCert) {
				cfg.IDP.SignCert = idp.SignCert.ValueStringPointer()
			}
			cfg.IDP.SignKey = idp.SignKey.ValueString()
		}
	}

	subjects, d := elementsOf[samlSubjectModel](ctx, settings[0].Subject)
	diags.Append(d...)
	if len(subjects) > 0 {
		cfg.Subject.Fmt = subjects[0].Fmt.ValueString()
		cfg.Subject.Src = subjects[0].Src.ValueString()
	}

	attrmaps, d := elementsOf[samlAttrMapModel](ctx, settings[0].Attrmap)
	diags.Append(d...)
	cfg.Attrmap = make([]eaa.AttrMapping, 0, len(attrmaps))
	for _, a := range attrmaps {
		cfg.Attrmap = append(cfg.Attrmap, eaa.AttrMapping{
			Name: a.Name.ValueString(), Fname: a.Fname.ValueString(), Fmt: a.Fmt.ValueString(),
			Val: a.Val.ValueString(), Src: a.Src.ValueString(), Rule: a.Rule.ValueString(),
		})
	}
	return []eaa.SAMLConfig{cfg}, diags
}

// wsfedSettingsBody returns the WS-Federation settings the PUT sends, like samlSettingsBody. self_signed is
// always sent: the backend fails without it.
func wsfedSettingsBody(ctx context.Context, block types.List, current []eaa.WSFEDConfig) ([]eaa.WSFEDConfig, diag.Diagnostics) {
	cfg := defaultWSFedConfig()
	if len(current) > 0 {
		cfg = current[0]
	}
	settings, diags := elementsOf[wsfedSettingsModel](ctx, block)
	if diags.HasError() || len(settings) == 0 {
		return []eaa.WSFEDConfig{cfg}, diags
	}

	sps, d := elementsOf[wsfedSPModel](ctx, settings[0].SP)
	diags.Append(d...)
	if len(sps) > 0 {
		sp := sps[0]
		cfg.SP.EntityID = sp.EntityID.ValueString()
		cfg.SP.SLOURL = sp.SLOURL.ValueString()
		cfg.SP.DSTURL = sp.DSTURL.ValueString()
		cfg.SP.RespBind = sp.RespBind.ValueString()
		cfg.SP.TokenLife = sp.TokenLife.ValueInt64()
		cfg.SP.EncrAlgo = sp.EncrAlgo.ValueString()
	}

	idps, d := elementsOf[wsfedIDPModel](ctx, settings[0].IDP)
	diags.Append(d...)
	if len(idps) > 0 {
		idp := idps[0]
		if tf.IsKnown(idp.EntityID) {
			cfg.IDP.EntityID = idp.EntityID.ValueString()
		}
		cfg.IDP.SignAlgo = idp.SignAlgo.ValueString()
		cfg.IDP.SelfSigned = idp.SelfSigned.ValueBool()
		if !cfg.IDP.SelfSigned {
			if tf.IsKnown(idp.SignCert) {
				cfg.IDP.SignCert = idp.SignCert.ValueString()
			}
			cfg.IDP.SignKey = idp.SignKey.ValueString()
		}
	}

	subjects, d := elementsOf[wsfedSubjectModel](ctx, settings[0].Subject)
	diags.Append(d...)
	if len(subjects) > 0 {
		s := subjects[0]
		cfg.Subject = eaa.WSFEDSubjectConfig{
			Fmt: s.Fmt.ValueString(), CustomFmt: s.CustomFmt.ValueString(), Src: s.Src.ValueString(),
			Val: s.Val.ValueString(), Rule: s.Rule.ValueString(),
		}
	}

	attrmaps, d := elementsOf[wsfedAttrMapModel](ctx, settings[0].Attrmap)
	diags.Append(d...)
	cfg.Attrmap = make([]eaa.WSFEDAttrMapping, 0, len(attrmaps))
	for _, a := range attrmaps {
		cfg.Attrmap = append(cfg.Attrmap, eaa.WSFEDAttrMapping{
			Name: a.Name.ValueString(), Fmt: a.Fmt.ValueString(), CustomFmt: a.CustomFmt.ValueString(),
			Val: a.Val.ValueString(), Src: a.Src.ValueString(), Rule: a.Rule.ValueString(),
		})
	}
	return []eaa.WSFEDConfig{cfg}, diags
}

// readsSettingsBlock reports whether a settings block is read from the API: when the prior has it, or on import when
// the protocol is enabled. The API keeps stale settings of a protocol that was switched off.
func readsSettingsBlock(prior types.List, enabled, importing bool) bool {
	if importing {
		return enabled
	}
	return len(prior.Elements()) > 0
}

// listOf returns a list of the given element models. Pass an empty, non-nil slice for an empty list: a nil slice
// becomes a null list.
func listOf[T any](ctx context.Context, attrTypes map[string]attr.Type, elements []T) (types.List, diag.Diagnostics) {
	return types.ListValueFrom(ctx, types.ObjectType{AttrTypes: attrTypes}, elements)
}

// readSAMLSettings maps the API SAML settings. sign_key and token_life aren't returned by the API and are
// carried over from prior. Sub-blocks the prior doesn't have stay empty, except on import.
func readSAMLSettings(ctx context.Context, prior types.List, app *eaa.ApplicationResponse, importing bool) (types.List, diag.Diagnostics) {
	if !readsSettingsBlock(prior, app.SAML, importing) || len(app.SAMLSettings) == 0 {
		return listOf(ctx, samlSettingsModel{}.attrTypes(), []samlSettingsModel{})
	}
	cfg := app.SAMLSettings[0]
	priorSettings, diags := elementsOf[samlSettingsModel](ctx, prior)
	var p samlSettingsModel
	if len(priorSettings) > 0 {
		p = priorSettings[0]
	}

	priorSPs, d := elementsOf[samlSPModel](ctx, p.SP)
	diags.Append(d...)
	sps := []samlSPModel{}
	if importing || len(priorSPs) > 0 {
		tokenLife := types.Int64Value(3600)
		if len(priorSPs) > 0 && tf.IsKnown(priorSPs[0].TokenLife) {
			tokenLife = priorSPs[0].TokenLife
		}
		sps = append(sps, samlSPModel{
			EntityID:  tf.StringValueOrNullIfEmpty(cfg.SP.EntityID),
			ACSURL:    tf.StringValueOrNullIfEmpty(cfg.SP.ACSURL),
			SLOURL:    tf.StringValueOrNullIfEmpty(cfg.SP.SLOURL),
			DSTURL:    tf.StringValueOrNullIfEmpty(cfg.SP.DSTURL),
			RespBind:  tf.StringValueOrNullIfEmpty(cfg.SP.ReqBind),
			TokenLife: tokenLife,
			EncrAlgo:  tf.StringValueOrNullIfEmpty(cfg.SP.EncrAlgo),
		})
	}

	priorIDPs, d := elementsOf[samlIDPModel](ctx, p.IDP)
	diags.Append(d...)
	idps := []samlIDPModel{}
	if importing || len(priorIDPs) > 0 {
		signKey := types.StringNull()
		if len(priorIDPs) > 0 {
			signKey = knownOrNull(priorIDPs[0].SignKey)
		}
		idps = append(idps, samlIDPModel{
			EntityID:   tf.StringValueOrNullIfEmpty(cfg.IDP.EntityID),
			SignAlgo:   tf.StringValueOrNullIfEmpty(cfg.IDP.SignAlgo),
			SignCert:   stringOrNull(cfg.IDP.SignCert),
			SignKey:    signKey,
			SelfSigned: types.BoolValue(cfg.IDP.SelfSigned),
		})
	}

	priorSubjects, d := elementsOf[samlSubjectModel](ctx, p.Subject)
	diags.Append(d...)
	subjects := []samlSubjectModel{}
	if importing || len(priorSubjects) > 0 {
		subjects = append(subjects, samlSubjectModel{Fmt: tf.StringValueOrNullIfEmpty(cfg.Subject.Fmt), Src: tf.StringValueOrNullIfEmpty(cfg.Subject.Src)})
	}

	priorAttrmaps, d := elementsOf[samlAttrMapModel](ctx, p.Attrmap)
	diags.Append(d...)
	priorNames := make([]string, 0, len(priorAttrmaps))
	for _, a := range priorAttrmaps {
		priorNames = append(priorNames, a.Name.ValueString())
	}
	attrmaps := []samlAttrMapModel{}
	for _, a := range orderLike(cfg.Attrmap, priorNames, func(a eaa.AttrMapping) string { return a.Name }) {
		attrmaps = append(attrmaps, samlAttrMapModel{
			Name: types.StringValue(a.Name), Fname: tf.StringValueOrNullIfEmpty(a.Fname), Fmt: tf.StringValueOrNullIfEmpty(a.Fmt),
			Val: tf.StringValueOrNullIfEmpty(a.Val), Src: types.StringValue(a.Src), Rule: tf.StringValueOrNullIfEmpty(a.Rule),
		})
	}

	element := samlSettingsModel{}
	element.SP, d = listOf(ctx, samlSPModel{}.attrTypes(), sps)
	diags.Append(d...)
	element.IDP, d = listOf(ctx, samlIDPModel{}.attrTypes(), idps)
	diags.Append(d...)
	element.Subject, d = listOf(ctx, samlSubjectModel{}.attrTypes(), subjects)
	diags.Append(d...)
	element.Attrmap, d = listOf(ctx, samlAttrMapModel{}.attrTypes(), attrmaps)
	diags.Append(d...)
	list, d := listOf(ctx, samlSettingsModel{}.attrTypes(), []samlSettingsModel{element})
	diags.Append(d...)
	return list, diags
}

// readWSFedSettings maps the API WS-Federation settings, like readSAMLSettings; token_life is read from the API.
func readWSFedSettings(ctx context.Context, prior types.List, app *eaa.ApplicationResponse, importing bool) (types.List, diag.Diagnostics) {
	if !readsSettingsBlock(prior, app.WSFED, importing) || len(app.WSFEDSettings) == 0 {
		return listOf(ctx, wsfedSettingsModel{}.attrTypes(), []wsfedSettingsModel{})
	}
	cfg := app.WSFEDSettings[0]
	priorSettings, diags := elementsOf[wsfedSettingsModel](ctx, prior)
	var p wsfedSettingsModel
	if len(priorSettings) > 0 {
		p = priorSettings[0]
	}

	priorSPs, d := elementsOf[wsfedSPModel](ctx, p.SP)
	diags.Append(d...)
	sps := []wsfedSPModel{}
	if importing || len(priorSPs) > 0 {
		sps = append(sps, wsfedSPModel{
			EntityID:  tf.StringValueOrNullIfEmpty(cfg.SP.EntityID),
			SLOURL:    tf.StringValueOrNullIfEmpty(cfg.SP.SLOURL),
			DSTURL:    tf.StringValueOrNullIfEmpty(cfg.SP.DSTURL),
			RespBind:  tf.StringValueOrNullIfEmpty(cfg.SP.RespBind),
			TokenLife: types.Int64Value(cfg.SP.TokenLife),
			EncrAlgo:  tf.StringValueOrNullIfEmpty(cfg.SP.EncrAlgo),
		})
	}

	priorIDPs, d := elementsOf[wsfedIDPModel](ctx, p.IDP)
	diags.Append(d...)
	idps := []wsfedIDPModel{}
	if importing || len(priorIDPs) > 0 {
		signKey := types.StringNull()
		if len(priorIDPs) > 0 {
			signKey = knownOrNull(priorIDPs[0].SignKey)
		}
		idps = append(idps, wsfedIDPModel{
			EntityID:   tf.StringValueOrNullIfEmpty(cfg.IDP.EntityID),
			SignAlgo:   tf.StringValueOrNullIfEmpty(cfg.IDP.SignAlgo),
			SignCert:   tf.StringValueOrNullIfEmpty(cfg.IDP.SignCert),
			SignKey:    signKey,
			SelfSigned: types.BoolValue(cfg.IDP.SelfSigned),
		})
	}

	priorSubjects, d := elementsOf[wsfedSubjectModel](ctx, p.Subject)
	diags.Append(d...)
	subjects := []wsfedSubjectModel{}
	if importing || len(priorSubjects) > 0 {
		subjects = append(subjects, wsfedSubjectModel{
			Fmt: tf.StringValueOrNullIfEmpty(cfg.Subject.Fmt), CustomFmt: tf.StringValueOrNullIfEmpty(cfg.Subject.CustomFmt),
			Src: tf.StringValueOrNullIfEmpty(cfg.Subject.Src), Val: tf.StringValueOrNullIfEmpty(cfg.Subject.Val),
			Rule: tf.StringValueOrNullIfEmpty(cfg.Subject.Rule),
		})
	}

	priorAttrmaps, d := elementsOf[wsfedAttrMapModel](ctx, p.Attrmap)
	diags.Append(d...)
	priorNames := make([]string, 0, len(priorAttrmaps))
	for _, a := range priorAttrmaps {
		priorNames = append(priorNames, a.Name.ValueString())
	}
	attrmaps := []wsfedAttrMapModel{}
	for _, a := range orderLike(cfg.Attrmap, priorNames, func(a eaa.WSFEDAttrMapping) string { return a.Name }) {
		attrmaps = append(attrmaps, wsfedAttrMapModel{
			Name: tf.StringValueOrNullIfEmpty(a.Name), Fmt: tf.StringValueOrNullIfEmpty(a.Fmt),
			CustomFmt: tf.StringValueOrNullIfEmpty(a.CustomFmt), Val: tf.StringValueOrNullIfEmpty(a.Val),
			Src: tf.StringValueOrNullIfEmpty(a.Src), Rule: tf.StringValueOrNullIfEmpty(a.Rule),
		})
	}

	element := wsfedSettingsModel{}
	element.SP, d = listOf(ctx, wsfedSPModel{}.attrTypes(), sps)
	diags.Append(d...)
	element.IDP, d = listOf(ctx, wsfedIDPModel{}.attrTypes(), idps)
	diags.Append(d...)
	element.Subject, d = listOf(ctx, wsfedSubjectModel{}.attrTypes(), subjects)
	diags.Append(d...)
	element.Attrmap, d = listOf(ctx, wsfedAttrMapModel{}.attrTypes(), attrmaps)
	diags.Append(d...)
	list, d := listOf(ctx, wsfedSettingsModel{}.attrTypes(), []wsfedSettingsModel{element})
	diags.Append(d...)
	return list, diags
}

// readOIDCSettings maps the server-generated OpenID Connect endpoints. oidc_clients has no effect and is
// carried over from prior.
func readOIDCSettings(ctx context.Context, prior types.List, app *eaa.ApplicationResponse, importing bool) (types.List, diag.Diagnostics) {
	if !readsSettingsBlock(prior, app.OIDC, importing) || app.OIDCSettings == nil {
		return listOf(ctx, oidcSettingsModel{}.attrTypes(), []oidcSettingsModel{})
	}
	priorSettings, diags := elementsOf[oidcSettingsModel](ctx, prior)
	clients := types.ListValueMust(types.ObjectType{AttrTypes: oidcClientModel{}.attrTypes()}, []attr.Value{})
	if len(priorSettings) > 0 && tf.IsKnown(priorSettings[0].OIDCClients) {
		clients = priorSettings[0].OIDCClients
	}
	s := app.OIDCSettings
	list, d := listOf(ctx, oidcSettingsModel{}.attrTypes(), []oidcSettingsModel{{
		AuthorizationEndpoint: tf.StringValueOrNullIfEmpty(s.AuthorizationEndpoint),
		TokenEndpoint:         tf.StringValueOrNullIfEmpty(s.TokenEndpoint),
		UserinfoEndpoint:      tf.StringValueOrNullIfEmpty(s.UserinfoEndpoint),
		JWKSURI:               tf.StringValueOrNullIfEmpty(s.JWKSURI),
		DiscoveryURL:          tf.StringValueOrNullIfEmpty(s.DiscoveryURL),
		CertsURI:              tf.StringValueOrNullIfEmpty(s.CertsURI),
		CheckSessionIframe:    tf.StringValueOrNullIfEmpty(s.CheckSessionIframe),
		EndSessionEndpoint:    tf.StringValueOrNullIfEmpty(s.EndSessionEndpoint),
		OpenIDMetadata:        tf.StringValueOrNullIfEmpty(s.OpenIDMetadata),
		OIDCClients:           clients,
	}})
	diags.Append(d...)
	return list, diags
}

// idpMayBeReassigned reports whether the apply may assign an identity provider: the plan assigns one (auth_enabled is
// "true" and app_authentication sets app_idp) and there's no state, auth_enabled was not "true", app_idp differs from
// the state, or the directories and groups change in a way that needs the identity provider to be assigned again
// (authNeedsReassign). Unknown values may turn out to assign one. state is nil on create.
func idpMayBeReassigned(ctx context.Context, plan applicationResourceModel, state *applicationResourceModel) (bool, diag.Diagnostics) {
	if plan.AppAuthentication.IsUnknown() {
		return true, nil
	}
	planAuth, diags := elementsOf[appAuthenticationModel](ctx, plan.AppAuthentication)
	if diags.HasError() || len(planAuth) == 0 {
		return false, diags
	}
	planIDP := planAuth[0].AppIDP
	if planIDP.IsNull() || planIDP.ValueString() == "" && !planIDP.IsUnknown() {
		return false, diags
	}
	if !plan.AuthEnabled.IsUnknown() && plan.AuthEnabled.ValueString() != "true" {
		return false, diags
	}
	if state == nil || planIDP.IsUnknown() || plan.AuthEnabled.IsUnknown() || state.AuthEnabled.ValueString() != "true" {
		return true, diags
	}
	stateAuth, d := elementsOf[appAuthenticationModel](ctx, state.AppAuthentication)
	diags.Append(d...)
	if diags.HasError() || len(stateAuth) == 0 || !planIDP.Equal(stateAuth[0].AppIDP) {
		return true, diags
	}
	reassign, d := authNeedsReassign(ctx, planAuth[0], stateAuth[0])
	diags.Append(d...)
	return reassign, diags
}

// planRegeneratedIDP marks the server-generated idp values of a SAML or WS-Federation settings block unknown in the
// plan when the server regenerates them. Assigning another identity provider regenerates entity_id, which holds the
// login host of the identity provider, and a self-signed sign_cert; turning self_signed true regenerates sign_cert.
// Values set in the configuration are kept. settings returns the idp list of a settings block element; the idp
// elements of both protocols have the same attributes.
func planRegeneratedIDP[T any](ctx context.Context, plan, state, config types.List, attrTypes map[string]attr.Type,
	settings func(*T) *types.List, idpChanged bool) (types.List, diag.Diagnostics) {
	planSettings, diags := elementsOf[T](ctx, plan)
	stateSettings, d := elementsOf[T](ctx, state)
	diags.Append(d...)
	configSettings, d := elementsOf[T](ctx, config)
	diags.Append(d...)
	if diags.HasError() || len(planSettings) == 0 {
		return plan, diags
	}

	idps, d := elementsOf[samlIDPModel](ctx, *settings(&planSettings[0]))
	diags.Append(d...)
	if diags.HasError() || len(idps) == 0 {
		return plan, diags
	}
	configured := samlIDPModel{EntityID: types.StringNull(), SignCert: types.StringNull()}
	if len(configSettings) > 0 {
		configIDPs, d := elementsOf[samlIDPModel](ctx, *settings(&configSettings[0]))
		diags.Append(d...)
		if len(configIDPs) > 0 {
			configured = configIDPs[0]
		}
	}
	wasSelfSigned := false
	if len(stateSettings) > 0 {
		stateIDPs, d := elementsOf[samlIDPModel](ctx, *settings(&stateSettings[0]))
		diags.Append(d...)
		wasSelfSigned = len(stateIDPs) > 0 && stateIDPs[0].SelfSigned.ValueBool()
	}
	if diags.HasError() {
		return plan, diags
	}

	changed := false
	if idpChanged && configured.EntityID.IsNull() && !idps[0].EntityID.IsUnknown() {
		idps[0].EntityID = types.StringUnknown()
		changed = true
	}
	// An unknown self_signed may turn out true.
	selfSigned := idps[0].SelfSigned.IsUnknown() || idps[0].SelfSigned.ValueBool()
	if configured.SignCert.IsNull() && !idps[0].SignCert.IsUnknown() && selfSigned && (idpChanged || !wasSelfSigned) {
		idps[0].SignCert = types.StringUnknown()
		changed = true
	}
	if !changed {
		return plan, diags
	}

	idpList, d := listOf(ctx, samlIDPModel{}.attrTypes(), idps)
	diags.Append(d...)
	*settings(&planSettings[0]) = idpList
	list, d := listOf(ctx, attrTypes, planSettings)
	diags.Append(d...)
	return list, diags
}

// endpoints returns the server-generated endpoint attributes of the OpenID Connect settings.
func (m *oidcSettingsModel) endpoints() []*types.String {
	return []*types.String{
		&m.AuthorizationEndpoint, &m.TokenEndpoint, &m.UserinfoEndpoint, &m.JWKSURI, &m.DiscoveryURL,
		&m.CertsURI, &m.CheckSessionIframe, &m.EndSessionEndpoint, &m.OpenIDMetadata,
	}
}

// planRegeneratedOIDCEndpoints marks the planned OpenID Connect endpoints unknown: the server derives them from the
// login host of the identity provider, so they change when another identity provider is assigned.
func planRegeneratedOIDCEndpoints(ctx context.Context, plan types.List) (types.List, diag.Diagnostics) {
	planSettings, diags := elementsOf[oidcSettingsModel](ctx, plan)
	if diags.HasError() || len(planSettings) == 0 {
		return plan, diags
	}
	for _, endpoint := range planSettings[0].endpoints() {
		*endpoint = types.StringUnknown()
	}
	return listOf(ctx, oidcSettingsModel{}.attrTypes(), planSettings)
}
