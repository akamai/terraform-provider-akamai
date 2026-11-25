package datastream

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	v4 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream/v4"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/ptr"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	streamList = []datastream.StreamDetails{
		{
			StreamID:        1,
			StreamName:      "Stream1",
			StreamStatus:    datastream.StreamStatusDeactivated,
			StreamVersion:   2,
			LatestVersion:   2,
			GroupID:         1234,
			ContractID:      "1-ABCDE",
			ProductID:       "P-1234",
			CreatedBy:       "user1",
			CreatedDate:     "14-07-2020 07:07:40 GMT",
			IntegrationType: "PM_DEPENDENT",
			Properties: []datastream.Property{
				{
					PropertyID:      13371337,
					PropertyName:    "property_name_1",
					IntegrationType: "PM_DEPENDENT",
				},
			},
		},
		{
			StreamID:        2,
			StreamName:      "Stream2",
			StreamStatus:    datastream.StreamStatusActivated,
			StreamVersion:   3,
			LatestVersion:   3,
			GroupID:         4321,
			ContractID:      "2-ABCDE",
			ProductID:       "P-1234",
			CreatedBy:       "user2",
			CreatedDate:     "24-07-2020 07:07:40 GMT",
			IntegrationType: "HYBRID",
			Properties: []datastream.Property{
				{
					PropertyID:      23372337,
					PropertyName:    "property_name_2",
					IntegrationType: "HYBRID",
				},
				{
					PropertyID:      33373337,
					PropertyName:    "property_name_3",
					IntegrationType: "DS_MANAGED",
				},
			},
		},
	}

	streamListWithEmptyFields = []datastream.StreamDetails{
		{
			StreamID:      3,
			StreamName:    "Stream3",
			StreamStatus:  datastream.StreamStatusActivated,
			StreamVersion: 1,
			LatestVersion: 1,
			GroupID:       1234,
			ContractID:    "1-ABCDE",
			ProductID:     "P-1234",
			CreatedBy:     "user3",
			CreatedDate:   "01-08-2020 07:07:40 GMT",
			// IntegrationType: "" (empty string when not set)
			Properties: []datastream.Property{
				{
					PropertyID:   44374437,
					PropertyName: "property_name_4",
					// IntegrationType: "" (empty string when not set)
				},
			},
		},
	}

	streamListWithOptionalIDs = []datastream.StreamDetails{
		{
			StreamID:      4,
			StreamName:    "Stream4",
			StreamStatus:  datastream.StreamStatusActivated,
			StreamVersion: 1,
			LatestVersion: 1,
			GroupID:       0,
			ContractID:    "",
			ProductID:     "P-1234",
			CreatedBy:     "user4",
			CreatedDate:   "02-08-2020 07:07:40 GMT",
			Properties: []datastream.Property{
				{
					PropertyID:   54375437,
					PropertyName: "property_name_5",
				},
			},
		},
	}

	streamListWithZeroGroupPopulatedContract = []datastream.StreamDetails{
		{
			StreamID:      5,
			StreamName:    "Stream5",
			StreamStatus:  datastream.StreamStatusActivated,
			StreamVersion: 1,
			LatestVersion: 1,
			GroupID:       0,
			ContractID:    "1-ABCDE",
			ProductID:     "P-1234",
			CreatedBy:     "user5",
			CreatedDate:   "03-08-2020 07:07:40 GMT",
			Properties: []datastream.Property{
				{
					PropertyID:   64376437,
					PropertyName: "property_name_6",
				},
			},
		},
	}

	streamListWithPopulatedGroupEmptyContract = []datastream.StreamDetails{
		{
			StreamID:      6,
			StreamName:    "Stream6",
			StreamStatus:  datastream.StreamStatusActivated,
			StreamVersion: 1,
			LatestVersion: 1,
			GroupID:       4321,
			ContractID:    "",
			ProductID:     "P-1234",
			CreatedBy:     "user6",
			CreatedDate:   "04-08-2020 07:07:40 GMT",
			Properties: []datastream.Property{
				{
					PropertyID:   74377437,
					PropertyName: "property_name_7",
				},
			},
		},
	}

	streamListForSpecificGroup = []datastream.StreamDetails{streamList[1]}

	appSecStreamList = []datastream.StreamDetails{
		{
			LogType:       datastream.LogTypeAppSec,
			StreamID:      10,
			StreamName:    "AppSecStream1",
			StreamStatus:  datastream.StreamStatusActivated,
			StreamVersion: 1,
			LatestVersion: 1,
			GroupID:       1234,
			ContractID:    "1-ABCDE",
			ProductID:     "KSD",
			CreatedBy:     "user1",
			CreatedDate:   "01-01-2024 00:00:00 GMT",
			AppSecConfigs: []datastream.AppSecConfig{
				{AppSecID: 12345, AppSecName: "WAF Security File"},
			},
		},
	}

	answerXStreamList = []datastream.StreamDetails{
		{
			LogType:       datastream.LogTypeAnswerX,
			StreamID:      20,
			StreamName:    "AnswerXStream1",
			StreamStatus:  datastream.StreamStatusActivated,
			StreamVersion: 1,
			LatestVersion: 1,
			GroupID:       4321,
			ContractID:    "2-ABCDE",
			ProductID:     "P-5678",
			CreatedBy:     "user2",
			CreatedDate:   "02-02-2024 00:00:00 GMT",
			AnswerXServiceIDs: []datastream.AnswerXServiceDetail{
				{SSID: 101, Name: "ServiceA", Product: "AnswerX"},
				{SSID: 202, Name: "ServiceB", Product: "AnswerX"},
			},
		},
	}

	answerXStreamListReorderedServiceIDs = []datastream.StreamDetails{
		{
			LogType:       datastream.LogTypeAnswerX,
			StreamID:      20,
			StreamName:    "AnswerXStream1",
			StreamStatus:  datastream.StreamStatusActivated,
			StreamVersion: 1,
			LatestVersion: 1,
			GroupID:       4321,
			ContractID:    "2-ABCDE",
			ProductID:     "P-5678",
			CreatedBy:     "user2",
			CreatedDate:   "02-02-2024 00:00:00 GMT",
			AnswerXServiceIDs: []datastream.AnswerXServiceDetail{
				{SSID: 202, Name: "ServiceB", Product: "AnswerX"},
				{SSID: 101, Name: "ServiceA", Product: "AnswerX"},
			},
		},
	}
)

