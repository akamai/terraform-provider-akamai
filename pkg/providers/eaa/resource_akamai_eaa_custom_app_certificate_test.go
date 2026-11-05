package eaa

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v11/internal/edgegrid"
	tst "github.com/akamai/terraform-provider-akamai/v11/internal/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/ptr"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// newCustomAppCertificateResponse returns a custom app certificate the way the API returns it, without associations.
func newCustomAppCertificateResponse(t *testing.T, uuidURL, name, cert string) *eaa.CertificateResponse {
	t.Helper()
	return &eaa.CertificateResponse{
		UUIDURL:    uuidURL,
		Name:       name,
		Cert:       cert,
		CertType:   eaa.CertTypeAppInt,
		CN:         "app.example.com",
		Subject:    "CN=app.example.com,O=Example",
		Issuer:     "CN=Example Issuing CA,O=Example",
		IssuedAt:   eaa.Timestamp{Time: tst.NewTimeFromString(t, "2026-01-01T00:00:00Z")},
		ExpiredAt:  eaa.Timestamp{Time: tst.NewTimeFromString(t, "2027-01-01T00:00:00Z")},
		DaysLeft:   80,
		Status:     1,
		CreatedAt:  eaa.Timestamp{Time: tst.NewTimeFromString(t, "2026-01-02T03:04:05.123456Z")},
		ModifiedAt: eaa.Timestamp{Time: tst.NewTimeFromString(t, "2026-01-02T03:04:05.123456Z")},
	}
}

// checkCustomAppCertificate checks every attribute of a certificate built by newCustomAppCertificateResponse.
func checkCustomAppCertificate(contractID, uuidURL, name, cert, privateKey string) test.StateChecker {
	return test.NewStateChecker("akamai_eaa_custom_app_certificate.test").
		CheckEqual("contract_id", contractID).
		CheckEqual("name", name).
		CheckEqual("cert", cert).
		CheckEqual("private_key", privateKey).
		CheckEqual("password", "").
		CheckEqual("uuid_url", uuidURL).
		CheckEqual("cn", "app.example.com").
		CheckEqual("subject", "CN=app.example.com,O=Example").
		CheckEqual("issuer", "CN=Example Issuing CA,O=Example").
		CheckEqual("issued_at", "2026-01-01T00:00:00Z").
		CheckEqual("expired_at", "2027-01-01T00:00:00Z").
		CheckEqual("days_left", "80").
		CheckEqual("status", "1").
		CheckEqual("app_count", "0").
		CheckEqual("dir_count", "0").
		CheckEqual("cert_type", "1").
		CheckEqual("created_at", "2026-01-02T03:04:05.123456Z").
		CheckEqual("modified_at", "2026-01-02T03:04:05.123456Z").
		CheckEqual("apps.#", "0").
		CheckEqual("idps.#", "0").
		CheckEqual("cert_idps.#", "0").
		CheckEqual("client_cert_idps.#", "0").
		CheckEqual("saml_cert_idps.#", "0").
		CheckEqual("saml_custom_sign_cert_idps.#", "0").
		CheckEqual("deploy_status.#", "0")
}

// checkCustomAppCertificateImport checks every attribute of an imported certificate built by
// newCustomAppCertificateResponse. The API never returns private_key, so import leaves it unset.
func checkCustomAppCertificateImport(contractID, uuidURL, name, cert string) test.ImportChecker {
	return test.NewImportChecker().
		CheckEqual("contract_id", contractID).
		CheckEqual("name", name).
		CheckEqual("cert", cert).
		CheckMissing("private_key").
		CheckEqual("password", "").
		CheckEqual("uuid_url", uuidURL).
		CheckEqual("cn", "app.example.com").
		CheckEqual("subject", "CN=app.example.com,O=Example").
		CheckEqual("issuer", "CN=Example Issuing CA,O=Example").
		CheckEqual("issued_at", "2026-01-01T00:00:00Z").
		CheckEqual("expired_at", "2027-01-01T00:00:00Z").
		CheckEqual("days_left", "80").
		CheckEqual("status", "1").
		CheckEqual("app_count", "0").
		CheckEqual("dir_count", "0").
		CheckEqual("cert_type", "1").
		CheckEqual("created_at", "2026-01-02T03:04:05.123456Z").
		CheckEqual("modified_at", "2026-01-02T03:04:05.123456Z").
		CheckEqual("apps.#", "0").
		CheckEqual("idps.#", "0").
		CheckEqual("cert_idps.#", "0").
		CheckEqual("client_cert_idps.#", "0").
		CheckEqual("saml_cert_idps.#", "0").
		CheckEqual("saml_custom_sign_cert_idps.#", "0").
		CheckEqual("deploy_status.#", "0")
}

func mockCreateCustomAppCertificate(m *eaa.Mock, contractID, name, cert, privateKey, password string, response *eaa.CertificateResponse, err error) *mock.Call {
	return m.On("CreateCertificate", testutils.MockContext, eaa.CreateCertificateRequest{
		ContractID: contractID,
		Body: eaa.CreateCertificateBody{
			CertType:   eaa.CertTypeAppInt,
			Name:       name,
			Cert:       cert,
			PrivateKey: privateKey,
			Password:   ptr.To(password),
		},
	}).Return(certificateWriteResponse(response), err)
}

func mockGetCustomAppCertificate(m *eaa.Mock, uuidURL, contractID string, response *eaa.CertificateResponse, err error) *mock.Call {
	return m.On("GetCertificate", testutils.MockContext, eaa.GetCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
		Expand:      true,
	}).Return(response, err)
}

// mockReadCustomAppCertificate mocks times successful reads of cert, each followed by the lookup of its deployment
// status, which searches by its name. The certificate has never been deployed.
func mockReadCustomAppCertificate(m *eaa.Mock, contractID string, cert *eaa.CertificateResponse, times int) {
	mockReadCustomAppCertificateWithDeployStatus(m, contractID, cert, []eaa.CertificateDeployStatus{}, times)
}

// mockReadCustomAppCertificateWithDeployStatus is mockReadCustomAppCertificate with the given deployment status.
func mockReadCustomAppCertificateWithDeployStatus(m *eaa.Mock, contractID string, cert *eaa.CertificateResponse, deployStatus []eaa.CertificateDeployStatus, times int) {
	mockGetCustomAppCertificate(m, cert.UUIDURL, contractID, cert, nil).Times(times)
	mockListThinCertificates(m, contractID, cert.Name, 0, thinCertificates(false, eaa.ThinCertificateResponse{
		Name: cert.Name, UUIDURL: cert.UUIDURL, CertType: cert.CertType, DeployStatus: deployStatus,
	}), nil).Times(times)
}

// deployStatusCheck checks one entry of deploy_status.
func deployStatusCheck(logicalPopID, popName knownvalue.Check, status int64) knownvalue.Check {
	return knownvalue.ObjectExact(map[string]knownvalue.Check{
		"logical_pop_id": logicalPopID,
		"pop_name":       popName,
		"status":         knownvalue.Int64Exact(status),
	})
}

