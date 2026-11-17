package eaa

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	tst "github.com/akamai/terraform-provider-akamai/v12/internal/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/ptr"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/stretchr/testify/mock"
)

// This file holds the mock helpers and builders shared by the TestResourceApplication cases, so each case's init is
// a short, chronological list of high-level calls. Mocks with identical arguments are consumed in
// registration order, so every case registers them in the order the resource makes the calls. The read and list
// helpers register a mock that matches once; chain Times(n) for repeated calls.

// appTestUUID is the UUID of the application every case creates.
const appTestUUID = "app-uuid-1"

// appErrorRegexp matches a diagnostic with the given summary and detail.
func appErrorRegexp(summary, detail string) *regexp.Regexp {
	return tst.ErrPattern(`(?s)Error: ` + regexp.QuoteMeta(summary) + `.*` + regexp.QuoteMeta(detail))
}

// mockAppMinimal returns the application as the API holds it after a create that only sets name.
func mockAppMinimal() *eaa.ApplicationResponse {
	return &eaa.ApplicationResponse{
		UUIDURL:                appTestUUID,
		Name:                   "app-1",
		AppProfile:             1,
		AppType:                1,
		ClientAppMode:          1,
		AuthEnabled:            "false",
		Domain:                 2,
		DomainSuffix:           "go.akamai-access.com",
		Host:                   ptr.To("app-1"),
		CName:                  ptr.To("app-1.go.akamai-access.com"),
		POP:                    "pop-uuid-1",
		POPName:                "US-East-1",
		POPRegion:              "US",
		TLSSuiteName:           ptr.To("TLS Suite v2"),
		AppOperational:         1,
		AppStatus:              1,
		AppDeployed:            true,
		AppProfileID:           ptr.To("profile-uuid-1"),
		SupportedClientVersion: 1,
		// The API returns this placeholder when the application has no tunnel hosts.
		TunnelInternalHosts: []eaa.TunnelInternalHost{{Host: "", PortRange: "", ProtoType: 1}},
		AdvancedSettings: eaa.AdvancedSettings{
			AppAuth:         "none",
			HealthCheckType: "0",
		},
	}
}

// mockAppImported is an application with SAML, advanced settings, agents, authentication and an access rule, as
// import_full.tf describes it. The API also returns stale WS-Federation and OpenID Connect settings of protocols that
// are switched off; an import doesn't read them.
func mockAppImported() *eaa.ApplicationResponse {
	app := mockAppMinimal()
	app.AuthEnabled = "true"
	app.SAML = true
	app.SAMLSettings = []eaa.SAMLConfig{{
		SP:      eaa.SPConfig{EntityID: "https://sp.example.com", ACSURL: "https://sp.example.com/acs", ReqBind: "post", EncrAlgo: "aes256-cbc"},
		IDP:     eaa.IDPConfig{EntityID: "https://idp.example.com/app-uuid-1", SelfSigned: true, SignAlgo: "SHA256", SignCert: ptr.To("IDP-CERT")},
		Subject: eaa.SubjectConfig{Fmt: "email", Src: "user.email"},
	}}
	app.WSFEDSettings = []eaa.WSFEDConfig{{SP: eaa.WSFEDSPConfig{EntityID: "https://stale-wsfed.example.com"}}}
	app.OIDCSettings = &eaa.OIDCSettings{AuthorizationEndpoint: "https://stale-oidc.example.com/authorize"}
	app.AdvancedSettings.LoginURL = ptr.To("https://login.example.com")
	return app
}