func TestDataDatastreams(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		init  func(*datastream.Mock)
		steps []resource.TestStep
	}{
		"list streams": {
			init: func(m *datastream.Mock) {
				// read
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{LogType: datastream.LogTypeCDN}).
					Return(streamList, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_without_groupid.tf"),
					Check:  streamsChecks(streamList),
				},
			},
		},
		"list streams with specified group id": {
			init: func(m *datastream.Mock) {
				// read
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{
					GroupID: ptr.To(1234),
					LogType: datastream.LogTypeCDN, // default log type
				}).Return(streamListForSpecificGroup, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_with_groupid.tf"),
					Check:  streamsChecks(streamListForSpecificGroup),
				},
			},
		},
		"list streams with specified group id using grp prefix": {
			init: func(m *datastream.Mock) {
				// read
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{
					LogType: datastream.LogTypeCDN, // default log type
					GroupID: ptr.To(1234),
				}).Return(streamListForSpecificGroup, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_with_groupid_with_prefix.tf"),
					Check:  streamsChecks(streamListForSpecificGroup),
				},
			},
		},
		"list streams with specified group id using invalid prefix": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_with_groupid_with_invalid_prefix.tf"),
					ExpectError: regexp.MustCompile("Invalid reference"),
				},
			},
		},
		"list streams - empty list": {
			init: func(m *datastream.Mock) {
				// read
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{LogType: datastream.LogTypeCDN}).
					Return([]datastream.StreamDetails{}, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_without_groupid.tf"),
					Check:  streamsChecks([]datastream.StreamDetails{}),
				},
			},
		},
		"list streams with empty integration_type": {
			init: func(m *datastream.Mock) {
				// read
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{LogType: datastream.LogTypeCDN}).
					Return(streamListWithEmptyFields, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_without_groupid.tf"),
					Check:  streamsChecks(streamListWithEmptyFields),
				},
			},
		},
		"list streams with optional group_id and contract_id": {
			init: func(m *datastream.Mock) {
				// read
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{LogType: datastream.LogTypeCDN}).
					Return(streamListWithOptionalIDs, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_without_groupid.tf"),
					Check:  streamsChecks(streamListWithOptionalIDs),
				},
			},
		},
		"list streams with zero group_id and populated contract_id": {
			init: func(m *datastream.Mock) {
				// read
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{LogType: datastream.LogTypeCDN}).
					Return(streamListWithZeroGroupPopulatedContract, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_without_groupid.tf"),
					Check:  streamsChecks(streamListWithZeroGroupPopulatedContract),
				},
			},
		},
		"list streams with populated group_id and empty contract_id": {
			init: func(m *datastream.Mock) {
				// read
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{LogType: datastream.LogTypeCDN}).
					Return(streamListWithPopulatedGroupEmptyContract, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_without_groupid.tf"),
					Check:  streamsChecks(streamListWithPopulatedGroupEmptyContract),
				},
			},
		},
		"could not fetch stream list": {
			init: func(m *datastream.Mock) {
				// read
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{LogType: datastream.LogTypeCDN}).
					Return(nil, fmt.Errorf("failed to get stream list")).Once()
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_without_groupid.tf"),
					ExpectError: regexp.MustCompile("failed to get stream list"),
				},
			},
		},
		"list appsec streams": {
			init: func(m *datastream.Mock) {
				// read
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{
					LogType: datastream.LogTypeAppSec,
				}).Return(appSecStreamList, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_appsec.tf"),
					Check: resource.ComposeAggregateTestCheckFunc(
						resource.TestCheckResourceAttr("data.akamai_datastreams.test", "streams_details.#", "1"),
						resource.TestCheckResourceAttr("data.akamai_datastreams.test", "streams_details.0.stream_id", "10"),
						resource.TestCheckResourceAttr("data.akamai_datastreams.test", "streams_details.0.stream_name", "AppSecStream1"),
						resource.TestCheckResourceAttr("data.akamai_datastreams.test", "streams_details.0.properties.#", "0"),
						resource.TestCheckResourceAttr("data.akamai_datastreams.test", "streams_details.0.app_sec_configs.#", "1"),
						resource.TestCheckResourceAttr("data.akamai_datastreams.test", "streams_details.0.app_sec_configs.0.app_sec_id", "12345"),
						resource.TestCheckResourceAttr("data.akamai_datastreams.test", "streams_details.0.app_sec_configs.0.app_sec_name", "WAF Security File"),
					),
				},
			},
		},
		"list answerx streams": {
			init: func(m *datastream.Mock) {
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{
					LogType: datastream.LogTypeAnswerX,
				}).Return(answerXStreamList, nil).Times(3)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_answerx.tf"),
					Check: resource.ComposeAggregateTestCheckFunc(
						test.NewStateChecker("data.akamai_datastreams.test").
							CheckEqual("streams_details.#", "1").
							CheckEqual("streams_details.0.stream_id", "20").
							CheckEqual("streams_details.0.stream_name", "AnswerXStream1").
							CheckEqual("streams_details.0.properties.#", "0").
							CheckEqual("streams_details.0.service_ids.#", "2").
							Build(),
						checkServiceIDsSet("data.akamai_datastreams.test", "streams_details.0.service_ids", []datastream.AnswerXServiceDetail{
							{SSID: 101, Name: "ServiceA", Product: "AnswerX"},
							{SSID: 202, Name: "ServiceB", Product: "AnswerX"},
						}),
					),
				},
			},
		},
		"list answerx streams with reordered service IDs has no diff": {
			init: func(m *datastream.Mock) {
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{
					LogType: datastream.LogTypeAnswerX,
				}).Return(answerXStreamList, nil).Times(3)
				m.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{
					LogType: datastream.LogTypeAnswerX,
				}).Return(answerXStreamListReorderedServiceIDs, nil).Times(2)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_answerx.tf"),
					Check: resource.ComposeAggregateTestCheckFunc(
						test.NewStateChecker("data.akamai_datastreams.test").
							CheckEqual("streams_details.#", "1").
							CheckEqual("streams_details.0.stream_id", "20").
							CheckEqual("streams_details.0.stream_name", "AnswerXStream1").
							CheckEqual("streams_details.0.properties.#", "0").
							CheckEqual("streams_details.0.service_ids.#", "2").
							Build(),
						checkServiceIDsSet("data.akamai_datastreams.test", "streams_details.0.service_ids", []datastream.AnswerXServiceDetail{
							{SSID: 101, Name: "ServiceA", Product: "AnswerX"},
							{SSID: 202, Name: "ServiceB", Product: "AnswerX"},
						}),
					),
				},
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_answerx.tf"),
					PlanOnly:           true,
					ExpectNonEmptyPlan: false,
				},
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			if test.init != nil {
				test.init(client.DataStream)
			}
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, NewSubprovider()),
				IsUnitTest:               true,
				Steps:                    test.steps,
			})
			client.DataStream.AssertExpectations(t)
		})
	}
}

