package eaa

import (
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/ptr"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// appMinimalAttributes are the attributes of the application mockAppMinimal describes, and appMinimalMissing the
// attributes it doesn't have; checkAppMinimal and checkAppMinimalImport check all of them.
var (
	appMinimalAttributes = test.AttributeBatch{
		"contract_id":             "C-0N7RAC7",
		"name":                    "app-1",
		"uuid_url":                "app-uuid-1",
		"app_profile":             "http",
		"app_type":                "enterprise",
		"client_app_mode":         "tcp",
		"host":                    "app-1",
		"domain":                  "wapp",
		"domain_suffix":           "go.akamai-access.com",
		"cname":                   "app-1.go.akamai-access.com",
		"pop":                     "pop-uuid-1",
		"popname":                 "US-East-1",
		"popregion":               "US",
		"tls_suite_name":          "TLS Suite v2",
		"auth_enabled":            "false",
		"saml":                    "false",
		"oidc":                    "false",
		"wsfed":                   "false",
		"app_operational":         "1",
		"app_status":              "1",
		"app_deployed":            "true",
		"servers.#":               "0",
		"tunnel_internal_hosts.#": "0",
		"saml_settings.#":         "0",
		"wsfed_settings.#":        "0",
		"oidc_settings.#":         "0",
		"app_authentication.#":    "0",
		"service.#":               "0",
		"oidcclients.#":           "0",
	}
	appMinimalMissing = []string{
		"description", "bookmark_url", "protocol", "origin_host", "orig_tls", "origin_port", "agents.#",
		"app_category", "app_bundle", "cert", "cert_body", "cert_name", "cert_type", "advanced_settings.%",
		"advanced_settings_generated.g2o_key", "advanced_settings_generated.g2o_nonce",
		"advanced_settings_generated.edge_cookie_key", "advanced_settings_generated.sla_object_url",
	}
)

// appSAMLSignCertPath is the path of the signing certificate of the SAML identity provider.
var appSAMLSignCertPath = tfjsonpath.New("saml_settings").AtSliceIndex(0).AtMapKey("idp").AtSliceIndex(0).AtMapKey("sign_cert")

// checkAppMinimal checks every attribute of the application mockAppMinimal describes.
func checkAppMinimal() test.StateChecker {
	checker := test.NewStateChecker("akamai_eaa_application.test").CheckEqualBatch("", appMinimalAttributes)
	for _, attr := range appMinimalMissing {
		checker = checker.CheckMissing(attr)
	}
	return checker
}

// checkAppMinimalImport checks every attribute of the application mockAppMinimal describes after an import. An
// import reads every advanced setting that has a value.
func checkAppMinimalImport() test.ImportChecker {
	checker := test.NewImportChecker().CheckEqualBatch("", appMinimalAttributes)
	for _, attr := range appMinimalMissing {
		checker = checker.CheckMissing(attr)
	}
	return checker.
		CheckEqual("advanced_settings.%", "2").
		CheckEqual("advanced_settings.app_auth", "none").
		CheckEqual("advanced_settings.health_check_type", "Default")
}

func TestResourceApplication(t *testing.T) {
	t.Parallel()

	const testContractID = "C-0N7RAC7"

	tests := map[string]struct {
		init  func(*eaa.Mock)
		steps []resource.TestStep
	}{
		"create - minimal sends a POST without advanced settings": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// create
				mockAppCreateSteps(m, testContractID,
					eaa.CreateApplicationRequest{Name: "app-1", AppProfile: 1, AppType: 1, ClientAppMode: 1},
					app, mockAppUpdateBody(app))
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: app}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					Check:  checkAppMinimal().Build(),
				},
			},
		},
		"create - servers and tunnel hosts keep config order and orig_tls": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				before.AppType, before.ClientAppMode = 4, 2
				after := mockAppMinimal()
				after.AppType, after.ClientAppMode = 4, 2
				// The API ignores orig_tls and returns the tunnel hosts in another order.
				after.Servers = []eaa.Server{{OriginHost: "origin-1.example.com", OriginPort: 443, OriginProtocol: "https"}}
				after.TunnelInternalHosts = []eaa.TunnelInternalHost{
					{Host: "10.0.0.2", PortRange: "80-443", ProtoType: 1},
					{Host: "10.0.0.1", PortRange: "22", ProtoType: 1},
				}
				body := mockAppUpdateBody(before)
				body.Servers = []eaa.Server{{OriginHost: "origin-1.example.com", OrigTLS: true, OriginPort: 443, OriginProtocol: "https"}}
				body.TunnelInternalHosts = []eaa.TunnelInternalHost{
					{Host: "10.0.0.1", PortRange: "22", ProtoType: 1},
					{Host: "10.0.0.2", PortRange: "80-443", ProtoType: 1},
				}
				createRequest := mockAppCreateRequest()
				createRequest.AppType, createRequest.ClientAppMode = 4, 2
				// create
				mockAppCreateSteps(m, testContractID, createRequest, before, body)
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_servers.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("servers.#", "1").
						CheckEqual("servers.0.origin_host", "origin-1.example.com").
						CheckEqual("servers.0.orig_tls", "true").
						CheckEqual("servers.0.origin_port", "443").
						CheckEqual("servers.0.origin_protocol", "https").
						CheckEqual("tunnel_internal_hosts.#", "2").
						CheckEqual("tunnel_internal_hosts.0.host", "10.0.0.1").
						CheckEqual("tunnel_internal_hosts.0.port_range", "22").
						CheckEqual("tunnel_internal_hosts.0.proto_type", "1").
						CheckEqual("tunnel_internal_hosts.1.host", "10.0.0.2").
						CheckEqual("tunnel_internal_hosts.1.port_range", "80-443").
						CheckEqual("tunnel_internal_hosts.1.proto_type", "1").
						Build(),
				},
			},
		},
		"create - category, bundle and popregion are resolved by name": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				after := mockAppMinimal()
				after.AppCategory = eaa.AppCategory{Name: "Finance", UUIDURL: "cat-uuid-1"}
				after.AppBundle = "bundle-uuid-1"
				after.POP, after.POPName, after.POPRegion = "pop-uuid-2", "EU-West-1", "EU"
				body := mockAppUpdateBody(before)
				body.AppCategory = &eaa.AppCategory{Name: "Finance", UUIDURL: "cat-uuid-1"}
				body.AppBundle = "bundle-uuid-1"
				body.POP = "pop-uuid-2"
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, before)
				mockAppListCategories(m, testContractID,
					eaa.AppCategory{Name: "Other", UUIDURL: "cat-uuid-0"},
					eaa.AppCategory{Name: "Finance", UUIDURL: "cat-uuid-1"})
				// The bundle lookup walks two pages.
				mockAppListBundles(m, testContractID, 0, &eaa.ListAppBundlesResponse{
					Meta:    eaa.PaginationMeta{Limit: 1, Next: ptr.To("/next")},
					Objects: []eaa.AppBundle{{Name: "Bundle-0", UUIDURL: "bundle-uuid-0"}},
				})
				mockAppListBundles(m, testContractID, 1, &eaa.ListAppBundlesResponse{
					Meta:    eaa.PaginationMeta{Limit: 1},
					Objects: []eaa.AppBundle{{Name: "Bundle-1", UUIDURL: "bundle-uuid-1"}},
				})
				mockListPops(m, 0, &eaa.ListPopsResponse{Pops: []eaa.Pop{
					{Region: "US", UUIDURL: "pop-uuid-1"},
					{Region: "EU", UUIDURL: "pop-uuid-2"},
				}}, nil).Once()
				mockAppUpdate(m, body)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{
					app:     after,
					bundles: []eaa.AppBundle{{Name: "Bundle-0", UUIDURL: "bundle-uuid-0"}, {Name: "Bundle-1", UUIDURL: "bundle-uuid-1"}},
				}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_lookups.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("app_category", "Finance").
						CheckEqual("app_bundle", "Bundle-1").
						CheckEqual("popregion", "EU").
						CheckEqual("pop", "pop-uuid-2").
						CheckEqual("popname", "EU-West-1").
						Build(),
				},
			},
		},
		"create - custom domain with a self-signed certificate creates the certificate": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				after := mockAppMinimal()
				after.Domain = 1
				after.Host = ptr.To("app.example.com")
				after.CName = ptr.To("app.example.com")
				after.Cert = ptr.To("cert-uuid-1")
				body := mockAppUpdateBody(before)
				body.Domain = "1"
				body.Host = ptr.To("app.example.com")
				body.Cert = ptr.To("cert-uuid-1")
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, before)
				mockAppListThinCertificates(m, testContractID, eaa.CertTypeAppSSCInt,
					eaa.ThinCertificateResponse{Name: "other.example.com", UUIDURL: "cert-uuid-0", CertType: eaa.CertTypeAppSSCInt})
				mockAppCreateCertificate(m, testContractID, "app.example.com", "cert-uuid-1")
				mockAppUpdate(m, body)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after, cert: &eaa.CertificateResponse{
					UUIDURL:  "cert-uuid-1",
					Name:     "app.example.com",
					CertType: eaa.CertTypeAppSSCInt,
					Cert:     "-----BEGIN CERTIFICATE-----\nAPP\n-----END CERTIFICATE-----\n",
				}}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_custom_domain.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("domain", "custom").
						CheckEqual("host", "app.example.com").
						CheckEqual("cert", "cert-uuid-1").
						CheckEqual("cert_name", "app.example.com").
						CheckEqual("cert_type", "self_signed").
						CheckEqual("cert_body", "-----BEGIN CERTIFICATE-----\nAPP\n-----END CERTIFICATE-----\n").
						Build(),
				},
			},
		},
		"create - custom domain with an uploaded certificate finds it by name": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				after := mockAppMinimal()
				after.Domain = 1
				after.Host = ptr.To("app.example.com")
				after.Cert = ptr.To("cert-uuid-up")
				body := mockAppUpdateBody(before)
				body.Domain = "1"
				body.Host = ptr.To("app.example.com")
				body.Cert = ptr.To("cert-uuid-up")
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, before)
				mockAppListThinCertificates(m, testContractID, eaa.CertTypeAppInt,
					eaa.ThinCertificateResponse{Name: "my-cert", UUIDURL: "cert-uuid-up", CertType: eaa.CertTypeAppInt})
				mockAppUpdate(m, body)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after, cert: &eaa.CertificateResponse{
					UUIDURL: "cert-uuid-up", Name: "my-cert", CertType: eaa.CertTypeAppInt, Cert: "PEM",
				}}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_uploaded_cert.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("cert", "cert-uuid-up").
						CheckEqual("cert_name", "my-cert").
						CheckEqual("cert_type", "uploaded").
						CheckEqual("cert_body", "PEM").
						Build(),
				},
			},
		},
		"create - deploy not ready only warns": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, app)
				mockAppUpdate(m, mockAppUpdateBody(app))
				mockAppDeploy(m, testContractID, "")
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: app}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					Check:  checkAppMinimal().Build(),
				},
			},
		},
		"create - SAML settings overlay the server defaults": {
			init: func(m *eaa.Mock) {
				// A fresh application returns the backend's default SAML settings, including fields HCL doesn't model.
				before := mockAppMinimal()
				before.SAMLSettings = []eaa.SAMLConfig{{
					SP:      eaa.SPConfig{ReqBind: "post", EncrAlgo: "aes256-cbc", ForceAuth: true, Metadata: "sp-metadata"},
					IDP:     eaa.IDPConfig{EntityID: "https://idp.example.com/app-uuid-1", SelfSigned: true, SignAlgo: "SHA256", SignCert: ptr.To("IDP-CERT"), Metadata: "idp-metadata"},
					Subject: eaa.SubjectConfig{Fmt: "email", Src: "user.email"},
				}}
				settings := eaa.SAMLConfig{
					SP: eaa.SPConfig{
						EntityID: "https://sp.example.com", ACSURL: "https://sp.example.com/acs",
						ReqBind: "post", EncrAlgo: "aes256-cbc", ForceAuth: true, Metadata: "sp-metadata",
					},
					IDP:     eaa.IDPConfig{EntityID: "https://idp.example.com/app-uuid-1", SelfSigned: true, SignAlgo: "SHA1", SignCert: ptr.To("IDP-CERT"), Metadata: "idp-metadata"},
					Subject: eaa.SubjectConfig{Fmt: "email", Src: "user.userPrincipalName"},
					Attrmap: []eaa.AttrMapping{{Name: "email", Src: "user.email"}},
				}
				body := mockAppUpdateBody(before)
				body.SAML = true
				body.SAMLSettings = []eaa.SAMLConfig{settings}
				after := mockAppMinimal()
				after.SAML = true
				after.SAMLSettings = []eaa.SAMLConfig{settings}
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, body)
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_saml.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("saml", "true").
						CheckEqual("advanced_settings.%", "1").
						CheckEqual("advanced_settings.app_auth", "SAML2.0").
						CheckEqual("saml_settings.#", "1").
						CheckEqualBatch("saml_settings.0.sp.0.", test.AttributeBatch{
							"entity_id":  "https://sp.example.com",
							"acs_url":    "https://sp.example.com/acs",
							"resp_bind":  "post",
							"token_life": "3600",
							"encr_algo":  "aes256-cbc",
						}).
						CheckMissing("saml_settings.0.sp.0.slo_url").
						CheckMissing("saml_settings.0.sp.0.dst_url").
						CheckEqualBatch("saml_settings.0.idp.0.", test.AttributeBatch{
							"entity_id":   "https://idp.example.com/app-uuid-1",
							"sign_algo":   "SHA1",
							"sign_cert":   "IDP-CERT",
							"self_signed": "true",
						}).
						CheckMissing("saml_settings.0.idp.0.sign_key").
						CheckEqual("saml_settings.0.subject.0.fmt", "email").
						CheckEqual("saml_settings.0.subject.0.src", "user.userPrincipalName").
						CheckEqual("saml_settings.0.attrmap.#", "1").
						CheckEqual("saml_settings.0.attrmap.0.name", "email").
						CheckEqual("saml_settings.0.attrmap.0.src", "user.email").
						CheckMissing("saml_settings.0.attrmap.0.fname").
						Build(),
				},
			},
		},
		"create - SaaS application selects OpenID Connect through protocol": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				before.AppType = 2
				body := mockAppUpdateBody(before)
				body.OIDC = true
				after := mockAppMinimal()
				after.AppType = 2
				after.OIDC = true
				after.OIDCSettings = &eaa.OIDCSettings{
					AuthorizationEndpoint: "https://login.example.com/authorize",
					TokenEndpoint:         "https://login.example.com/token",
					UserinfoEndpoint:      "https://login.example.com/userinfo",
					JWKSURI:               "https://login.example.com/jwks",
					DiscoveryURL:          "https://login.example.com/.well-known/openid-configuration",
					CertsURI:              "https://login.example.com/certs",
					CheckSessionIframe:    "https://login.example.com/session",
					EndSessionEndpoint:    "https://login.example.com/logout",
					OpenIDMetadata:        "https://login.example.com/metadata",
				}
				after.OIDCClients = []eaa.AppOIDCClient{{UUIDURL: "oidc-client-uuid-1", Name: "client-1"}}
				createRequest := mockAppCreateRequest()
				createRequest.AppType = 2
				// create
				mockAppCreateSteps(m, testContractID, createRequest, before, body)
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_oidc_saas.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("app_type", "saas").
						CheckEqual("protocol", "OpenID Connect 1.0").
						CheckEqual("oidc", "true").
						CheckEqual("saml", "false").
						CheckEqual("oidc_settings.#", "1").
						CheckEqualBatch("oidc_settings.0.", test.AttributeBatch{
							"authorization_endpoint": "https://login.example.com/authorize",
							"token_endpoint":         "https://login.example.com/token",
							"userinfo_endpoint":      "https://login.example.com/userinfo",
							"jwks_uri":               "https://login.example.com/jwks",
							"discovery_url":          "https://login.example.com/.well-known/openid-configuration",
							"certs_uri":              "https://login.example.com/certs",
							"check_session_iframe":   "https://login.example.com/session",
							"end_session_endpoint":   "https://login.example.com/logout",
							"openid_metadata":        "https://login.example.com/metadata",
							"oidc_clients.#":         "0",
						}).
						CheckEqual("oidcclients.#", "1").
						CheckEqual("oidcclients.0.uuid_url", "oidc-client-uuid-1").
						CheckEqual("oidcclients.0.name", "client-1").
						Build(),
				},
			},
		},
		"create - OpenID Connect selected through app_auth is read back in the configured spelling": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				body := mockAppUpdateBody(before)
				body.OIDC = true
				body.AdvancedSettings.AppAuth = "oidc"
				after := mockAppMinimal()
				after.OIDC = true
				after.AdvancedSettings.AppAuth = "oidc"
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, body)
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_oidc_app_auth.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("oidc", "true").
						CheckEqual("advanced_settings.%", "1").
						CheckEqual("advanced_settings.app_auth", "OpenID Connect 1.0").
						Build(),
				},
			},
		},
		"create - WS-Federation selected through app_auth is read back in the configured spelling": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				body := mockAppUpdateBody(before)
				body.WSFED = true
				// A new application has no WS-Federation settings, so the PUT sends the backend defaults: the backend
				// rejects an empty resp_bind.
				body.WSFEDSettings = []eaa.WSFEDConfig{mockWSFedDefaults()}
				after := mockAppMinimal()
				after.WSFED = true
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, body)
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_wsfed_app_auth.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("wsfed", "true").
						CheckEqual("advanced_settings.%", "1").
						CheckEqual("advanced_settings.app_auth", "wsfed").
						Build(),
				},
			},
		},
		"create - SAML selected through app_auth without saml_settings sends the backend defaults": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				body := mockAppUpdateBody(before)
				body.SAML = true
				// A new application has no SAML settings; the backend rejects an empty req_bind.
				body.SAMLSettings = []eaa.SAMLConfig{mockSAMLDefaults()}
				after := mockAppMinimal()
				after.SAML = true
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, body)
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_saml_app_auth.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("saml", "true").
						CheckEqual("advanced_settings.app_auth", "SAML2.0").
						Build(),
				},
			},
		},
		"create - WS-Federation settings with an uploaded signing certificate": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				settings := eaa.WSFEDConfig{
					SP:      eaa.WSFEDSPConfig{EntityID: "https://wsfed.example.com", RespBind: "post", TokenLife: 7200, EncrAlgo: "aes256-cbc"},
					IDP:     eaa.WSFEDIDPConfig{SignAlgo: "SHA256", SignCert: "CERT", SignKey: "KEY", SelfSigned: false},
					Subject: eaa.WSFEDSubjectConfig{Fmt: "email", Src: "user.email"}, // the default subject of a new application
					Attrmap: []eaa.WSFEDAttrMapping{},
				}
				body := mockAppUpdateBody(before)
				body.WSFED = true
				body.WSFEDSettings = []eaa.WSFEDConfig{settings}
				after := mockAppMinimal()
				after.WSFED = true
				// The API never returns the signing key.
				readBack := settings
				readBack.IDP.EntityID = "https://idp.example.com/wsfed"
				readBack.IDP.SignKey = ""
				after.WSFEDSettings = []eaa.WSFEDConfig{readBack}
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, body)
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_wsfed.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("wsfed", "true").
						CheckEqual("wsfed_settings.0.sp.0.entity_id", "https://wsfed.example.com").
						CheckEqual("wsfed_settings.0.sp.0.token_life", "7200").
						CheckEqual("wsfed_settings.0.idp.0.entity_id", "https://idp.example.com/wsfed").
						CheckEqual("wsfed_settings.0.idp.0.self_signed", "false").
						CheckEqual("wsfed_settings.0.idp.0.sign_cert", "CERT").
						CheckEqual("wsfed_settings.0.idp.0.sign_key", "KEY").
						CheckEqual("wsfed_settings.0.subject.#", "0").
						CheckEqual("wsfed_settings.0.attrmap.#", "0").
						Build(),
				},
			},
		},
		"create - advanced settings are sent in the PUT and read back in the configured spelling": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				settings := before.AdvancedSettings
				settings.LoginURL = ptr.To("https://login.example.com")
				settings.XWappPoolSize = 20
				settings.CookieDomain = eaa.CookieDomains{"a.example.com"}
				settings.CustomHeaders = []eaa.CustomHeader{{AttributeType: "user", Header: "X-User"}}
				settings.RemoteSparkMapClipboard = "true"
				settings.RemoteSparkMapDisk = "false"
				settings.HealthCheckType = "5"
				body := mockAppUpdateBody(before)
				body.AdvancedSettings = settings
				after := mockAppMinimal()
				after.AdvancedSettings = settings
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, body)
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_advanced.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("advanced_settings.%", "7").
						CheckEqualBatch("advanced_settings.", test.AttributeBatch{
							"login_url":                  "https://login.example.com",
							"x_wapp_pool_size":           "020",
							"cookie_domain":              "a.example.com",
							"custom_headers":             `[{"attribute":"","attribute_type":"user","header":"X-User"}]`,
							"remote_spark_map_clipboard": "true",
							"remote_spark_mapDisk":       "false",
							"health_check_type":          "TCP",
						}).
						CheckMissing("advanced_settings.app_auth").
						CheckMissing("advanced_settings_generated.g2o_key").
						Build(),
				},
			},
		},
		"create - backend rewrites a key: apply succeeds and the refresh shows the drift": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				body := mockAppUpdateBody(before)
				body.AdvancedSettings.AuthenticatedServerConnLimit = "100"
				after := mockAppMinimal()
				after.AdvancedSettings.AuthenticatedServerConnLimit = "50"
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, body)
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_conn_limit.tf"),
					ExpectNonEmptyPlan: true,
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("advanced_settings.authenticated_server_conn_limit", "100").
						Build(),
				},
			},
		},
		"create - agent name matched case-insensitively keeps config spelling": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), app, mockAppUpdateBody(app))
				mockAppListConnectors(m, testContractID, mockAppConnectors()...)
				mockAppAssignAgents(m, testContractID, "agent-uuid-a", "agent-uuid-b")
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: app, agents: []eaa.AppAgent{
					{Name: "Connector-A", UUIDURL: "agent-uuid-a"},
					{Name: "connector-b", UUIDURL: "agent-uuid-b"},
				}}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_agents.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("agents.#", "2").
						CheckSetContains("agents", "connector-a").
						CheckSetContains("agents", "connector-b").
						Build(),
				},
			},
		},
		"create - identity provider, directories and groups are assigned, all groups when app_groups is empty": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				body := mockAppUpdateBody(before)
				body.AuthEnabled = "true"
				after := mockAppMinimal()
				after.AuthEnabled = "true"
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, body)
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPDirectories(m, "idp-uuid-1", testContractID,
					eaa.DirectoryData{Name: "Dir-1", UUID: "dir-uuid-1", Groups: []eaa.GroupData{
						{Name: "Group-1", UUIDURL: "group-uuid-1"}, {Name: "Group-2", UUIDURL: "group-uuid-2"},
					}},
					eaa.DirectoryData{Name: "Dir-2", UUID: "dir-uuid-2", Groups: []eaa.GroupData{
						{Name: "Group-3", UUIDURL: "group-uuid-3"}, {Name: "Group-4", UUIDURL: "group-uuid-4"},
					}})
				mockAppListIDPMemberships(m, testContractID)
				mockAppAssignIDP(m, testContractID, "idp-uuid-1")
				mockAppAssignDirectory(m, testContractID, "dir-uuid-1", "enable")
				mockAppAssignGroups(m, testContractID, eaa.AppGroupAssignment{UUIDURL: "group-uuid-1", EnableMFA: "inherit"})
				// Dir-2 has no app_groups: all its groups are assigned with enable_mfa inherit.
				mockAppAssignDirectory(m, testContractID, "dir-uuid-2", "inherit")
				mockAppAssignGroups(m, testContractID,
					eaa.AppGroupAssignment{UUIDURL: "group-uuid-3", EnableMFA: "inherit"},
					eaa.AppGroupAssignment{UUIDURL: "group-uuid-4", EnableMFA: "inherit"})
				// read: create's final read and the refresh after apply; the API lists Dir-2 first
				mockAppRead(m, testContractID, appReadMocks{
					app:          after,
					readsAppAuth: true,
					idps:         []eaa.AppIDPMembership{mockAppIDPMembership("IDP-1", "idp-uuid-1")},
					directories: []eaa.AppDirectoryMembership{
						{Directory: eaa.DirectoryMembership{Name: "Dir-2", DirectoryUUIDURL: "dir-uuid-2"}, EnableMFA: "inherit"},
						{Directory: eaa.DirectoryMembership{Name: "Dir-1", DirectoryUUIDURL: "dir-uuid-1"}, EnableMFA: "enable"},
					},
					groups: []eaa.AppGroupMembership{
						{Group: eaa.GroupMembership{DirName: "Dir-1", DirUUIDURL: "dir-uuid-1", GroupName: "Group-1", GroupUUIDURL: "group-uuid-1"}, EnableMFA: "inherit"},
						{Group: eaa.GroupMembership{DirName: "Dir-2", DirUUIDURL: "dir-uuid-2", GroupName: "Group-3", GroupUUIDURL: "group-uuid-3"}, EnableMFA: "inherit"},
						{Group: eaa.GroupMembership{DirName: "Dir-2", DirUUIDURL: "dir-uuid-2", GroupName: "Group-4", GroupUUIDURL: "group-uuid-4"}, EnableMFA: "inherit"},
					},
				}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_app_auth.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("auth_enabled", "true").
						CheckEqual("app_authentication.#", "1").
						CheckEqual("app_authentication.0.app_idp", "IDP-1").
						CheckEqual("app_authentication.0.app_directories.#", "2").
						CheckEqual("app_authentication.0.app_directories.0.name", "Dir-1").
						CheckEqual("app_authentication.0.app_directories.0.enable_mfa", "enable").
						CheckEqual("app_authentication.0.app_directories.0.app_groups.#", "1").
						CheckEqual("app_authentication.0.app_directories.0.app_groups.0.name", "Group-1").
						CheckEqual("app_authentication.0.app_directories.0.app_groups.0.enable_mfa", "inherit").
						CheckEqual("app_authentication.0.app_directories.1.name", "Dir-2").
						CheckEqual("app_authentication.0.app_directories.1.enable_mfa", "inherit").
						// Dir-2 is configured without app_groups, so its assigned groups stay out of state.
						CheckEqual("app_authentication.0.app_directories.1.app_groups.#", "0").
						CheckEqual("app_authentication.0.app_directories.1.app_groups.#", "0").
						Build(),
				},
			},
		},
		"create - identity provider the server assigned on create is kept, and the directories are assigned": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				body := mockAppUpdateBody(before)
				body.AuthEnabled = "true"
				after := mockAppMinimal()
				after.AuthEnabled = "true"
				// create: the server assigns the only identity provider of the tenant when it creates the application,
				// so it's neither unassigned nor assigned again
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, body)
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPDirectories(m, "idp-uuid-1", testContractID,
					eaa.DirectoryData{Name: "Dir-1", UUID: "dir-uuid-1", Groups: []eaa.GroupData{
						{Name: "Group-1", UUIDURL: "group-uuid-1"}, {Name: "Group-2", UUIDURL: "group-uuid-2"},
					}},
					eaa.DirectoryData{Name: "Dir-2", UUID: "dir-uuid-2", Groups: []eaa.GroupData{{Name: "Group-3", UUIDURL: "group-uuid-3"}}})
				mockAppListIDPMemberships(m, testContractID, mockAppIDPMembership("IDP-1", "idp-uuid-1"))
				mockAppAssignDirectory(m, testContractID, "dir-uuid-1", "enable")
				mockAppAssignGroups(m, testContractID, eaa.AppGroupAssignment{UUIDURL: "group-uuid-1", EnableMFA: "inherit"})
				mockAppAssignDirectory(m, testContractID, "dir-uuid-2", "inherit")
				mockAppAssignGroups(m, testContractID, eaa.AppGroupAssignment{UUIDURL: "group-uuid-3", EnableMFA: "inherit"})
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{
					app:          after,
					readsAppAuth: true,
					idps:         []eaa.AppIDPMembership{mockAppIDPMembership("IDP-1", "idp-uuid-1")},
					directories: []eaa.AppDirectoryMembership{
						{Directory: eaa.DirectoryMembership{Name: "Dir-1", DirectoryUUIDURL: "dir-uuid-1"}, EnableMFA: "enable"},
						{Directory: eaa.DirectoryMembership{Name: "Dir-2", DirectoryUUIDURL: "dir-uuid-2"}, EnableMFA: "inherit"},
					},
					groups: []eaa.AppGroupMembership{
						{Group: eaa.GroupMembership{DirName: "Dir-1", DirUUIDURL: "dir-uuid-1", GroupName: "Group-1", GroupUUIDURL: "group-uuid-1"}, EnableMFA: "inherit"},
						{Group: eaa.GroupMembership{DirName: "Dir-2", DirUUIDURL: "dir-uuid-2", GroupName: "Group-3", GroupUUIDURL: "group-uuid-3"}, EnableMFA: "inherit"},
					},
				}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_app_auth.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("app_authentication.0.app_idp", "IDP-1").
						CheckEqual("app_authentication.0.app_directories.#", "2").
						CheckEqual("app_authentication.0.app_directories.0.name", "Dir-1").
						CheckEqual("app_authentication.0.app_directories.0.app_groups.#", "1").
						CheckEqual("app_authentication.0.app_directories.1.name", "Dir-2").
						CheckEqual("app_authentication.0.app_directories.1.app_groups.#", "0").
						Build(),
				},
			},
		},
		"create - another identity provider the server assigned on create is replaced": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				body := mockAppUpdateBody(before)
				body.AuthEnabled = "true"
				after := mockAppMinimal()
				after.AuthEnabled = "true"
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, body)
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPMemberships(m, testContractID, mockAppIDPMembership("IDP-2", "idp-uuid-2"))
				mockAppBulkUnAssignIDPs(m, testContractID, "membership-idp-uuid-2")
				mockAppAssignIDP(m, testContractID, "idp-uuid-1")
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{
					app: after, readsAppAuth: true,
					idps: []eaa.AppIDPMembership{mockAppIDPMembership("IDP-1", "idp-uuid-1")},
				}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_app_auth_idp.tf"),
					Check:  test.NewStateChecker("akamai_eaa_application.test").CheckEqual("app_authentication.0.app_idp", "IDP-1").Build(),
				},
			},
		},
		"create - service status and access rules": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				adminsRule := eaa.ACLSetting{Operator: "==", Type: "group", Value: "admins"}
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), app, mockAppUpdateBody(app))
				mockAppGetACLService(m, testContractID, mockAppAccessService("disabled"))
				mockAppModifyService(m, testContractID, mockAppAccessService("disabled"), eaa.RuleOn)
				mockAppCreateAccessRule(m, testContractID, "service-uuid-1", mockAppAccessRuleBody("allow-admins", 1, adminsRule))
				// read: create's final read and the refresh after apply
				service := mockAppAccessService("enabled")
				mockAppRead(m, testContractID, appReadMocks{app: app, service: &service, rules: []eaa.AccessRule{
					{Name: "allow-admins", Status: 1, Settings: []eaa.ACLSetting{adminsRule}, UUIDURL: "rule-uuid-1"},
				}}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_service.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("service.#", "1").
						CheckEqual("service.0.service_type", "access").
						CheckEqual("service.0.status", "on").
						CheckEqual("service.0.access_rule.#", "1").
						CheckEqual("service.0.access_rule.0.name", "allow-admins").
						CheckEqual("service.0.access_rule.0.status", "on").
						CheckEqual("service.0.access_rule.0.rule.#", "1").
						CheckEqual("service.0.access_rule.0.rule.0.operator", "==").
						CheckEqual("service.0.access_rule.0.rule.0.type", "group").
						CheckEqual("service.0.access_rule.0.rule.0.value", "admins").
						Build(),
				},
			},
		},
		"create - every block": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				adminsRule := eaa.ACLSetting{Operator: "==", Type: "group", Value: "admins"}
				samlSettings := eaa.SAMLConfig{
					// A new application has no SAML settings, so the backend defaults fill what HCL doesn't model.
					SP: eaa.SPConfig{
						EntityID: "https://sp.example.com", ACSURL: "https://sp.example.com/acs", ReqBind: "post", EncrAlgo: "aes256-cbc",
						SLOReqVerify: true, SLOBind: "post",
					},
					IDP:     eaa.IDPConfig{SignAlgo: "SHA256", SelfSigned: true, RespBind: "post"},
					Subject: eaa.SubjectConfig{Fmt: "email", Src: "user.email"},
					Attrmap: []eaa.AttrMapping{{Name: "email", Src: "user.email"}},
				}
				body := mockAppUpdateBody(before)
				body.Description = ptr.To("every block")
				body.Domain = "1"
				body.Host = ptr.To("app.example.com")
				body.Cert = ptr.To("cert-uuid-1")
				body.BookmarkURL = "https://bookmark.example.com"
				body.AuthEnabled = "true"
				body.AppCategory = &eaa.AppCategory{Name: "Finance", UUIDURL: "cat-uuid-1"}
				body.AppBundle = "bundle-uuid-1"
				body.POP = "pop-uuid-2"
				body.Servers = []eaa.Server{{OriginHost: "origin-1.example.com", OrigTLS: true, OriginPort: 443, OriginProtocol: "https"}}
				body.AdvancedSettings.LoginURL = ptr.To("https://login.example.com")
				body.SAML = true
				body.SAMLSettings = []eaa.SAMLConfig{samlSettings}
				after := mockAppMinimal()
				after.Description = ptr.To("every block")
				after.Domain = 1
				after.Host = ptr.To("app.example.com")
				after.CName = ptr.To("app.example.com")
				after.Cert = ptr.To("cert-uuid-1")
				after.BookmarkURL = "https://bookmark.example.com"
				after.AuthEnabled = "true"
				after.AppCategory = eaa.AppCategory{Name: "Finance", UUIDURL: "cat-uuid-1"}
				after.AppBundle = "bundle-uuid-1"
				after.POP, after.POPName, after.POPRegion = "pop-uuid-2", "EU-West-1", "EU"
				// The API ignores orig_tls.
				after.Servers = []eaa.Server{{OriginHost: "origin-1.example.com", OriginPort: 443, OriginProtocol: "https"}}
				after.AdvancedSettings.LoginURL = ptr.To("https://login.example.com")
				after.SAML = true
				// The server generates the identity provider entity ID and signing certificate.
				afterSAML := samlSettings
				afterSAML.IDP.EntityID = "https://idp.example.com/app-uuid-1"
				afterSAML.IDP.SignCert = ptr.To("IDP-CERT")
				after.SAMLSettings = []eaa.SAMLConfig{afterSAML}
				createRequest := mockAppCreateRequest()
				createRequest.Description = ptr.To("every block")
				// create
				mockAppCreate(m, createRequest)
				mockAppGet(m, testContractID, before)
				mockAppListCategories(m, testContractID, eaa.AppCategory{Name: "Finance", UUIDURL: "cat-uuid-1"})
				mockAppListBundles(m, testContractID, 0, &eaa.ListAppBundlesResponse{
					Objects: []eaa.AppBundle{{Name: "Bundle-1", UUIDURL: "bundle-uuid-1"}},
				})
				mockListPops(m, 0, &eaa.ListPopsResponse{Pops: []eaa.Pop{
					{Region: "US", UUIDURL: "pop-uuid-1"},
					{Region: "EU", UUIDURL: "pop-uuid-2"},
				}}, nil).Once()
				mockAppListThinCertificates(m, testContractID, eaa.CertTypeAppSSCInt,
					eaa.ThinCertificateResponse{Name: "app.example.com", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppSSCInt})
				mockAppUpdate(m, body)
				mockAppListConnectors(m, testContractID, mockAppConnectors()...)
				mockAppAssignAgents(m, testContractID, "agent-uuid-a")
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPDirectories(m, "idp-uuid-1", testContractID,
					eaa.DirectoryData{Name: "Dir-1", UUID: "dir-uuid-1", Groups: []eaa.GroupData{{Name: "Group-1", UUIDURL: "group-uuid-1"}}})
				mockAppListIDPMemberships(m, testContractID)
				mockAppAssignIDP(m, testContractID, "idp-uuid-1")
				mockAppAssignDirectory(m, testContractID, "dir-uuid-1", "inherit")
				mockAppAssignGroups(m, testContractID, eaa.AppGroupAssignment{UUIDURL: "group-uuid-1", EnableMFA: "inherit"})
				mockAppGetACLService(m, testContractID, mockAppAccessService("disabled"))
				mockAppModifyService(m, testContractID, mockAppAccessService("disabled"), eaa.RuleOn)
				mockAppCreateAccessRule(m, testContractID, "service-uuid-1", mockAppAccessRuleBody("allow-admins", 1, adminsRule))
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: create's final read and the refresh after apply
				service := mockAppAccessService("enabled")
				mockAppRead(m, testContractID, appReadMocks{
					app:     after,
					bundles: []eaa.AppBundle{{Name: "Bundle-1", UUIDURL: "bundle-uuid-1"}},
					cert: &eaa.CertificateResponse{
						UUIDURL: "cert-uuid-1", Name: "app.example.com", CertType: eaa.CertTypeAppSSCInt, Cert: "PEM",
					},
					agents:       []eaa.AppAgent{{Name: "Connector-A", UUIDURL: "agent-uuid-a"}},
					readsAppAuth: true,
					idps:         []eaa.AppIDPMembership{mockAppIDPMembership("IDP-1", "idp-uuid-1")},
					directories: []eaa.AppDirectoryMembership{
						{Directory: eaa.DirectoryMembership{Name: "Dir-1", DirectoryUUIDURL: "dir-uuid-1"}, EnableMFA: "inherit"},
					},
					groups: []eaa.AppGroupMembership{
						{Group: eaa.GroupMembership{DirName: "Dir-1", DirUUIDURL: "dir-uuid-1", GroupName: "Group-1", GroupUUIDURL: "group-uuid-1"}, EnableMFA: "inherit"},
					},
					service: &service,
					rules:   []eaa.AccessRule{{Name: "allow-admins", Status: 1, Settings: []eaa.ACLSetting{adminsRule}, UUIDURL: "rule-uuid-1"}},
				}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_every_block.tf"),
					Check: checkAppMinimal().
						CheckEqual("description", "every block").
						CheckEqual("domain", "custom").
						CheckEqual("host", "app.example.com").
						CheckEqual("cname", "app.example.com").
						CheckEqual("bookmark_url", "https://bookmark.example.com").
						CheckEqual("auth_enabled", "true").
						CheckEqual("saml", "true").
						CheckEqual("app_category", "Finance").
						CheckEqual("app_bundle", "Bundle-1").
						CheckEqual("popregion", "EU").
						CheckEqual("pop", "pop-uuid-2").
						CheckEqual("popname", "EU-West-1").
						CheckEqual("cert", "cert-uuid-1").
						CheckEqual("cert_name", "app.example.com").
						CheckEqual("cert_type", "self_signed").
						CheckEqual("cert_body", "PEM").
						CheckEqual("agents.#", "1").
						CheckSetContains("agents", "Connector-A").
						CheckEqual("advanced_settings.%", "1").
						CheckEqual("advanced_settings.login_url", "https://login.example.com").
						CheckEqual("saml_settings.#", "1").
						CheckEqualBatch("saml_settings.0.sp.0.", test.AttributeBatch{
							"entity_id":  "https://sp.example.com",
							"acs_url":    "https://sp.example.com/acs",
							"resp_bind":  "post",
							"token_life": "3600",
							"encr_algo":  "aes256-cbc",
						}).
						CheckMissing("saml_settings.0.sp.0.slo_url").
						CheckMissing("saml_settings.0.sp.0.dst_url").
						CheckEqualBatch("saml_settings.0.idp.0.", test.AttributeBatch{
							"entity_id":   "https://idp.example.com/app-uuid-1",
							"sign_algo":   "SHA256",
							"sign_cert":   "IDP-CERT",
							"self_signed": "true",
						}).
						CheckMissing("saml_settings.0.idp.0.sign_key").
						CheckEqual("saml_settings.0.subject.0.fmt", "email").
						CheckEqual("saml_settings.0.subject.0.src", "user.email").
						CheckEqual("saml_settings.0.attrmap.#", "1").
						CheckEqual("saml_settings.0.attrmap.0.name", "email").
						CheckEqual("saml_settings.0.attrmap.0.src", "user.email").
						CheckEqual("app_authentication.#", "1").
						CheckEqual("app_authentication.0.app_idp", "IDP-1").
						CheckEqual("app_authentication.0.app_directories.#", "1").
						CheckEqual("app_authentication.0.app_directories.0.name", "Dir-1").
						CheckEqual("app_authentication.0.app_directories.0.enable_mfa", "inherit").
						CheckEqual("app_authentication.0.app_directories.0.app_groups.#", "1").
						CheckEqual("app_authentication.0.app_directories.0.app_groups.0.name", "Group-1").
						CheckEqual("app_authentication.0.app_directories.0.app_groups.0.enable_mfa", "inherit").
						CheckEqual("service.#", "1").
						CheckEqual("service.0.service_type", "access").
						CheckEqual("service.0.status", "on").
						CheckEqual("service.0.access_rule.#", "1").
						CheckEqual("service.0.access_rule.0.name", "allow-admins").
						CheckEqual("service.0.access_rule.0.status", "on").
						CheckEqual("service.0.access_rule.0.rule.#", "1").
						CheckEqual("service.0.access_rule.0.rule.0.operator", "==").
						CheckEqual("service.0.access_rule.0.rule.0.type", "group").
						CheckEqual("service.0.access_rule.0.rule.0.value", "admins").
						CheckEqual("servers.#", "1").
						CheckEqual("servers.0.origin_host", "origin-1.example.com").
						CheckEqual("servers.0.orig_tls", "true").
						CheckEqual("servers.0.origin_port", "443").
						CheckEqual("servers.0.origin_protocol", "https").
						Build(),
				},
			},
		},
		"update - description removed from config is cleared": {
			init: func(m *eaa.Mock) {
				withDescription := mockAppMinimal()
				withDescription.Description = ptr.To("first")
				createRequest := mockAppCreateRequest()
				createRequest.Description = ptr.To("first")
				createBody := mockAppUpdateBody(mockAppMinimal())
				createBody.Description = ptr.To("first")
				updateBody := mockAppUpdateBody(withDescription)
				updateBody.Description = nil
				// create
				mockAppCreateSteps(m, testContractID, createRequest, mockAppMinimal(), createBody)
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: withDescription}, 3)
				// update
				mockAppUpdateSteps(m, testContractID, withDescription, updateBody)
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: mockAppMinimal()}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_description.tf"),
					Check:  test.NewStateChecker("akamai_eaa_application.test").CheckEqual("description", "first").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					Check:  checkAppMinimal().Build(),
				},
			},
		},
		"update - bookmark_url removed from config is cleared": {
			init: func(m *eaa.Mock) {
				withBookmark := mockAppMinimal()
				withBookmark.BookmarkURL = "https://bookmark.example.com"
				createBody := mockAppUpdateBody(mockAppMinimal())
				createBody.BookmarkURL = "https://bookmark.example.com"
				updateBody := mockAppUpdateBody(withBookmark)
				updateBody.BookmarkURL = ""
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), mockAppMinimal(), createBody)
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: withBookmark}, 3)
				// update
				mockAppUpdateSteps(m, testContractID, withBookmark, updateBody)
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: mockAppMinimal()}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_bookmark.tf"),
					Check:  test.NewStateChecker("akamai_eaa_application.test").CheckEqual("bookmark_url", "https://bookmark.example.com").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					Check:  checkAppMinimal().Build(),
				},
			},
		},
		"update - host change refreshes cname and domain suffix": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				before.AdvancedSettings.SLAObjectURL = ptr.To("https://app-1.go.akamai-access.com/sla")
				after := mockAppMinimal()
				after.Host = ptr.To("app-2")
				after.CName = ptr.To("app-2.go.akamai-access.com")
				// A host change makes the server regenerate the SLA object URL, and the edge cookie key when it's empty.
				after.AdvancedSettings.SLAObjectURL = ptr.To("https://app-2.go.akamai-access.com/sla")
				after.AdvancedSettings.EdgeCookieKey = ptr.To("edge-cookie-key")
				body := mockAppUpdateBody(before)
				body.Host = ptr.To("app-2")
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, mockAppUpdateBody(before))
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: before}, 3)
				// update: the deployed application is revoked from deployment before its host changes, and the
				// deploy at the end deploys it again
				mockAppRevoke(m, testContractID, nil)
				mockAppUpdateSteps(m, testContractID, before, body)
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_host.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue("akamai_eaa_application.test", tfjsonpath.New("host"), knownvalue.StringExact("app-2")),
						plancheck.ExpectUnknownValue("akamai_eaa_application.test", tfjsonpath.New("cname")),
						plancheck.ExpectUnknownValue("akamai_eaa_application.test", tfjsonpath.New("domain_suffix")),
						plancheck.ExpectUnknownValue("akamai_eaa_application.test", tfjsonpath.New("cert_name")),
						plancheck.ExpectUnknownValue("akamai_eaa_application.test", tfjsonpath.New("cert_type")),
						plancheck.ExpectUnknownValue("akamai_eaa_application.test", tfjsonpath.New("advanced_settings_generated").AtMapKey("sla_object_url")),
						plancheck.ExpectUnknownValue("akamai_eaa_application.test", tfjsonpath.New("advanced_settings_generated").AtMapKey("edge_cookie_key")),
					}},
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("host", "app-2").
						CheckEqual("cname", "app-2.go.akamai-access.com").
						CheckEqual("domain_suffix", "go.akamai-access.com").
						CheckEqual("pop", "pop-uuid-1").
						CheckEqual("popname", "US-East-1").
						CheckMissing("cert_name").
						CheckMissing("cert_type").
						CheckEqual("advanced_settings_generated.sla_object_url", "https://app-2.go.akamai-access.com/sla").
						CheckEqual("advanced_settings_generated.edge_cookie_key", "edge-cookie-key").
						Build(),
				},
			},
		},
		"update - domain change to wapp reads back the host the API makes of it": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				custom := mockAppMinimal()
				custom.Domain = 1
				custom.Host = ptr.To("app.example.com")
				custom.CName = ptr.To("app.example.com")
				custom.Cert = ptr.To("cert-uuid-1")
				createBody := mockAppUpdateBody(before)
				createBody.Domain = "1"
				createBody.Host = ptr.To("app.example.com")
				createBody.Cert = ptr.To("cert-uuid-1")
				// The API stores the host of an application on the Akamai domain with dashes for dots, and drops
				// the certificate.
				wapp := mockAppMinimal()
				wapp.Host = ptr.To("app-example-com")
				wapp.CName = ptr.To("app-example-com.go.akamai-access.com")
				updateBody := mockAppUpdateBody(custom)
				updateBody.Domain = "2"
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, before)
				mockAppListThinCertificates(m, testContractID, eaa.CertTypeAppSSCInt)
				mockAppCreateCertificate(m, testContractID, "app.example.com", "cert-uuid-1")
				mockAppUpdate(m, createBody)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: custom, cert: &eaa.CertificateResponse{
					UUIDURL: "cert-uuid-1", Name: "app.example.com", CertType: eaa.CertTypeAppSSCInt, Cert: "PEM",
				}}, 3)
				// update
				mockAppRevoke(m, testContractID, nil)
				mockAppUpdateSteps(m, testContractID, custom, updateBody)
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: wapp}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_custom_domain.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_domain_wapp.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("domain", "wapp").
						CheckEqual("host", "app-example-com").
						CheckEqual("cname", "app-example-com.go.akamai-access.com").
						CheckMissing("cert_name").
						Build(),
				},
			},
		},
		"error - host with a dot on the Akamai domain kept from the state": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), app, mockAppUpdateBody(app))
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: app}, 3)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_host_dotted.tf"),
					ExpectError: appErrorRegexp("Invalid Host", `set host to "app-example-com", or set domain to custom`),
				},
			},
		},
		"update - host change of an application that isn't deployed doesn't revoke it": {
			init: func(m *eaa.Mock) {
				// The deploy is still pending, so the application isn't deployed yet.
				before := mockAppMinimal()
				before.AppDeployed, before.AppStatus = false, 3
				after := mockAppMinimal()
				after.AppDeployed, after.AppStatus = false, 3
				after.Host = ptr.To("app-2")
				after.CName = ptr.To("app-2.go.akamai-access.com")
				body := mockAppUpdateBody(before)
				body.Host = ptr.To("app-2")
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, mockAppUpdateBody(before))
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: before}, 3)
				// update: no revoke
				mockAppUpdateSteps(m, testContractID, before, body)
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_host.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("host", "app-2").
						CheckEqual("app_deployed", "false").
						Build(),
				},
			},
		},
		"update - popregion change resolves new POP and removed category is cleared": {
			init: func(m *eaa.Mock) {
				withCategory := mockAppMinimal()
				withCategory.AppCategory = eaa.AppCategory{Name: "Finance", UUIDURL: "cat-uuid-1"}
				after := mockAppMinimal()
				after.POP, after.POPName, after.POPRegion = "pop-uuid-2", "EU-West-1", "EU"
				createBody := mockAppUpdateBody(mockAppMinimal())
				createBody.AppCategory = &eaa.AppCategory{Name: "Finance", UUIDURL: "cat-uuid-1"}
				updateBody := mockAppUpdateBody(withCategory)
				// A removed category is sent as null, which clears it.
				updateBody.AppCategory = nil
				updateBody.POP = "pop-uuid-2"
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, mockAppMinimal())
				mockAppListCategories(m, testContractID, eaa.AppCategory{Name: "Finance", UUIDURL: "cat-uuid-1"})
				mockAppUpdate(m, createBody)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: withCategory}, 3)
				// update
				mockAppGet(m, testContractID, withCategory)
				mockListPops(m, 0, &eaa.ListPopsResponse{Pops: []eaa.Pop{
					{Region: "US", UUIDURL: "pop-uuid-1"},
					{Region: "EU", UUIDURL: "pop-uuid-2"},
				}}, nil).Once()
				mockAppUpdate(m, updateBody)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_category.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_popregion.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckMissing("app_category").
						CheckEqual("popregion", "EU").
						CheckEqual("pop", "pop-uuid-2").
						CheckEqual("popname", "EU-West-1").
						Build(),
				},
			},
		},
		"update - app_bundle removed from config clears the bundle": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				withBundle := mockAppMinimal()
				withBundle.AppBundle = "bundle-uuid-1"
				createBody := mockAppUpdateBody(before)
				createBody.AppBundle = "bundle-uuid-1"
				// Without app_bundle the key is omitted from the PUT, which clears the bundle.
				updateBody := mockAppUpdateBody(withBundle)
				updateBody.AppBundle = ""
				bundles := []eaa.AppBundle{{Name: "Bundle-1", UUIDURL: "bundle-uuid-1"}}
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, before)
				mockAppListBundles(m, testContractID, 0, &eaa.ListAppBundlesResponse{Objects: bundles})
				mockAppUpdate(m, createBody)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: withBundle, bundles: bundles}, 3)
				// update
				mockAppUpdateSteps(m, testContractID, withBundle, updateBody)
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: before}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_bundle.tf"),
					Check:  test.NewStateChecker("akamai_eaa_application.test").CheckEqual("app_bundle", "Bundle-1").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					Check:  checkAppMinimal().Build(),
				},
			},
		},
		"update - a key removed from advanced_settings stops being managed": {
			init: func(m *eaa.Mock) {
				withLogin := mockAppMinimal()
				withLogin.AdvancedSettings.LoginURL = ptr.To("https://login.example.com")
				withBoth := mockAppMinimal()
				withBoth.AdvancedSettings.LoginURL = ptr.To("https://login.example.com")
				withBoth.AdvancedSettings.LogoutURL = ptr.To("https://logout.example.com")
				createBody := mockAppUpdateBody(mockAppMinimal())
				createBody.AdvancedSettings.LoginURL = ptr.To("https://login.example.com")
				updateBody := mockAppUpdateBody(withLogin)
				updateBody.AdvancedSettings.LogoutURL = ptr.To("https://logout.example.com")
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), mockAppMinimal(), createBody)
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: withLogin}, 3)
				// update: login_url stays on the server, untouched
				mockAppUpdateSteps(m, testContractID, withLogin, updateBody)
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: withBoth}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_advanced_login.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_advanced_logout.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("advanced_settings.%", "1").
						CheckEqual("advanced_settings.logout_url", "https://logout.example.com").
						CheckMissing("advanced_settings.login_url").
						Build(),
				},
			},
		},
		"update - advanced_settings removed from config stops managing keys": {
			init: func(m *eaa.Mock) {
				withLogin := mockAppMinimal()
				withLogin.AdvancedSettings.LoginURL = ptr.To("https://login.example.com")
				body := mockAppUpdateBody(mockAppMinimal())
				body.AdvancedSettings.LoginURL = ptr.To("https://login.example.com")
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), mockAppMinimal(), body)
				// read: create's final read, the refresh after apply and the plan-only step
				mockAppRead(m, testContractID, appReadMocks{app: withLogin}, 3)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_advanced_login.tf")},
				{
					// Optional+Computed with UseStateForUnknown: no diff, nothing is sent.
					Config:   testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					PlanOnly: true,
				},
			},
		},
		"create - custom_headers returned in another order cause no diff": {
			init: func(m *eaa.Mock) {
				headerA := eaa.CustomHeader{Header: "X-A", AttributeType: "custom", Attribute: "a"}
				headerB := eaa.CustomHeader{Header: "X-B", AttributeType: "custom", Attribute: "b"}
				createBody := mockAppUpdateBody(mockAppMinimal())
				createBody.AdvancedSettings.CustomHeaders = []eaa.CustomHeader{headerA, headerB}
				reordered := mockAppMinimal()
				reordered.AdvancedSettings.CustomHeaders = []eaa.CustomHeader{headerB, headerA}
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), mockAppMinimal(), createBody)
				// read: create's final read and the refresh after apply; the API returns the headers
				// in another order
				mockAppRead(m, testContractID, appReadMocks{app: reordered}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_custom_headers.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("advanced_settings.custom_headers",
							`[{"attribute":"a","attribute_type":"custom","header":"X-A"},{"attribute":"b","attribute_type":"custom","header":"X-B"}]`).
						Build(),
				},
			},
		},
		"create - session_sticky false read back as null has no diff": {
			init: func(m *eaa.Mock) {
				body := mockAppUpdateBody(mockAppMinimal())
				body.AdvancedSettings.SessionSticky = "false"
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), mockAppMinimal(), body)
				// read: the backend stores "false" as null, so session_sticky is read back as "".
				mockAppRead(m, testContractID, appReadMocks{app: mockAppMinimal()}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_session_sticky_false.tf"),
					Check:  test.NewStateChecker("akamai_eaa_application.test").CheckEqual("advanced_settings.session_sticky", "false").Build(),
				},
			},
		},
		"update - cookie_domain [] clears all domains": {
			init: func(m *eaa.Mock) {
				withCookie := mockAppMinimal()
				withCookie.AdvancedSettings.CookieDomain = eaa.CookieDomains{"a.example.com"}
				createBody := mockAppUpdateBody(mockAppMinimal())
				createBody.AdvancedSettings.CookieDomain = eaa.CookieDomains{"a.example.com"}
				updateBody := mockAppUpdateBody(withCookie)
				updateBody.AdvancedSettings.CookieDomain = eaa.CookieDomains{}
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), mockAppMinimal(), createBody)
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: withCookie}, 3)
				// update
				mockAppUpdateSteps(m, testContractID, withCookie, updateBody)
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: mockAppMinimal()}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_cookie.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_cookie_clear.tf"),
					Check:  test.NewStateChecker("akamai_eaa_application.test").CheckEqual("advanced_settings.cookie_domain", "[]").Build(),
				},
			},
		},
		"update - enabling edge authentication and G2O sends the PUT sequence once": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				settings := before.AdvancedSettings
				settings.EdgeAuthenticationEnabled = "true"
				settings.G2OEnabled = "true"
				edgeAuthOff := mockAppUpdateBody(before)
				edgeAuthOff.AdvancedSettings = settings
				edgeAuthOff.AdvancedSettings.EdgeAuthenticationEnabled = "false"
				edgeAuthOn := mockAppUpdateBody(before)
				edgeAuthOn.AdvancedSettings = settings
				withG2OKeys := edgeAuthOn
				withG2OKeys.AdvancedSettings.G2OKey = ptr.To("g2o-key")
				withG2OKeys.AdvancedSettings.G2ONonce = ptr.To("g2o-nonce")
				after := mockAppMinimal()
				after.AdvancedSettings = withG2OKeys.AdvancedSettings
				after.AdvancedSettings.EdgeCookieKey = ptr.To("edge-cookie-key")
				after.AdvancedSettings.SLAObjectURL = ptr.To("https://sla.example.com")
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, mockAppUpdateBody(before))
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: before}, 3)
				// update
				mockAppGet(m, testContractID, before)
				mockAppUpdate(m, edgeAuthOff)
				mockAppUpdate(m, edgeAuthOn)
				mockAppUpdateG2O(m, "g2o-key", "g2o-nonce")
				mockAppUpdate(m, withG2OKeys)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_edge_g2o.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqualBatch("advanced_settings_generated.", test.AttributeBatch{
							"g2o_key":         "g2o-key",
							"g2o_nonce":       "g2o-nonce",
							"edge_cookie_key": "edge-cookie-key",
							"sla_object_url":  "https://sla.example.com",
						}).
						Build(),
				},
			},
		},
		"update - host change with edge authentication and G2O sends the regenerated values in the later PUTs": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				before.AdvancedSettings.SLAObjectURL = ptr.To("https://app-1.go.akamai-access.com/sla")
				settings := before.AdvancedSettings
				settings.EdgeAuthenticationEnabled = "true"
				settings.G2OEnabled = "true"
				edgeAuthOff := mockAppUpdateBody(before)
				edgeAuthOff.Host = ptr.To("app-2")
				edgeAuthOff.AdvancedSettings = settings
				edgeAuthOff.AdvancedSettings.EdgeAuthenticationEnabled = "false"
				// The host change makes the server regenerate the SLA object URL, and the empty edge cookie key, in the
				// first PUT; the later PUTs send them back.
				regenerated := mockAppMinimal()
				regenerated.Host = ptr.To("app-2")
				regenerated.CName = ptr.To("app-2.go.akamai-access.com")
				regenerated.AdvancedSettings = edgeAuthOff.AdvancedSettings
				regenerated.AdvancedSettings.SLAObjectURL = ptr.To("https://app-2.go.akamai-access.com/sla")
				regenerated.AdvancedSettings.EdgeCookieKey = ptr.To("edge-cookie-key")
				edgeAuthOn := edgeAuthOff
				edgeAuthOn.AdvancedSettings.EdgeAuthenticationEnabled = "true"
				edgeAuthOn.AdvancedSettings.SLAObjectURL = ptr.To("https://app-2.go.akamai-access.com/sla")
				edgeAuthOn.AdvancedSettings.EdgeCookieKey = ptr.To("edge-cookie-key")
				withG2OKeys := edgeAuthOn
				withG2OKeys.AdvancedSettings.G2OKey = ptr.To("g2o-key")
				withG2OKeys.AdvancedSettings.G2ONonce = ptr.To("g2o-nonce")
				after := *regenerated
				after.AdvancedSettings = withG2OKeys.AdvancedSettings
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, mockAppUpdateBody(before))
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: before}, 3)
				// update
				mockAppGet(m, testContractID, before)
				mockAppRevoke(m, testContractID, nil)
				mockAppUpdateReturning(m, edgeAuthOff, regenerated)
				mockAppUpdate(m, edgeAuthOn)
				mockAppUpdateG2O(m, "g2o-key", "g2o-nonce")
				mockAppUpdate(m, withG2OKeys)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: &after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_host_edge_g2o.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("host", "app-2").
						CheckEqualBatch("advanced_settings_generated.", test.AttributeBatch{
							"g2o_key":         "g2o-key",
							"g2o_nonce":       "g2o-nonce",
							"edge_cookie_key": "edge-cookie-key",
							"sla_object_url":  "https://app-2.go.akamai-access.com/sla",
						}).
						Build(),
				},
			},
		},
		"update - g2o_enabled unknown at plan time marks the G2O values unknown": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				g2oOn := mockAppUpdateBody(before)
				g2oOn.AdvancedSettings.G2OEnabled = "true"
				withG2OKeys := g2oOn
				withG2OKeys.AdvancedSettings.G2OKey = ptr.To("g2o-key")
				withG2OKeys.AdvancedSettings.G2ONonce = ptr.To("g2o-nonce")
				after := mockAppMinimal()
				after.AdvancedSettings = withG2OKeys.AdvancedSettings
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, mockAppUpdateBody(before))
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: before}, 3)
				// update
				mockAppGet(m, testContractID, before)
				mockAppUpdate(m, g2oOn)
				mockAppUpdateG2O(m, "g2o-key", "g2o-nonce")
				mockAppUpdate(m, withG2OKeys)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_g2o_unknown.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("advanced_settings.g2o_enabled", "true").
						CheckEqual("advanced_settings_generated.g2o_key", "g2o-key").
						CheckEqual("advanced_settings_generated.g2o_nonce", "g2o-nonce").
						Build(),
				},
			},
		},
		"update - agents are added and removed, and removing the attribute unassigns all": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				agentA := eaa.AppAgent{Name: "Connector-A", UUIDURL: "agent-uuid-a"}
				agentB := eaa.AppAgent{Name: "connector-b", UUIDURL: "agent-uuid-b"}
				agentC := eaa.AppAgent{Name: "connector-c", UUIDURL: "agent-uuid-c"}
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), app, mockAppUpdateBody(app))
				mockAppListConnectors(m, testContractID, mockAppConnectors()...)
				mockAppAssignAgents(m, testContractID, "agent-uuid-a", "agent-uuid-b")
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: app, agents: []eaa.AppAgent{agentA, agentB}}, 3)
				// update: a → c
				mockAppGet(m, testContractID, app)
				mockAppUpdate(m, mockAppUpdateBody(app))
				mockAppListAgents(m, testContractID, agentA, agentB)
				mockAppListConnectors(m, testContractID, mockAppConnectors()...)
				mockAppAssignAgents(m, testContractID, "agent-uuid-c")
				mockAppUnAssignAgents(m, testContractID, "agent-uuid-a")
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: update's final read, the refresh after apply, step 3's plan
				mockAppRead(m, testContractID, appReadMocks{app: app, agents: []eaa.AppAgent{agentB, agentC}}, 3)
				// update: all unassigned
				mockAppGet(m, testContractID, app)
				mockAppUpdate(m, mockAppUpdateBody(app))
				mockAppListAgents(m, testContractID, agentB, agentC)
				mockAppUnAssignAgents(m, testContractID, "agent-uuid-b", "agent-uuid-c")
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: app}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_agents.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_agents.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("agents.#", "2").
						CheckSetContains("agents", "connector-b").
						CheckSetContains("agents", "connector-c").
						Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					Check:  test.NewStateChecker("akamai_eaa_application.test").CheckMissing("agents.#").Build(),
				},
			},
		},
		"update - auth_enabled without block leaves memberships alone": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				authEnabled := mockAppMinimal()
				authEnabled.AuthEnabled = "true"
				createBody := mockAppUpdateBody(before)
				createBody.AuthEnabled = "true"
				updateBody := mockAppUpdateBody(authEnabled)
				updateBody.Description = ptr.To("second")
				after := mockAppMinimal()
				after.AuthEnabled = "true"
				after.Description = ptr.To("second")
				// create: no app_authentication block, so no identity provider calls
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, createBody)
				// read: create's final read, the refresh after apply, step 2's plan; no membership calls
				mockAppRead(m, testContractID, appReadMocks{app: authEnabled}, 3)
				// update: neither auth_enabled nor the block changed, so no unassign/reassign
				mockAppUpdateSteps(m, testContractID, authEnabled, updateBody)
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_auth_enabled.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_auth_enabled_description.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("description", "second").
						CheckEqual("app_authentication.#", "0").
						Build(),
				},
			},
		},
		"update - enabling auth_enabled without block leaves memberships alone": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				updateBody := mockAppUpdateBody(before)
				updateBody.AuthEnabled = "true"
				after := mockAppMinimal()
				after.AuthEnabled = "true"
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, mockAppUpdateBody(before))
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: before}, 3)
				// update: no app_authentication block in plan or state, so no memberships are listed or unassigned
				mockAppUpdateSteps(m, testContractID, before, updateBody)
				// read: update's final read and the refresh after apply; no membership calls
				mockAppRead(m, testContractID, appReadMocks{app: after}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_auth_enabled.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("auth_enabled", "true").
						CheckEqual("app_authentication.#", "0").
						Build(),
				},
			},
		},
		"update - changed identity provider is unassigned and the new one assigned": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				authEnabled := mockAppMinimal()
				authEnabled.AuthEnabled = "true"
				createBody := mockAppUpdateBody(before)
				createBody.AuthEnabled = "true"
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, createBody)
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPMemberships(m, testContractID)
				mockAppAssignIDP(m, testContractID, "idp-uuid-1")
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{
					app: authEnabled, readsAppAuth: true,
					idps: []eaa.AppIDPMembership{mockAppIDPMembership("IDP-1", "idp-uuid-1")},
				}, 3)
				// update
				mockAppUpdateSteps(m, testContractID, authEnabled, mockAppUpdateBody(authEnabled))
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPMemberships(m, testContractID, mockAppIDPMembership("IDP-1", "idp-uuid-1"))
				mockAppBulkUnAssignIDPs(m, testContractID, "membership-idp-uuid-1")
				mockAppAssignIDP(m, testContractID, "idp-uuid-2")
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{
					app: authEnabled, readsAppAuth: true,
					idps: []eaa.AppIDPMembership{mockAppIDPMembership("IDP-2", "idp-uuid-2")},
				}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_app_auth_idp.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("app_authentication.0.app_idp", "IDP-1").
						CheckEqual("app_authentication.0.app_directories.#", "0").
						Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_app_auth_idp.tf"),
					Check:  test.NewStateChecker("akamai_eaa_application.test").CheckEqual("app_authentication.0.app_idp", "IDP-2").Build(),
				},
			},
		},
		"update - changed identity provider regenerates the self-signed SAML signing certificate and entity ID": {
			init: func(m *eaa.Mock) {
				samlSettings := func(entityID, signCert string) []eaa.SAMLConfig {
					return []eaa.SAMLConfig{{
						SP:      eaa.SPConfig{ReqBind: "post", EncrAlgo: "aes256-cbc"},
						IDP:     eaa.IDPConfig{EntityID: entityID, SelfSigned: true, SignAlgo: "SHA256", SignCert: ptr.To(signCert)},
						Subject: eaa.SubjectConfig{Fmt: "email", Src: "user.email"},
						Attrmap: []eaa.AttrMapping{},
					}}
				}
				before := mockAppMinimal()
				before.SAMLSettings = samlSettings("https://idp-1.example.com/saml/idp/sso", "IDP-1-CERT")
				createBody := mockAppUpdateBody(before)
				createBody.AuthEnabled = "true"
				createBody.SAML = true
				withIDP1 := mockAppMinimal()
				withIDP1.AuthEnabled = "true"
				withIDP1.SAML = true
				withIDP1.SAMLSettings = samlSettings("https://idp-1.example.com/saml/idp/sso", "IDP-1-CERT")
				// Assigning another identity provider makes the server replace the self-signed certificate and the
				// entity ID, which holds the login host of the identity provider.
				withIDP2 := mockAppMinimal()
				withIDP2.AuthEnabled = "true"
				withIDP2.SAML = true
				withIDP2.SAMLSettings = samlSettings("https://idp-2.example.com/saml/idp/sso", "IDP-2-CERT")
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, createBody)
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPMemberships(m, testContractID)
				mockAppAssignIDP(m, testContractID, "idp-uuid-1")
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{
					app: withIDP1, readsAppAuth: true,
					idps: []eaa.AppIDPMembership{mockAppIDPMembership("IDP-1", "idp-uuid-1")},
				}, 3)
				// update
				mockAppUpdateSteps(m, testContractID, withIDP1, mockAppUpdateBody(withIDP1))
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPMemberships(m, testContractID, mockAppIDPMembership("IDP-1", "idp-uuid-1"))
				mockAppBulkUnAssignIDPs(m, testContractID, "membership-idp-uuid-1")
				mockAppAssignIDP(m, testContractID, "idp-uuid-2")
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{
					app: withIDP2, readsAppAuth: true,
					idps: []eaa.AppIDPMembership{mockAppIDPMembership("IDP-2", "idp-uuid-2")},
				}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_saml_app_idp.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("app_authentication.0.app_idp", "IDP-1").
						CheckEqual("saml_settings.0.idp.0.sign_cert", "IDP-1-CERT").
						CheckEqual("saml_settings.0.idp.0.entity_id", "https://idp-1.example.com/saml/idp/sso").
						Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_saml_app_idp.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("app_authentication.0.app_idp", "IDP-2").
						CheckEqual("saml_settings.0.idp.0.sign_cert", "IDP-2-CERT").
						CheckEqual("saml_settings.0.idp.0.entity_id", "https://idp-2.example.com/saml/idp/sso").
						Build(),
				},
			},
		},
		"update - adding a directory keeps the identity provider, removing it assigns the identity provider again, and an unknown one changes nothing": {
			init: func(m *eaa.Mock) {
				samlSettings := func(signCert string) []eaa.SAMLConfig {
					return []eaa.SAMLConfig{{
						SP:      eaa.SPConfig{ReqBind: "post", EncrAlgo: "aes256-cbc"},
						IDP:     eaa.IDPConfig{EntityID: "https://idp-1.example.com/saml/idp/sso", SelfSigned: true, SignAlgo: "SHA256", SignCert: ptr.To(signCert)},
						Subject: eaa.SubjectConfig{Fmt: "email", Src: "user.email"},
						Attrmap: []eaa.AttrMapping{},
					}}
				}
				before := mockAppMinimal()
				before.SAMLSettings = samlSettings("IDP-1-CERT")
				createBody := mockAppUpdateBody(before)
				createBody.AuthEnabled = "true"
				createBody.SAML = true
				withIDP1 := mockAppMinimal()
				withIDP1.AuthEnabled = "true"
				withIDP1.SAML = true
				withIDP1.SAMLSettings = samlSettings("IDP-1-CERT")
				// Assigning the identity provider again makes the server replace the self-signed certificate.
				reassigned := mockAppMinimal()
				reassigned.AuthEnabled = "true"
				reassigned.SAML = true
				reassigned.SAMLSettings = samlSettings("IDP-1-CERT-2")
				idp1 := []eaa.AppIDPMembership{mockAppIDPMembership("IDP-1", "idp-uuid-1")}
				dir1 := eaa.DirectoryData{Name: "Dir-1", UUID: "dir-uuid-1", Groups: []eaa.GroupData{
					{Name: "Group-1", UUIDURL: "group-uuid-1"}, {Name: "Group-2", UUIDURL: "group-uuid-2"},
				}}
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, createBody)
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPMemberships(m, testContractID)
				mockAppAssignIDP(m, testContractID, "idp-uuid-1")
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: withIDP1, readsAppAuth: true, idps: idp1}, 3)
				// update: Dir-1 is added; the identity provider is kept, so its certificate is too
				mockAppGet(m, testContractID, withIDP1)
				mockAppUpdate(m, mockAppUpdateBody(withIDP1))
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPDirectories(m, "idp-uuid-1", testContractID, dir1)
				mockAppListIDPMemberships(m, testContractID, idp1...)
				mockAppAssignDirectory(m, testContractID, "dir-uuid-1", "inherit")
				mockAppAssignGroups(m, testContractID, eaa.AppGroupAssignment{UUIDURL: "group-uuid-1", EnableMFA: "inherit"})
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: update's final read, the refresh after apply, step 3's plan
				mockAppRead(m, testContractID, appReadMocks{
					app: withIDP1, readsAppAuth: true, idps: idp1,
					directories: []eaa.AppDirectoryMembership{
						{Directory: eaa.DirectoryMembership{Name: "Dir-1", DirectoryUUIDURL: "dir-uuid-1"}, EnableMFA: "inherit"},
					},
					groups: []eaa.AppGroupMembership{
						{Group: eaa.GroupMembership{DirName: "Dir-1", DirUUIDURL: "dir-uuid-1", GroupName: "Group-1", GroupUUIDURL: "group-uuid-1"}, EnableMFA: "inherit"},
					},
				}, 3)
				// update: Dir-1 is removed, which only unassigning the identity provider does
				mockAppGet(m, testContractID, withIDP1)
				mockAppUpdate(m, mockAppUpdateBody(withIDP1))
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPMemberships(m, testContractID, idp1...)
				mockAppBulkUnAssignIDPs(m, testContractID, "membership-idp-uuid-1")
				mockAppAssignIDP(m, testContractID, "idp-uuid-1")
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: update's final read, the refresh after apply, step 4's plan and the plan-only step 5
				mockAppRead(m, testContractID, appReadMocks{app: reassigned, readsAppAuth: true, idps: idp1}, 4)
				// update: IDP-9 doesn't exist, so the update fails before anything is unassigned
				mockAppGet(m, testContractID, reassigned)
				mockAppUpdate(m, mockAppUpdateBody(reassigned))
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_saml_app_idp.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_saml_app_idp_directory.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue("akamai_eaa_application.test", appSAMLSignCertPath, knownvalue.StringExact("IDP-1-CERT")),
					}},
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("app_authentication.0.app_idp", "IDP-1").
						CheckEqual("app_authentication.0.app_directories.#", "1").
						CheckEqual("app_authentication.0.app_directories.0.name", "Dir-1").
						CheckEqual("app_authentication.0.app_directories.0.app_groups.#", "1").
						CheckEqual("app_authentication.0.app_directories.0.app_groups.0.name", "Group-1").
						CheckEqual("saml_settings.0.idp.0.sign_cert", "IDP-1-CERT").
						Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_saml_app_idp.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue("akamai_eaa_application.test", appSAMLSignCertPath),
					}},
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("app_authentication.0.app_idp", "IDP-1").
						CheckEqual("app_authentication.0.app_directories.#", "0").
						CheckEqual("saml_settings.0.idp.0.sign_cert", "IDP-1-CERT-2").
						Build(),
				},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_saml_app_idp_missing.tf"),
					ExpectError: appErrorRegexp("Failed to Find Identity Provider", `IDP "IDP-9" not found`),
				},
				{
					// The refresh reads the identity provider the failed update left assigned.
					Config:   testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_saml_app_idp.tf"),
					PlanOnly: true,
				},
			},
		},
		"create and update - assigning an identity provider re-sends the WS-Federation PUT": {
			init: func(m *eaa.Mock) {
				// The server generates the WS-Federation entity ID and self-signed certificate in the PUT, from the
				// identity provider assigned at that moment, so the PUT is sent again after each assignment.
				wsfedSettings := func(entityID, signCert string) []eaa.WSFEDConfig {
					return []eaa.WSFEDConfig{{
						SP:      eaa.WSFEDSPConfig{RespBind: "post", TokenLife: 3600, EncrAlgo: "aes256-cbc"},
						IDP:     eaa.WSFEDIDPConfig{EntityID: entityID, SignAlgo: "SHA256", SignCert: signCert, SelfSigned: true},
						Subject: eaa.WSFEDSubjectConfig{Fmt: "email", Src: "user.email"},
						Attrmap: []eaa.WSFEDAttrMapping{},
					}}
				}
				before := mockAppMinimal()
				createBody := mockAppUpdateBody(before)
				createBody.AuthEnabled = "true"
				createBody.WSFED = true
				createBody.WSFEDSettings = wsfedSettings("", "")
				withIDP1 := mockAppMinimal()
				withIDP1.AuthEnabled = "true"
				withIDP1.WSFED = true
				withIDP1.WSFEDSettings = wsfedSettings("https://idp-1.example.com/wsfed/idp/sso", "IDP-1-CERT")
				withIDP2 := mockAppMinimal()
				withIDP2.AuthEnabled = "true"
				withIDP2.WSFED = true
				withIDP2.WSFEDSettings = wsfedSettings("https://idp-2.example.com/wsfed/idp/sso", "IDP-2-CERT")
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, before)
				mockAppUpdate(m, createBody)
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPMemberships(m, testContractID)
				mockAppAssignIDP(m, testContractID, "idp-uuid-1")
				mockAppUpdate(m, createBody)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{
					app: withIDP1, readsAppAuth: true,
					idps: []eaa.AppIDPMembership{mockAppIDPMembership("IDP-1", "idp-uuid-1")},
				}, 3)
				// update
				mockAppGet(m, testContractID, withIDP1)
				mockAppUpdate(m, mockAppUpdateBody(withIDP1))
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPMemberships(m, testContractID, mockAppIDPMembership("IDP-1", "idp-uuid-1"))
				mockAppBulkUnAssignIDPs(m, testContractID, "membership-idp-uuid-1")
				mockAppAssignIDP(m, testContractID, "idp-uuid-2")
				mockAppUpdate(m, mockAppUpdateBody(withIDP1))
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{
					app: withIDP2, readsAppAuth: true,
					idps: []eaa.AppIDPMembership{mockAppIDPMembership("IDP-2", "idp-uuid-2")},
				}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_wsfed_app_idp.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("app_authentication.0.app_idp", "IDP-1").
						CheckEqual("wsfed_settings.0.idp.0.entity_id", "https://idp-1.example.com/wsfed/idp/sso").
						CheckEqual("wsfed_settings.0.idp.0.sign_cert", "IDP-1-CERT").
						Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_wsfed_app_idp.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("app_authentication.0.app_idp", "IDP-2").
						CheckEqual("wsfed_settings.0.idp.0.entity_id", "https://idp-2.example.com/wsfed/idp/sso").
						CheckEqual("wsfed_settings.0.idp.0.sign_cert", "IDP-2-CERT").
						Build(),
				},
			},
		},
		"create - the WS-Federation PUT re-sent after the identity provider assignment keeps the regenerated SLA object URL": {
			init: func(m *eaa.Mock) {
				wsfedSettings := func(entityID, signCert string) []eaa.WSFEDConfig {
					return []eaa.WSFEDConfig{{
						SP:      eaa.WSFEDSPConfig{RespBind: "post", TokenLife: 3600, EncrAlgo: "aes256-cbc"},
						IDP:     eaa.WSFEDIDPConfig{EntityID: entityID, SignAlgo: "SHA256", SignCert: signCert, SelfSigned: true},
						Subject: eaa.WSFEDSubjectConfig{Fmt: "email", Src: "user.email"},
						Attrmap: []eaa.WSFEDAttrMapping{},
					}}
				}
				before := mockAppMinimal()
				before.AdvancedSettings.SLAObjectURL = ptr.To("https://app-1.go.akamai-access.com/sla")
				createBody := mockAppUpdateBody(before)
				createBody.Host = ptr.To("app-2")
				createBody.AuthEnabled = "true"
				createBody.WSFED = true
				createBody.WSFEDSettings = wsfedSettings("", "")
				// The host change makes the server regenerate the SLA object URL in the first PUT.
				afterPUT := mockAppMinimal()
				afterPUT.Host = ptr.To("app-2")
				afterPUT.CName = ptr.To("app-2.go.akamai-access.com")
				afterPUT.AuthEnabled = "true"
				afterPUT.WSFED = true
				afterPUT.WSFEDSettings = wsfedSettings("", "")
				afterPUT.AdvancedSettings.SLAObjectURL = ptr.To("https://app-2.go.akamai-access.com/sla")
				resendBody := createBody
				resendBody.AdvancedSettings.SLAObjectURL = ptr.To("https://app-2.go.akamai-access.com/sla")
				after := *afterPUT
				after.WSFEDSettings = wsfedSettings("https://idp-1.example.com/wsfed/idp/sso", "IDP-1-CERT")
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, before)
				mockAppUpdateReturning(m, createBody, afterPUT)
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPMemberships(m, testContractID)
				mockAppAssignIDP(m, testContractID, "idp-uuid-1")
				mockAppUpdate(m, resendBody)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{
					app: &after, readsAppAuth: true,
					idps: []eaa.AppIDPMembership{mockAppIDPMembership("IDP-1", "idp-uuid-1")},
				}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_wsfed_app_idp_host.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("host", "app-2").
						CheckEqual("advanced_settings_generated.sla_object_url", "https://app-2.go.akamai-access.com/sla").
						CheckEqual("wsfed_settings.0.idp.0.entity_id", "https://idp-1.example.com/wsfed/idp/sso").
						Build(),
				},
			},
		},
		"update - turning auth_enabled on assigns the identity provider and re-sends the WS-Federation PUT": {
			init: func(m *eaa.Mock) {
				wsfedSettings := func(entityID, signCert string) []eaa.WSFEDConfig {
					return []eaa.WSFEDConfig{{
						SP:      eaa.WSFEDSPConfig{RespBind: "post", TokenLife: 3600, EncrAlgo: "aes256-cbc"},
						IDP:     eaa.WSFEDIDPConfig{EntityID: entityID, SignAlgo: "SHA256", SignCert: signCert, SelfSigned: true},
						Subject: eaa.WSFEDSubjectConfig{Fmt: "email", Src: "user.email"},
						Attrmap: []eaa.WSFEDAttrMapping{},
					}}
				}
				before := mockAppMinimal()
				createBody := mockAppUpdateBody(before)
				createBody.WSFED = true
				createBody.WSFEDSettings = wsfedSettings("", "")
				// Without an identity provider the server generates nothing.
				withoutIDP := mockAppMinimal()
				withoutIDP.WSFED = true
				withoutIDP.WSFEDSettings = wsfedSettings("", "")
				updateBody := mockAppUpdateBody(withoutIDP)
				updateBody.AuthEnabled = "true"
				withIDP1 := mockAppMinimal()
				withIDP1.AuthEnabled = "true"
				withIDP1.WSFED = true
				withIDP1.WSFEDSettings = wsfedSettings("https://idp-1.example.com/wsfed/idp/sso", "IDP-1-CERT")
				// create: auth_enabled is "false", so nothing is assigned
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, createBody)
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: withoutIDP}, 3)
				// update
				mockAppGet(m, testContractID, withoutIDP)
				mockAppUpdate(m, updateBody)
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPMemberships(m, testContractID)
				mockAppAssignIDP(m, testContractID, "idp-uuid-1")
				mockAppUpdate(m, updateBody)
				mockAppDeploy(m, testContractID, "cmd_1")
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{
					app: withIDP1, readsAppAuth: true,
					idps: []eaa.AppIDPMembership{mockAppIDPMembership("IDP-1", "idp-uuid-1")},
				}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_wsfed_app_idp_auth_off.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckMissing("wsfed_settings.0.idp.0.entity_id").
						CheckMissing("wsfed_settings.0.idp.0.sign_cert").
						Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_wsfed_app_idp.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("app_authentication.0.app_idp", "IDP-1").
						CheckEqual("wsfed_settings.0.idp.0.entity_id", "https://idp-1.example.com/wsfed/idp/sso").
						CheckEqual("wsfed_settings.0.idp.0.sign_cert", "IDP-1-CERT").
						Build(),
				},
			},
		},
		"create - access rules and conditions returned in another order cause no diff": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				service := mockAppAccessService("enabled")
				bob := eaa.ACLSetting{Operator: "==", Type: "user", Value: "bob"}
				admins := eaa.ACLSetting{Operator: "==", Type: "group", Value: "admins"}
				alice := eaa.ACLSetting{Operator: "==", Type: "user", Value: "alice"}
				old := eaa.ACLSetting{Operator: "==", Type: "url", Value: "/old"}
				// create: the rules are sent in config order
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), app, mockAppUpdateBody(app))
				mockAppGetACLService(m, testContractID, service)
				mockAppCreateAccessRule(m, testContractID, "service-uuid-1", mockAppAccessRuleBody("allow-team", 1, bob, admins, alice))
				mockAppCreateAccessRule(m, testContractID, "service-uuid-1", mockAppAccessRuleBody("block-old", 1, old))
				// read: create's final read and the refresh after apply; the API lists the rules in
				// another order and the conditions grouped by type
				mockAppRead(m, testContractID, appReadMocks{app: app, service: &service, rules: []eaa.AccessRule{
					{Name: "block-old", Status: 1, Settings: []eaa.ACLSetting{old}, UUIDURL: "rule-uuid-2"},
					{Name: "allow-team", Status: 1, Settings: []eaa.ACLSetting{admins, alice, bob}, UUIDURL: "rule-uuid-1"},
				}}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_service_rule_conditions.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("service.0.access_rule.0.name", "allow-team").
						CheckEqual("service.0.access_rule.0.rule.0.value", "bob").
						CheckEqual("service.0.access_rule.0.rule.1.value", "admins").
						CheckEqual("service.0.access_rule.0.rule.2.value", "alice").
						CheckEqual("service.0.access_rule.1.name", "block-old").
						Build(),
				},
			},
		},
		"update - service is turned off and access rules are modified, created and deleted": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				service := mockAppAccessService("enabled")
				admins := eaa.ACLSetting{Operator: "==", Type: "group", Value: "admins"}
				old := eaa.ACLSetting{Operator: "==", Type: "url", Value: "/old"}
				us := eaa.ACLSetting{Operator: "==", Type: "country", Value: "US"}
				createdRules := []eaa.AccessRule{
					{Name: "allow-admins", Status: 1, Settings: []eaa.ACLSetting{admins}, UUIDURL: "rule-uuid-1"},
					{Name: "block-old", Status: 1, Settings: []eaa.ACLSetting{old}, UUIDURL: "rule-uuid-2"},
				}
				// create: the service is already on, so its status isn't sent
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), app, mockAppUpdateBody(app))
				mockAppGetACLService(m, testContractID, service)
				mockAppCreateAccessRule(m, testContractID, "service-uuid-1", mockAppAccessRuleBody("allow-admins", 1, admins))
				mockAppCreateAccessRule(m, testContractID, "service-uuid-1", mockAppAccessRuleBody("block-old", 1, old))
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: app, service: &service, rules: createdRules}, 3)
				// update: the service is turned off
				mockAppUpdateSteps(m, testContractID, app, mockAppUpdateBody(app))
				mockAppGetACLService(m, testContractID, service)
				mockAppModifyService(m, testContractID, service, eaa.RuleOff)
				mockAppListAccessRules(m, testContractID, "service-uuid-1", createdRules...)
				mockAppModifyAccessRule(m, testContractID, "service-uuid-1", "rule-uuid-1", mockAppAccessRuleBody("allow-admins", 0, admins))
				mockAppCreateAccessRule(m, testContractID, "service-uuid-1", mockAppAccessRuleBody("allow-us", 1, us))
				mockAppDeleteAccessRule(m, testContractID, "service-uuid-1", "rule-uuid-2")
				// read: update's final read and the refresh after apply; the API lists allow-us first
				serviceOff := mockAppAccessService("off")
				mockAppRead(m, testContractID, appReadMocks{app: app, service: &serviceOff, rules: []eaa.AccessRule{
					{Name: "allow-us", Status: 1, Settings: []eaa.ACLSetting{us}, UUIDURL: "rule-uuid-3"},
					{Name: "allow-admins", Status: 0, Settings: []eaa.ACLSetting{admins}, UUIDURL: "rule-uuid-1"},
				}}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_service_rules.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_service_rules.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("service.#", "1").
						CheckEqual("service.0.service_type", "access").
						CheckEqual("service.0.status", "off").
						CheckEqual("service.0.access_rule.#", "2").
						CheckEqual("service.0.access_rule.0.name", "allow-admins").
						CheckEqual("service.0.access_rule.0.status", "off").
						CheckEqual("service.0.access_rule.0.rule.#", "1").
						CheckEqual("service.0.access_rule.0.rule.0.type", "group").
						CheckEqual("service.0.access_rule.1.name", "allow-us").
						CheckEqual("service.0.access_rule.1.status", "on").
						CheckEqual("service.0.access_rule.1.rule.#", "1").
						CheckEqual("service.0.access_rule.1.rule.0.operator", "==").
						CheckEqual("service.0.access_rule.1.rule.0.type", "country").
						CheckEqual("service.0.access_rule.1.rule.0.value", "US").
						Build(),
				},
			},
		},
		"update - unknown advanced setting values are planned and applied": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				login1 := mockAppMinimal()
				login1.AdvancedSettings.LoginURL = ptr.To("https://login.example.com")
				login2 := mockAppMinimal()
				login2.AdvancedSettings.LoginURL = ptr.To("https://login2.example.com")
				login2.Host = ptr.To("app-2")
				login2.CName = ptr.To("app-2.go.akamai-access.com")
				createBody := mockAppUpdateBody(before)
				createBody.AdvancedSettings.LoginURL = ptr.To("https://login.example.com")
				updateBody := mockAppUpdateBody(login1)
				updateBody.Host = ptr.To("app-2")
				updateBody.AdvancedSettings.LoginURL = ptr.To("https://login2.example.com")
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, createBody)
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: login1}, 3)
				// update: the host resolves to app-2, so the deployed application is revoked before the PUT
				mockAppRevoke(m, testContractID, nil)
				mockAppUpdateSteps(m, testContractID, login1, updateBody)
				// read: update's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: login2}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/unknown_values.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("host", "app-1").
						CheckEqual("advanced_settings.login_url", "https://login.example.com").
						Build(),
				},
				{
					// login_url and host are unknown at plan time; ModifyPlan marks cname, domain_suffix, cert_name and
					// cert_type unknown because host changes.
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/unknown_values_update.tf"),
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("advanced_settings.%", "1").
						CheckEqual("advanced_settings.login_url", "https://login2.example.com").
						CheckEqual("host", "app-2").
						CheckEqual("cname", "app-2.go.akamai-access.com").
						CheckEqual("domain_suffix", "go.akamai-access.com").
						CheckEqual("pop", "pop-uuid-1").
						CheckEqual("popname", "US-East-1").
						CheckMissing("cert_name").
						CheckMissing("cert_type").
						Build(),
				},
			},
		},
		"refresh - application deleted outside terraform is removed from state": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), app, mockAppUpdateBody(app))
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: app}, 2)
				// read: the plan-only step finds it gone
				mockAppGetFails(m, testContractID, appNotFoundError(eaa.ErrGetApplication))
				// delete: the plan-only step didn't persist the removal; a 404 counts as deleted
				mockAppDeleteFails(m, testContractID, appNotFoundError(eaa.ErrDeleteApplication))
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
				},
			},
		},
		"refresh - API error other than not found fails the refresh and keeps the application in state": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), app, mockAppUpdateBody(app))
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: app}, 2)
				// read: step 2's refresh fails
				mockAppGetFails(m, testContractID, appServerError(eaa.ErrGetApplication))
				// delete: the application is still in state
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					PlanOnly:    true,
					ExpectError: appErrorRegexp("Failed to Read Application", "application app-uuid-1: get application failed: request failed: boom"),
				},
			},
		},
		"import - by uuid_url and contract_id": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// read: the import and the plan-only step
				mockAppRead(m, testContractID, appReadMocks{app: app}, 2)
				// read: the import also reads the access control service
				mockAppGetACLService(m, testContractID, mockAppAccessService("disabled"))
				mockAppListAccessRules(m, testContractID, "service-uuid-1")
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					ResourceName:       "akamai_eaa_application.test",
					ImportState:        true,
					ImportStateId:      "app-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck:   checkAppMinimalImport().Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					PlanOnly: true,
				},
			},
		},
		"import - application with every block has an empty plan": {
			init: func(m *eaa.Mock) {
				service := mockAppAccessService("enabled")
				// read: the import lists the directories of the IDP to tell whether all groups of Dir-1 are assigned
				mockAppListIDPDirectories(m, "idp-uuid-1", testContractID,
					eaa.DirectoryData{Name: "Dir-1", UUID: "dir-uuid-1", Groups: []eaa.GroupData{{Name: "Group-1", UUIDURL: "group-uuid-1"}}})
				// read: the import and the plan-only step
				mockAppRead(m, testContractID, appReadMocks{
					app:          mockAppImported(),
					agents:       []eaa.AppAgent{{Name: "Connector-A", UUIDURL: "agent-uuid-a"}},
					readsAppAuth: true,
					idps:         []eaa.AppIDPMembership{mockAppIDPMembership("IDP-1", "idp-uuid-1")},
					directories: []eaa.AppDirectoryMembership{
						{Directory: eaa.DirectoryMembership{Name: "Dir-1", DirectoryUUIDURL: "dir-uuid-1"}, EnableMFA: "inherit"},
					},
					// Every group of Dir-1 is assigned with enable_mfa inherit, as for a directory without app_groups.
					groups: []eaa.AppGroupMembership{
						{Group: eaa.GroupMembership{DirName: "Dir-1", DirUUIDURL: "dir-uuid-1", GroupName: "Group-1", GroupUUIDURL: "group-uuid-1"}},
					},
					service: &service,
					rules: []eaa.AccessRule{
						{Name: "allow-admins", Status: 1, Settings: []eaa.ACLSetting{{Operator: "==", Type: "group", Value: "admins"}}, UUIDURL: "rule-uuid-1"},
					},
				}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResourceApplication/import_full.tf"),
					ResourceName:       "akamai_eaa_application.test",
					ImportState:        true,
					ImportStateId:      "app-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck: test.NewImportChecker().
						CheckEqual("uuid_url", "app-uuid-1").
						CheckEqual("contract_id", "C-0N7RAC7").
						CheckEqual("name", "app-1").
						CheckEqual("app_profile", "http").
						CheckEqual("app_type", "enterprise").
						CheckEqual("client_app_mode", "tcp").
						CheckEqual("auth_enabled", "true").
						CheckEqual("saml", "true").
						CheckEqual("oidc", "false").
						CheckEqual("wsfed", "false").
						CheckEqual("host", "app-1").
						CheckEqual("domain", "wapp").
						CheckEqual("domain_suffix", "go.akamai-access.com").
						CheckEqual("cname", "app-1.go.akamai-access.com").
						CheckEqual("pop", "pop-uuid-1").
						CheckEqual("popname", "US-East-1").
						CheckEqual("popregion", "US").
						CheckEqual("tls_suite_name", "TLS Suite v2").
						CheckEqual("app_operational", "1").
						CheckEqual("app_status", "1").
						CheckEqual("app_deployed", "true").
						CheckEqual("agents.#", "1").
						CheckEqual("agents.0", "Connector-A").
						CheckEqual("advanced_settings.%", "3").
						CheckEqual("advanced_settings.app_auth", "none").
						CheckEqual("advanced_settings.health_check_type", "Default").
						CheckEqual("advanced_settings.login_url", "https://login.example.com").
						CheckMissing("advanced_settings_generated.g2o_key").
						CheckMissing("advanced_settings_generated.g2o_nonce").
						CheckMissing("advanced_settings_generated.edge_cookie_key").
						CheckMissing("advanced_settings_generated.sla_object_url").
						CheckEqual("saml_settings.#", "1").
						CheckEqual("saml_settings.0.sp.#", "1").
						CheckEqualBatch("saml_settings.0.sp.0.", test.AttributeBatch{
							"entity_id":  "https://sp.example.com",
							"acs_url":    "https://sp.example.com/acs",
							"resp_bind":  "post",
							"token_life": "3600",
							"encr_algo":  "aes256-cbc",
						}).
						CheckMissing("saml_settings.0.sp.0.slo_url").
						CheckMissing("saml_settings.0.sp.0.dst_url").
						CheckEqual("saml_settings.0.idp.#", "1").
						CheckEqualBatch("saml_settings.0.idp.0.", test.AttributeBatch{
							"entity_id":   "https://idp.example.com/app-uuid-1",
							"sign_algo":   "SHA256",
							"sign_cert":   "IDP-CERT",
							"self_signed": "true",
						}).
						CheckMissing("saml_settings.0.idp.0.sign_key").
						CheckEqual("saml_settings.0.subject.#", "1").
						CheckEqual("saml_settings.0.subject.0.fmt", "email").
						CheckEqual("saml_settings.0.subject.0.src", "user.email").
						CheckEqual("saml_settings.0.attrmap.#", "0").
						// The API returns stale WS-Federation and OpenID Connect settings, but their flags are false.
						CheckEqual("wsfed_settings.#", "0").
						CheckEqual("oidc_settings.#", "0").
						CheckEqual("app_authentication.#", "1").
						CheckEqual("app_authentication.0.app_idp", "IDP-1").
						CheckEqual("app_authentication.0.app_directories.#", "1").
						CheckEqual("app_authentication.0.app_directories.0.name", "Dir-1").
						CheckEqual("app_authentication.0.app_directories.0.enable_mfa", "inherit").
						CheckEqual("app_authentication.0.app_directories.0.app_groups.#", "0").
						CheckEqual("service.#", "1").
						CheckEqual("service.0.service_type", "access").
						CheckEqual("service.0.status", "on").
						CheckEqual("service.0.access_rule.#", "1").
						CheckEqual("service.0.access_rule.0.name", "allow-admins").
						CheckEqual("service.0.access_rule.0.status", "on").
						CheckEqual("service.0.access_rule.0.rule.#", "1").
						CheckEqual("service.0.access_rule.0.rule.0.operator", "==").
						CheckEqual("service.0.access_rule.0.rule.0.type", "group").
						CheckEqual("service.0.access_rule.0.rule.0.value", "admins").
						CheckEqual("servers.#", "0").
						CheckEqual("tunnel_internal_hosts.#", "0").
						CheckEqual("oidcclients.#", "0").
						CheckMissing("description").
						CheckMissing("protocol").
						CheckMissing("bookmark_url").
						CheckMissing("origin_host").
						CheckMissing("orig_tls").
						CheckMissing("origin_port").
						CheckMissing("app_category").
						CheckMissing("app_bundle").
						CheckMissing("cert").
						CheckMissing("cert_body").
						CheckMissing("cert_name").
						CheckMissing("cert_type").
						Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResourceApplication/import_full.tf"),
					PlanOnly: true,
				},
			},
		},
		"import - service that is off but has rules is imported": {
			init: func(m *eaa.Mock) {
				service := mockAppAccessService("off")
				// read: the import and the plan-only step
				mockAppRead(m, testContractID, appReadMocks{app: mockAppMinimal(), service: &service, rules: []eaa.AccessRule{
					{Name: "allow-admins", Status: 0, Settings: []eaa.ACLSetting{{Operator: "==", Type: "group", Value: "admins"}}, UUIDURL: "rule-uuid-1"},
					{Name: "allow-us", Status: 1, Settings: []eaa.ACLSetting{{Operator: "==", Type: "country", Value: "US"}}, UUIDURL: "rule-uuid-2"},
				}}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_service_rules.tf"),
					ResourceName:       "akamai_eaa_application.test",
					ImportState:        true,
					ImportStateId:      "app-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck: test.NewImportChecker().
						CheckEqual("auth_enabled", "false").
						CheckEqual("app_authentication.#", "0").
						CheckEqual("service.#", "1").
						CheckEqual("service.0.service_type", "access").
						CheckEqual("service.0.status", "off").
						CheckEqual("service.0.access_rule.#", "2").
						CheckEqual("service.0.access_rule.0.name", "allow-admins").
						CheckEqual("service.0.access_rule.0.status", "off").
						CheckEqual("service.0.access_rule.0.rule.0.type", "group").
						CheckEqual("service.0.access_rule.1.name", "allow-us").
						CheckEqual("service.0.access_rule.1.status", "on").
						CheckEqual("service.0.access_rule.1.rule.0.type", "country").
						Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_service_rules.tf"),
					PlanOnly: true,
				},
			},
		},
		"error - invalid attribute values": {
			init: func(*eaa.Mock) {},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_app_profile.tf"),
					ExpectError: appErrorRegexp("Invalid Attribute Value Match",
						`Attribute app_profile value must be one of: ["http" "sharepoint" "jira" "rdp" "vnc" "ssh" "jenkins" "confluence" "tcp" "smb"], got: "ftp"`),
				},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_contract_id.tf"),
					ExpectError: appErrorRegexp("Invalid Attribute Value Length", "Attribute contract_id string length must be at least 1, got: 0"),
				},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_contract_id_blank.tf"),
					ExpectError: appErrorRegexp("Invalid Attribute Value Match", "Attribute contract_id must not be blank"),
				},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_two_saml_blocks.tf"),
					ExpectError: appErrorRegexp("Invalid Attribute Value", "Attribute saml_settings list must contain at most 1 elements, got: 2"),
				},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_service_type.tf"),
					ExpectError: appErrorRegexp("Invalid Attribute Value Match", `Attribute service[0].service_type value must be one of: ["access"], got: "waf"`),
				},
				{
					// The API returns "" as absent, so an empty description could never be read back.
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_empty_description.tf"),
					ExpectError: appErrorRegexp("Invalid Attribute Value Length", "Attribute description string length must be at least 1, got: 0"),
				},
				{
					// The API returns 0 as absent, so a zero proto_type could never be read back.
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_zero_proto_type.tf"),
					ExpectError: appErrorRegexp("Invalid Attribute Value", "Attribute tunnel_internal_hosts[0].proto_type value must be at least 1, got: 0"),
				},
				{
					// The server generates the OpenID Connect endpoints from the identity provider.
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_oidc_endpoint.tf"),
					ExpectError: appErrorRegexp("Invalid Configuration for Read-Only Attribute",
						"Cannot set value for this attribute as the provider has marked it as read-only. Remove the configuration line setting the value."),
				},
				{
					// The API replaces the dots of a host on the Akamai domain with dashes.
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_wapp_host.tf"),
					ExpectError: appErrorRegexp("Invalid Host", `set host to "app-example-com", or set domain to custom`),
				},
				{
					// The API stores the host in lower case, so an uppercase letter would never be read back.
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_host_uppercase.tf"),
					ExpectError: appErrorRegexp("Invalid Attribute Value Match", "must be lower case"),
				},
				{
					// Nested settings strings are read back the same way.
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_empty_saml_entity_id.tf"),
					ExpectError: appErrorRegexp("Invalid Attribute Value Length", "Attribute saml_settings[0].sp[0].entity_id string length must be at least 1, got: 0"),
				},
			},
		},
		"error - invalid advanced settings": {
			init: func(*eaa.Mock) {},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_advanced_unknown_key.tf"),
					ExpectError: appErrorRegexp("Invalid Advanced Setting", `unknown advanced setting "not_a_setting"`),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_advanced_alias_both.tf"),
					ExpectError: appErrorRegexp("Invalid Advanced Setting",
						`"remote_spark_map_disk" and "remote_spark_mapDisk" set the same advanced setting; set only one of them`),
				},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_advanced_json.tf"),
					ExpectError: appErrorRegexp("Invalid Advanced Setting", "the value must be a JSON document; use jsonencode(...)"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_advanced_numeric.tf"),
					ExpectError: appErrorRegexp("Invalid Advanced Setting",
						`parse numeric string "many": strconv.ParseInt: parsing "many": invalid syntax`),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_advanced_health_check.tf"),
					ExpectError: appErrorRegexp("Invalid Advanced Setting",
						`unknown health check type "PING"; use one of Default, HTTP, HTTPS, TLS, SSLv3, TCP, None, or its number`),
				},
			},
		},
		"error - connector names that differ only in case": {
			init: func(*eaa.Mock) {},
			steps: []resource.TestStep{
				{
					// Connector names are matched case-insensitively, so both names would assign one connector.
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_agents_case_duplicates.tf"),
					ExpectError: appErrorRegexp("Duplicate Connector Names",
						`connector names "Conn-A", "conn-a" differ only in case and name the same connector; set it once`),
				},
			},
		},
		"error - settings block of another protocol": {
			init: func(*eaa.Mock) {},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_protocol_conflict_saas.tf"),
					ExpectError: appErrorRegexp("Conflicting Authentication Settings",
						"wsfed_settings configures WS-Federation, but the configuration selects SAML; remove wsfed_settings or select WS-Federation"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_protocol_conflict_app_auth.tf"),
					ExpectError: appErrorRegexp("Conflicting Authentication Settings",
						"saml_settings configures SAML, but the configuration selects OpenID Connect; remove saml_settings or select SAML"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_protocol_conflict_blocks.tf"),
					ExpectError: appErrorRegexp("Conflicting Authentication Settings",
						"oidc_settings configures OpenID Connect, but the configuration selects SAML; remove oidc_settings or select OpenID Connect"),
				},
			},
		},
		"error - server without origin_port or origin_protocol": {
			init: func(*eaa.Mock) {},
			steps: []resource.TestStep{
				{
					// The API silently drops a server that lacks one of the three, so it could never be read back.
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_server_no_port.tf"),
					ExpectError: appErrorRegexp("Incomplete Server",
						"server origin-1.example.com sets no origin_port; the API ignores a server unless origin_host, origin_port and origin_protocol are all set"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_server_no_port_protocol.tf"),
					ExpectError: appErrorRegexp("Incomplete Server",
						"server origin-2.example.com sets no origin_port and no origin_protocol; the API ignores a server unless origin_host, origin_port and origin_protocol are all set"),
				},
			},
		},
		"error - tunnel hosts on an application that isn't a tunnel application in tunnel mode": {
			init: func(*eaa.Mock) {},
			steps: []resource.TestStep{
				{
					// app_type defaults to enterprise.
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_tunnel_hosts_default.tf"),
					ExpectError: appErrorRegexp("Invalid Tunnel Hosts",
						`tunnel_internal_hosts applies only to tunnel applications, but app_type is "enterprise"; the API ignores the hosts of other applications`),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_tunnel_hosts_bookmark.tf"),
					ExpectError: appErrorRegexp("Invalid Tunnel Hosts",
						`tunnel_internal_hosts applies only to tunnel applications, but app_type is "bookmark"; the API ignores the hosts of other applications`),
				},
				{
					// Applications are created in tcp mode when client_app_mode isn't set.
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_tunnel_hosts_tcp_mode.tf"),
					ExpectError: appErrorRegexp("Invalid Tunnel Hosts",
						`tunnel_internal_hosts applies only to applications with client_app_mode "tunnel"; the API ignores the hosts of other applications`),
				},
			},
		},
		"error - removing every tunnel host": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				before.AppType, before.ClientAppMode = 4, 2
				after := mockAppMinimal()
				after.AppType, after.ClientAppMode = 4, 2
				after.Servers = []eaa.Server{{OriginHost: "origin-1.example.com", OriginPort: 443, OriginProtocol: "https"}}
				after.TunnelInternalHosts = []eaa.TunnelInternalHost{
					{Host: "10.0.0.1", PortRange: "22", ProtoType: 1},
					{Host: "10.0.0.2", PortRange: "80-443", ProtoType: 1},
				}
				body := mockAppUpdateBody(before)
				body.Servers = []eaa.Server{{OriginHost: "origin-1.example.com", OrigTLS: true, OriginPort: 443, OriginProtocol: "https"}}
				body.TunnelInternalHosts = after.TunnelInternalHosts
				createRequest := mockAppCreateRequest()
				createRequest.AppType, createRequest.ClientAppMode = 4, 2
				// create
				mockAppCreateSteps(m, testContractID, createRequest, before, body)
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: after}, 3)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_servers.tf")},
				{
					// The API keeps the hosts when it gets none, so they would be read back.
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_servers_no_tunnel_hosts.tf"),
					ExpectError: appErrorRegexp("Invalid Tunnel Hosts",
						"The API doesn't remove every tunnel_internal_hosts block of an application; keep at least one, or recreate the application"),
				},
			},
		},
		"error - failed POST stores nothing": {
			init: func(m *eaa.Mock) {
				// create: nothing is stored, so there's nothing to delete
				mockAppCreateFails(m, mockAppCreateRequest(), appServerError(eaa.ErrCreateApplication))
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					ExpectError: appErrorRegexp("Failed to Create Application", `application "app-1": create application failed: request failed: boom`),
				},
			},
		},
		"plan - matching settings block, distinct connectors, complete servers and unknown values pass validation": {
			init: func(*eaa.Mock) {},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResourceApplication/valid_protocol_and_agents.tf"),
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
				},
			},
		},
		"error - app_type cannot be updated": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), app, mockAppUpdateBody(app))
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: app}, 3)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_app_type.tf"),
					ExpectError: appErrorRegexp("Update not Supported", "updating field `app_type` is not possible"),
				},
			},
		},
		"error - app category not found taints the application": {
			init: func(m *eaa.Mock) {
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, mockAppMinimal())
				mockAppListCategories(m, testContractID, eaa.AppCategory{Name: "Other", UUIDURL: "cat-uuid-0"})
				// read: step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: mockAppMinimal()}, 1)
				// delete: the tainted application is destroyed
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_category.tf"),
					ExpectError: appErrorRegexp("Failed to Find App Category", `application app-uuid-1: app category "Finance" not found`),
				},
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_category.tf"),
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
					ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("akamai_eaa_application.test", plancheck.ResourceActionReplace),
					}},
				},
			},
		},
		"error - failed deploy taints the application and the next plan replaces it": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, app)
				mockAppUpdate(m, mockAppUpdateBody(app))
				mockAppDeployFails(m, testContractID, appServerError(eaa.ErrDeployApplication))
				// read: step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: app}, 1)
				// delete: the tainted application is destroyed
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					ExpectError: appErrorRegexp("Failed to Deploy Application", "application app-uuid-1: deploy application failed: request failed: boom"),
				},
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
					ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("akamai_eaa_application.test", plancheck.ResourceActionReplace),
					}},
				},
			},
		},
		"error - failed deploy on update is deployed by the next plan": {
			init: func(m *eaa.Mock) {
				withDescription := func(status int64) *eaa.ApplicationResponse {
					app := mockAppMinimal()
					app.Description = ptr.To("first")
					app.AppStatus = status
					return app
				}
				body := mockAppUpdateBody(mockAppMinimal())
				body.Description = ptr.To("first")
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), mockAppMinimal(), mockAppUpdateBody(mockAppMinimal()))
				// read: create's final read, the refresh after apply, step 2's plan
				mockAppRead(m, testContractID, appReadMocks{app: mockAppMinimal()}, 3)
				// update: the change is sent, but the deploy fails
				mockAppGet(m, testContractID, mockAppMinimal())
				mockAppUpdate(m, body)
				mockAppDeployFails(m, testContractID, appServerError(eaa.ErrDeployApplication))
				// read: step 3's plan; the change is on the server, but it isn't deployed (app_status ready)
				mockAppRead(m, testContractID, appReadMocks{app: withDescription(appStatusReady)}, 1)
				// update: the same body is sent again and the application is deployed
				mockAppUpdateSteps(m, testContractID, withDescription(appStatusReady), body)
				// read: update's final read and the refresh after apply; the deploy is pending
				mockAppRead(m, testContractID, appReadMocks{app: withDescription(3)}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_description.tf"),
					ExpectError: appErrorRegexp("Failed to Deploy Application", "application app-uuid-1: deploy application failed: request failed: boom"),
				},
				{
					// The refresh matches the configuration, but the application has changes that aren't deployed.
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_description.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("akamai_eaa_application.test", plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue("akamai_eaa_application.test", tfjsonpath.New("app_status")),
					}},
					Check: test.NewStateChecker("akamai_eaa_application.test").
						CheckEqual("description", "first").
						CheckEqual("app_status", "3").
						Build(),
				},
			},
		},
		"error - app bundle not found": {
			init: func(m *eaa.Mock) {
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, mockAppMinimal())
				mockAppListBundles(m, testContractID, 0, &eaa.ListAppBundlesResponse{Objects: []eaa.AppBundle{{Name: "Bundle-0", UUIDURL: "bundle-uuid-0"}}})
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_bundle.tf"),
					ExpectError: appErrorRegexp("Failed to Find App Bundle", `application app-uuid-1: app bundle "Bundle-1" not found`),
				},
			},
		},
		"error - POP region not found": {
			init: func(m *eaa.Mock) {
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, mockAppMinimal())
				mockListPops(m, 0, &eaa.ListPopsResponse{Pops: []eaa.Pop{{Region: "US", UUIDURL: "pop-uuid-1"}}}, nil).Once()
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_popregion.tf"),
					ExpectError: appErrorRegexp("Failed to Find POP", `application app-uuid-1: POP region "APAC" not found`),
				},
			},
		},
		"error - uploaded certificate not found": {
			init: func(m *eaa.Mock) {
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, mockAppMinimal())
				mockAppListThinCertificates(m, testContractID, eaa.CertTypeAppInt)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_uploaded_cert.tf"),
					ExpectError: appErrorRegexp("Failed to Find Certificate", `application app-uuid-1: uploaded certificate "my-cert" not found`),
				},
			},
		},
		"error - uploaded certificate without cert_name": {
			init: func(m *eaa.Mock) {
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, mockAppMinimal())
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_uploaded_cert_no_name.tf"),
					ExpectError: appErrorRegexp("Failed to Find Certificate", `application app-uuid-1: cert_name is required when cert_type is "uploaded"`),
				},
			},
		},
		"error - failed PUT leaves the application tainted": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, app)
				mockAppUpdateFails(m, mockAppUpdateBody(app), appServerError(eaa.ErrUpdateApplication))
				// delete: the tainted application is destroyed
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					ExpectError: appErrorRegexp("Failed to Update Application", "application app-uuid-1: update application failed: request failed: boom"),
				},
			},
		},
		"error - failed revoke stops the host change before the PUT": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, mockAppUpdateBody(before))
				// read: create's final read, the refresh after apply, step 2's plan and the plan-only step 3
				mockAppRead(m, testContractID, appReadMocks{app: before}, 4)
				// update: the revoke fails, so no PUT is sent
				mockAppGet(m, testContractID, before)
				mockAppRevoke(m, testContractID, appServerError(eaa.ErrRevokeApplication))
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_host.tf"),
					ExpectError: appErrorRegexp("Failed to Revoke Application",
						"application app-uuid-1 must be revoked from deployment to change its host: revoke application failed: request failed: boom"),
				},
				{
					// The refresh reads the unchanged host, so the change is planned again.
					Config:             testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_host.tf"),
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
				},
			},
		},
		"error - failed lookup on a host change fails before the revoke": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), before, mockAppUpdateBody(before))
				// read: create's final read, the refresh after apply, step 2's plan and the plan-only step 3
				mockAppRead(m, testContractID, appReadMocks{app: before}, 4)
				// update: the app category lookup fails while the body is built, so the deployed application is
				// neither revoked nor updated
				mockAppGet(m, testContractID, before)
				mockAppListCategories(m, testContractID, eaa.AppCategory{Name: "Other", UUIDURL: "cat-uuid-0"})
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_host_category.tf"),
					ExpectError: appErrorRegexp("Failed to Find App Category", `application app-uuid-1: app category "Finance" not found`),
				},
				{
					// The refresh reads the unchanged host, so the change is planned again.
					Config:             testutils.LoadFixtureString(t, "testdata/TestResourceApplication/update_host_category.tf"),
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
				},
			},
		},
		"error - connector not found": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, app)
				mockAppUpdate(m, mockAppUpdateBody(app))
				mockAppListConnectors(m, testContractID, eaa.Connector{Name: "connector-b", UUIDURL: "agent-uuid-b"})
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_agents.tf"),
					ExpectError: appErrorRegexp("Failed to Find Connector", `connector "connector-a" not found`),
				},
			},
		},
		"error - directory not found in the identity provider": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				body := mockAppUpdateBody(before)
				body.AuthEnabled = "true"
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, before)
				mockAppUpdate(m, body)
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPDirectories(m, "idp-uuid-1", testContractID, eaa.DirectoryData{Name: "Dir-1", UUID: "dir-uuid-1"})
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_app_auth_directory.tf"),
					ExpectError: appErrorRegexp("Failed to Find Directory", `directory "Dir-9" not found in IDP "IDP-1"`),
				},
			},
		},
		"error - group not found in the directory": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				body := mockAppUpdateBody(before)
				body.AuthEnabled = "true"
				// create: the lookup fails before anything is assigned
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, before)
				mockAppUpdate(m, body)
				mockAppListIDPs(m, testContractID, mockAppIDPs()...)
				mockAppListIDPDirectories(m, "idp-uuid-1", testContractID,
					eaa.DirectoryData{Name: "Dir-1", UUID: "dir-uuid-1", Groups: []eaa.GroupData{{Name: "Group-1", UUIDURL: "group-uuid-1"}}})
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_app_auth_group.tf"),
					ExpectError: appErrorRegexp("Failed to Find Group", `group "Group-9" not found in directory "Dir-1"`),
				},
			},
		},
		"error - directories without an identity provider": {
			init: func(m *eaa.Mock) {
				before := mockAppMinimal()
				body := mockAppUpdateBody(before)
				body.AuthEnabled = "true"
				// create
				mockAppCreate(m, mockAppCreateRequest())
				mockAppGet(m, testContractID, before)
				mockAppUpdate(m, body)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/invalid_app_auth_no_idp.tf"),
					ExpectError: appErrorRegexp("Failed to Assign Identity Provider", "app_authentication.app_idp is required to assign directories"),
				},
			},
		},
		"error - import id without contract_id": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), app, mockAppUpdateBody(app))
				// read: create's final read and the refresh after apply
				mockAppRead(m, testContractID, appReadMocks{app: app}, 2)
				// delete
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config:        testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					ResourceName:  "akamai_eaa_application.test",
					ImportState:   true,
					ImportStateId: "app-uuid-1",
					ExpectError: appErrorRegexp("Incorrect Import ID",
						"invalid number of importID parts: 1; you need to provide an importID in the format 'uuid_url,contract_id'"),
				},
			},
		},
		"error - import of an application that doesn't exist": {
			init: func(m *eaa.Mock) {
				// read: the import finds no application
				mockAppGetFails(m, testContractID, appNotFoundError(eaa.ErrGetApplication))
			},
			steps: []resource.TestStep{
				{
					Config:        testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					ResourceName:  "akamai_eaa_application.test",
					ImportState:   true,
					ImportStateId: "app-uuid-1,C-0N7RAC7",
					ExpectError: appErrorRegexp("Cannot import non-existent remote object",
						"the provider detected that no object exists with the given id"),
				},
			},
		},
		"delete - error is reported": {
			init: func(m *eaa.Mock) {
				app := mockAppMinimal()
				// create
				mockAppCreateSteps(m, testContractID, mockAppCreateRequest(), app, mockAppUpdateBody(app))
				// read: create's final read, the refresh after apply, the destroy step's plan
				mockAppRead(m, testContractID, appReadMocks{app: app}, 3)
				// delete: the destroy step fails, the end-of-test destroy succeeds
				mockAppDeleteFails(m, testContractID, appServerError(eaa.ErrDeleteApplication))
				mockAppDelete(m, testContractID)
			},
			steps: []resource.TestStep{
				{Config: testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf")},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResourceApplication/create_minimal.tf"),
					Destroy:     true,
					ExpectError: appErrorRegexp("Failed to Delete Application", "application app-uuid-1: delete application failed: request failed: boom"),
				},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := edgegrid.NewTestClient()
			tc.init(client.EAA)

			resource.UnitTest(t, resource.TestCase{
				IsUnitTest:               true,
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, NewSubprovider()),
				Steps:                    tc.steps,
			})

			client.EAA.AssertExpectations(t)
		})
	}
}
