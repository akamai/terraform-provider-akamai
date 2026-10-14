package eaa

import (
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v11/internal/edgegrid"
	tst "github.com/akamai/terraform-provider-akamai/v11/internal/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/ptr"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/mock"
)

// mockListConnectors mocks the page of connectors starting at offset.
func mockListConnectors(m *eaa.Mock, offset int64, contractID string, response *eaa.ListConnectorsResponse, err error) *mock.Call {
	return m.On("ListConnectors", testutils.MockContext, eaa.ListConnectorsRequest{
		Offset:     offset,
		Limit:      maxPageSize,
		ContractID: contractID,
	}).Return(response, err)
}

func TestDataConnectors(t *testing.T) {
	t.Parallel()

	// testContractID is the contract every fixture other than the validation cases uses.
	const testContractID = "C-0N7RAC7"

	tests := map[string]struct {
		init  func(*eaa.Mock)
		steps []resource.TestStep
	}{
		"happy path - single page with populated and absent optional fields": {
			init: func(m *eaa.Mock) {
				// read
				mockListConnectors(m, 0, testContractID, &eaa.ListConnectorsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 4, Limit: maxPageSize},
					Connectors: []eaa.Connector{
						{
							Name:      "connector-1",
							UUID:      "uuid-1",
							UUIDURL:   "uuid-url-1",
							Reach:     1,
							State:     2,
							AgentType: 3,
							OSVersion: ptr.To("Ubuntu 22.04"),
							PublicIP:  ptr.To("203.0.113.10"),
							PrivateIP: ptr.To("10.0.0.10"),
							Region:    ptr.To("us-east-1"),
						},
						{
							// A connector that has not checked in yet: reach, state
							// and agent_type are always returned, while os_version,
							// public_ip, private_ip and region are null.
							Name:      "connector-2",
							UUID:      "uuid-2",
							UUIDURL:   "uuid-url-2",
							Reach:     0,
							State:     1,
							AgentType: 1,
						},
						{
							// Present but empty must be null too, not "".
							Name:      "connector-3",
							UUID:      "uuid-3",
							UUIDURL:   "uuid-url-3",
							Reach:     1,
							State:     4,
							AgentType: 1,
							OSVersion: ptr.To(""),
							PublicIP:  ptr.To(""),
							PrivateIP: ptr.To(""),
							Region:    ptr.To(""),
						},
						{
							// The three non-pointer strings get the same treatment:
							// an empty value is null, not "".
							Name:      "",
							UUID:      "",
							UUIDURL:   "",
							Reach:     1,
							State:     4,
							AgentType: 1,
						},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataConnectors/data_connectors.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_connectors.test").
						CheckEqual("contract_id", testContractID).
						CheckEqual("connectors.#", "4").
						CheckEqual("connectors.0.name", "connector-1").
						CheckEqual("connectors.0.uuid", "uuid-1").
						CheckEqual("connectors.0.uuid_url", "uuid-url-1").
						CheckEqual("connectors.0.reach", "1").
						CheckEqual("connectors.0.state", "2").
						// `type` is the schema name for the API's agent_type.
						CheckEqual("connectors.0.type", "3").
						CheckEqual("connectors.0.os_version", "Ubuntu 22.04").
						CheckEqual("connectors.0.public_ip", "203.0.113.10").
						CheckEqual("connectors.0.private_ip", "10.0.0.10").
						CheckEqual("connectors.0.region", "us-east-1").
						CheckEqual("connectors.1.name", "connector-2").
						// 0 is a real value: the connector is unreachable.
						CheckEqual("connectors.1.reach", "0").
						CheckEqual("connectors.1.state", "1").
						CheckEqual("connectors.1.type", "1").
						CheckMissing("connectors.1.os_version").
						CheckMissing("connectors.1.public_ip").
						CheckMissing("connectors.1.private_ip").
						CheckMissing("connectors.1.region").
						CheckEqual("connectors.2.name", "connector-3").
						CheckMissing("connectors.2.os_version").
						CheckMissing("connectors.2.public_ip").
						CheckMissing("connectors.2.private_ip").
						CheckMissing("connectors.2.region").
						CheckMissing("connectors.3.name").
						CheckMissing("connectors.3.uuid").
						CheckMissing("connectors.3.uuid_url").
						Build(),
				},
			},
		},
		"happy path - no connectors yields an empty list": {
			init: func(m *eaa.Mock) {
				// read
				mockListConnectors(m, 0, testContractID, &eaa.ListConnectorsResponse{
					Meta:       eaa.PaginationMeta{TotalCount: 0, Limit: maxPageSize},
					Connectors: []eaa.Connector{},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataConnectors/data_connectors.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_connectors.test").
						CheckEqual("contract_id", testContractID).
						Build(),
					// `connectors.# = 0` cannot tell an empty list from a null one,
					// and a null list breaks length()/for_each in consumer configurations.
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("data.akamai_eaa_connectors.test",
							tfjsonpath.New("connectors"), knownvalue.ListSizeExact(0)),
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
					next := fmt.Sprintf("/crux/v1/mgmt-pop/agents?limit=2&offset=%d", offset)
					return &next
				}

				mockListConnectors(m, 0, testContractID, &eaa.ListConnectorsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 5, Limit: 2, Offset: 0, Next: page(2)},
					Connectors: []eaa.Connector{
						{Name: "connector-0", UUID: "uuid-0", UUIDURL: "uuid-url-0"},
						{Name: "connector-1", UUID: "uuid-1", UUIDURL: "uuid-url-1"},
					},
				}, nil).Times(readPhases)

				mockListConnectors(m, 2, testContractID, &eaa.ListConnectorsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 5, Limit: 2, Offset: 2, Next: page(4)},
					Connectors: []eaa.Connector{
						{Name: "connector-2", UUID: "uuid-2", UUIDURL: "uuid-url-2"},
						{Name: "connector-3", UUID: "uuid-3", UUIDURL: "uuid-url-3"},
					},
				}, nil).Times(readPhases)

				mockListConnectors(m, 4, testContractID, &eaa.ListConnectorsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 5, Limit: 2, Offset: 4},
					Connectors: []eaa.Connector{
						{Name: "connector-4", UUID: "uuid-4", UUIDURL: "uuid-url-4"},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataConnectors/data_connectors.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_connectors.test").
						// Pages accumulate in order across the whole walk.
						CheckEqual("connectors.#", "5").
						CheckEqual("connectors.0.name", "connector-0").
						CheckEqual("connectors.1.name", "connector-1").
						CheckEqual("connectors.2.name", "connector-2").
						CheckEqual("connectors.3.name", "connector-3").
						CheckEqual("connectors.4.name", "connector-4").
						CheckEqual("connectors.4.uuid_url", "uuid-url-4").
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
				next := "/crux/v1/mgmt-pop/agents?limit=1000&offset=1000"
				mockListConnectors(m, 0, testContractID, &eaa.ListConnectorsResponse{
					Meta:       eaa.PaginationMeta{Limit: maxPageSize, Next: &next},
					Connectors: []eaa.Connector{},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataConnectors/data_connectors.tf"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("data.akamai_eaa_connectors.test",
							tfjsonpath.New("connectors"), knownvalue.ListSizeExact(0)),
					},
				},
			},
		},
		"error - request fails on the first page and reports contract_id": {
			init: func(m *eaa.Mock) {
				// read
				mockListConnectors(m, 0, testContractID, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrListConnectors, errors.New("internal server error"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataConnectors/data_connectors.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to list connectors.*` +
						regexp.QuoteMeta(`contract_id="C-0N7RAC7": list connectors failed: request failed: internal server error`)),
				},
			},
		},
		"error - request fails on a later page and still names the contract": {
			init: func(m *eaa.Mock) {
				// read
				next := "/crux/v1/mgmt-pop/agents?limit=1000&offset=1000"
				mockListConnectors(m, 0, testContractID, &eaa.ListConnectorsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 1001, Limit: maxPageSize, Next: &next},
					Connectors: []eaa.Connector{
						{Name: "connector-1", UUID: "uuid-1", UUIDURL: "uuid-url-1"},
					},
				}, nil).Once()

				mockListConnectors(m, maxPageSize, testContractID, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrListConnectors, errors.New("internal server error"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataConnectors/data_connectors.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to list connectors.*` +
						regexp.QuoteMeta(`contract_id="C-0N7RAC7": list connectors failed: request failed: internal server error`)),
				},
			},
		},
		"error - contract_id is required": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataConnectors/data_connectors_missing_contract.tf"),
					ExpectError: regexp.MustCompile(`The argument "contract_id" is required, but no definition was found`),
				},
			},
		},
		"error - empty contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataConnectors/data_connectors_empty_contract.tf"),
					ExpectError: regexp.MustCompile(`Attribute contract_id string length must be at least 1, got: 0`),
				},
			},
		},
		"error - whitespace-only contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataConnectors/data_connectors_blank_contract.tf"),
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