// mockAppUpdateBody returns the PUT body the resource sends for app when the configuration manages nothing the API
// doesn't already hold: every field comes from the GET, as buildUpdateBody does.
func mockAppUpdateBody(app *eaa.ApplicationResponse) eaa.UpdateApplicationBody {
	return eaa.UpdateApplicationBody{
		Name:                   app.Name,
		Description:            app.Description,
		AppProfile:             app.AppProfile,
		AppType:                app.AppType,
		ClientAppMode:          app.ClientAppMode,
		Host:                   app.Host,
		BookmarkURL:            app.BookmarkURL,
		AppLogo:                app.AppLogo,
		OrigTLS:                app.OrigTLS,
		OriginHost:             app.OriginHost,
		OriginPort:             app.OriginPort,
		TunnelInternalHosts:    []eaa.TunnelInternalHost{},
		Servers:                []eaa.Server{},
		POP:                    app.POP,
		AuthType:               app.AuthType,
		Cert:                   app.Cert,
		AuthEnabled:            app.AuthEnabled,
		SSLCACert:              app.SSLCACert,
		AppBundle:              app.AppBundle,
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
		Domain:                 strconv.FormatInt(app.Domain, 10),
	}
}

func mockAppCreate(m *eaa.Mock, request eaa.CreateApplicationRequest) *mock.Call {
	return m.On("CreateApplication", testutils.MockContext, request).
		Return(&eaa.CreateApplicationResponse{UUIDURL: appTestUUID, Name: request.Name}, nil).Once()
}

func mockAppCreateFails(m *eaa.Mock, request eaa.CreateApplicationRequest, err error) *mock.Call {
	return m.On("CreateApplication", testutils.MockContext, request).Return(nil, err).Once()
}

func mockAppGet(m *eaa.Mock, contractID string, app *eaa.ApplicationResponse) *mock.Call {
	return m.On("GetApplication", testutils.MockContext, eaa.GetApplicationRequest{
		AppUUIDURL: appTestUUID,
		ContractID: contractID,
	}).Return(app, nil).Once()
}

func mockAppUpdate(m *eaa.Mock, body eaa.UpdateApplicationBody) *mock.Call {
	return m.On("UpdateApplication", testutils.MockContext, eaa.UpdateApplicationRequest{
		UUIDURL: appTestUUID,
		Body:    body,
	}).Return(&eaa.UpdateApplicationResponse{UUIDURL: appTestUUID, Name: body.Name}, nil).Once()
}

// mockAppUpdateReturning mocks a PUT whose response is app, the application as the server holds it after the PUT.
func mockAppUpdateReturning(m *eaa.Mock, body eaa.UpdateApplicationBody, app *eaa.ApplicationResponse) *mock.Call {
	return m.On("UpdateApplication", testutils.MockContext, eaa.UpdateApplicationRequest{
		UUIDURL: appTestUUID,
		Body:    body,
	}).Return(app, nil).Once()
}

func mockAppDeploy(m *eaa.Mock, contractID string, cmdID string) *mock.Call {
	return m.On("DeployApplication", testutils.MockContext, eaa.DeployApplicationRequest{
		AppUUIDURL: appTestUUID,
		ContractID: contractID,
		Body:       eaa.DeployApplicationBody{DeployNote: "deploying the app managed through terraform"},
	}).Return(&eaa.DeployApplicationResponse{CMDID: cmdID}, nil).Once()
}

func mockAppDeployFails(m *eaa.Mock, contractID string, err error) *mock.Call {
	return m.On("DeployApplication", testutils.MockContext, eaa.DeployApplicationRequest{
		AppUUIDURL: appTestUUID,
		ContractID: contractID,
		Body:       eaa.DeployApplicationBody{DeployNote: "deploying the app managed through terraform"},
	}).Return(nil, err).Once()
}

func mockAppDelete(m *eaa.Mock, contractID string) *mock.Call {
	return m.On("DeleteApplication", testutils.MockContext, eaa.DeleteApplicationRequest{
		AppUUIDURL: appTestUUID,
		ContractID: contractID,
	}).Return(nil).Once()
}

