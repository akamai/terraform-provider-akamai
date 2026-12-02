package cloudaccess

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/cloudaccess"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/ptr"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestDataKeyVersionAssociations(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		configPath string
		init       func(*cloudaccess.Mock)
		check      resource.TestCheckFunc
		error      *regexp.Regexp
	}{
		"happy path - properties and environments": {
			configPath: "testdata/TestDataKeyVersionAssociations/default.tf",
			init: func(m *cloudaccess.Mock) {
				m.On("GetAccessKeyVersionAssociations", testutils.MockContext, cloudaccess.GetAccessKeyVersionAssociationsRequest{
					AccessKeyUID: int64(123),
					Version:      int64(1),
				}).Return(&cloudaccess.GetAccessKeyVersionAssociationsResponse{
					AccessKeyUID: 123,
					Version:      1,
					Associations: []cloudaccess.UsageAssociations{
						{
							Properties: []cloudaccess.AssociatedProperty{
								{
									PropertyID:        "prp_1",
									PropertyName:      "my-property",
									StagingVersion:    ptr.To(int64(2)),
									ProductionVersion: ptr.To(int64(3)),
								},
							},
							Environments: []cloudaccess.AssociatedEnvironment{
								{
									WorkspaceName:          "ws-1",
									WorkspaceDisplayName:   "Workspace One",
									EnvironmentName:        "env-1",
									EnvironmentDisplayName: "Environment One",
									StagingVersion:         ptr.To(int64(4)),
									ProductionVersion:      ptr.To(int64(5)),
								},
							},
						},
					},
				}, nil)
			},
			check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "access_key_uid", "123"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "version", "1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.#", "1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.properties.#", "1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.properties.0.property_id", "prp_1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.properties.0.property_name", "my-property"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.properties.0.staging_version", "2"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.properties.0.production_version", "3"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.#", "1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.0.workspace_name", "ws-1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.0.workspace_display_name", "Workspace One"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.0.environment_name", "env-1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.0.environment_display_name", "Environment One"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.0.staging_version", "4"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.0.production_version", "5"),
			),
		},
		"happy path - nil staging and production versions": {
			configPath: "testdata/TestDataKeyVersionAssociations/default.tf",
			init: func(m *cloudaccess.Mock) {
				m.On("GetAccessKeyVersionAssociations", testutils.MockContext, cloudaccess.GetAccessKeyVersionAssociationsRequest{
					AccessKeyUID: int64(123),
					Version:      int64(1),
				}).Return(&cloudaccess.GetAccessKeyVersionAssociationsResponse{
					AccessKeyUID: 123,
					Version:      1,
					Associations: []cloudaccess.UsageAssociations{
						{
							Properties: []cloudaccess.AssociatedProperty{
								{
									PropertyID:        "prp_1",
									PropertyName:      "my-property",
									StagingVersion:    nil,
									ProductionVersion: nil,
								},
							},
							Environments: []cloudaccess.AssociatedEnvironment{
								{
									WorkspaceName:          "ws-1",
									WorkspaceDisplayName:   "Workspace One",
									EnvironmentName:        "env-1",
									EnvironmentDisplayName: "Environment One",
									StagingVersion:         nil,
									ProductionVersion:      nil,
								},
							},
						},
					},
				}, nil)
			},
			check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.#", "1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.properties.#", "1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.properties.0.property_id", "prp_1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.properties.0.property_name", "my-property"),
				resource.TestCheckNoResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.properties.0.staging_version"),
				resource.TestCheckNoResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.properties.0.production_version"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.#", "1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.0.workspace_name", "ws-1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.0.workspace_display_name", "Workspace One"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.0.environment_name", "env-1"),
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.0.environment_display_name", "Environment One"),
				resource.TestCheckNoResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.0.staging_version"),
				resource.TestCheckNoResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.0.environments.0.production_version"),
			),
		},
		"happy path - no associations": {
			configPath: "testdata/TestDataKeyVersionAssociations/default.tf",
			init: func(m *cloudaccess.Mock) {
				m.On("GetAccessKeyVersionAssociations", testutils.MockContext, cloudaccess.GetAccessKeyVersionAssociationsRequest{
					AccessKeyUID: int64(123),
					Version:      int64(1),
				}).Return(&cloudaccess.GetAccessKeyVersionAssociationsResponse{
					AccessKeyUID: 123,
					Version:      1,
					Associations: []cloudaccess.UsageAssociations{},
				}, nil)
			},
			check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.akamai_cloudaccess_key_version_associations.test", "associations.#", "0"),
			),
		},
		"API error": {
			configPath: "testdata/TestDataKeyVersionAssociations/default.tf",
			init: func(m *cloudaccess.Mock) {
				m.On("GetAccessKeyVersionAssociations", testutils.MockContext, cloudaccess.GetAccessKeyVersionAssociationsRequest{
					AccessKeyUID: int64(123),
					Version:      int64(1),
				}).Return(nil, fmt.Errorf("API error"))
			},
			error: regexp.MustCompile(`API error`),
		},
		"invalid config - missing access_key_uid": {
			configPath: "testdata/TestDataKeyVersionAssociations/missing_uid.tf",
			error:      regexp.MustCompile(`The argument "access_key_uid" is required`),
		},
		"invalid config - missing version": {
			configPath: "testdata/TestDataKeyVersionAssociations/missing_version.tf",
			error:      regexp.MustCompile(`The argument "version" is required`),
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			if test.init != nil {
				test.init(client.CloudAccess)
			}

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, NewSubprovider()),
				IsUnitTest:               true,
				Steps: []resource.TestStep{
					{
						Config:      testutils.LoadFixtureString(t, test.configPath),
						Check:       test.check,
						ExpectError: test.error,
					},
				},
			})
			client.CloudAccess.AssertExpectations(t)
		})
	}
}
