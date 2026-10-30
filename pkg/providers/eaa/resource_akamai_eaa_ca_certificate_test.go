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
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// newCACertificateResponse returns a CA certificate the way the API returns it, without associations.
func newCACertificateResponse(t *testing.T, uuidURL, name, cert string) *eaa.CertificateResponse {
	t.Helper()
	return &eaa.CertificateResponse{
		UUIDURL:    uuidURL,
		Name:       name,
		Cert:       cert,
		CertType:   eaa.CertTypeCAInt,
		CN:         "Example Root CA",
		Subject:    "CN=Example Root CA,O=Example",
		Issuer:     "CN=Example Root CA,O=Example",
		IssuedAt:   eaa.Timestamp{Time: tst.NewTimeFromString(t, "2026-01-01T00:00:00Z")},
		ExpiredAt:  eaa.Timestamp{Time: tst.NewTimeFromString(t, "2036-01-01T00:00:00Z")},
		DaysLeft:   3370,
		Status:     1,
		CreatedAt:  eaa.Timestamp{Time: tst.NewTimeFromString(t, "2026-01-02T03:04:05.123456Z")},
		ModifiedAt: eaa.Timestamp{Time: tst.NewTimeFromString(t, "2026-01-02T03:04:05.123456Z")},
	}
}

// checkCACertificate checks every attribute of a certificate built by newCACertificateResponse.
func checkCACertificate(contractID, uuidURL, name, cert string) test.StateChecker {
	return test.NewStateChecker("akamai_eaa_ca_certificate.test").
		CheckEqual("contract_id", contractID).
		CheckEqual("name", name).
		CheckEqual("cert", cert).
		CheckEqual("password", "").
		CheckEqual("uuid_url", uuidURL).
		CheckEqual("cn", "Example Root CA").
		CheckEqual("subject", "CN=Example Root CA,O=Example").
		CheckEqual("issuer", "CN=Example Root CA,O=Example").
		CheckEqual("issued_at", "2026-01-01T00:00:00Z").
		CheckEqual("expired_at", "2036-01-01T00:00:00Z").
		CheckEqual("days_left", "3370").
		CheckEqual("status", "1").
		CheckEqual("app_count", "0").
		CheckEqual("dir_count", "0").
		CheckEqual("cert_type", "6").
		CheckEqual("created_at", "2026-01-02T03:04:05.123456Z").
		CheckEqual("modified_at", "2026-01-02T03:04:05.123456Z").
		CheckEqual("apps.#", "0").
		CheckEqual("idps.#", "0").
		CheckEqual("cert_idps.#", "0").
		CheckEqual("client_cert_idps.#", "0").
		CheckEqual("saml_cert_idps.#", "0").
		CheckEqual("saml_custom_sign_cert_idps.#", "0")
}

// checkCACertificateImport checks every attribute of an imported certificate built by newCACertificateResponse.
func checkCACertificateImport(contractID, uuidURL, name, cert string) test.ImportChecker {
	return test.NewImportChecker().
		CheckEqual("contract_id", contractID).
		CheckEqual("name", name).
		CheckEqual("cert", cert).
		CheckEqual("password", "").
		CheckEqual("uuid_url", uuidURL).
		CheckEqual("cn", "Example Root CA").
		CheckEqual("subject", "CN=Example Root CA,O=Example").
		CheckEqual("issuer", "CN=Example Root CA,O=Example").
		CheckEqual("issued_at", "2026-01-01T00:00:00Z").
		CheckEqual("expired_at", "2036-01-01T00:00:00Z").
		CheckEqual("days_left", "3370").
		CheckEqual("status", "1").
		CheckEqual("app_count", "0").
		CheckEqual("dir_count", "0").
		CheckEqual("cert_type", "6").
		CheckEqual("created_at", "2026-01-02T03:04:05.123456Z").
		CheckEqual("modified_at", "2026-01-02T03:04:05.123456Z").
		CheckEqual("apps.#", "0").
		CheckEqual("idps.#", "0").
		CheckEqual("cert_idps.#", "0").
		CheckEqual("client_cert_idps.#", "0").
		CheckEqual("saml_cert_idps.#", "0").
		CheckEqual("saml_custom_sign_cert_idps.#", "0")
}