func checkServiceIDsSet(resourceName, key string, expected []datastream.AnswerXServiceDetail) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource not found: %s", resourceName)
		}

		expectedByID := make(map[int64]datastream.AnswerXServiceDetail, len(expected))
		for _, item := range expected {
			expectedByID[item.SSID] = item
		}

		actualByID := make(map[int64]datastream.AnswerXServiceDetail, len(expected))
		for attrKey, value := range rs.Primary.Attributes {
			if !strings.HasPrefix(attrKey, key+".") || !strings.HasSuffix(attrKey, ".id") {
				continue
			}

			elementKey := strings.TrimSuffix(strings.TrimPrefix(attrKey, key+"."), ".id")
			id, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid service id for %s: %w", attrKey, err)
			}

			actualByID[id] = datastream.AnswerXServiceDetail{
				SSID:    id,
				Name:    rs.Primary.Attributes[fmt.Sprintf("%s.%s.name", key, elementKey)],
				Product: rs.Primary.Attributes[fmt.Sprintf("%s.%s.product", key, elementKey)],
			}
		}

		if !assert.ObjectsAreEqualValues(expectedByID, actualByID) {
			expectedJSON, _ := json.Marshal(expectedByID)
			actualJSON, _ := json.Marshal(actualByID)
			return fmt.Errorf("unexpected service_ids for %s: expected %s, got %s", key, expectedJSON, actualJSON)
		}

		return nil
	}
}

