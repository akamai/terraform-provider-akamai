package eaa

import (
	"errors"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v11/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/ptr"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/mock"
)

// readPhases is how often a data source is read within a single successful test step.
// Steps that expect an error fail on the first read and mock the call `Once` instead.
const readPhases = 3

func mockListPops(m *eaa.Mock, offset int64, response *eaa.ListPopsResponse, err error) *mock.Call {
	return m.On("ListPops", testutils.MockContext, eaa.ListPopsRequest{
		Shared: "true",
		Limit:  1000,
		Offset: offset,
	}).Return(response, err)
}

func TestDataPops(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		init  func(*eaa.Mock)
		steps []resource.TestStep
	}{
		"happy path - list pops": {
			init: func(m *eaa.Mock) {
				mockListPops(m, 0, &eaa.ListPopsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 3},
					Pops: []eaa.Pop{
						{
							CreatedAt:           eaa.Timestamp{Time: time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)},
							ModifiedAt:          eaa.Timestamp{Time: time.Date(2024, 2, 20, 8, 45, 30, 0, time.UTC)},
							Region:              "US",
							Description:         ptr.To("US East Pop"),
							Facility:            "us-east-1",
							Name:                "US-East-1",
							PopCategory:         []string{"primary"},
							PopType:             "shared",
							RelatedFailoverPop:  "us-west-1",
							RelatedFailoverName: "US-West-1",
							UUIDURL:             "abc-123-uuid-url",
						},
						{
							Region:  "EU",
							Name:    "EU-West-1",
							UUIDURL: "def-456-uuid-url",
						},
						{
							// Empty (rather than absent) values must be null too.
							Region:      "APAC",
							Description: ptr.To(""),
							Name:        "AP-South-1",
							PopCategory: []string{},
							UUIDURL:     "ghi-789-uuid-url",
						},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataPops/data_pops.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_pops.test").
						CheckEqual("pops.#", "3").
						// All fields present.
						CheckEqualBatch("pops.0.", test.AttributeBatch{
							"created_at":            "2024-01-15T10:30:00Z",
							"modified_at":           "2024-02-20T08:45:30Z",
							"region":                "US",
							"description":           "US East Pop",
							"facility":              "us-east-1",
							"name":                  "US-East-1",
							"pop_category.#":        "1",
							"pop_category.0":        "primary",
							"pop_type":              "shared",
							"related_failover_pop":  "us-west-1",
							"related_failover_name": "US-West-1",
							"uuid_url":              "abc-123-uuid-url",
						}).
						// Optional fields absent - they must be null, not "".
						CheckEqualBatch("pops.1.", test.AttributeBatch{
							"region":   "EU",
							"name":     "EU-West-1",
							"uuid_url": "def-456-uuid-url",
						}).
						// Absent timestamps must be null, not the zero time.
						CheckMissing("pops.1.created_at").
						CheckMissing("pops.1.modified_at").
						CheckMissing("pops.1.description").
						CheckMissing("pops.1.facility").
						CheckMissing("pops.1.pop_category.#").
						CheckMissing("pops.1.pop_type").
						CheckMissing("pops.1.related_failover_pop").
						CheckMissing("pops.1.related_failover_name").
						// Optional fields present but empty - they must be null too, except
						// an empty category list, which stays an empty list.
						CheckEqualBatch("pops.2.", test.AttributeBatch{
							"region":         "APAC",
							"name":           "AP-South-1",
							"uuid_url":       "ghi-789-uuid-url",
							"pop_category.#": "0",
						}).
						CheckMissing("pops.2.created_at").
						CheckMissing("pops.2.modified_at").
						CheckMissing("pops.2.description").
						CheckMissing("pops.2.facility").
						CheckMissing("pops.2.pop_type").
						CheckMissing("pops.2.related_failover_pop").
						CheckMissing("pops.2.related_failover_name").
						Build(),
				},
			},
		},
		"happy path - no pops returned yields an empty list": {
			init: func(m *eaa.Mock) {
				// read
				mockListPops(m, 0, &eaa.ListPopsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 0},
					Pops: []eaa.Pop{},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataPops/data_pops.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_pops.test").
						CheckEqual("pops.#", "0").
						Build(),
				},
			},
		},
		"happy path - api caps the page size below the requested limit": {
			init: func(m *eaa.Mock) {
				// read - the api applied a limit of 1, so the next offset is 1, not 1000.
				next := "/crux/v1/mgmt-pop/pops?offset=1"
				mockListPops(m, 0, &eaa.ListPopsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 2, Limit: 1, Next: &next},
					Pops: []eaa.Pop{
						{Region: "US", Name: "US-East-1", UUIDURL: "abc-123-uuid-url", PopType: "shared"},
					},
				}, nil).Times(readPhases)
				mockListPops(m, 1, &eaa.ListPopsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 2, Limit: 1},
					Pops: []eaa.Pop{
						{Region: "EU", Name: "EU-West-1", UUIDURL: "def-456-uuid-url", PopType: "shared"},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataPops/data_pops.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_pops.test").
						CheckEqual("pops.#", "2").
						CheckEqual("pops.0.region", "US").
						CheckEqual("pops.0.name", "US-East-1").
						CheckEqual("pops.1.region", "EU").
						CheckEqual("pops.1.name", "EU-West-1").
						Build(),
				},
			},
		},
		"defensive - an empty page stops pagination even when next is set": {
			init: func(m *eaa.Mock) {
				next := "/crux/v1/mgmt-pop/pops?offset=2"
				mockListPops(m, 0, &eaa.ListPopsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 2, Limit: 1, Next: &next},
					Pops: []eaa.Pop{
						{Region: "US", Name: "US-East-1", UUIDURL: "abc-123-uuid-url"},
					},
				}, nil).Times(readPhases)
				mockListPops(m, 1, &eaa.ListPopsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 2, Limit: 1, Next: &next},
					Pops: []eaa.Pop{},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataPops/data_pops.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_pops.test").
						CheckEqual("pops.#", "1").
						CheckEqual("pops.0.name", "US-East-1").
						Build(),
				},
			},
		},
		"error - request fails on the first page": {
			init: func(m *eaa.Mock) {
				// read
				mockListPops(m, 0, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrGetPops, errors.New("internal server error"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataPops/data_pops.tf"),
					ExpectError: regexp.MustCompile(`Error: Unable to list POPs(.|\n)*` +
						`get pops failed: request failed: internal server error`),
				},
			},
		},
		"error - request fails on a later page and no partial result is kept": {
			init: func(m *eaa.Mock) {
				// read
				next := "/crux/v1/mgmt-pop/pops?offset=1"
				mockListPops(m, 0, &eaa.ListPopsResponse{
					Meta: eaa.PaginationMeta{TotalCount: 2, Limit: 1, Next: &next},
					Pops: []eaa.Pop{
						{Region: "US", Name: "US-East-1", UUIDURL: "abc-123-uuid-url"},
					},
				}, nil).Once()
				mockListPops(m, 1, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrGetPops, errors.New("internal server error"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataPops/data_pops.tf"),
					ExpectError: regexp.MustCompile(`Error: Unable to list POPs(.|\n)*` +
						`get pops failed: request failed: internal server error`),
				},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := edgegrid.NewTestClient()
			tc.init(client.EAA)

			resource.UnitTest(t, resource.TestCase{
				IsUnitTest:               true,
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, NewSubprovider()),
				Steps:                    tc.steps,
			})

			client.EAA.AssertExpectations(t)
		})
	}
}
