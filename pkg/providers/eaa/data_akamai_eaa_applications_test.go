package eaa

import (
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v11/internal/edgegrid"
	tst "github.com/akamai/terraform-provider-akamai/v11/internal/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/mock"
)

// mockListApplications mocks the page of applications starting at offset.
func mockListApplications(m *eaa.Mock, offset int64, contractID string, response *eaa.ListApplicationsResponse, err error) *mock.Call {
	return m.On("ListApplications", testutils.MockContext, eaa.ListApplicationsRequest{
		ContractID: contractID,
		Limit:      maxPageSize,
		Offset:     offset,
	}).Return(response, err)
}

func TestDataApplications(t *testing.T) {
	t.Parallel()

	// testContractID is the contract every fixture other than the validation cases uses.
	const testContractID = "C-0N7RAC7"

	tests := map[string]struct {
		init  func(*eaa.Mock)
		steps []resource.TestStep
	}{
		"happy path - single page with populated and absent fields": {
			init: func(m *eaa.Mock) {
				// read
				mockListApplications(m, 0, testContractID, &eaa.ListApplicationsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 2, Limit: maxPageSize},
					Objects: []eaa.App{
						{Name: "app-1", UUIDURL: "uuid-url-1"},
						{
							// An empty value is null, not "".
							Name:    "",
							UUIDURL: "",
						},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataApplications/data_applications.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_applications.test").
						CheckEqual("contract_id", testContractID).
						CheckEqual("apps.#", "2").
						CheckEqual("apps.0.name", "app-1").
						CheckEqual("apps.0.uuid_url", "uuid-url-1").
						CheckMissing("apps.1.name").
						CheckMissing("apps.1.uuid_url").
						CheckMissing("id").
						Build(),
				},
			},
		},
		"happy path - no applications yields an empty list": {
			init: func(m *eaa.Mock) {
				// read
				mockListApplications(m, 0, testContractID, &eaa.ListApplicationsResponse{
					Meta:    eaa.PaginationMeta{TotalCount: 0, Limit: maxPageSize},
					Objects: []eaa.App{},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataApplications/data_applications.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_applications.test").
						CheckEqual("contract_id", testContractID).
						Build(),
					// `apps.# = 0` cannot tell an empty list from a null one,
					// and a null list breaks length()/for_each in consumer configurations.
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("data.akamai_eaa_applications.test",
							tfjsonpath.New("apps"), knownvalue.ListSizeExact(0)),
					},
				},
			},
		},
		"happy path - paginates using the limit the api applied": {
			init: func(m *eaa.Mock) {
				// read
				//
				// The api capped the page at 2 despite the larger requested
				// limit, so each offset must advance by meta.limit rather than
				// by maxPageSize.
				page := func(offset int64) *string {
					next := fmt.Sprintf("/crux/v3/mgmt-pop/apps?limit=2&offset=%d", offset)
					return &next
				}

				mockListApplications(m, 0, testContractID, &eaa.ListApplicationsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 5, Limit: 2, Offset: 0, Next: page(2)},
					Objects: []eaa.App{
						{Name: "app-0", UUIDURL: "uuid-url-0"},
						{Name: "app-1", UUIDURL: "uuid-url-1"},
					},
				}, nil).Times(readPhases)

				mockListApplications(m, 2, testContractID, &eaa.ListApplicationsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 5, Limit: 2, Offset: 2, Next: page(4)},
					Objects: []eaa.App{
						{Name: "app-2", UUIDURL: "uuid-url-2"},
						{Name: "app-3", UUIDURL: "uuid-url-3"},
					},
				}, nil).Times(readPhases)

				mockListApplications(m, 4, testContractID, &eaa.ListApplicationsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 5, Limit: 2, Offset: 4},
					Objects: []eaa.App{
						{Name: "app-4", UUIDURL: "uuid-url-4"},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataApplications/data_applications.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_applications.test").
						// Pages accumulate in order across the whole walk.
						CheckEqual("apps.#", "5").
						CheckEqual("apps.0.name", "app-0").
						CheckEqual("apps.1.name", "app-1").
						CheckEqual("apps.2.name", "app-2").
						CheckEqual("apps.3.name", "app-3").
						CheckEqual("apps.4.name", "app-4").
						CheckEqual("apps.4.uuid_url", "uuid-url-4").
						Build(),
				},
			},
		},
		"defensive - an empty page stops pagination even when next is set": {
			init: func(m *eaa.Mock) {
				// read
				//
				// A page that is both empty and claims a successor cannot come
				// from the real paginator; the break exists so a misbehaving
				// api cannot spin the walk forever.
				next := "/crux/v3/mgmt-pop/apps?limit=1000&offset=1000"
				mockListApplications(m, 0, testContractID, &eaa.ListApplicationsResponse{
					Meta:    eaa.PaginationMeta{Limit: maxPageSize, Next: &next},
					Objects: []eaa.App{},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataApplications/data_applications.tf"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("data.akamai_eaa_applications.test",
							tfjsonpath.New("apps"), knownvalue.ListSizeExact(0)),
					},
				},
			},
		},
		"error - request fails on the first page and reports contract_id": {
			init: func(m *eaa.Mock) {
				// read
				mockListApplications(m, 0, testContractID, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrListApplications, errors.New("internal server error"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataApplications/data_applications.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to list applications.*` +
						regexp.QuoteMeta(`contract_id="C-0N7RAC7": list applications failed: request failed: internal server error`)),
				},
			},
		},
		"error - request fails on a later page and still names the contract": {
			init: func(m *eaa.Mock) {
				// read
				next := "/crux/v3/mgmt-pop/apps?limit=1000&offset=1000"
				mockListApplications(m, 0, testContractID, &eaa.ListApplicationsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 1001, Limit: maxPageSize, Next: &next},
					Objects: []eaa.App{
						{Name: "app-1", UUIDURL: "uuid-url-1"},
					},
				}, nil).Once()

				mockListApplications(m, maxPageSize, testContractID, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrListApplications, errors.New("internal server error"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataApplications/data_applications.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to list applications.*` +
						regexp.QuoteMeta(`contract_id="C-0N7RAC7": list applications failed: request failed: internal server error`)),
				},
			},
		},
		"error - contract_id is required": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataApplications/data_applications_missing_contract.tf"),
					ExpectError: regexp.MustCompile(`The argument "contract_id" is required, but no definition was found`),
				},
			},
		},
		"error - empty contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataApplications/data_applications_empty_contract.tf"),
					ExpectError: regexp.MustCompile(`Attribute contract_id string length must be at least 1, got: 0`),
				},
			},
		},
		"error - whitespace-only contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataApplications/data_applications_blank_contract.tf"),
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