func streamsChecks(details []datastream.StreamDetails) resource.TestCheckFunc {
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr("data.akamai_datastreams.test", "streams_details.#", strconv.Itoa(len(details))),
	}
	for idx, stream := range details {
		attrName := func(attr string) string { return fmt.Sprintf("streams_details.%d.%s", idx, attr) }
		testCheck := []resource.TestCheckFunc{
			resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("stream_id"), strconv.FormatInt(stream.StreamID, 10)),
			resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("stream_name"), stream.StreamName),
			resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("stream_version"), strconv.FormatInt(stream.StreamVersion, 10)),
			resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("group_id"), strconv.Itoa(stream.GroupID)),
			resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("contract_id"), stream.ContractID),
			propertiesCheck(attrName("properties"), stream.Properties),
			resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("latest_version"), strconv.FormatInt(stream.LatestVersion, 10)),
			resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("product_id"), stream.ProductID),
			resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("stream_status"), string(stream.StreamStatus)),
			resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("created_by"), stream.CreatedBy),
			resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("created_date"), stream.CreatedDate),
		}
		// Only check integration_type if it's non-empty (API may not return it)
		if stream.IntegrationType != "" {
			testCheck = append(testCheck, resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("integration_type"), stream.IntegrationType))
		}
		checks = append(checks, resource.ComposeAggregateTestCheckFunc(testCheck...))
	}
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func propertiesCheck(key string, properties []datastream.Property) resource.TestCheckFunc {
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr("data.akamai_datastreams.test", fmt.Sprintf("%s.#", key), strconv.Itoa(len(properties))),
	}
	for idx, property := range properties {
		attrName := func(attr string) string { return fmt.Sprintf("%s.%d.%s", key, idx, attr) }
		testCheck := []resource.TestCheckFunc{
			resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("property_id"), strconv.Itoa(property.PropertyID)),
			resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("property_name"), property.PropertyName),
		}
		// Only check integration_type if it's non-empty (API may not return it)
		if property.IntegrationType != "" {
			testCheck = append(testCheck, resource.TestCheckResourceAttr("data.akamai_datastreams.test", attrName("integration_type"), property.IntegrationType))
		}
		checks = append(checks, testCheck...)
	}

	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func TestCreateStreamsAttrs_optionalGroupAndContractIDs(t *testing.T) {
	t.Parallel()

	attrs := createStreamsAttrs([]datastream.StreamDetails{
		{
			StreamID:      99,
			StreamName:    "optional-ids",
			StreamStatus:  datastream.StreamStatusActivated,
			StreamVersion: 1,
			LatestVersion: 1,
			GroupID:       0,
			ContractID:    "",
			ProductID:     "P-1234",
			CreatedBy:     "user",
			CreatedDate:   "01-01-2024 00:00:00 GMT",
		},
	})

	require.Len(t, attrs, 1)
	streamAttr, ok := attrs[0].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, 0, streamAttr["group_id"])
	assert.Equal(t, "", streamAttr["contract_id"])
	_, hasIntegrationType := streamAttr["integration_type"]
	assert.False(t, hasIntegrationType)
}