func mockCreateCACertificate(m *eaa.Mock, contractID, name, cert string, response *eaa.CertificateResponse, err error) *mock.Call {
	return m.On("CreateCertificate", testutils.MockContext, eaa.CreateCertificateRequest{
		ContractID: contractID,
		Body: eaa.CreateCertificateBody{
			CertType: eaa.CertTypeCAInt,
			Name:     name,
			Cert:     cert,
			Password: new(""),
		},
	}).Return(response, err)
}

func mockGetCACertificate(m *eaa.Mock, uuidURL, contractID string, response *eaa.CertificateResponse, err error) *mock.Call {
	return m.On("GetCertificate", testutils.MockContext, eaa.GetCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
		Expand:      true,
	}).Return(response, err)
}

func mockUpdateCACertificate(m *eaa.Mock, uuidURL, contractID, name, cert string, response *eaa.CertificateResponse, err error) *mock.Call {
	return m.On("UpdateCertificate", testutils.MockContext, eaa.UpdateCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
		Body: eaa.UpdateCertificateBody{
			CertType:   eaa.CertTypeCAInt,
			Name:       name,
			Cert:       cert,
			PrivateKey: "",
			Password:   new(""),
		},
	}).Return(response, err)
}

func mockDeleteCACertificate(m *eaa.Mock, uuidURL, contractID string, err error) *mock.Call {
	return m.On("DeleteCertificate", testutils.MockContext, eaa.DeleteCertificateRequest{
		CertUUIDURL: uuidURL,
		ContractID:  contractID,
	}).Return(err)
}

// caCertificateAPIError returns an error shaped like the ones the eaa SDK returns for a failed API call.
func caCertificateAPIError(sentinel error, status int, title, detail string) error {
	return fmt.Errorf("%w: %w", sentinel, &eaa.Error{StatusCode: status, Title: title, Detail: detail})
}