func mockDeleteCustomAppCertificate(m *eaa.Mock, uuidURL, contractID string, err error) *mock.Call {
	return m.On("DeleteCertificate", testutils.MockContext, eaa.DeleteCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
	}).Return(err)
}

// customAppCertificateAPIError returns an error shaped like the ones the eaa SDK returns for a failed API call.
func customAppCertificateAPIError(sentinel error, status int, title, detail string) error {
	return fmt.Errorf("%w: %w", sentinel, &eaa.Error{StatusCode: status, Title: title, Detail: detail})
}

func mockUpdateCustomAppCertificate(m *eaa.Mock, uuidURL, contractID, name, cert, privateKey, password string, response *eaa.CertificateResponse, err error) *mock.Call {
	return m.On("UpdateCertificate", testutils.MockContext, eaa.UpdateCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
		Body: eaa.UpdateCertificateBody{
			CertType:   eaa.CertTypeAppInt,
			Name:       name,
			Cert:       cert,
			PrivateKey: privateKey,
			Password:   ptr.To(password),
		},
	}).Return(certificateWriteResponse(response), err)
}

// certificateWriteResponse wraps a certificate in the response type of CreateCertificate and UpdateCertificate.
func certificateWriteResponse(cert *eaa.CertificateResponse) *eaa.CreateCertificateResponse {
	if cert == nil {
		return nil
	}
	return &eaa.CreateCertificateResponse{CertificateResponse: *cert}
}

func mockListThinCertificates(m *eaa.Mock, contractID, search string, offset int64, response *eaa.ListThinCertificatesResponse, err error) *mock.Call {
	return m.On("ListThinCertificates", testutils.MockContext, eaa.ListThinCertificatesRequest{
		ContractID: contractID,
		CertType:   eaa.CertTypeAppInt,
		Search:     search,
		Limit:      1000,
		Offset:     offset,
	}).Return(response, err)
}

func mockDeployCertificate(m *eaa.Mock, uuidURL, contractID string, err error) *mock.Call {
	return m.On("DeployCertificate", testutils.MockContext, eaa.DeployCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
	}).Return(err)
}

// thinCertificates returns one page of the thin certificate list. hasNext marks that another page follows.
func thinCertificates(hasNext bool, objects ...eaa.ThinCertificateResponse) *eaa.ListThinCertificatesResponse {
	page := &eaa.ListThinCertificatesResponse{Meta: eaa.PaginationMeta{Limit: 1000}, Objects: objects}
	if hasNext {
		page.Meta.Next = ptr.To("/crux/v1/mgmt-pop/certificates/thin?limit=1000&offset=1000")
	}
	return page
}