func TestCreateStreamsAttrs_omittedGroupWithPopulatedContract(t *testing.T) {
	t.Parallel()

	attrs := createStreamsAttrs([]datastream.StreamDetails{
		{
			StreamID:      100,
			StreamName:    "omitted-group",
			StreamStatus:  datastream.StreamStatusActivated,
			StreamVersion: 1,
			LatestVersion: 1,
			GroupID:       0,
			ContractID:    "1-ABCDE",
			ProductID:     "P-1234",
			CreatedBy:     "user",
			CreatedDate:   "01-01-2024 00:00:00 GMT",
		},
	})

	require.Len(t, attrs, 1)
	streamAttr := attrs[0].(map[string]interface{})
	assert.Equal(t, 0, streamAttr["group_id"])
	assert.Equal(t, "1-ABCDE", streamAttr["contract_id"])
}

func TestCreateStreamsAttrs_explicitZeroGroupWithPopulatedContract(t *testing.T) {
	t.Parallel()

	attrs := createStreamsAttrs([]datastream.StreamDetails{
		{
			StreamID:      102,
			StreamName:    "zero-group",
			StreamStatus:  datastream.StreamStatusActivated,
			StreamVersion: 1,
			LatestVersion: 1,
			GroupID:       0,
			ContractID:    "1-ABCDE",
			ProductID:     "P-1234",
			CreatedBy:     "user",
			CreatedDate:   "01-01-2024 00:00:00 GMT",
		},
	})

	require.Len(t, attrs, 1)
	streamAttr := attrs[0].(map[string]interface{})
	assert.Equal(t, 0, streamAttr["group_id"])
	assert.Equal(t, "1-ABCDE", streamAttr["contract_id"])
}

func TestCreateStreamsAttrs_populatedGroupWithEmptyContract(t *testing.T) {
	t.Parallel()

	attrs := createStreamsAttrs([]datastream.StreamDetails{
		{
			StreamID:      101,
			StreamName:    "empty-contract",
			StreamStatus:  datastream.StreamStatusActivated,
			StreamVersion: 1,
			LatestVersion: 1,
			GroupID:       4321,
			ContractID:    "",
			ProductID:     "P-1234",
			CreatedBy:     "user",
			CreatedDate:   "01-01-2024 00:00:00 GMT",
		},
	})

	require.Len(t, attrs, 1)
	streamAttr := attrs[0].(map[string]interface{})
	assert.Equal(t, 4321, streamAttr["group_id"])
	assert.Equal(t, "", streamAttr["contract_id"])
}