// appReadMocks is what the API returns to the calls one Read of the resource makes; mockAppRead mocks the calls
// these fields describe.
type appReadMocks struct {
	app *eaa.ApplicationResponse
	// bundles is the single page ListAppBundles returns; it's listed only when the application has a bundle.
	bundles []eaa.AppBundle
	// cert is what GetCertificate returns; it's called only when the application has a certificate.
	cert *eaa.CertificateResponse
	// agents is the single page ListAppAgents returns.
	agents []eaa.AppAgent
	// readsAppAuth is true when Read lists the memberships: auth_enabled is "true" and the state has an
	// app_authentication block, or the read is an import.
	readsAppAuth bool
	idps         []eaa.AppIDPMembership
	directories  []eaa.AppDirectoryMembership
	groups       []eaa.AppGroupMembership
	// service is the access control service GetACLService returns; Read lists it and its rules when it's set.
	service *eaa.AppService
	rules   []eaa.AccessRule
}

// mockAppRead mocks every call of `times` Reads.
func mockAppRead(m *eaa.Mock, contractID string, r appReadMocks, times int) {
	mockAppGet(m, contractID, r.app).Times(times)
	mockAppListAgents(m, contractID, r.agents...).Times(times)
	if r.app.AppBundle != "" {
		mockAppListBundles(m, contractID, 0, &eaa.ListAppBundlesResponse{Objects: r.bundles}).Times(times)
	}
	if r.app.Cert != nil && *r.app.Cert != "" {
		mockAppGetCertificate(m, contractID, *r.app.Cert, r.cert).Times(times)
	}
	if r.readsAppAuth {
		mockAppListIDPMemberships(m, contractID, r.idps...).Times(times)
		mockAppListDirectoryMemberships(m, contractID, r.directories...).Times(times)
		mockAppListGroupMemberships(m, contractID, r.groups...).Times(times)
	}
	if r.service != nil {
		mockAppGetACLService(m, contractID, *r.service).Times(times)
		mockAppListAccessRules(m, contractID, r.service.UUIDURL, r.rules...).Times(times)
	}
}

// mockAppCreateSteps mocks a create that sends createRequest and then the PUT body, and deploys the result.
func mockAppCreateSteps(m *eaa.Mock, contractID string, createRequest eaa.CreateApplicationRequest, before *eaa.ApplicationResponse, body eaa.UpdateApplicationBody) {
	mockAppCreate(m, createRequest)
	mockAppGet(m, contractID, before)
	mockAppUpdate(m, body)
	mockAppDeploy(m, contractID, "cmd_1")
}

// mockAppCreateRequest is the POST of a configuration that only sets contract_id and name.
func mockAppCreateRequest() eaa.CreateApplicationRequest {
	return eaa.CreateApplicationRequest{Name: "app-1", AppProfile: 1, AppType: 1, ClientAppMode: 1}
}

// mockAppUpdateSteps mocks an update that reads before, sends body and deploys.
func mockAppUpdateSteps(m *eaa.Mock, contractID string, before *eaa.ApplicationResponse, body eaa.UpdateApplicationBody) {
	mockAppGet(m, contractID, before)
	mockAppUpdate(m, body)
	mockAppDeploy(m, contractID, "cmd_1")
}

// mockAppRevoke mocks revoking the application from deployment, returning the revoke status unless err is set.
func mockAppRevoke(m *eaa.Mock, contractID string, err error) *mock.Call {
	var resp *eaa.RevokeApplicationResponse
	if err == nil {
		resp = &eaa.RevokeApplicationResponse{Status: "Processing request app revoke"}
	}
	return m.On("RevokeApplication", testutils.MockContext, eaa.RevokeApplicationRequest{
		AppUUIDURL: appTestUUID,
		ContractID: contractID,
	}).Return(resp, err).Once()
}

func mockAppListCategories(m *eaa.Mock, contractID string, categories ...eaa.AppCategory) *mock.Call {
	return m.On("ListAppCategories", testutils.MockContext, eaa.ListAppCategoriesRequest{ContractID: contractID}).
		Return(&eaa.ListAppCategoriesResponse{Categories: categories}, nil).Once()
}

func mockAppListBundles(m *eaa.Mock, contractID string, offset int64, response *eaa.ListAppBundlesResponse) *mock.Call {
	return m.On("ListAppBundles", testutils.MockContext, eaa.ListAppBundlesRequest{
		ContractID: contractID,
		Limit:      1000,
		Offset:     offset,
	}).Return(response, nil).Once()
}

