package mtlskeystore

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/mtlskeystore"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/ptr"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	intTest "github.com/akamai/terraform-provider-akamai/v12/internal/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestClientCertificatesDataSource(t *testing.T) {
	t.Parallel()
	commonStateChecker := test.NewStateChecker("data.akamai_mtlskeystore_client_certificates.client_certificates").
		CheckEqual("certificates.0.associations_count", "10").
		CheckEqual("certificates.0.certificate_id", "1").
		CheckEqual("certificates.0.certificate_name", "testName").
		CheckEqual("certificates.0.created_by", "testUser").
		CheckEqual("certificates.0.created_date", "2001-01-01T01:11:11Z").
		CheckEqual("certificates.0.geography", "CORE").
		CheckEqual("certificates.0.key_algorithm", "RSA").
		CheckEqual("certificates.0.signer", "AKAMAI").
		CheckEqual("certificates.0.subject", "/CN=clientauth_example_com_SSL_2024/O=Akamai Technologies Inc./OU=Media/C=US/").
		CheckEqual("certificates.0.secure_network", "STANDARD_TLS").
		CheckEqual("certificates.0.notification_emails.0", "test@example.com").
		CheckEqual("certificates.0.notification_emails.1", "test1@example.com").
		CheckEqual("certificates.0.properties_count", "8").
		CheckEqual("certificates.0.versions.0.associations_count", "3").
		CheckEqual("certificates.0.versions.0.expiry_date", "2001-02-01T01:11:11Z").
		CheckEqual("certificates.0.versions.0.properties_count", "2").
		CheckEqual("certificates.0.versions.0.version", "1").
		CheckEqual("certificates.1.associations_count", "12").
		CheckEqual("certificates.1.certificate_id", "2").
		CheckEqual("certificates.1.certificate_name", "testName2").
		CheckEqual("certificates.1.created_by", "testUser2").
		CheckEqual("certificates.1.created_date", "2001-01-01T01:11:11Z").
		CheckEqual("certificates.1.geography", "CHINA_AND_CORE").
		CheckEqual("certificates.1.key_algorithm", "ECDSA").
		CheckEqual("certificates.1.signer", "THIRD_PARTY").
		CheckEqual("certificates.1.subject", "/CN=clientauth_example_com_SSL_2025/O=Akamai Technologies Inc./OU=Media/C=CN/").
		CheckEqual("certificates.1.secure_network", "ENHANCED_TLS").
		CheckEqual("certificates.1.notification_emails.0", "test2@example.com").
		CheckEqual("certificates.1.notification_emails.1", "test21@example.com").
		CheckEqual("certificates.1.properties_count", "9").
		CheckEqual("certificates.1.versions.0.associations_count", "7").
		CheckEqual("certificates.1.versions.0.expiry_date", "2001-03-01T01:11:11Z").
		CheckEqual("certificates.1.versions.0.properties_count", "5").
		CheckEqual("certificates.1.versions.0.version", "2")

	commonListClientCertificatesResponse := &mtlskeystore.ListClientCertificatesResponse{
		Certificates: []mtlskeystore.ListClientCertificatesResponseItem{
			{
				Certificate: mtlskeystore.Certificate{
					CertificateID:      1,
					CertificateName:    "testName",
					CreatedBy:          "testUser",
					CreatedDate:        intTest.NewTimeFromString(t, "2001-01-01T01:11:11Z"),
					Geography:          "CORE",
					KeyAlgorithm:       "RSA",
					Signer:             "AKAMAI",
					Subject:            "/CN=clientauth_example_com_SSL_2024/O=Akamai Technologies Inc./OU=Media/C=US/",
					SecureNetwork:      "STANDARD_TLS",
					NotificationEmails: []string{"test@example.com", "test1@example.com"},
				},
				AssociationsCount: 10,
				PropertiesCount:   8,
				Versions: []mtlskeystore.ClientCertificateVersionSummary{
					{
						AssociationsCount: 3,
						ExpiryDate:        ptr.To(intTest.NewTimeFromString(t, "2001-02-01T01:11:11Z")),
						PropertiesCount:   2,
						Version:           1,
					},
				},
			},
			{
				Certificate: mtlskeystore.Certificate{
					CertificateID:      2,
					CertificateName:    "testName2",
					CreatedBy:          "testUser2",
					CreatedDate:        intTest.NewTimeFromString(t, "2001-01-01T01:11:11Z"),
					Geography:          "CHINA_AND_CORE",
					KeyAlgorithm:       "ECDSA",
					Signer:             "THIRD_PARTY",
					Subject:            "/CN=clientauth_example_com_SSL_2025/O=Akamai Technologies Inc./OU=Media/C=CN/",
					SecureNetwork:      "ENHANCED_TLS",
					NotificationEmails: []string{"test2@example.com", "test21@example.com"},
				},
				AssociationsCount: 12,
				PropertiesCount:   9,
				Versions: []mtlskeystore.ClientCertificateVersionSummary{
					{
						AssociationsCount: 7,
						ExpiryDate:        ptr.To(intTest.NewTimeFromString(t, "2001-03-01T01:11:11Z")),
						PropertiesCount:   5,
						Version:           2,
					},
				},
			},
		},
	}
	tests := map[string]struct {
		init  func(*mtlskeystore.Mock)
		steps []resource.TestStep
		error *regexp.Regexp
	}{
		"happy path": {
			init: func(m *mtlskeystore.Mock) {
				mockListClientCertificates(m, commonListClientCertificatesResponse, false)
			},
			steps: []resource.TestStep{
				{
					Config: `provider "akamai" {
  								edgerc = "../../common/testutils/edgerc"
							}

							data "akamai_mtlskeystore_client_certificates" "client_certificates" {
							}`,
					Check: commonStateChecker.Build(),
				},
			},
		},
		"error API response": {
			init: func(m *mtlskeystore.Mock) {
				mockListClientCertificates(m, &mtlskeystore.ListClientCertificatesResponse{}, true)
			},
			steps: []resource.TestStep{
				{
					Config: `provider "akamai" {
  								edgerc = "../../common/testutils/edgerc"
							}

							data "akamai_mtlskeystore_client_certificates" "client_certificates" {
							}`,
					ExpectError: regexp.MustCompile("oops"),
				},
			},
		},
		"error - empty list of client certificates": {
			init: func(m *mtlskeystore.Mock) {
				m.On("ListClientCertificates", testutils.MockContext, mtlskeystore.ListClientCertificatesRequest{IncludeVersions: true}).Return(nil, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: `provider "akamai" {
  								edgerc = "../../common/testutils/edgerc"
							}

							data "akamai_mtlskeystore_client_certificates" "client_certificates" {
							}`,
					ExpectError: regexp.MustCompile("No Client Certificates"),
				},
			},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			if test.init != nil {
				test.init(client.MTLSKeystore)
			}

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, NewSubprovider()),
				IsUnitTest:               true,
				Steps:                    test.steps,
			})

			client.MTLSKeystore.AssertExpectations(t)
		})

	}

}

func mockListClientCertificates(m *mtlskeystore.Mock, clientCertificates *mtlskeystore.ListClientCertificatesResponse, throwsError bool) {
	if throwsError {
		m.On("ListClientCertificates", testutils.MockContext, mtlskeystore.ListClientCertificatesRequest{IncludeVersions: true}).Return(nil, fmt.Errorf("oops")).Once()
		return
	}
	m.On("ListClientCertificates", testutils.MockContext, mtlskeystore.ListClientCertificatesRequest{IncludeVersions: true}).Return(clientCertificates, nil).Times(3)
}