func TestCreateStreamsAttrs_setsIntegrationTypeOnlyWhenPresent(t *testing.T) {
	t.Parallel()

	withType := createStreamsAttrs([]datastream.StreamDetails{{
		StreamID: 1, StreamName: "a", StreamStatus: datastream.StreamStatusActivated,
		StreamVersion: 1, LatestVersion: 1, ProductID: "P", CreatedBy: "u", CreatedDate: "d",
		IntegrationType: "HYBRID",
	}})
	withoutType := createStreamsAttrs([]datastream.StreamDetails{{
		StreamID: 2, StreamName: "b", StreamStatus: datastream.StreamStatusActivated,
		StreamVersion: 1, LatestVersion: 1, ProductID: "P", CreatedBy: "u", CreatedDate: "d",
	}})

	_, hasWith := withType[0].(map[string]interface{})["integration_type"]
	_, hasWithout := withoutType[0].(map[string]interface{})["integration_type"]
	assert.True(t, hasWith)
	assert.False(t, hasWithout)
}

func TestCreateStreamsAttrs_alwaysEmitsContractAndGroupIDKeys(t *testing.T) {
	t.Parallel()

	attrs := createStreamsAttrs([]datastream.StreamDetails{{
		StreamID: 1, StreamName: "a", StreamStatus: datastream.StreamStatusActivated,
		StreamVersion: 1, LatestVersion: 1, GroupID: 0, ContractID: "",
		ProductID: "P", CreatedBy: "u", CreatedDate: "d",
	}})

	streamAttr := attrs[0].(map[string]interface{})
	_, hasGroupID := streamAttr["group_id"]
	_, hasContractID := streamAttr["contract_id"]
	assert.True(t, hasGroupID, "group_id key must always be present in datasource attrs")
	assert.True(t, hasContractID, "contract_id key must always be present in datasource attrs")
	assert.Equal(t, 0, streamAttr["group_id"])
	assert.Equal(t, "", streamAttr["contract_id"])
}

// TestDataDatastreamsV4 checks that the V4 list returns both the properties and the environments of the streams,
// including the streams that have only environments, and follows the cursor of the API.
func TestDataDatastreamsV4(t *testing.T) {
	t.Parallel()

	testClient := edgegrid.NewTestClient()
	nextCursor := "cursor-2"
	testClient.DataStreamV4.On("ListStreams", testutils.MockContext, v4.ListStreamsRequest{Limit: 100, StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListStreamsResponse{
			Streams: []v4.Stream{{
				ID:            1,
				Name:          "mixed",
				StreamType:    "cdn",
				Status:        new("active"),
				LatestVersion: new(int64(3)),
				Objects: []v4.StreamObjectDetails{
					{ObjectType: new("Property"), PropertyID: new(int64(10)), Name: new("prop.example.com"), IntegrationType: new("DS_MANAGED")},
					{ObjectType: new("Environment"), EnvironmentID: new(int64(20)), Name: new("env-one"), WorkspaceID: new(int64(30)), WorkspaceName: new("workspace-one"), HostnameList: []string{"two.example.test", "one.example.test"}, IntegrationType: new("DS_MANAGED")},
				},
			}},
			Pagination: &v4.Pagination{NextCursor: &nextCursor},
		}, nil).Times(3)
	testClient.DataStreamV4.On("ListStreams", testutils.MockContext, v4.ListStreamsRequest{Limit: 100, StreamType: v4.StreamTypeCDN, Cursor: nextCursor}).
		Return(&v4.ListStreamsResponse{
			Streams: []v4.Stream{{
				ID:            2,
				Name:          "environment-only",
				StreamType:    "cdn",
				Status:        new("inactive"),
				LatestVersion: new(int64(1)),
				Objects: []v4.StreamObjectDetails{
					{ObjectType: new("Environment"), EnvironmentID: new(int64(21)), Name: new("env-two")},
				},
			}},
			Pagination: &v4.Pagination{},
		}, nil).Times(3)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{{
			Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_v4.tf"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.akamai_datastreams.test", "streams_details.#", "2"),
				// streams_details is a set, so each element is matched by its attributes and not by its position.
				resource.TestCheckTypeSetElemNestedAttrs("data.akamai_datastreams.test", "streams_details.*", map[string]string{
					"stream_id":                       "1",
					"stream_name":                     "mixed",
					"stream_status":                   string(datastream.StreamStatusActivated),
					"latest_version":                  "3",
					"properties.#":                    "1",
					"properties.0.property_id":        "10",
					"properties.0.property_name":      "prop.example.com",
					"properties.0.integration_type":   "DS_MANAGED",
					"environments.#":                  "1",
					"environments.0.environment_id":   "20",
					"environments.0.environment_name": "env-one",
					"environments.0.workspace_id":     "30",
					"environments.0.workspace_name":   "workspace-one",
					"environments.0.integration_type": "DS_MANAGED",
					"environments.0.hostname_list.#":  "2",
					"environments.0.hostname_list.0":  "one.example.test",
					"environments.0.hostname_list.1":  "two.example.test",
				}),
				resource.TestCheckTypeSetElemNestedAttrs("data.akamai_datastreams.test", "streams_details.*", map[string]string{
					"stream_id":                       "2",
					"stream_name":                     "environment-only",
					"stream_status":                   string(datastream.StreamStatusInactive),
					"latest_version":                  "1",
					"properties.#":                    "0",
					"environments.#":                  "1",
					"environments.0.environment_id":   "21",
					"environments.0.environment_name": "env-two",
					"environments.0.hostname_list.#":  "0",
				}),
			),
		}},
	})

	testClient.DataStreamV4.AssertExpectations(t)
}