func mockAppListThinCertificates(m *eaa.Mock, contractID string, certType int64, certs ...eaa.ThinCertificateResponse) *mock.Call {
	return m.On("ListThinCertificates", testutils.MockContext, eaa.ListThinCertificatesRequest{
		ContractID: contractID,
		CertType:   certType,
		Limit:      1000,
	}).Return(&eaa.ListThinCertificatesResponse{Objects: certs}, nil).Once()
}

func mockAppCreateCertificate(m *eaa.Mock, contractID, host, certUUID string) *mock.Call {
	return m.On("CreateCertificate", testutils.MockContext, eaa.CreateCertificateRequest{
		ContractID: contractID,
		Body:       eaa.CreateCertificateBody{HostName: host, CertType: eaa.CertTypeAppSSCInt},
	}).Return(&eaa.CreateCertificateResponse{CertificateResponse: eaa.CertificateResponse{
		UUIDURL: certUUID, Name: host, CertType: eaa.CertTypeAppSSCInt,
	}}, nil).Once()
}

func mockAppGetCertificate(m *eaa.Mock, contractID, certUUID string, cert *eaa.CertificateResponse) *mock.Call {
	return m.On("GetCertificate", testutils.MockContext, eaa.GetCertificateRequest{
		CertUUIDURL: certUUID,
		ContractID:  contractID,
	}).Return(cert, nil).Once()
}

// appNotFoundError is the error the SDK returns for an application that doesn't exist.
func appNotFoundError(sentinel error) error {
	return fmt.Errorf("%w: %w", sentinel, &eaa.Error{StatusCode: http.StatusNotFound, Title: "Not Found", Detail: "app not found"})
}

// appServerError is the error the SDK returns when a request fails.
func appServerError(sentinel error) error {
	return fmt.Errorf("%w: request failed: %w", sentinel, errors.New("boom"))
}

func mockAppGetFails(m *eaa.Mock, contractID string, err error) *mock.Call {
	return m.On("GetApplication", testutils.MockContext, eaa.GetApplicationRequest{
		AppUUIDURL: appTestUUID,
		ContractID: contractID,
	}).Return(nil, err).Once()
}

func mockAppUpdateFails(m *eaa.Mock, body eaa.UpdateApplicationBody, err error) *mock.Call {
	return m.On("UpdateApplication", testutils.MockContext, eaa.UpdateApplicationRequest{
		UUIDURL: appTestUUID,
		Body:    body,
	}).Return(nil, err).Once()
}

func mockAppDeleteFails(m *eaa.Mock, contractID string, err error) *mock.Call {
	return m.On("DeleteApplication", testutils.MockContext, eaa.DeleteApplicationRequest{
		AppUUIDURL: appTestUUID,
		ContractID: contractID,
	}).Return(err).Once()
}

func mockAppUpdateG2O(m *eaa.Mock, key, nonce string) *mock.Call {
	return m.On("UpdateG2O", testutils.MockContext, eaa.UpdateG2ORequest{AppUUIDURL: appTestUUID}).
		Return(&eaa.UpdateG2OResponse{G2OEnabled: "true", G2OKey: key, G2ONonce: nonce}, nil).Once()
}

func mockAppListAgents(m *eaa.Mock, contractID string, agents ...eaa.AppAgent) *mock.Call {
	objects := make([]eaa.AppAgentObject, 0, len(agents))
	for _, agent := range agents {
		objects = append(objects, eaa.AppAgentObject{Agent: agent})
	}
	return m.On("ListAppAgents", testutils.MockContext, eaa.ListAppAgentsRequest{
		AppUUIDURL: appTestUUID,
		ContractID: contractID,
		Limit:      1000,
	}).Return(&eaa.ListAppAgentsResponse{Agents: objects}, nil).Once()
}

func mockAppListConnectors(m *eaa.Mock, contractID string, connectors ...eaa.Connector) *mock.Call {
	return m.On("ListConnectors", testutils.MockContext, eaa.ListConnectorsRequest{ContractID: contractID, Limit: 1000}).
		Return(&eaa.ListConnectorsResponse{Connectors: connectors}, nil).Once()
}