func TestResCACertificate(t *testing.T) {
	t.Parallel()

	const (
		testContractID    = "C-0N7RAC7"
		testCACert        = "-----BEGIN CERTIFICATE-----\nMIIBCACERTONE\n-----END CERTIFICATE-----\n"
		testCACertUpdated = "-----BEGIN CERTIFICATE-----\nMIIBCACERTTWO\n-----END CERTIFICATE-----\n"
		resourceAddress   = "akamai_eaa_ca_certificate.test"
	)

	tests := map[string]struct {
		init  func(*eaa.Mock)
		steps []resource.TestStep
	}{
		"create - minimal config": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(2)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
			},
		},
		"create - password is kept in state only, associations with their statuses": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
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
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(2)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_with_password.tf"),
					Check: checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).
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
		"update - name, cert and password are updated in place": {
			init: func(m *eaa.Mock) {
				before := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				after := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-2", testCACertUpdated)
				after.ModifiedAt = eaa.Timestamp{Time: tst.NewTimeFromString(t, "2026-02-01T00:00:00Z")}
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockGetCACertificate(m, "cert-uuid-1", testContractID, before, nil).Times(3)
				// update
				mockUpdateCACertificate(m, "cert-uuid-1", testContractID, "ca-cert-2", testCACertUpdated, after, nil).Once()
				// read: update's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-1", testContractID, after, nil).Times(2)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/update.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
							// Attributes that never change keep their values in the plan.
							plancheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("uuid_url"), knownvalue.StringExact("cert-uuid-1")),
							plancheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("cert_type"), knownvalue.StringExact("6")),
							plancheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("created_at"), knownvalue.StringExact("2026-01-02T03:04:05.123456Z")),
						},
					},
					Check: checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-2", testCACertUpdated).
						CheckEqual("password", "n3w").
						CheckEqual("modified_at", "2026-02-01T00:00:00Z").
						Build(),
				},
			},
		},
		"update - whitespace-only cert change is saved without calling the API": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read: create's final read, the refresh after apply, the second step's two refreshes and the plan-only step
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(5)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/update_cert_whitespace.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
							// No API call is made, so computed attributes keep their values in the plan.
							plancheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("modified_at"), knownvalue.StringExact("2026-01-02T03:04:05.123456Z")),
						},
					},
					Check: checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert+"\n").Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResCACertificate/update_cert_whitespace.tf"),
					PlanOnly: true,
				},
			},
		},
		"update - password-only change is saved without calling the API": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read: create's final read, the refresh after apply, the second step's two refreshes and the plan-only step
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(5)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/update_password_only.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
							// No API call is made, so computed attributes keep their values in the plan.
							plancheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("modified_at"), knownvalue.StringExact("2026-01-02T03:04:05.123456Z")),
						},
					},
					Check: checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).
						CheckEqual("password", "s3cr3t").
						Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResCACertificate/update_password_only.tf"),
					PlanOnly: true,
				},
			},
		},
		"refresh - server-side changes are reflected in state": {
			init: func(m *eaa.Mock) {
				before := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				after := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				after.DaysLeft = 3369
				after.AppCount = 1
				after.Apps = []eaa.AssociatedCertificateObject{{Name: "app-1", UUIDURL: "app-uuid-1", AppStatus: 2}}
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, before, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-1", testContractID, before, nil).Times(2)
				// read: both refreshes of the second step
				mockGetCACertificate(m, "cert-uuid-1", testContractID, after, nil).Times(2)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check: checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).
						CheckEqual("days_left", "3369").
						CheckEqual("app_count", "1").
						CheckEqual("apps.#", "1").
						CheckEqualBatch("apps.0.", test.AttributeBatch{"name": "app-1", "uuid_url": "app-uuid-1", "status": "2"}).
						Build(),
				},
			},
		},
		"refresh - certificate that expired after creation has negative days_left": {
			init: func(m *eaa.Mock) {
				valid := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// The API rejects expired certificates on create, but a stored one expires over time.
				expired := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				expired.ExpiredAt = eaa.Timestamp{Time: tst.NewTimeFromString(t, "2026-01-08T00:00:00Z")}
				expired.DaysLeft = -5
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, valid, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-1", testContractID, valid, nil).Times(2)
				// read: both refreshes of the second step
				mockGetCACertificate(m, "cert-uuid-1", testContractID, expired, nil).Times(2)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check: checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).
						CheckEqual("expired_at", "2026-01-08T00:00:00Z").
						CheckEqual("days_left", "-5").
						Build(),
				},
			},
		},
		"refresh - name changed outside Terraform is detected": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				renamed := newCACertificateResponse(t, "cert-uuid-1", "renamed-outside", testCACert)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(2)
				// read: the refresh step and its follow-up plan
				mockGetCACertificate(m, "cert-uuid-1", testContractID, renamed, nil).Times(2)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					RefreshState:       true,
					ExpectNonEmptyPlan: true,
					RefreshPlanChecks: resource.RefreshPlanChecks{
						PostRefresh: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
						},
					},
					Check: checkCACertificate(testContractID, "cert-uuid-1", "renamed-outside", testCACert).Build(),
				},
			},
		},
		"refresh - cert returned with different surrounding whitespace keeps the configured value": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				trimmed := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", strings.TrimSpace(testCACert))
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(2)
				// read: both refreshes of the second step return the certificate without its trailing newline
				mockGetCACertificate(m, "cert-uuid-1", testContractID, trimmed, nil).Times(2)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
			},
		},
		"refresh - cert changed outside Terraform is detected": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				changed := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACertUpdated)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(2)
				// read: the refresh step and its follow-up plan
				mockGetCACertificate(m, "cert-uuid-1", testContractID, changed, nil).Times(2)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					RefreshState:       true,
					ExpectNonEmptyPlan: true,
					RefreshPlanChecks: resource.RefreshPlanChecks{
						PostRefresh: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
						},
					},
					Check: checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACertUpdated).Build(),
				},
			},
		},
		"refresh - certificate deleted outside Terraform is removed from state": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(2)
				// read: the refresh step finds it gone; nothing is left to delete
				mockGetCACertificate(m, "cert-uuid-1", testContractID, nil,
					caCertificateAPIError(eaa.ErrGetCertificate, http.StatusNotFound, "Not Found", "")).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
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
		"update - contract_id change replaces the certificate": {
			init: func(m *eaa.Mock) {
				const otherContractID = "C-0N7RAC8"
				first := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				second := newCACertificateResponse(t, "cert-uuid-2", "ca-cert-1", testCACert)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, first, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockGetCACertificate(m, "cert-uuid-1", testContractID, first, nil).Times(3)
				// delete: the replacement destroys the old certificate first
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
				// create
				mockCreateCACertificate(m, otherContractID, "ca-cert-1", testCACert, second, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-2", otherContractID, second, nil).Times(2)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-2", otherContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/update_contract.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionDestroyBeforeCreate),
						},
					},
					Check: checkCACertificate("C-0N7RAC8", "cert-uuid-2", "ca-cert-1", testCACert).Build(),
				},
			},
		},
		"import - by uuid_url and contract_id gives an empty plan": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// read: the import and the plan-only step
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(2)
				// delete: ImportStatePersist leaves the certificate in state
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					// Import must be the first step: importing into a working dir that already manages the
					// address fails with "Resource already managed by Terraform".
					Config:       testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					ResourceName: resourceAddress,
					ImportState:  true,
					// Spaces around the separator are trimmed.
					ImportStateId:      "cert-uuid-1, C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck:   checkCACertificateImport(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					PlanOnly: true,
				},
			},
		},
		"import - config cert differing only in whitespace is saved without calling the API": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// read: the import and the second step's two refreshes
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(3)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResCACertificate/update_cert_whitespace.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "cert-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck:   checkCACertificateImport(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/update_cert_whitespace.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
						},
					},
					Check: checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert+"\n").Build(),
				},
			},
		},
		"import - config with a password is saved without calling the API": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// read: the import and the second step's two refreshes
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(3)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_with_password.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "cert-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck:   checkCACertificateImport(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_with_password.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
						},
					},
					Check: checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).
						CheckEqual("password", "s3cr3t").
						Build(),
				},
			},
		},
		"delete - certificate already gone counts as deleted": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(2)
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID,
					caCertificateAPIError(eaa.ErrDeleteCertificate, http.StatusNotFound, "Not Found", "")).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
			},
		},
		"error - contract_id is required": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCACertificate/missing_contract.tf"),
					ExpectError: tst.ErrPattern(`(?s)Missing required argument.*The argument "contract_id" is required, but no definition was found`),
				},
			},
		},
		"error - empty contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCACertificate/empty_contract.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value Length.*Attribute contract_id string length must be at least 1, got: 0`),
				},
			},
		},
		"error - whitespace-only contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCACertificate/blank_contract.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value Match.*Attribute contract_id must not be blank`),
				},
			},
		},
		"error - name is required": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCACertificate/missing_name.tf"),
					ExpectError: tst.ErrPattern(`(?s)Missing required argument.*The argument "name" is required, but no definition was found`),
				},
			},
		},
		"error - empty name is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCACertificate/empty_name.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value Length.*Attribute name string length must be at least 1, got: 0`),
				},
			},
		},
		"error - whitespace-only name is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCACertificate/blank_name.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value Match.*Attribute name must not be blank`),
				},
			},
		},
		"error - cert is required": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResCACertificate/missing_cert.tf"),
					ExpectError: tst.ErrPattern(`(?s)Missing required argument.*The argument "cert" is required, but no definition was found`),
				},
			},
		},
		"error - non-PEM cert is rejected": {
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/invalid_cert.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Certificate.*` + regexp.QuoteMeta(
						`certificate content must be PEM-encoded (-----BEGIN CERTIFICATE-----); binary formats such as DER, PKCS12, and PFX are not supported`)),
				},
			},
		},
		"error - PEM that is not a certificate is rejected": {
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/unsupported_pem.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Certificate.*` + regexp.QuoteMeta(
						`unsupported PEM type; only -----BEGIN CERTIFICATE----- is accepted`)),
				},
			},
		},
		"error - cert without END line is rejected": {
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/missing_end_cert.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Certificate.*` + regexp.QuoteMeta(
						`certificate content must end with -----END CERTIFICATE-----`)),
				},
			},
		},
		"error - create fails": {
			init: func(m *eaa.Mock) {
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, nil,
					caCertificateAPIError(eaa.ErrCreateCertificate, http.StatusBadRequest, "Bad Request", "Certificate already exists.")).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to create CA certificate.*` + regexp.QuoteMeta(
						`Failed to create CA certificate "ca-cert-1" for contract "C-0N7RAC7": create certificate failed: Title: Bad Request; Type: ; Detail: Certificate already exists.`)),
				},
			},
		},
		"error - read after create fails and taints the certificate": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Times(2)
				// read
				mockGetCACertificate(m, "cert-uuid-1", testContractID, nil,
					caCertificateAPIError(eaa.ErrGetCertificate, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// read: the second step's first refresh, the replacement's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(3)
				// delete: the tainted certificate is replaced, then destroyed at the end of the test
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Times(2)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to read CA certificate.*` + regexp.QuoteMeta(
						`CA certificate "cert-uuid-1" was created for contract "C-0N7RAC7", but reading it back failed: get certificate failed: Title: Internal Server Error; Type: ; Detail: boom. It is marked as tainted and will be replaced on the next apply.`)),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionDestroyBeforeCreate),
						},
					},
					Check: checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
			},
		},
		"error - certificate that is not a CA certificate is rejected": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				appCert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				appCert.CertType = eaa.CertTypeAppInt
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read
				mockGetCACertificate(m, "cert-uuid-1", testContractID, appCert, nil).Once()
				// delete: the tainted certificate is destroyed at the end of the test
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to read CA certificate.*` + regexp.QuoteMeta(
						`CA certificate "cert-uuid-1" was created for contract "C-0N7RAC7", but reading it back failed: not a CA certificate: certificate "cert-uuid-1" has cert_type=1, expected=6. It is marked as tainted and will be replaced on the next apply.`)),
				},
			},
		},
		"error - refresh fails and keeps the certificate in state": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(2)
				// read: the refresh step fails with a non-404 error
				mockGetCACertificate(m, "cert-uuid-1", testContractID, nil,
					caCertificateAPIError(eaa.ErrGetCertificate, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// delete: the certificate is still in state at the end of the test
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					RefreshState: true,
					ExpectError: tst.ErrPattern(`(?s)Unable to read CA certificate.*` + regexp.QuoteMeta(
						`Failed to read CA certificate "cert-uuid-1" for contract "C-0N7RAC7": get certificate failed: Title: Internal Server Error; Type: ; Detail: boom`)),
				},
			},
		},
		"error - name-only update is rejected by the API": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(3)
				// update: the API's duplicate check does not exclude the certificate being updated
				mockUpdateCACertificate(m, "cert-uuid-1", testContractID, "ca-cert-2", testCACert, nil,
					caCertificateAPIError(eaa.ErrUpdateCertificate, http.StatusBadRequest, "Bad Request", "Certificate already exists.")).Once()
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/update_name_only.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to update CA certificate.*` + regexp.QuoteMeta(
						`Failed to update CA certificate "cert-uuid-1" for contract "C-0N7RAC7": update certificate failed: Title: Bad Request; Type: ; Detail: Certificate already exists.`)),
				},
			},
		},
		"error - read after update fails": {
			init: func(m *eaa.Mock) {
				before := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				after := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-2", testCACertUpdated)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockGetCACertificate(m, "cert-uuid-1", testContractID, before, nil).Times(3)
				// update
				mockUpdateCACertificate(m, "cert-uuid-1", testContractID, "ca-cert-2", testCACertUpdated, after, nil).Once()
				// read
				mockGetCACertificate(m, "cert-uuid-1", testContractID, nil,
					caCertificateAPIError(eaa.ErrGetCertificate, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// delete
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/update.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to read CA certificate.*` + regexp.QuoteMeta(
						`CA certificate "cert-uuid-1" for contract "C-0N7RAC7" was updated, but reading it back failed: get certificate failed: Title: Internal Server Error; Type: ; Detail: boom. The next plan may show the same change again.`)),
				},
			},
		},
		"error - delete fails": {
			init: func(m *eaa.Mock) {
				cert := newCACertificateResponse(t, "cert-uuid-1", "ca-cert-1", testCACert)
				// create
				mockCreateCACertificate(m, testContractID, "ca-cert-1", testCACert, cert, nil).Once()
				// read: create's final read, the refresh after apply and the destroy step's refresh
				mockGetCACertificate(m, "cert-uuid-1", testContractID, cert, nil).Times(3)
				// delete: the destroy step fails, the end-of-test destroy succeeds
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID,
					caCertificateAPIError(eaa.ErrDeleteCertificate, http.StatusBadRequest, "Bad Request",
						"Delete action not allowed - This cert is presently associated with an application, directory or an identity provider.")).Once()
				mockDeleteCACertificate(m, "cert-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Check:  checkCACertificate(testContractID, "cert-uuid-1", "ca-cert-1", testCACert).Build(),
				},
				{
					Config:  testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					Destroy: true,
					ExpectError: tst.ErrPattern(`(?s)Unable to delete CA certificate.*` + regexp.QuoteMeta(
						`Failed to delete CA certificate "cert-uuid-1" for contract "C-0N7RAC7": delete certificate failed: Title: Bad Request; Type: ; Detail: Delete action not allowed - This cert is presently associated with an application, directory or an identity provider.`)),
				},
			},
		},
		"error - import ID without contract_id is rejected": {
			steps: []resource.TestStep{
				{
					// ImportState rejects the ID before calling the API, so nothing needs to be mocked.
					Config:        testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					ResourceName:  resourceAddress,
					ImportState:   true,
					ImportStateId: "cert-uuid-1",
					ExpectError: tst.ErrPattern(`(?s)Incorrect Import ID.*` + regexp.QuoteMeta(
						`invalid number of importID parts: 1; you need to provide an importID in the format 'uuid_url,contract_id'`)),
				},
			},
		},
		"error - import of a certificate that is not a CA certificate is rejected": {
			init: func(m *eaa.Mock) {
				appCert := newCACertificateResponse(t, "cert-uuid-1", "app-cert-1", testCACert)
				appCert.CertType = eaa.CertTypeAppInt
				// read
				mockGetCACertificate(m, "cert-uuid-1", testContractID, appCert, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:        testutils.LoadFixtureString(t, "testdata/TestResCACertificate/create_minimal.tf"),
					ResourceName:  resourceAddress,
					ImportState:   true,
					ImportStateId: "cert-uuid-1,C-0N7RAC7",
					ExpectError: tst.ErrPattern(`(?s)Unable to read CA certificate.*` + regexp.QuoteMeta(
						`Failed to read CA certificate "cert-uuid-1" for contract "C-0N7RAC7": not a CA certificate: certificate "cert-uuid-1" has cert_type=1, expected=6`)),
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

func TestPEMCertificateValidator(t *testing.T) {
	t.Parallel()

	const notPEM = "certificate content must be PEM-encoded (-----BEGIN CERTIFICATE-----); binary formats such as DER, PKCS12, and PFX are not supported"

	tests := map[string]struct {
		value         types.String
		expectedError string
	}{
		"certificate": {
			value: types.StringValue("-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n"),
		},
		"certificate with surrounding whitespace": {
			value: types.StringValue("\n   -----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n  "),
		},
		"certificate chain": {
			value: types.StringValue("-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n-----BEGIN CERTIFICATE-----\nMIIC\n-----END CERTIFICATE-----\n"),
		},
		"certificate without END line": {
			value:         types.StringValue("-----BEGIN CERTIFICATE-----\nMIIB\n"),
			expectedError: "certificate content must end with -----END CERTIFICATE-----",
		},
		"certificate ending with another PEM type": {
			value:         types.StringValue("-----BEGIN CERTIFICATE-----\nMIIB\n-----END PRIVATE KEY-----\n"),
			expectedError: "certificate content must end with -----END CERTIFICATE-----",
		},
		"null value is skipped": {
			value: types.StringNull(),
		},
		"unknown value is skipped": {
			value: types.StringUnknown(),
		},
		"other PEM type": {
			value:         types.StringValue("-----BEGIN PRIVATE KEY-----\nMIIB\n-----END PRIVATE KEY-----\n"),
			expectedError: "unsupported PEM type; only -----BEGIN CERTIFICATE----- is accepted",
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

			req := validator.StringRequest{Path: path.Root("cert"), ConfigValue: tc.value}
			resp := &validator.StringResponse{}
			pemCertificateValidator{}.ValidateString(context.Background(), req, resp)

			if tc.expectedError == "" {
				assert.False(t, resp.Diagnostics.HasError(), "unexpected diagnostics: %v", resp.Diagnostics)
				return
			}
			assert.Equal(t, 1, resp.Diagnostics.ErrorsCount())
			assert.Equal(t, "Invalid Certificate", resp.Diagnostics.Errors()[0].Summary())
			assert.Equal(t, tc.expectedError, resp.Diagnostics.Errors()[0].Detail())
		})
	}
}

func TestCACertificatePasswordIsDeprecated(t *testing.T) {
	t.Parallel()

	resp := &fwresource.SchemaResponse{}
	NewCACertificateResource().Schema(context.Background(), fwresource.SchemaRequest{}, resp)

	assert.Equal(t,
		"The password attribute has no effect on CA certificates and will be removed in a future release. Remove it from your configuration.",
		resp.Schema.Attributes["password"].GetDeprecationMessage())
}