// TestDataDatastreamsV4Validation checks that the V4 list rejects the arguments that it doesn't support, without an
// API call.
func TestDataDatastreamsV4Validation(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		fixture string
		err     string
	}{
		"group_id": {
			fixture: "testdata/TestDataDatastreams/list_streams_v4_group_id.tf",
			err:     "`group_id` isn't supported with `delivery_manager_support = true`",
		},
		"log type other than CDN": {
			fixture: "testdata/TestDataDatastreams/list_streams_v4_edgeworkers.tf",
			err:     "log_type \"EDGEWORKERS\" isn't supported with `delivery_manager_support = true`",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{{
					Config:      testutils.LoadFixtureString(t, tc.fixture),
					ExpectError: regexp.MustCompile(regexp.QuoteMeta(tc.err)),
				}},
			})

			testClient.DataStreamV4.AssertExpectations(t)
		})
	}
}

// TestDataDatastreamsV4RepeatedCursor checks that the V4 list stops when the API keeps returning the same cursor.
func TestDataDatastreamsV4RepeatedCursor(t *testing.T) {
	t.Parallel()

	testClient := edgegrid.NewTestClient()
	cursor := "cursor-1"
	testClient.DataStreamV4.On("ListStreams", testutils.MockContext, v4.ListStreamsRequest{Limit: 100, StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListStreamsResponse{Pagination: &v4.Pagination{NextCursor: &cursor}}, nil).Once()
	testClient.DataStreamV4.On("ListStreams", testutils.MockContext, v4.ListStreamsRequest{Limit: 100, StreamType: v4.StreamTypeCDN, Cursor: cursor}).
		Return(&v4.ListStreamsResponse{Pagination: &v4.Pagination{NextCursor: &cursor}}, nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{{
			Config:      testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_v4.tf"),
			ExpectError: regexp.MustCompile(`pagination returned a non-advancing cursor "cursor-1"`),
		}},
	})

	testClient.DataStreamV4.AssertExpectations(t)
}