func mockAppAssignAgents(m *eaa.Mock, contractID string, agentUUIDs ...string) *mock.Call {
	agents := make([]eaa.AgentUUIDURL, 0, len(agentUUIDs))
	// The API answers with the list of assigned agents.
	assigned := make(eaa.AssignAgentsResponse, 0, len(agentUUIDs))
	for _, id := range agentUUIDs {
		agents = append(agents, eaa.AgentUUIDURL{UUIDURL: id})
		assigned = append(assigned, eaa.AppAgentObject{Agent: eaa.AppAgent{UUIDURL: id}})
	}
	return m.On("AssignAgents", testutils.MockContext, eaa.AssignAgentsRequest{
		AppUUIDURL: appTestUUID,
		ContractID: contractID,
		Body:       eaa.AssignAgentsBody{Agents: agents},
	}).Return(assigned, nil).Once()
}

func mockAppUnAssignAgents(m *eaa.Mock, contractID string, agentUUIDs ...string) *mock.Call {
	return m.On("UnAssignAgents", testutils.MockContext, eaa.UnAssignAgentsRequest{
		AppUUIDURL: appTestUUID,
		ContractID: contractID,
		Body:       eaa.UnAssignAgentsBody{Agents: agentUUIDs},
	}).Return(nil).Once()
}

// mockAppConnectors are the connectors of the account.
func mockAppConnectors() []eaa.Connector {
	return []eaa.Connector{
		{Name: "Connector-A", UUIDURL: "agent-uuid-a"},
		{Name: "connector-b", UUIDURL: "agent-uuid-b"},
		{Name: "connector-c", UUIDURL: "agent-uuid-c"},
	}
}

func mockAppListIDPMemberships(m *eaa.Mock, contractID string, memberships ...eaa.AppIDPMembership) *mock.Call {
	return m.On("ListAppIDPMembership", testutils.MockContext, eaa.ListAppIDPMembershipRequest{
		AppUUIDURL: appTestUUID, ContractID: contractID, Limit: 1000,
	}).Return(&eaa.ListAppIDPMembershipResponse{AppIDPMemberships: memberships}, nil).Once()
}

func mockAppListDirectoryMemberships(m *eaa.Mock, contractID string, memberships ...eaa.AppDirectoryMembership) *mock.Call {
	return m.On("ListAppDirectoryMembership", testutils.MockContext, eaa.ListAppDirectoryMembershipRequest{
		AppUUIDURL: appTestUUID, ContractID: contractID, Limit: 1000,
	}).Return(&eaa.ListAppDirectoryMembershipResponse{AppDirectoryMemberships: memberships}, nil).Once()
}

func mockAppListGroupMemberships(m *eaa.Mock, contractID string, memberships ...eaa.AppGroupMembership) *mock.Call {
	return m.On("ListAppGroupMembership", testutils.MockContext, eaa.ListAppGroupMembershipRequest{
		AppUUIDURL: appTestUUID, ContractID: contractID, Limit: 1000,
	}).Return(&eaa.ListAppGroupMembershipResponse{AppGroupMemberships: memberships}, nil).Once()
}

func mockAppListIDPs(m *eaa.Mock, contractID string, idps ...eaa.IDPData) *mock.Call {
	return m.On("ListIDPs", testutils.MockContext, eaa.ListIDPsRequest{ContractID: contractID, Limit: 1000}).
		Return(&eaa.ListIDPsResponse{IDPs: idps}, nil).Once()
}

func mockAppListIDPDirectories(m *eaa.Mock, idpUUID, contractID string, directories ...eaa.DirectoryData) *mock.Call {
	return m.On("ListIDPDirectories", testutils.MockContext, eaa.ListIDPDirectoriesRequest{IDPUUID: idpUUID, ContractID: contractID, Limit: 1000}).
		Return(&eaa.ListIDPDirectoriesResponse{Directories: directories}, nil).Once()
}