func TestResCustomAppCertificate(t *testing.T) {
	t.Parallel()

	const (
		testContractID        = "C-0N7RAC7"
		testAppCert           = "-----BEGIN CERTIFICATE-----\nMIIBAPPCERTONE\n-----END CERTIFICATE-----\n"
		testAppCertUpdated    = "-----BEGIN CERTIFICATE-----\nMIIBAPPCERTTWO\n-----END CERTIFICATE-----\n"
		testPrivateKey        = "-----BEGIN PRIVATE KEY-----\nMIIBAPPKEYONE\n-----END PRIVATE KEY-----\n"
		testPrivateKeyUpdated = "-----BEGIN PRIVATE KEY-----\nMIIBAPPKEYTWO\n-----END PRIVATE KEY-----\n"
		resourceAddress       = "akamai_eaa_custom_app_certificate.test"
	)

	tests := map[string]struct {
		init  func(*eaa.Mock)
		steps []resource.TestStep
	}{
		"create - minimal config sends an empty password": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
			},
		},
		"create - password and associations with their statuses": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				cert.AppCount = 1
				cert.DirCount = 2
				// Apps carry app_status; every IdP list carries idp_status.
				cert.Apps = []eaa.AssociatedCertificateObject{{Name: "app-1", UUIDURL: "app-uuid-1", AppStatus: 2}}
				cert.IDPs = []eaa.AssociatedCertificateObject{
					{Name: "idp-1", UUIDURL: "idp-uuid-1", IDPStatus: 3},
					{Name: "idp-2", UUIDURL: "idp-uuid-2", IDPStatus: 1},
				}
				cert.CertIDPs = []eaa.AssociatedCertificateObject{{Name: "idp-1", UUIDURL: "idp-uuid-1", IDPStatus: 3}}
				cert.ClientCertIDPs = []eaa.AssociatedCertificateObject{{Name: "idp-2", UUIDURL: "idp-uuid-2", IDPStatus: 1}}
				cert.SAMLCertIDPs = []eaa.AssociatedCertificateObject{{Name: "idp-3", UUIDURL: "idp-uuid-3", IDPStatus: 4}}
				cert.SAMLCustomSignCertIDPs = []eaa.AssociatedCertificateObject{{Name: "idp-4", UUIDURL: "idp-uuid-4", IDPStatus: 5}}
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "s3cr3t", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_with_password.tf"),
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).
						CheckEqual("password", "s3cr3t").
						CheckEqual("app_count", "1").
						CheckEqual("dir_count", "2").
						CheckEqual("apps.#", "1").
						CheckEqualBatch("apps.0.", test.AttributeBatch{"name": "app-1", "uuid_url": "app-uuid-1", "status": "2"}).
						CheckEqual("idps.#", "2").
						CheckEqualBatch("idps.0.", test.AttributeBatch{"name": "idp-1", "uuid_url": "idp-uuid-1", "status": "3"}).
						CheckEqualBatch("idps.1.", test.AttributeBatch{"name": "idp-2", "uuid_url": "idp-uuid-2", "status": "1"}).
						CheckEqual("cert_idps.#", "1").
						CheckEqualBatch("cert_idps.0.", test.AttributeBatch{"name": "idp-1", "uuid_url": "idp-uuid-1", "status": "3"}).
						CheckEqual("client_cert_idps.#", "1").
						CheckEqualBatch("client_cert_idps.0.", test.AttributeBatch{"name": "idp-2", "uuid_url": "idp-uuid-2", "status": "1"}).
						CheckEqual("saml_cert_idps.#", "1").
						CheckEqualBatch("saml_cert_idps.0.", test.AttributeBatch{"name": "idp-3", "uuid_url": "idp-uuid-3", "status": "4"}).
						CheckEqual("saml_custom_sign_cert_idps.#", "1").
						CheckEqualBatch("saml_custom_sign_cert_idps.0.", test.AttributeBatch{"name": "idp-4", "uuid_url": "idp-uuid-4", "status": "5"}).
						Build(),
				},
			},
		},
		"create - cert and private_key in heredocs are sent and saved with their trailing newline": {
			init: func(m *eaa.Mock) {
				// The API strips surrounding whitespace from the certificate on create.
				stripped := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", strings.TrimSpace(testAppCert))
				// create: a heredoc ends with a newline, which is sent as is
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", stripped, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, stripped, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_heredoc.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
			},
		},
		"create - private_key from another resource is unknown at plan time": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create: the key is known by the time the certificate is created
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/private_key_unknown.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
			},
		},
		"create - cert from another resource is unknown at plan time": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create: the cert is known by the time the certificate is created
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/cert_unknown.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
			},
		},
		"create - deploy_status of every POP, with a removed logical POP leaving its ID and name null": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificateWithDeployStatus(m, testContractID, cert, []eaa.CertificateDeployStatus{
					{LogicalPopID: "lpop-uuid-1", PopName: "us-east", Status: eaa.CertDeployStatusInProgressInt},
					{LogicalPopID: "lpop-uuid-2", PopName: "eu-west", Status: eaa.CertDeployStatusCompletedInt},
					// The API returns no logical POP ID or POP name once the logical POP is removed.
					{Status: eaa.CertDeployStatusFailedInt},
				}, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).
						CheckEqual("deploy_status.#", "3").
						Build(),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("deploy_status"), knownvalue.ListExact([]knownvalue.Check{
							deployStatusCheck(knownvalue.StringExact("lpop-uuid-1"), knownvalue.StringExact("us-east"), 1),
							deployStatusCheck(knownvalue.StringExact("lpop-uuid-2"), knownvalue.StringExact("eu-west"), 2),
							deployStatusCheck(knownvalue.Null(), knownvalue.Null(), 3),
						})),
					},
				},
			},
		},
		"create - deploy_status of a certificate never deployed is an empty list": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("deploy_status"), knownvalue.ListExact([]knownvalue.Check{})),
					},
				},
			},
		},
		"create - deploy_status the API omits is null": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply; the lookup has no deploy_status field
				mockReadCustomAppCertificateWithDeployStatus(m, testContractID, cert, nil, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("deploy_status"), knownvalue.Null()),
					},
				},
			},
		},
		"create - failed deploy_status lookup leaves it null without failing the create": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply; the deploy_status lookup fails every time
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(2)
				mockListThinCertificates(m, testContractID, "app-cert-1", 0, nil,
					customAppCertificateAPIError(eaa.ErrListThinCertificates, http.StatusInternalServerError, "Internal Server Error", "boom")).Times(2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("deploy_status"), knownvalue.Null()),
					},
				},
			},
		},
		"create - association without a name or UUID URL leaves them null": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				cert.AppCount = 1
				cert.Apps = []eaa.AssociatedCertificateObject{{AppStatus: 2}}
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).
						CheckEqual("app_count", "1").
						CheckEqual("apps.#", "1").
						CheckMissing("apps.0.name").
						CheckMissing("apps.0.uuid_url").
						CheckEqual("apps.0.status", "2").
						Build(),
				},
			},
		},
		"update - rotation of a certificate no application uses skips the deployment": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				after.ModifiedAt = eaa.Timestamp{Time: tst.NewTimeFromString(t, "2026-02-01T00:00:00Z")}
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy: the lookup shows that nothing uses the certificate, so it is not deployed
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-1", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt, Associated: ptr.To(false)}), nil).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
							// Attributes that never change keep their values in the plan.
							plancheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("uuid_url"), knownvalue.StringExact("cert-uuid-1")),
							plancheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("cert_type"), knownvalue.StringExact("1")),
							plancheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("created_at"), knownvalue.StringExact("2026-01-02T03:04:05.123456Z")),
						},
					},
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated).
						CheckEqual("modified_at", "2026-02-01T00:00:00Z").
						Build(),
				},
			},
		},
		"update - rotation with cert and private_key in indented heredocs sends them with their trailing newline": {
			init: func(m *eaa.Mock) {
				// The API strips surrounding whitespace from the certificate.
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", strings.TrimSpace(testAppCert))
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", strings.TrimSpace(testAppCertUpdated))
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update: <<-EOT drops the indentation but keeps the final newline
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy: the lookup shows that nothing uses the certificate, so it is not deployed
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-1", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt, Associated: ptr.To(false)}), nil).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_heredoc.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate_heredoc.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
						},
					},
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated).Build(),
				},
			},
		},
		"update - rotation of a certificate in use deploys it": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				before.AppCount = 1
				before.Apps = []eaa.AssociatedCertificateObject{{Name: "app-1", UUIDURL: "app-uuid-1", AppStatus: 2}}
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				after.AppCount = 1
				after.Apps = before.Apps
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-1", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt, Associated: ptr.To(true)}), nil).Once()
				mockDeployCertificate(m, "cert-uuid-1", testContractID, nil).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).
						CheckEqual("app_count", "1").
						CheckEqual("apps.#", "1").
						Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated).
						CheckEqual("app_count", "1").
						CheckEqual("apps.#", "1").
						CheckEqualBatch("apps.0.", test.AttributeBatch{"name": "app-1", "uuid_url": "app-uuid-1", "status": "2"}).
						Build(),
				},
			},
		},
		"update - deployment finds the certificate on a later page": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy: the search matches names and CNs by substring, so other certificates come first
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(true, eaa.ThinCertificateResponse{Name: "app-cert-10", UUIDURL: "cert-uuid-10", CertType: eaa.CertTypeAppInt, Associated: ptr.To(true)}), nil).Once()
				mockListThinCertificates(m, testContractID, "app-cert-1", 1000,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-1", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt, Associated: ptr.To(true)}), nil).Once()
				mockDeployCertificate(m, "cert-uuid-1", testContractID, nil).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated).Build(),
				},
			},
		},
		"update - tenant without decoupled certificate deployment skips the deployment": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				after.AppCount = 1
				after.Apps = []eaa.AssociatedCertificateObject{{Name: "app-1", UUIDURL: "app-uuid-1", AppStatus: 2}}
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy: the tenant can't deploy certificates, which isn't a failure; a warning lists what to re-deploy
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-1", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt, Associated: ptr.To(true)}), nil).Once()
				mockDeployCertificate(m, "cert-uuid-1", testContractID,
					customAppCertificateAPIError(eaa.ErrDeployCertificate, http.StatusForbidden, "", "DecoupleCertAppFeatureKey is not enabled for tenant.")).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated).
						CheckEqual("app_count", "1").
						CheckEqual("apps.#", "1").
						CheckEqualBatch("apps.0.", test.AttributeBatch{"name": "app-1", "uuid_url": "app-uuid-1", "status": "2"}).
						Build(),
				},
			},
		},
		"update - failed deployment still applies the update": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				after.AppCount = 2
				after.Apps = []eaa.AssociatedCertificateObject{{Name: "app-1", UUIDURL: "app-uuid-1", AppStatus: 2}}
				after.IDPs = []eaa.AssociatedCertificateObject{{Name: "idp-1", UUIDURL: "idp-uuid-1", IDPStatus: 1}}
				after.CertIDPs = after.IDPs
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy: the deployment fails; a warning lists what to re-deploy and why
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-1", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt, Associated: ptr.To(true)}), nil).Once()
				mockDeployCertificate(m, "cert-uuid-1", testContractID,
					customAppCertificateAPIError(eaa.ErrDeployCertificate, http.StatusBadRequest, "", "Certificate deployment could not be initiated.")).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated).
						CheckEqual("app_count", "2").
						CheckEqual("apps.#", "1").
						CheckEqual("idps.#", "1").
						CheckEqual("cert_idps.#", "1").
						Build(),
				},
			},
		},
		"update - failed certificate lookup skips the deployment": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy: the lookup fails, so nothing is deployed
				mockListThinCertificates(m, testContractID, "app-cert-1", 0, nil,
					customAppCertificateAPIError(eaa.ErrListThinCertificates, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated).Build(),
				},
			},
		},
		"update - certificate without the associated flag is not deployed": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy: the API omits associated, so nothing is deployed
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-1", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt}), nil).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated).Build(),
				},
			},
		},
		"update - certificate missing from the lookup is not deployed": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy: only a different certificate matches the search, so nothing is deployed
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-10", UUIDURL: "cert-uuid-10", CertType: eaa.CertTypeAppInt, Associated: ptr.To(true)}), nil).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated).Build(),
				},
			},
		},
		"update - empty lookup page ends the search without deploying": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy: the page is empty but links to another one; the search stops instead of following it
				mockListThinCertificates(m, testContractID, "app-cert-1", 0, thinCertificates(true), nil).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated).Build(),
				},
			},
		},
		"update - rename is sent together with the rotated certificate": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-2", testAppCertUpdated)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-2", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy: the lookup searches by the new name
				mockListThinCertificates(m, testContractID, "app-cert-2", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-2", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt, Associated: ptr.To(false)}), nil).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rename.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-2", testAppCertUpdated, testPrivateKeyUpdated).Build(),
				},
			},
		},
		"update - password change is sent together with the rotated certificate": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "n3w-s3cr3t", after, nil).Once()
				// deploy
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-1", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt, Associated: ptr.To(false)}), nil).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_password.tf"),
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated).
						CheckEqual("password", "n3w-s3cr3t").
						Build(),
				},
			},
		},
		"update - imported certificate is rotated together with private_key": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				// import: the type check, which doesn't read the deployment status
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, before, nil).Once()
				// read: the read after import and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 2)
				// update: the import stored the default password
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-1", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt, Associated: ptr.To(false)}), nil).Once()
				// read: update's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/without_private_key.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "cert-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck:   checkCustomAppCertificateImport(testContractID, "cert-uuid-1", "app-cert-1", testAppCert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
						},
					},
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated).Build(),
				},
			},
		},
		"update - whitespace-only cert change plans no change": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read, the refresh after apply and both refreshes of the second step
				mockReadCustomAppCertificate(m, testContractID, cert, 4)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_cert_whitespace.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectEmptyPlan(),
						},
					},
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
			},
		},
		"update - whitespace-only cert change unknown at plan time plans no change at apply": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read, the refresh after apply and both refreshes of the second step
				mockReadCustomAppCertificate(m, testContractID, cert, 4)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					// The cert is unknown at plan time, so an update is planned. Once it's known it differs only by
					// whitespace, and the plan made again at apply is empty instead of inconsistent.
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/cert_unknown_trimmed.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
							plancheck.ExpectUnknownValue(resourceAddress, tfjsonpath.New("cert")),
						},
					},
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
			},
		},
		"update - removing the trailing newline the API stripped plans no change": {
			init: func(m *eaa.Mock) {
				// The API strips surrounding whitespace from the certificate on create. Sending the stripped value
				// back would fail as a duplicate of itself.
				stripped := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", strings.TrimSpace(testAppCert))
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", stripped, nil).Once()
				// read: create's final read, the refresh after apply and both refreshes of the second step
				mockReadCustomAppCertificate(m, testContractID, stripped, 4)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_cert_trimmed.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectEmptyPlan(),
						},
					},
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
			},
		},
		"update - contract_id change replaces the certificate": {
			init: func(m *eaa.Mock) {
				const otherContractID = "C-0N7RAC8"
				first := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				second := newCustomAppCertificateResponse(t, "cert-uuid-2", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", first, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, first, 3)
				// delete: the replacement destroys the old certificate first
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
				// create
				mockCreateCustomAppCertificate(m, otherContractID, "app-cert-1", testAppCert, testPrivateKey, "", second, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, otherContractID, second, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-2", otherContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_contract.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionDestroyBeforeCreate),
						},
					},
					Check: checkCustomAppCertificate("C-0N7RAC8", "cert-uuid-2", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
			},
		},
		"refresh - server-side changes are reflected in state": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after.DaysLeft = 79
				after.AppCount = 1
				after.Apps = []eaa.AssociatedCertificateObject{{Name: "app-1", UUIDURL: "app-uuid-1", AppStatus: 2}}
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, before, 2)
				// read: both refreshes of the second step
				mockReadCustomAppCertificate(m, testContractID, after, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					// private_key is never returned by the API, so it keeps the configured value.
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).
						CheckEqual("days_left", "79").
						CheckEqual("app_count", "1").
						CheckEqual("apps.#", "1").
						CheckEqualBatch("apps.0.", test.AttributeBatch{"name": "app-1", "uuid_url": "app-uuid-1", "status": "2"}).
						Build(),
				},
			},
		},
		"refresh - name changed outside Terraform is detected": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				renamed := newCustomAppCertificateResponse(t, "cert-uuid-1", "renamed-outside", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// read: the refresh step and its follow-up plan
				mockReadCustomAppCertificate(m, testContractID, renamed, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					RefreshState:       true,
					ExpectNonEmptyPlan: true,
					RefreshPlanChecks: resource.RefreshPlanChecks{
						PostRefresh: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
						},
					},
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "renamed-outside", testAppCert, testPrivateKey).Build(),
				},
			},
		},
		"refresh - cert returned without its trailing newline keeps the configured value": {
			init: func(m *eaa.Mock) {
				// The API strips surrounding whitespace from the certificate on create.
				stripped := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", strings.TrimSpace(testAppCert))
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", stripped, nil).Once()
				// read: create's final read, the refresh after apply and both refreshes of the second step
				mockReadCustomAppCertificate(m, testContractID, stripped, 4)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
			},
		},
		"refresh - cert changed outside Terraform is detected": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				changed := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// read: the refresh step and its follow-up plan
				mockReadCustomAppCertificate(m, testContractID, changed, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					RefreshState:       true,
					ExpectNonEmptyPlan: true,
					RefreshPlanChecks: resource.RefreshPlanChecks{
						PostRefresh: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
						},
					},
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCertUpdated, testPrivateKey).Build(),
				},
			},
		},
		"refresh - deploy_status follows the deployment started by an update": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				before.AppCount = 1
				before.Apps = []eaa.AssociatedCertificateObject{{Name: "app-1", UUIDURL: "app-uuid-1", AppStatus: 2}}
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				after.AppCount = 1
				after.Apps = before.Apps
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-1", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt, Associated: ptr.To(true)}), nil).Once()
				mockDeployCertificate(m, "cert-uuid-1", testContractID, nil).Once()
				// read: update's final read and the refresh after apply; the background deployment has already started here, which isn't guaranteed
				mockReadCustomAppCertificateWithDeployStatus(m, testContractID, after, []eaa.CertificateDeployStatus{
					{LogicalPopID: "lpop-uuid-1", PopName: "us-east", Status: eaa.CertDeployStatusInProgressInt},
				}, 2)
				// read: both refreshes of the third step; the deployment has completed
				mockReadCustomAppCertificateWithDeployStatus(m, testContractID, after, []eaa.CertificateDeployStatus{
					{LogicalPopID: "lpop-uuid-1", PopName: "us-east", Status: eaa.CertDeployStatusCompletedInt},
				}, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectUnknownValue(resourceAddress, tfjsonpath.New("deploy_status")),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("deploy_status"), knownvalue.ListExact([]knownvalue.Check{
							deployStatusCheck(knownvalue.StringExact("lpop-uuid-1"), knownvalue.StringExact("us-east"), 1),
						})),
					},
				},
				{
					// A computed attribute changing on refresh plans no change.
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectEmptyPlan(),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("deploy_status"), knownvalue.ListExact([]knownvalue.Check{
							deployStatusCheck(knownvalue.StringExact("lpop-uuid-1"), knownvalue.StringExact("us-east"), 2),
						})),
					},
				},
			},
		},
		"refresh - failed deploy_status lookup keeps the value in state": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificateWithDeployStatus(m, testContractID, cert, []eaa.CertificateDeployStatus{
					{LogicalPopID: "lpop-uuid-1", PopName: "us-east", Status: eaa.CertDeployStatusCompletedInt},
				}, 2)
				// read: both refreshes of the second step; the lookup fails, then misses the certificate
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(2)
				mockListThinCertificates(m, testContractID, "app-cert-1", 0, nil,
					customAppCertificateAPIError(eaa.ErrListThinCertificates, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				mockListThinCertificates(m, testContractID, "app-cert-1", 0, thinCertificates(false), nil).Once()
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectEmptyPlan(),
						},
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("deploy_status"), knownvalue.ListExact([]knownvalue.Check{
							deployStatusCheck(knownvalue.StringExact("lpop-uuid-1"), knownvalue.StringExact("us-east"), 2),
						})),
					},
				},
			},
		},
		"refresh - certificate deleted outside Terraform is removed from state": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// read: the refresh step finds it gone; nothing is left to delete
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, nil,
					customAppCertificateAPIError(eaa.ErrGetCertificate, http.StatusNotFound, "Not Found", "")).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					RefreshState:       true,
					ExpectNonEmptyPlan: true,
					RefreshPlanChecks: resource.RefreshPlanChecks{
						PostRefresh: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionCreate),
						},
					},
				},
			},
		},
		"delete - certificate already gone counts as deleted": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID,
					customAppCertificateAPIError(eaa.ErrDeleteCertificate, http.StatusNotFound, "Not Found", "")).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
			},
		},
		"import - without private_key in config gives an empty plan": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// import: the type check, which doesn't read the deployment status
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, cert, nil).Once()
				// read: the read after import and the plan-only step
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// delete: ImportStatePersist leaves the certificate in state
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					// Import must be the first step: importing into a working dir that already manages the
					// address fails with "Resource already managed by Terraform".
					Config:       testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/without_private_key.tf"),
					ResourceName: resourceAddress,
					ImportState:  true,
					// Spaces around the separator are trimmed.
					ImportStateId:      "cert-uuid-1, C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck:   checkCustomAppCertificateImport(testContractID, "cert-uuid-1", "app-cert-1", testAppCert).Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/without_private_key.tf"),
					PlanOnly: true,
				},
			},
		},
		"import - cert stored without its trailing newline plans no change": {
			init: func(m *eaa.Mock) {
				// The API strips surrounding whitespace from the certificate on create.
				stripped := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", strings.TrimSpace(testAppCert))
				// import: the type check, which doesn't read the deployment status
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, stripped, nil).Once()
				// read: the read after import and both refreshes of the second step
				mockReadCustomAppCertificate(m, testContractID, stripped, 3)
				// delete: ImportStatePersist leaves the certificate in state
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/without_private_key.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "cert-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck:   checkCustomAppCertificateImport(testContractID, "cert-uuid-1", "app-cert-1", strings.TrimSpace(testAppCert)).Build(),
				},
				{
					// Only the trailing newline differs, so the plan keeps the stored cert.
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/without_private_key.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectEmptyPlan(),
						},
					},
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", strings.TrimSpace(testAppCert), "").
						CheckMissing("private_key").
						Build(),
				},
			},
		},
		"import - cert in a heredoc plans no change": {
			init: func(m *eaa.Mock) {
				// The API strips surrounding whitespace from the certificate on create.
				stripped := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", strings.TrimSpace(testAppCert))
				// import: the type check, which doesn't read the deployment status
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, stripped, nil).Once()
				// read: the read after import and both refreshes of the second step
				mockReadCustomAppCertificate(m, testContractID, stripped, 3)
				// delete: ImportStatePersist leaves the certificate in state
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/without_private_key_heredoc.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "cert-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck:   checkCustomAppCertificateImport(testContractID, "cert-uuid-1", "app-cert-1", strings.TrimSpace(testAppCert)).Build(),
				},
				{
					// The heredoc ends with a newline the stored cert doesn't have, so the plan keeps the stored cert.
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/without_private_key_heredoc.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectEmptyPlan(),
						},
					},
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", strings.TrimSpace(testAppCert), "").
						CheckMissing("private_key").
						Build(),
				},
			},
		},
		"error - contract_id is required": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/missing_contract.tf"),
					ExpectError: tst.ErrPattern(`(?s)Missing required argument.*The argument "contract_id" is required, but no definition was found`),
				},
			},
		},
		"error - empty contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/empty_contract.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value Length.*Attribute contract_id string length must be at least 1, got: 0`),
				},
			},
		},
		"error - whitespace-only contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/blank_contract.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value Match.*Attribute contract_id must not be blank`),
				},
			},
		},
		"error - empty name is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/empty_name.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value Length.*Attribute name string length must be at least 1, got: 0`),
				},
			},
		},
		"error - whitespace-only name is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/blank_name.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value Match.*Attribute name must not be blank`),
				},
			},
		},
		"error - name with surrounding whitespace is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/name_with_whitespace.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value Match.*Attribute name must not have leading or trailing whitespace`),
				},
			},
		},
		"error - non-PEM cert is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/invalid_cert.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value Match.*Attribute cert must be in PEM format`),
				},
			},
		},
		"error - PEM that is not a certificate is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/unsupported_pem.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value Match.*Attribute cert must be in PEM format`),
				},
			},
		},
		"error - non-PEM private_key is rejected": {
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/invalid_private_key.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Private Key.*` + regexp.QuoteMeta(
						`private key must be PEM-encoded (-----BEGIN ... PRIVATE KEY-----); binary formats such as DER, PKCS12, and PFX are not supported`)),
				},
			},
		},
		"error - certificate given as private_key is rejected": {
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/certificate_as_private_key.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Private Key.*` + regexp.QuoteMeta(
						`unsupported PEM type; only private keys (-----BEGIN ... PRIVATE KEY-----) are accepted`)),
				},
			},
		},
		"error - private_key is required to create the certificate": {
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/without_private_key.tf"),
					ExpectError: tst.ErrPattern(`(?s)Missing private key.*` + regexp.QuoteMeta(
						"`private_key` is required to create or update a custom app certificate.")),
				},
			},
		},
		"error - create fails": {
			init: func(m *eaa.Mock) {
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", nil,
					customAppCertificateAPIError(eaa.ErrCreateCertificate, http.StatusBadRequest, "Bad Request", "Private key/certificate do not match")).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to create custom app certificate.*` + regexp.QuoteMeta(
						`Failed to create custom app certificate "app-cert-1" for contract "C-0N7RAC7": create certificate failed: Title: Bad Request; Type: ; Detail: Private key/certificate do not match`)),
				},
			},
		},
		"error - read after create fails and taints the certificate": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Times(2)
				// read
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, nil,
					customAppCertificateAPIError(eaa.ErrGetCertificate, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// read: the second step's first refresh, the replacement's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, cert, 3)
				// delete: the tainted certificate is replaced, then destroyed at the end of the test
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Times(2)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to read custom app certificate.*` + regexp.QuoteMeta(
						`Custom app certificate "cert-uuid-1" was created for contract "C-0N7RAC7", but reading it back failed: get certificate failed: Title: Internal Server Error; Type: ; Detail: boom. It is marked as tainted and will be replaced on the next apply.`)),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionDestroyBeforeCreate),
						},
					},
					Check: checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
			},
		},
		"error - refresh fails and keeps the certificate in state": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// read: the refresh step fails with a non-404 error
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, nil,
					customAppCertificateAPIError(eaa.ErrGetCertificate, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// delete: the certificate is still in state at the end of the test
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					RefreshState: true,
					ExpectError: tst.ErrPattern(`(?s)Unable to read custom app certificate.*` + regexp.QuoteMeta(
						`Failed to read custom app certificate "cert-uuid-1" for contract "C-0N7RAC7": get certificate failed: Title: Internal Server Error; Type: ; Detail: boom`)),
				},
			},
		},
		"error - delete of a certificate in use fails": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read, the refresh after apply and the destroy step's refresh
				mockReadCustomAppCertificate(m, testContractID, cert, 3)
				// delete: the destroy step fails, the end-of-test destroy succeeds
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID,
					customAppCertificateAPIError(eaa.ErrDeleteCertificate, http.StatusBadRequest, "Bad Request",
						"Delete action not allowed - This cert is presently associated with an application, directory or an identity provider.")).Once()
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config:  testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Destroy: true,
					ExpectError: tst.ErrPattern(`(?s)Unable to delete custom app certificate.*` + regexp.QuoteMeta(
						`Failed to delete custom app certificate "cert-uuid-1" for contract "C-0N7RAC7": delete certificate failed: Title: Bad Request; Type: ; Detail: Delete action not allowed - This cert is presently associated with an application, directory or an identity provider.`)),
				},
			},
		},
		"error - key-only update is rejected by the API": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, cert, 3)
				// update: the unchanged cert hits the API's duplicate check
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCert, testPrivateKeyUpdated, "", nil,
					customAppCertificateAPIError(eaa.ErrUpdateCertificate, http.StatusBadRequest, "Bad Request", "Certificate already exists.")).Once()
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_key_only.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to update custom app certificate.*` + regexp.QuoteMeta(
						`Failed to update custom app certificate "cert-uuid-1" for contract "C-0N7RAC7": update certificate failed: Title: Bad Request; Type: ; Detail: Certificate already exists.`)),
				},
			},
		},
		"error - name-only update is rejected by the API": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", cert, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, cert, 3)
				// update: the unchanged cert hits the API's duplicate check
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-2", testAppCert, testPrivateKey, "", nil,
					customAppCertificateAPIError(eaa.ErrUpdateCertificate, http.StatusBadRequest, "Bad Request", "Certificate already exists.")).Once()
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_name_only.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to update custom app certificate.*` + regexp.QuoteMeta(
						`Failed to update custom app certificate "cert-uuid-1" for contract "C-0N7RAC7": update certificate failed: Title: Bad Request; Type: ; Detail: Certificate already exists.`)),
				},
			},
		},
		"error - read after update fails": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-1", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt, Associated: ptr.To(false)}), nil).Once()
				// read
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, nil,
					customAppCertificateAPIError(eaa.ErrGetCertificate, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// read: the plan-only step
				mockReadCustomAppCertificate(m, testContractID, after, 1)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to read custom app certificate.*` + regexp.QuoteMeta(
						`Custom app certificate "cert-uuid-1" for contract "C-0N7RAC7" was updated, but reading it back failed: get certificate failed: Title: Internal Server Error; Type: ; Detail: boom. The new values are saved; the next refresh reads the rest.`)),
				},
				{
					// The rotated cert and private_key were saved, so refreshing against the updated certificate
					// shows no change.
					Config:   testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					PlanOnly: true,
				},
			},
		},
		"error - import with private_key in config plans an update that the API rejects": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// import: the type check, which doesn't read the deployment status
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, cert, nil).Once()
				// read: the read after import and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// update: private_key isn't in state after import; the unchanged cert hits the API's duplicate check
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCert, testPrivateKey, "", nil,
					customAppCertificateAPIError(eaa.ErrUpdateCertificate, http.StatusBadRequest, "Bad Request", "Certificate already exists.")).Once()
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "cert-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck:   checkCustomAppCertificateImport(testContractID, "cert-uuid-1", "app-cert-1", testAppCert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
						},
					},
					ExpectError: tst.ErrPattern(`(?s)Unable to update custom app certificate.*` + regexp.QuoteMeta(
						`Failed to update custom app certificate "cert-uuid-1" for contract "C-0N7RAC7": update certificate failed: Title: Bad Request; Type: ; Detail: Certificate already exists.`)),
				},
			},
		},
		"error - read after a failed deployment fails": {
			init: func(m *eaa.Mock) {
				before := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				after := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCertUpdated)
				// create
				mockCreateCustomAppCertificate(m, testContractID, "app-cert-1", testAppCert, testPrivateKey, "", before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockReadCustomAppCertificate(m, testContractID, before, 3)
				// update
				mockUpdateCustomAppCertificate(m, "cert-uuid-1", testContractID, "app-cert-1", testAppCertUpdated, testPrivateKeyUpdated, "", after, nil).Once()
				// deploy: the deployment fails; a warning reports it next to the read error
				mockListThinCertificates(m, testContractID, "app-cert-1", 0,
					thinCertificates(false, eaa.ThinCertificateResponse{Name: "app-cert-1", UUIDURL: "cert-uuid-1", CertType: eaa.CertTypeAppInt, Associated: ptr.To(true)}), nil).Once()
				mockDeployCertificate(m, "cert-uuid-1", testContractID,
					customAppCertificateAPIError(eaa.ErrDeployCertificate, http.StatusBadRequest, "", "Certificate deployment could not be initiated.")).Once()
				// read: update's final read fails
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, nil,
					customAppCertificateAPIError(eaa.ErrGetCertificate, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					Check:  checkCustomAppCertificate(testContractID, "cert-uuid-1", "app-cert-1", testAppCert, testPrivateKey).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_rotate.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to read custom app certificate.*` + regexp.QuoteMeta(
						`Custom app certificate "cert-uuid-1" for contract "C-0N7RAC7" was updated, but reading it back failed: get certificate failed: Title: Internal Server Error; Type: ; Detail: boom. The new values are saved; the next refresh reads the rest.`)),
				},
			},
		},
		"error - private_key is required to change an imported certificate": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// import: the type check, which doesn't read the deployment status
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, cert, nil).Once()
				// read: the read after import and the second step's refresh
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/without_private_key.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "cert-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_without_private_key.tf"),
					ExpectError: tst.ErrPattern(`(?s)Missing private key.*` + regexp.QuoteMeta(
						"`private_key` is required to create or update a custom app certificate.")),
				},
			},
		},
		"error - private_key is required to move an imported certificate to another contract": {
			init: func(m *eaa.Mock) {
				cert := newCustomAppCertificateResponse(t, "cert-uuid-1", "app-cert-1", testAppCert)
				// import: the type check, which doesn't read the deployment status
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, cert, nil).Once()
				// read: the read after import and the second step's refresh
				mockReadCustomAppCertificate(m, testContractID, cert, 2)
				// delete
				mockDeleteCustomAppCertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/without_private_key.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "cert-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck:   checkCustomAppCertificateImport(testContractID, "cert-uuid-1", "app-cert-1", testAppCert).Build(),
				},
				{
					// The replacement creates a new certificate, which needs the key.
					Config: testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/update_contract_without_private_key.tf"),
					ExpectError: tst.ErrPattern(`(?s)Missing private key.*` + regexp.QuoteMeta(
						"`private_key` is required to create or update a custom app certificate.")),
				},
			},
		},
		"error - import ID without contract_id is rejected": {
			steps: []resource.TestStep{
				{
					// ImportState rejects the ID before calling the API, so nothing needs to be mocked.
					Config:        testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					ResourceName:  resourceAddress,
					ImportState:   true,
					ImportStateId: "cert-uuid-1",
					ExpectError: tst.ErrPattern(`(?s)Incorrect Import ID.*` + regexp.QuoteMeta(
						`invalid number of importID parts: 1; you need to provide an importID in the format 'uuid_url,contract_id'`)),
				},
			},
		},
		"error - import of a certificate that is not a custom app certificate is rejected": {
			init: func(m *eaa.Mock) {
				caCert := newCustomAppCertificateResponse(t, "cert-uuid-1", "ca-cert-1", testAppCert)
				caCert.CertType = eaa.CertTypeCAInt
				// read: the import's type check
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, caCert, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:        testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					ResourceName:  resourceAddress,
					ImportState:   true,
					ImportStateId: "cert-uuid-1,C-0N7RAC7",
					ExpectError: tst.ErrPattern(`(?s)Unable to import custom app certificate.*` + regexp.QuoteMeta(
						`Certificate "cert-uuid-1" in contract "C-0N7RAC7" is not a custom app certificate: cert_type=6, expected=1`)),
				},
			},
		},
		"error - import of a certificate that doesn't exist is rejected": {
			init: func(m *eaa.Mock) {
				// read: the import's type check
				mockGetCustomAppCertificate(m, "cert-uuid-1", testContractID, nil,
					customAppCertificateAPIError(eaa.ErrGetCertificate, http.StatusNotFound, "Not Found", "")).Once()
			},
			steps: []resource.TestStep{
				{
					Config:        testutils.LoadFixtureString(t, "testdata/TestResCustomAppCertificate/create_minimal.tf"),
					ResourceName:  resourceAddress,
					ImportState:   true,
					ImportStateId: "cert-uuid-1,C-0N7RAC7",
					ExpectError: tst.ErrPattern(`(?s)Unable to import custom app certificate.*` + regexp.QuoteMeta(
						`Failed to read custom app certificate "cert-uuid-1" for contract "C-0N7RAC7": get certificate failed:`)),
				},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := edgegrid.NewTestClient()
			if tc.init != nil {
				tc.init(client.EAA)
			}

			resource.UnitTest(t, resource.TestCase{
				IsUnitTest:               true,
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, NewSubprovider()),
				Steps:                    tc.steps,
			})

			client.EAA.AssertExpectations(t)
		})
	}
}

