package edgeworkers

import (
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/edgeworkers"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/ptr"
	"github.com/akamai/terraform-provider-akamai/v11/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/mock"
)

func TestDataEdgeworkersEnvironments(t *testing.T) {
	t.Parallel()

	prodVersion := int64(3)
	stagingVersion := int64(10)
	devTestVersion := int64(2)

	prodVersionLink := "/delivery-manager/v1/workspaces/my-site-ws-5678/environments/my-prod-env-1223434/versions/3/generated-rule-tree"
	stagingVersionLink := "/delivery-manager/v1/workspaces/my-site-ws-5678/environments/my-prod-env-1223434/versions/10/generated-rule-tree"
	devTestVersionLink := "/delivery-manager/v1/workspaces/my-site-ws-5678/environments/my-dev-env-777/versions/2/generated-rule-tree"

	baseResponse := &edgeworkers.ListEnvironmentsResponse{
		LimitedAccessToEnvironments: false,
		Environments: []edgeworkers.Environment{
			{
				EnvironmentName:        "my-prod-env-1223434",
				EnvironmentDisplayName: "my-prod-env",
				ProfileType:            "Production",
				WorkspaceName:          "my-site-ws-5678",
				WorkspaceDisplayName:   "my-site-ws",
				LatestVersion:          11,
				StagingVersion:         ptr.To(stagingVersion),
				StagingVersionLink:     ptr.To(stagingVersionLink),
				ProductionVersion:      ptr.To(prodVersion),
				ProductionVersionLink:  ptr.To(prodVersionLink),
			},
			{
				EnvironmentName:        "my-dev-env-777",
				EnvironmentDisplayName: "my-dev-env",
				ProfileType:            "Dev-test",
				WorkspaceName:          "my-site-ws-5678",
				WorkspaceDisplayName:   "my-site-ws",
				LatestVersion:          3,
				DevTestVersion:         ptr.To(devTestVersion),
				DevTestVersionLink:     ptr.To(devTestVersionLink),
			},
		},
	}

	baseChecker := test.NewStateChecker("data.akamai_edgeworkers_environments.test").
		CheckEqual("edgeworker_id", "123").
		CheckEqual("limited_access_to_environments", "false").
		CheckEqual("environments.#", "2").
		CheckEqual("environments.0.environment_name", "my-prod-env-1223434").
		CheckEqual("environments.0.environment_display_name", "my-prod-env").
		CheckEqual("environments.0.profile_type", "Production").
		CheckEqual("environments.0.workspace_name", "my-site-ws-5678").
		CheckEqual("environments.0.workspace_display_name", "my-site-ws").
		CheckEqual("environments.0.latest_version", "11").
		CheckEqual("environments.0.staging_version", "10").
		CheckEqual("environments.0.staging_version_link", stagingVersionLink).
		CheckEqual("environments.0.production_version", "3").
		CheckEqual("environments.0.production_version_link", prodVersionLink).
		CheckMissing("environments.0.dev_test_version").
		CheckMissing("environments.0.dev_test_version_link").
		CheckEqual("environments.1.environment_name", "my-dev-env-777").
		CheckEqual("environments.1.environment_display_name", "my-dev-env").
		CheckEqual("environments.1.profile_type", "Dev-test").
		CheckEqual("environments.1.workspace_name", "my-site-ws-5678").
		CheckEqual("environments.1.workspace_display_name", "my-site-ws").
		CheckEqual("environments.1.latest_version", "3").
		CheckMissing("environments.1.staging_version").
		CheckMissing("environments.1.staging_version_link").
		CheckMissing("environments.1.production_version").
		CheckMissing("environments.1.production_version_link").
		CheckEqual("environments.1.dev_test_version", "2").
		CheckEqual("environments.1.dev_test_version_link", devTestVersionLink)

	tests := map[string]struct {
		init  func(*edgeworkers.Mock)
		steps []resource.TestStep
	}{
		"read environments without active_only filter": {
			init: func(m *edgeworkers.Mock) {
				mockListEnvironments(m, edgeworkers.ListEnvironmentsRequest{
					EdgeWorkerID: 123,
					ActiveOnly:   false,
				}, baseResponse, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "./testdata/TestDataEdgeworkersEnvironments/basic.tf"),
					Check: baseChecker.
						CheckMissing("active_only").
						Build(),
				},
			},
		},
		"read environments with active_only=true": {
			init: func(m *edgeworkers.Mock) {
				mockListEnvironments(m, edgeworkers.ListEnvironmentsRequest{
					EdgeWorkerID: 123,
					ActiveOnly:   true,
				}, &edgeworkers.ListEnvironmentsResponse{
					LimitedAccessToEnvironments: true,
					Environments:                baseResponse.Environments[:1],
				}, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "./testdata/TestDataEdgeworkersEnvironments/active_only.tf"),
					Check: test.NewStateChecker("data.akamai_edgeworkers_environments.test").
						CheckEqual("edgeworker_id", "123").
						CheckEqual("active_only", "true").
						CheckEqual("limited_access_to_environments", "true").
						CheckEqual("environments.#", "1").
						CheckEqual("environments.0.environment_name", "my-prod-env-1223434").
						CheckEqual("environments.0.latest_version", "11").
						Build(),
				},
			},
		},
		"read environments - empty list": {
			init: func(m *edgeworkers.Mock) {
				mockListEnvironments(m, edgeworkers.ListEnvironmentsRequest{
					EdgeWorkerID: 123,
					ActiveOnly:   false,
				}, &edgeworkers.ListEnvironmentsResponse{
					LimitedAccessToEnvironments: false,
					Environments:                []edgeworkers.Environment{},
				}, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "./testdata/TestDataEdgeworkersEnvironments/basic.tf"),
					Check: test.NewStateChecker("data.akamai_edgeworkers_environments.test").
						CheckEqual("limited_access_to_environments", "false").
						CheckEqual("environments.#", "0").
						Build(),
				},
			},
		},
		"API error": {
			init: func(m *edgeworkers.Mock) {
				mockListEnvironments(m, edgeworkers.ListEnvironmentsRequest{
					EdgeWorkerID: 123,
					ActiveOnly:   false,
				}, nil, &edgeworkers.Error{
					Title:  "EdgeWorker not found",
					Status: 404,
				}).Once()
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "./testdata/TestDataEdgeworkersEnvironments/basic.tf"),
					ExpectError: regexp.MustCompile("Read Environments failed"),
				},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			if tc.init != nil {
				tc.init(client.EdgeWorkers)
			}

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, NewSubprovider()),
				IsUnitTest:               true,
				Steps:                    tc.steps,
			})

			client.EdgeWorkers.AssertExpectations(t)
		})
	}
}

func mockListEnvironments(m *edgeworkers.Mock, req edgeworkers.ListEnvironmentsRequest, resp *edgeworkers.ListEnvironmentsResponse, err error) *mock.Call {
	if err != nil {
		return m.On("ListEnvironments", testutils.MockContext, req).Return(nil, err).Once()
	}
	return m.On("ListEnvironments", testutils.MockContext, req).Return(resp, nil).Once()
}
