package eaa

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	tst "github.com/akamai/terraform-provider-akamai/v12/internal/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/mock"
)

// mockGetApplication mocks a single application lookup.
func mockGetApplication(m *eaa.Mock, appUUIDURL, contractID string, response *eaa.ApplicationResponse, err error) *mock.Call {
	return m.On("GetApplication", testutils.MockContext, eaa.GetApplicationRequest{
		AppUUIDURL: appUUIDURL,
		ContractID: contractID,
	}).Return(response, err)
}

func TestDataTLSCipherSuites(t *testing.T) {
	t.Parallel()

	const testContractID = "C-0N7RAC7"

	tests := map[string]struct {
		init  func(*eaa.Mock)
		steps []resource.TestStep
	}{
		"happy path - sorted suites with a default": {
			init: func(m *eaa.Mock) {
				// read
				mockGetApplication(m, "app-123", testContractID, &eaa.ApplicationResponse{
					TLSCipherSuite: map[string]eaa.TLSCipherSuite{
						"CBC_VULNERABLE_CIPHERS": {
							SSLCipher:    "DHE-RSA-AES256-GCM-SHA384:ECDHE-ECDSA-AES256-SHA384:!RC4:!aNULL;",
							SSLProtocols: "TLSV1.1 TLSV1.2;",
							WeakCipher:   true,
						},
						"TLS Suite 2020": {
							SSLCipher:    "ECDHE-RSA-AES256-GCM-SHA384:ECDHE-RSA-AES128-GCM-SHA256:!RC4:!aNULL;",
							SSLProtocols: "TLSv1.2;",
						},
						"TLS13-TLS12-Strong-Ciphers": {
							Default:      true,
							Selected:     true,
							SSLCipher:    "TLS_AES_256_GCM_SHA384:TLS_CHACHA20_POLY1305_SHA256:TLS_AES_128_GCM_SHA256:!RC4:!aNULL;",
							SSLProtocols: "TLSv1.3 TLSv1.2;",
						},
						"suite-latest": {
							SSLCipher:    "ECDHE-RSA-AES128-GCM-SHA256:ECDHE-ECDSA-AES128-GCM-SHA256:HIGH:!RC4:!aNULL;",
							SSLProtocols: "TLSv1.2;",
						},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataTLSCipherSuites/data_tls_cipher_suites.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_tls_cipher_suites.test").
						CheckEqual("app_uuid_url", "app-123").
						CheckEqual("contract_id", testContractID).
						CheckEqual("default_suite_name", "TLS13-TLS12-Strong-Ciphers").
						CheckEqual("cipher_suites.#", "4").
						// Suites are sorted by name, so the byte ordering of the mixed
						// casing and separators above is what pins these indices.
						CheckEqualBatch("cipher_suites.0.", test.AttributeBatch{
							"name":          "CBC_VULNERABLE_CIPHERS",
							"default":       "false",
							"selected":      "false",
							"ssl_cipher":    "DHE-RSA-AES256-GCM-SHA384:ECDHE-ECDSA-AES256-SHA384:!RC4:!aNULL;",
							"ssl_protocols": "TLSV1.1 TLSV1.2;",
							"weak_cipher":   "true",
						}).
						CheckEqualBatch("cipher_suites.1.", test.AttributeBatch{
							"name":          "TLS Suite 2020",
							"default":       "false",
							"selected":      "false",
							"ssl_cipher":    "ECDHE-RSA-AES256-GCM-SHA384:ECDHE-RSA-AES128-GCM-SHA256:!RC4:!aNULL;",
							"ssl_protocols": "TLSv1.2;",
							"weak_cipher":   "false",
						}).
						CheckEqualBatch("cipher_suites.2.", test.AttributeBatch{
							"name":          "TLS13-TLS12-Strong-Ciphers",
							"default":       "true",
							"selected":      "true",
							"ssl_cipher":    "TLS_AES_256_GCM_SHA384:TLS_CHACHA20_POLY1305_SHA256:TLS_AES_128_GCM_SHA256:!RC4:!aNULL;",
							"ssl_protocols": "TLSv1.3 TLSv1.2;",
							"weak_cipher":   "false",
						}).
						CheckEqualBatch("cipher_suites.3.", test.AttributeBatch{
							"name":          "suite-latest",
							"default":       "false",
							"selected":      "false",
							"ssl_cipher":    "ECDHE-RSA-AES128-GCM-SHA256:ECDHE-ECDSA-AES128-GCM-SHA256:HIGH:!RC4:!aNULL;",
							"ssl_protocols": "TLSv1.2;",
							"weak_cipher":   "false",
						}).
						CheckEqualBatch("cipher_suite_names.", test.AttributeBatch{
							"#": "4",
							"0": "CBC_VULNERABLE_CIPHERS",
							"1": "TLS Suite 2020",
							"2": "TLS13-TLS12-Strong-Ciphers",
							"3": "suite-latest",
						}).
						Build(),
				},
			},
		},
		"happy path - no default suite leaves default_suite_name null": {
			init: func(m *eaa.Mock) {
				// read
				mockGetApplication(m, "app-123", testContractID, &eaa.ApplicationResponse{
					TLSCipherSuite: map[string]eaa.TLSCipherSuite{
						"TLS_AES_128": {
							Selected:     true,
							SSLCipher:    "AES128-GCM-SHA256",
							SSLProtocols: "TLSv1.2",
						},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataTLSCipherSuites/data_tls_cipher_suites.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_tls_cipher_suites.test").
						CheckMissing("default_suite_name").
						CheckEqual("cipher_suites.#", "1").
						CheckEqual("cipher_suites.0.name", "TLS_AES_128").
						CheckEqual("cipher_suites.0.default", "false").
						CheckEqual("cipher_suite_names.#", "1").
						CheckEqual("cipher_suite_names.0", "TLS_AES_128").
						Build(),
				},
			},
		},
		"happy path - no cipher suites returned yields empty lists": {
			init: func(m *eaa.Mock) {
				// read
				mockGetApplication(m, "app-123", testContractID, &eaa.ApplicationResponse{
					TLSCipherSuite: map[string]eaa.TLSCipherSuite{},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataTLSCipherSuites/data_tls_cipher_suites.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_tls_cipher_suites.test").
						CheckMissing("default_suite_name").
						CheckEqual("cipher_suites.#", "0").
						CheckEqual("cipher_suite_names.#", "0").
						Build(),
				},
			},
		},
		"happy path - a nil suite map yields empty lists, not null": {
			init: func(m *eaa.Mock) {
				// read
				mockGetApplication(m, "app-123", testContractID, &eaa.ApplicationResponse{}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataTLSCipherSuites/data_tls_cipher_suites.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_tls_cipher_suites.test").
						CheckMissing("default_suite_name").
						CheckEqual("cipher_suites.#", "0").
						CheckEqual("cipher_suite_names.#", "0").
						Build(),
				},
			},
		},
		"error - GetApplication API failure names the application": {
			init: func(m *eaa.Mock) {
				// read
				mockGetApplication(m, "app-123", testContractID, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrGetApplication, errors.New("internal server error"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataTLSCipherSuites/data_tls_cipher_suites.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to get TLS cipher suites.*` +
						regexp.QuoteMeta(`Failed to retrieve TLS cipher suites for application "app-123" (contract "C-0N7RAC7"): get application failed: request failed: internal server error`)),
				},
			},
		},
		"error - application does not exist": {
			init: func(m *eaa.Mock) {
				// read
				mockGetApplication(m, "app-123", testContractID, nil, fmt.Errorf("%w: %w", eaa.ErrGetApplication, &eaa.Error{
					StatusCode: http.StatusNotFound,
					Title:      "Not Found",
					Detail:     "application not found",
				})).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataTLSCipherSuites/data_tls_cipher_suites.tf"),
					ExpectError: tst.ErrPattern(`(?s)Application Not Found.*` +
						regexp.QuoteMeta(`No EAA application with uuid "app-123" exists under contract "C-0N7RAC7".`)),
				},
			},
		},
		"error - app_uuid_url is required": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataTLSCipherSuites/data_tls_cipher_suites_missing_app.tf"),
					ExpectError: regexp.MustCompile(`The argument "app_uuid_url" is required, but no definition was found`),
				},
			},
		},
		"error - empty app_uuid_url is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataTLSCipherSuites/data_tls_cipher_suites_empty_app.tf"),
					ExpectError: regexp.MustCompile(`Attribute app_uuid_url string length must be at least 1, got: 0`),
				},
			},
		},
		"error - whitespace-only app_uuid_url is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataTLSCipherSuites/data_tls_cipher_suites_blank_app.tf"),
					ExpectError: regexp.MustCompile(`Attribute app_uuid_url must not be blank`),
				},
			},
		},
		"error - contract_id is required": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataTLSCipherSuites/data_tls_cipher_suites_missing_contract.tf"),
					ExpectError: regexp.MustCompile(`The argument "contract_id" is required, but no definition was found`),
				},
			},
		},
		"error - empty contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataTLSCipherSuites/data_tls_cipher_suites_empty_contract.tf"),
					ExpectError: regexp.MustCompile(`Attribute contract_id string length must be at least 1, got: 0`),
				},
			},
		},
		"error - whitespace-only contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataTLSCipherSuites/data_tls_cipher_suites_blank_contract.tf"),
					ExpectError: regexp.MustCompile(`Attribute contract_id must not be blank`),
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
