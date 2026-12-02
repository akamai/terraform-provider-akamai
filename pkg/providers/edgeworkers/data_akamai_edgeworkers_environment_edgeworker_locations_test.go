package edgeworkers

import (
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/edgeworkers"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/mock"
)

func TestDataEdgeworkersEnvironmentEdgeworkerLocations(t *testing.T) {
	t.Parallel()

	baseRequest := edgeworkers.ListEdgeWorkerLocationsForEnvironmentRequest{
		EdgeWorkerID:       123,
		WorkspaceName:      "my-site-ws-5678",
		EnvironmentName:    "my-prod-env-1223434",
		EnvironmentVersion: 10,
	}

	baseResponse := &edgeworkers.ListEdgeWorkerLocationsForEnvironmentResponse{
		Locations: []edgeworkers.EdgeWorkerLocation{
			{Location: "/rules/children/12/children/46/behaviors/0", ContinueOnError: false},
			{Location: "/rules/children/12/children/2/behaviors/1", ContinueOnError: false},
			{Location: "/rules/behaviors/3", ContinueOnError: true},
		},
	}

	baseChecker := test.NewStateChecker("data.akamai_edgeworkers_environment_edgeworker_locations.test").
		CheckEqual("edgeworker_id", "123").
		CheckEqual("workspace_name", "my-site-ws-5678").
		CheckEqual("environment_name", "my-prod-env-1223434").
		CheckEqual("environment_version", "10").
		CheckEqual("locations.#", "3").
		CheckEqual("locations.0.location", "/rules/children/12/children/46/behaviors/0").
		CheckEqual("locations.0.continue_on_error", "false").
		CheckEqual("locations.1.location", "/rules/children/12/children/2/behaviors/1").
		CheckEqual("locations.1.continue_on_error", "false").
		CheckEqual("locations.2.location", "/rules/behaviors/3").
		CheckEqual("locations.2.continue_on_error", "true")

	tests := map[string]struct {
		init  func(*edgeworkers.Mock)
		steps []resource.TestStep
	}{
		"read edgeworker locations in environment": {
			init: func(m *edgeworkers.Mock) {
				mockListEdgeWorkerLocationsForEnvironment(m, baseRequest, baseResponse, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "./testdata/TestDataEdgeworkersEnvironmentEdgeworkerLocations/basic.tf"),
					Check:  baseChecker.Build(),
				},
			},
		},
		"read edgeworker locations - empty list": {
			init: func(m *edgeworkers.Mock) {
				mockListEdgeWorkerLocationsForEnvironment(m, baseRequest, &edgeworkers.ListEdgeWorkerLocationsForEnvironmentResponse{
					Locations: []edgeworkers.EdgeWorkerLocation{},
				}, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "./testdata/TestDataEdgeworkersEnvironmentEdgeworkerLocations/basic.tf"),
					Check: test.NewStateChecker("data.akamai_edgeworkers_environment_edgeworker_locations.test").
						CheckEqual("locations.#", "0").
						Build(),
				},
			},
		},
		"API error": {
			init: func(m *edgeworkers.Mock) {
				mockListEdgeWorkerLocationsForEnvironment(m, baseRequest, nil, &edgeworkers.Error{
					Title:  "EdgeWorker not found",
					Status: 404,
				}).Once()
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "./testdata/TestDataEdgeworkersEnvironmentEdgeworkerLocations/basic.tf"),
					ExpectError: regexp.MustCompile("Read EdgeWorker Locations in Environment failed"),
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

func mockListEdgeWorkerLocationsForEnvironment(m *edgeworkers.Mock, req edgeworkers.ListEdgeWorkerLocationsForEnvironmentRequest, resp *edgeworkers.ListEdgeWorkerLocationsForEnvironmentResponse, err error) *mock.Call {
	if err != nil {
		return m.On("ListEdgeWorkerLocationsForEnvironment", testutils.MockContext, req).Return(nil, err).Once()
	}
	return m.On("ListEdgeWorkerLocationsForEnvironment", testutils.MockContext, req).Return(resp, nil).Once()
}