func TestCustomAppCertificateRedeployWarnings(t *testing.T) {
	t.Parallel()

	deployErr := fmt.Errorf("%w: %w", eaa.ErrDeployCertificate,
		&eaa.Error{StatusCode: http.StatusBadRequest, Detail: "Certificate deployment could not be initiated."})
	notFoundErr := fmt.Errorf("certificate %q not found when searching certificates by name %q", "cert-uuid-1", "app-cert-1")
	apps := []eaa.AssociatedCertificateObject{{Name: "app-1"}, {Name: "app-2"}}
	idps := []eaa.AssociatedCertificateObject{{Name: "idp-1"}}

	tests := map[string]struct {
		cert      *eaa.CertificateResponse
		deployErr error
		expected  diag.Diagnostics
	}{
		"nothing uses the certificate": {
			cert: &eaa.CertificateResponse{},
		},
		"nothing uses the certificate and deployment failed": {
			cert:      &eaa.CertificateResponse{},
			deployErr: deployErr,
		},
		"applications use the certificate": {
			cert: &eaa.CertificateResponse{Apps: apps},
			expected: diag.Diagnostics{
				diag.NewWarningDiagnostic("Applications need to be re-deployed",
					"The following applications need to be re-deployed for the new certificate to take effect: [app-1, app-2]."),
			},
		},
		"identity providers use the certificate": {
			cert: &eaa.CertificateResponse{IDPs: idps},
			expected: diag.Diagnostics{
				diag.NewWarningDiagnostic("Identity providers need to be re-deployed",
					"The following IDPs need to be re-deployed for the new certificate to take effect: [idp-1]."),
			},
		},
		"applications and identity providers use the certificate and deployment failed": {
			cert:      &eaa.CertificateResponse{Apps: apps, IDPs: idps},
			deployErr: deployErr,
			expected: diag.Diagnostics{
				diag.NewWarningDiagnostic("Applications need to be re-deployed",
					"The following applications need to be re-deployed for the new certificate to take effect: [app-1, app-2]. "+
						"Automatic deployment failed: deploy certificate failed: Title: ; Type: ; Detail: Certificate deployment could not be initiated."),
				diag.NewWarningDiagnostic("Identity providers need to be re-deployed",
					"The following IDPs need to be re-deployed for the new certificate to take effect: [idp-1]. "+
						"Automatic deployment failed: deploy certificate failed: Title: ; Type: ; Detail: Certificate deployment could not be initiated."),
			},
		},
		"applications use the certificate and it was not found by the deployment lookup": {
			cert:      &eaa.CertificateResponse{Apps: apps},
			deployErr: notFoundErr,
			expected: diag.Diagnostics{
				diag.NewWarningDiagnostic("Applications need to be re-deployed",
					"The following applications need to be re-deployed for the new certificate to take effect: [app-1, app-2]. "+
						`Automatic deployment failed: certificate "cert-uuid-1" not found when searching certificates by name "app-cert-1".`),
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, redeployWarnings(tc.cert, tc.deployErr))
		})
	}
}