func mockAppAssignIDP(m *eaa.Mock, contractID, idpUUID string) *mock.Call {
	return m.On("AssignAppIDP", testutils.MockContext, eaa.AssignAppIDPRequest{
		ContractID: contractID,
		Body:       eaa.AssignAppIDPBody{App: appTestUUID, IDP: idpUUID},
	}).Return(&eaa.AssignAppIDPResponse{App: eaa.AssignAppIDPApp{AppUUIDURL: appTestUUID}, IDP: eaa.AssignAppIDPIDP{IDPUUIDURL: idpUUID}}, nil).Once()
}

func mockAppAssignDirectory(m *eaa.Mock, contractID, directoryUUID, enableMFA string) *mock.Call {
	return m.On("AssignIDPDirectory", testutils.MockContext, eaa.AssignIDPDirectoryRequest{
		ContractID: contractID,
		Body: eaa.AssignIDPDirectoryBody{Data: []eaa.AssignIDPDirectoryBodyItem{{
			Apps:        []string{appTestUUID},
			Directories: []eaa.DirectoryAssignment{{UUIDURL: directoryUUID, EnableMFA: enableMFA}},
		}}},
	}).Return(eaa.AssignIDPDirectoryResponse{{App: appTestUUID, Directory: directoryUUID, EnableMFA: enableMFA}}, nil).Once()
}

func mockAppAssignGroups(m *eaa.Mock, contractID string, groups ...eaa.AppGroupAssignment) *mock.Call {
	return m.On("AssignIDPDirectoryGroups", testutils.MockContext, eaa.AssignIDPDirectoryGroupsRequest{
		ContractID: contractID,
		Body: eaa.AssignIDPDirectoryGroupsBody{Data: []eaa.AssignIDPDirectoryGroupsBodyItem{{
			Apps:   []string{appTestUUID},
			Groups: groups,
		}}},
	}).Return(eaa.AssignIDPDirectoryGroupsResponse{}, nil).Once()
}

func mockAppBulkUnAssignIDPs(m *eaa.Mock, contractID string, membershipUUIDs ...string) *mock.Call {
	return m.On("BulkUnAssignAppIDP", testutils.MockContext, eaa.BulkUnAssignAppIDPRequest{
		ContractID: contractID,
		Body:       eaa.BulkUnAssignAppIDPBody{AppIDPUUIDURLs: membershipUUIDs},
	}).Return(nil).Once()
}

// mockAppIDPs are the identity providers of the account.
func mockAppIDPs() []eaa.IDPData {
	return []eaa.IDPData{{Name: "IDP-1", UUIDURL: "idp-uuid-1"}, {Name: "IDP-2", UUIDURL: "idp-uuid-2"}}
}

// mockAppIDPMembership is the membership of the application in an identity provider.
func mockAppIDPMembership(idpName, idpUUID string) eaa.AppIDPMembership {
	return eaa.AppIDPMembership{IDP: eaa.IDPMembership{Name: idpName, IDPUUIDURL: idpUUID}, UUIDURL: "membership-" + idpUUID}
}

func mockAppGetACLService(m *eaa.Mock, contractID string, service eaa.AppService) *mock.Call {
	return m.On("GetACLService", testutils.MockContext, eaa.GetACLServiceRequest{AppUUIDURL: appTestUUID, ContractID: contractID, Limit: 1000}).
		Return(&eaa.GetACLServiceResponse{Objects: []eaa.GetACLServiceObject{
			{Service: eaa.AppService{Name: "WAF", ServiceType: eaa.ServiceTypeWAFInt, Status: "disabled", UUIDURL: "service-uuid-waf"}},
			{Service: service, UUIDURL: "app-service-uuid-1"},
		}}, nil).Once()
}

func mockAppListAccessRules(m *eaa.Mock, contractID, serviceUUID string, rules ...eaa.AccessRule) *mock.Call {
	return m.On("ListAccessControlRules", testutils.MockContext, eaa.ListAccessControlRulesRequest{
		ServiceUUIDURL: serviceUUID, ContractID: contractID, Limit: 1000,
	}).Return(&eaa.ListAccessControlRulesResponse{ACLRules: rules}, nil).Once()
}