// TestDataDatastreamsV4CyclingCursors checks that the V4 list stops when the API cycles through several cursors.
func TestDataDatastreamsV4CyclingCursors(t *testing.T) {
	t.Parallel()

	testClient := edgegrid.NewTestClient()
	first, second := "cursor-1", "cursor-2"
	testClient.DataStreamV4.On("ListStreams", testutils.MockContext, v4.ListStreamsRequest{Limit: 100, StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListStreamsResponse{Pagination: &v4.Pagination{NextCursor: &first}}, nil).Once()
	testClient.DataStreamV4.On("ListStreams", testutils.MockContext, v4.ListStreamsRequest{Limit: 100, StreamType: v4.StreamTypeCDN, Cursor: first}).
		Return(&v4.ListStreamsResponse{Pagination: &v4.Pagination{NextCursor: &second}}, nil).Once()
	testClient.DataStreamV4.On("ListStreams", testutils.MockContext, v4.ListStreamsRequest{Limit: 100, StreamType: v4.StreamTypeCDN, Cursor: second}).
		Return(&v4.ListStreamsResponse{Pagination: &v4.Pagination{NextCursor: &first}}, nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{{
			Config:      testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_v4.tf"),
			ExpectError: regexp.MustCompile(`pagination returned a non-advancing cursor "cursor-1"`),
		}},
	})

	testClient.DataStreamV4.AssertExpectations(t)
}

func TestCreateV4StreamsAttrsRejectsMalformedObjects(t *testing.T) {
	t.Parallel()

	attrs, err := createV4StreamsAttrs([]v4.Stream{{ID: 7, Objects: []v4.StreamObjectDetails{{Name: stringPtr("no ids")}}}})
	require.Error(t, err)
	assert.Nil(t, attrs)
	assert.ErrorContains(t, err, "stream 7")
}

func TestCreateV4StreamsAttrsSortsAssociationsByID(t *testing.T) {
	t.Parallel()

	attrs, err := createV4StreamsAttrs([]v4.Stream{{ID: 7, Objects: []v4.StreamObjectDetails{
		{PropertyID: new(int64(30))},
		{EnvironmentID: new(int64(2))},
		{PropertyID: new(int64(10))},
		{EnvironmentID: new(int64(1))},
	}}})
	require.NoError(t, err)
	require.Len(t, attrs, 1)
	stream := attrs[0].(map[string]any)
	idsOf := func(key, idKey string) []int {
		var ids []int
		for _, item := range stream[key].([]any) {
			ids = append(ids, item.(map[string]any)[idKey].(int))
		}
		return ids
	}
	assert.Equal(t, []int{10, 30}, idsOf("properties", "property_id"))
	assert.Equal(t, []int{1, 2}, idsOf("environments", "environment_id"))
}

// TestCreateV4StreamsAttrsSortsHostnames checks that the hostnames of an environment are sorted, without changing the
// list of the API response.
func TestCreateV4StreamsAttrsSortsHostnames(t *testing.T) {
	t.Parallel()

	hostnames := []string{"b.example.test", "c.example.test", "a.example.test"}
	attrs, err := createV4StreamsAttrs([]v4.Stream{{ID: 7, Objects: []v4.StreamObjectDetails{
		{EnvironmentID: new(int64(1)), HostnameList: hostnames},
		{EnvironmentID: new(int64(2))},
	}}})
	require.NoError(t, err)
	environments := attrs[0].(map[string]any)["environments"].([]any)
	assert.Equal(t, []string{"a.example.test", "b.example.test", "c.example.test"}, environments[0].(map[string]any)["hostname_list"])
	assert.Empty(t, environments[1].(map[string]any)["hostname_list"])
	assert.Equal(t, []string{"b.example.test", "c.example.test", "a.example.test"}, hostnames, "the API response must not be reordered")
}

// TestCreateZonesAttrsSortsZones checks that the zones of an EDNS stream are sorted by name and ID, without changing the
// list of the API response.
func TestCreateZonesAttrsSortsZones(t *testing.T) {
	t.Parallel()

	zones := []datastream.Zone{{ZoneID: 3, ZoneName: "b.example.test"}, {ZoneID: 2, ZoneName: "a.example.test"}, {ZoneID: 1, ZoneName: "a.example.test"}}
	attrs := createZonesAttrs(zones)
	var got []string
	for _, attr := range attrs {
		zone := attr.(map[string]any)
		got = append(got, fmt.Sprintf("%s/%d", zone["zone_name"], zone["zone_id"]))
	}
	assert.Equal(t, []string{"a.example.test/1", "a.example.test/2", "b.example.test/3"}, got)
	assert.Equal(t, int64(3), zones[0].ZoneID, "the API response must not be reordered")
	assert.Empty(t, createZonesAttrs(nil))
}