func TestCustomAppCertificateUnchangedCertWarning(t *testing.T) {
	t.Parallel()

	const (
		cert    = "-----BEGIN CERTIFICATE-----\nMIIBAPPCERTONE\n-----END CERTIFICATE-----\n"
		newCert = "-----BEGIN CERTIFICATE-----\nMIIBAPPCERTTWO\n-----END CERTIFICATE-----\n"
		key     = "-----BEGIN PRIVATE KEY-----\nMIIBAPPKEYONE\n-----END PRIVATE KEY-----\n"
		newKey  = "-----BEGIN PRIVATE KEY-----\nMIIBAPPKEYTWO\n-----END PRIVATE KEY-----\n"
	)

	state := customAppCertificateResourceModel{
		ContractID: types.StringValue("C-0N7RAC7"),
		Name:       types.StringValue("app-cert-1"),
		Cert:       types.StringValue(cert),
		PrivateKey: types.StringValue(key),
		Password:   types.StringValue(""),
	}
	warning := diag.Diagnostics{diag.NewWarningDiagnostic("Certificate Unchanged",
		"Changing `name`, `password` or `private_key` requires a new `cert`. The API rejects updates that keep the same certificate.")}

	tests := map[string]struct {
		plan     func(customAppCertificateResourceModel) customAppCertificateResourceModel
		imported bool
		expected diag.Diagnostics
	}{
		"nothing changes": {
			plan: func(m customAppCertificateResourceModel) customAppCertificateResourceModel { return m },
		},
		"rotation changes cert together with the other attributes": {
			plan: func(m customAppCertificateResourceModel) customAppCertificateResourceModel {
				m.Name, m.Cert, m.PrivateKey, m.Password = types.StringValue("app-cert-2"), types.StringValue(newCert), types.StringValue(newKey), types.StringValue("s3cr3t")
				return m
			},
		},
		"whitespace-only cert change": {
			plan: func(m customAppCertificateResourceModel) customAppCertificateResourceModel {
				m.Cert = types.StringValue(cert + "\n")
				return m
			},
		},
		"contract_id change replaces the certificate": {
			plan: func(m customAppCertificateResourceModel) customAppCertificateResourceModel {
				m.ContractID, m.Name = types.StringValue("C-07HER"), types.StringValue("app-cert-2")
				return m
			},
		},
		"unknown cert": {
			plan: func(m customAppCertificateResourceModel) customAppCertificateResourceModel {
				m.Cert, m.Name = types.StringUnknown(), types.StringValue("app-cert-2")
				return m
			},
		},
		"unknown name": {
			plan: func(m customAppCertificateResourceModel) customAppCertificateResourceModel {
				m.Name = types.StringUnknown()
				return m
			},
		},
		"name changes": {
			plan: func(m customAppCertificateResourceModel) customAppCertificateResourceModel {
				m.Name = types.StringValue("app-cert-2")
				return m
			},
			expected: warning,
		},
		"name changes together with a whitespace-only cert change": {
			plan: func(m customAppCertificateResourceModel) customAppCertificateResourceModel {
				m.Name, m.Cert = types.StringValue("app-cert-2"), types.StringValue(strings.TrimSpace(cert))
				return m
			},
			expected: warning,
		},
		"name and password change": {
			plan: func(m customAppCertificateResourceModel) customAppCertificateResourceModel {
				m.Name, m.Password = types.StringValue("app-cert-2"), types.StringValue("s3cr3t")
				return m
			},
			expected: warning,
		},
		"name, password and private_key change": {
			plan: func(m customAppCertificateResourceModel) customAppCertificateResourceModel {
				m.Name, m.Password, m.PrivateKey = types.StringValue("app-cert-2"), types.StringValue("s3cr3t"), types.StringValue(newKey)
				return m
			},
			expected: warning,
		},
		"private_key added to an imported certificate": {
			plan: func(m customAppCertificateResourceModel) customAppCertificateResourceModel {
				m.PrivateKey = types.StringValue(key)
				return m
			},
			imported: true,
			expected: warning,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			prior := state
			if tc.imported {
				// The API never returns private_key, so an imported certificate has none in state.
				prior.PrivateKey = types.StringNull()
			}
			assert.Equal(t, tc.expected, unchangedCertWarning(tc.plan(state), prior))
		})
	}
}