func mockAppModifyService(m *eaa.Mock, contractID string, service eaa.AppService, status string) *mock.Call {
	return m.On("ModifyRule", testutils.MockContext, eaa.ModifyRuleRequest{
		ServiceUUIDURL: service.UUIDURL, ContractID: contractID, Body: eaa.ServiceBody{Name: service.Name, Status: status},
	}).Return(&eaa.ModifyRuleResponse{Name: service.Name, ServiceType: service.ServiceType, Status: status, UUIDURL: service.UUIDURL}, nil).Once()
}

// mockAppAccessRuleBody is the body the resource sends for an access rule.
func mockAppAccessRuleBody(name string, status int64, settings ...eaa.ACLSetting) eaa.RuleBody {
	return eaa.RuleBody{Name: name, Status: status, Action: 1, RuleType: 1, MergeGlobal: true, Settings: settings}
}

func mockAppCreateAccessRule(m *eaa.Mock, contractID, serviceUUID string, body eaa.RuleBody) *mock.Call {
	return m.On("CreateAccessRule", testutils.MockContext, eaa.CreateAccessRuleRequest{
		ServiceUUIDURL: serviceUUID, ContractID: contractID, Body: body,
	}).Return(&eaa.CreateAccessRuleResponse{}, nil).Once()
}

func mockAppModifyAccessRule(m *eaa.Mock, contractID, serviceUUID, ruleUUID string, body eaa.RuleBody) *mock.Call {
	return m.On("ModifyAccessRule", testutils.MockContext, eaa.ModifyAccessRuleRequest{
		ServiceUUIDURL: serviceUUID, RuleUUIDURL: ruleUUID, ContractID: contractID, Body: body,
	}).Return(&eaa.ModifyAccessRuleResponse{}, nil).Once()
}

func mockAppDeleteAccessRule(m *eaa.Mock, contractID, serviceUUID, ruleUUID string) *mock.Call {
	return m.On("DeleteAccessRule", testutils.MockContext, eaa.DeleteAccessRuleRequest{
		ServiceUUIDURL: serviceUUID, RuleUUIDURL: ruleUUID, ContractID: contractID,
	}).Return(nil).Once()
}

// mockAppAccessService is the access control service of the application.
func mockAppAccessService(status string) eaa.AppService {
	return eaa.AppService{Name: "Access Control", ServiceType: eaa.ServiceTypeAccessCtrlInt, Status: status, UUIDURL: "service-uuid-1"}
}

// mockSAMLDefaults is the SAML configuration the PUT starts from when the application has none: the backend
// defaults, as terraform-eaa sent them.
func mockSAMLDefaults() eaa.SAMLConfig {
	return eaa.SAMLConfig{
		SP:      eaa.SPConfig{ReqBind: "redirect", EncrAlgo: "aes256-cbc", SLOReqVerify: true, SLOBind: "post"},
		IDP:     eaa.IDPConfig{SelfSigned: true, SignAlgo: "SHA256", RespBind: "post"},
		Subject: eaa.SubjectConfig{Fmt: "email", Src: "user.email"},
		Attrmap: []eaa.AttrMapping{},
	}
}

// mockWSFedDefaults is the WS-Federation configuration the PUT starts from when the application has none, like
// mockSAMLDefaults.
func mockWSFedDefaults() eaa.WSFEDConfig {
	return eaa.WSFEDConfig{
		SP:      eaa.WSFEDSPConfig{RespBind: "post", TokenLife: 3600, EncrAlgo: "aes256-cbc"},
		IDP:     eaa.WSFEDIDPConfig{SignAlgo: "SHA256", SelfSigned: true},
		Subject: eaa.WSFEDSubjectConfig{Fmt: "email", Src: "user.email"},
		Attrmap: []eaa.WSFEDAttrMapping{},
	}
}
