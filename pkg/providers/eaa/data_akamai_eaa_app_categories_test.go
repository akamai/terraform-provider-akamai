package eaa

import (
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/mock"
)

func mockListAppCategories(m *eaa.Mock, contractID string, response *eaa.ListAppCategoriesResponse, err error) *mock.Call {
	return m.On("ListAppCategories", testutils.MockContext, eaa.ListAppCategoriesRequest{
		ContractID: contractID,
	}).Return(response, err)
}

func TestDataAppCategories(t *testing.T) {
	t.Parallel()

	const testContractID = "C-0N7RAC7"

	tests := map[string]struct {
		init  func(*eaa.Mock)
		steps []resource.TestStep
	}{
		"happy path - list app categories": {
			init: func(m *eaa.Mock) {
				// read
				mockListAppCategories(m, testContractID, &eaa.ListAppCategoriesResponse{
					Categories: []eaa.AppCategory{
						{Name: "Web Apps", UUIDURL: "web-apps-uuid-url"},
						{Name: "SaaS Apps", UUIDURL: "saas-apps-uuid-url"},
						// Empty values are kept as an entry with null fields, rather than
						// being dropped from the list.
						{Name: "", UUIDURL: ""},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataAppCategories/data_app_categories.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_app_categories.test").
						CheckEqual("contract_id", testContractID).
						CheckEqual("appcategories.#", "3").
						CheckEqual("appcategories.0.name", "Web Apps").
						CheckEqual("appcategories.0.uuid_url", "web-apps-uuid-url").
						CheckEqual("appcategories.1.name", "SaaS Apps").
						CheckEqual("appcategories.1.uuid_url", "saas-apps-uuid-url").
						// Empty values must be null, not ""
						CheckMissing("appcategories.2.name").
						CheckMissing("appcategories.2.uuid_url").
						Build(),
				},
			},
		},
		"happy path - empty API response": {
			init: func(m *eaa.Mock) {
				// read
				mockListAppCategories(m, testContractID, &eaa.ListAppCategoriesResponse{
					Categories: []eaa.AppCategory{},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataAppCategories/data_app_categories.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_app_categories.test").
						CheckEqual("contract_id", testContractID).
						Build(),
					// `appcategories.# = 0` cannot tell an empty list from a null one,
					// and a null list breaks length()/for_each in consumer configurations.
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("data.akamai_eaa_app_categories.test",
							tfjsonpath.New("appcategories"), knownvalue.ListSizeExact(0)),
					},
				},
			},
		},
		"error - API failure reports contract_id": {
			init: func(m *eaa.Mock) {
				// read
				mockListAppCategories(m, testContractID, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrListAppCategories, errors.New("internal server error"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataAppCategories/data_app_categories.tf"),
					// Terraform hard-wraps long diagnostic details, so the trailing
					// message may be split across lines.
					ExpectError: regexp.MustCompile(`Error: Unable to list app categories(.|\n)*` +
						`contract_id="C-0N7RAC7": list app categories failed: request failed:\s+internal\s+server error`),
				},
			},
		},
		"error - contract_id is required": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataAppCategories/data_app_categories_missing_contract.tf"),
					ExpectError: regexp.MustCompile(`The argument "contract_id" is required, but no definition was found`),
				},
			},
		},
		"error - empty contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataAppCategories/data_app_categories_empty_contract.tf"),
					ExpectError: regexp.MustCompile(`Attribute contract_id string length must be at least 1`),
				},
			},
		},
		"error - whitespace-only contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataAppCategories/data_app_categories_blank_contract.tf"),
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
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, NewSubprovider()),
				Steps:                    tc.steps,
			})

			client.EAA.AssertExpectations(t)
		})
	}
}