func TestPEMPrivateKeyValidator(t *testing.T) {
	t.Parallel()

	const (
		notPEM     = "private key must be PEM-encoded (-----BEGIN ... PRIVATE KEY-----); binary formats such as DER, PKCS12, and PFX are not supported"
		notAKeyPEM = "unsupported PEM type; only private keys (-----BEGIN ... PRIVATE KEY-----) are accepted"
	)

	tests := map[string]struct {
		value         types.String
		expectedError string
	}{
		"PKCS#8 key": {
			value: types.StringValue("-----BEGIN PRIVATE KEY-----\nMIIB\n-----END PRIVATE KEY-----\n"),
		},
		"PKCS#1 RSA key": {
			value: types.StringValue("-----BEGIN RSA PRIVATE KEY-----\nMIIB\n-----END RSA PRIVATE KEY-----\n"),
		},
		"EC key": {
			value: types.StringValue("-----BEGIN EC PRIVATE KEY-----\nMIIB\n-----END EC PRIVATE KEY-----\n"),
		},
		"encrypted key": {
			value: types.StringValue("-----BEGIN ENCRYPTED PRIVATE KEY-----\nMIIB\n-----END ENCRYPTED PRIVATE KEY-----\n"),
		},
		"key with surrounding whitespace and CRLF line endings": {
			value: types.StringValue("\n  -----BEGIN PRIVATE KEY-----\r\nMIIB\r\n-----END PRIVATE KEY-----\r\n  "),
		},
		"null value is skipped": {
			value: types.StringNull(),
		},
		"unknown value is skipped": {
			value: types.StringUnknown(),
		},
		"certificate": {
			value:         types.StringValue("-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n"),
			expectedError: notAKeyPEM,
		},
		"public key": {
			value:         types.StringValue("-----BEGIN PUBLIC KEY-----\nMIIB\n-----END PUBLIC KEY-----\n"),
			expectedError: notAKeyPEM,
		},
		"not PEM": {
			value:         types.StringValue("MIIB"),
			expectedError: notPEM,
		},
		"empty value": {
			value:         types.StringValue(""),
			expectedError: notPEM,
		},
		"whitespace-only value": {
			value:         types.StringValue("   \n"),
			expectedError: notPEM,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			req := validator.StringRequest{Path: path.Root("private_key"), ConfigValue: tc.value}
			resp := &validator.StringResponse{}
			pemPrivateKeyValidator{}.ValidateString(context.Background(), req, resp)

			if tc.expectedError == "" {
				assert.False(t, resp.Diagnostics.HasError(), "unexpected diagnostics: %v", resp.Diagnostics)
				return
			}
			assert.Equal(t, 1, resp.Diagnostics.ErrorsCount())
			assert.Equal(t, "Invalid Private Key", resp.Diagnostics.Errors()[0].Summary())
			assert.Equal(t, tc.expectedError, resp.Diagnostics.Errors()[0].Detail())
		})
	}
}
