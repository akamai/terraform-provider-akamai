package datastream

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	test "github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func edgeWorkersStreamConfiguration() datastream.StreamConfiguration {
	return datastream.StreamConfiguration{
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Format:    datastream.FormatTypeJson,
			Frequency: datastream.Frequency{IntervalInSeconds: 30},
		},
		Destination: datastream.AbstractConnector(&datastream.TrafficPeakConnector{
			ContentType:        "application/json",
			AuthenticationType: datastream.AuthenticationTypeBasic,
			CompressLogs:       true,
			DisplayName:        "TrafficPeakTest",
			Endpoint:           "https://example.com/ingest/event?table=unit_test&token=1234",
			UserName:           "username",
			Password:           "password",
		}),
		DatasetFields:      []datastream.DatasetFieldID{},
		ContractID:         "test_contract",
		GroupID:            42,
		StreamName:         "test-edgeworkers-stream",
		NotificationEmails: []string{"nobody@akamai.com"},
	}
}

// edgeWorkersStream returns a stream as the API does: with every data set field of the EdgeWorkers log type, which
// can't be configured.
func edgeWorkersStream(status datastream.StreamStatus, emails ...string) *datastream.DetailedStreamVersion {
	configuration := edgeWorkersStreamConfiguration()
	return &datastream.DetailedStreamVersion{
		LogType:               datastream.LogTypeEdgeWorkers,
		StreamStatus:          status,
		DeliveryConfiguration: configuration.DeliveryConfiguration,
		Destination: datastream.Destination{
			DestinationType:    datastream.DestinationTypeTrafficPeak,
			AuthenticationType: datastream.AuthenticationTypeBasic,
			CompressLogs:       true,
			DisplayName:        "TrafficPeakTest",
			Endpoint:           "https://example.com/ingest/event?table=unit_test&token=1234",
			ContentType:        "application/json",
		},
		ContractID: configuration.ContractID,
		GroupID:    configuration.GroupID,
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 3000, DatasetFieldName: "field_1", DatasetFieldJsonKey: "key_1"},
			{DatasetFieldID: 3001, DatasetFieldName: "field_2", DatasetFieldJsonKey: "key_2"},
			{DatasetFieldID: 3002, DatasetFieldName: "field_3", DatasetFieldJsonKey: "key_3"},
		},
		StreamID:           streamID,
		StreamName:         configuration.StreamName,
		StreamVersion:      1,
		LatestVersion:      1,
		NotificationEmails: emails,
		ModifiedDate:       "01-01-2020 12:00:00 GMT",
	}
}

// edgeWorkersNotFound is the error that GetStream returns for a stream that doesn't exist under the log type. The SDK
// matches ErrNotFound only for the errors of operations on an existing stream, so a bare API error isn't enough.
func edgeWorkersNotFound(logType datastream.LogType) error {
	return fmt.Errorf("%w: %w: %w", datastream.ErrGetStream, datastream.ErrNotFound, &datastream.Error{StatusCode: 404, Type: "not-found", Title: "Not Found", Detail: "stream not found for log type " + string(logType)})
}

func TestResourceStreamEdgeWorkersLogTypeValidation(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		tfFile    string
		withError *regexp.Regexp
	}{
		"dataset_fields can't be set": {
			tfFile:    "testdata/TestResourceStream/edgeworkers/edgeworkers_with_dataset_fields.tf",
			withError: regexp.MustCompile("cannot set `dataset_fields` when log_type is \"EDGEWORKERS\""),
		},
		"properties can't be set": {
			tfFile:    "testdata/TestResourceStream/edgeworkers/edgeworkers_with_properties.tf",
			withError: regexp.MustCompile("cannot set `properties` when log_type is \"EDGEWORKERS\""),
		},
		"app_sec_configs can't be set": {
			tfFile:    "testdata/TestResourceStream/edgeworkers/edgeworkers_with_app_sec_configs.tf",
			withError: regexp.MustCompile("cannot set `app_sec_configs` when log_type is \"EDGEWORKERS\""),
		},
		"missing contract_id": {
			tfFile:    "testdata/TestResourceStream/edgeworkers/edgeworkers_missing_contract_id.tf",
			withError: regexp.MustCompile("`contract_id` is required for log_type \"EDGEWORKERS\""),
		},
		"whitespace contract_id": {
			tfFile:    "testdata/TestResourceStream/edgeworkers/edgeworkers_whitespace_contract_id.tf",
			withError: regexp.MustCompile("`contract_id` is required for log_type \"EDGEWORKERS\""),
		},
		"missing group_id": {
			tfFile:    "testdata/TestResourceStream/edgeworkers/edgeworkers_missing_group_id.tf",
			withError: regexp.MustCompile("`group_id` is required for log_type \"EDGEWORKERS\""),
		},
		"group_id zero": {
			tfFile:    "testdata/TestResourceStream/edgeworkers/edgeworkers_group_id_zero.tf",
			withError: regexp.MustCompile("`group_id` must be at least 1 for log_type \"EDGEWORKERS\""),
		},
		"group_id negative": {
			tfFile:    "testdata/TestResourceStream/edgeworkers/edgeworkers_group_id_negative.tf",
			withError: regexp.MustCompile("`group_id` must be at least 1 for log_type \"EDGEWORKERS\""),
		},
		"invalid group_id": {
			tfFile:    "testdata/TestResourceStream/edgeworkers/edgeworkers_invalid_group_id.tf",
			withError: regexp.MustCompile("invalid `group_id`"),
		},
		"unknown log_type": {
			tfFile:    "testdata/TestResourceStream/edgeworkers/edgeworkers_invalid_log_type.tf",
			withError: regexp.MustCompile("expected log_type to be one of .*EDGEWORKERS"),
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			testClient := edgegrid.NewTestClient()
			client := testClient.DataStream

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{{
					Config:      testutils.LoadFixtureString(t, test.tfFile),
					ExpectError: test.withError,
				}},
			})

			client.AssertExpectations(t)
		})
	}
}

func TestResourceStreamEdgeWorkersCreateReadUpdate(t *testing.T) {
	t.Parallel()
	testClient := edgegrid.NewTestClient()
	client := testClient.DataStream
	configuration := edgeWorkersStreamConfiguration()

	getReq := datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeEdgeWorkers}

	// create.
	client.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{
		StreamConfiguration: configuration,
		Activate:            false,
		LogType:             datastream.LogTypeEdgeWorkers,
	}).Return(&datastream.DetailedStreamVersion{StreamID: streamID, StreamVersion: 1, GroupID: configuration.GroupID}, nil).Once()

	// read after create.
	client.On("GetStream", testutils.MockContext, getReq).
		Return(edgeWorkersStream(datastream.StreamStatusInactive, "nobody@akamai.com"), nil).Times(3)

	// update.
	updateReq := datastream.UpdateStreamRequest{
		StreamID:            streamID,
		LogType:             datastream.LogTypeEdgeWorkers,
		StreamConfiguration: configuration,
	}
	updateReq.StreamConfiguration.NotificationEmails = []string{"updated@akamai.com"}
	updateReq.StreamConfiguration.GroupID = 0 // the group ID isn't sent on update
	client.On("UpdateStream", testutils.MockContext, updateReq).
		Return(edgeWorkersStream(datastream.StreamStatusInactive, "updated@akamai.com"), nil).Once()

	// read after update, during import, and before delete.
	client.On("GetStream", testutils.MockContext, getReq).
		Return(edgeWorkersStream(datastream.StreamStatusInactive, "updated@akamai.com"), nil).Times(5)

	// import: the log type isn't known, so the provider probes CDN, APPSEC and ANSWERX first.
	client.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
		Return(nil, edgeWorkersNotFound(datastream.LogTypeCDN)).Once()
	client.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeAppSec}).
		Return(nil, edgeWorkersNotFound(datastream.LogTypeAppSec)).Once()
	client.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeAnswerX}).
		Return(nil, edgeWorkersNotFound(datastream.LogTypeAnswerX)).Once()

	// delete.
	client.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: streamID, LogType: datastream.LogTypeEdgeWorkers}).
		Return(nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/edgeworkers/create_edgeworkers_stream.tf"),
				// The API returns three data set fields, but they aren't configurable and must not show up in the state.
				Check: test.NewStateChecker("akamai_datastream.s").
					CheckEqual("id", strconv.FormatInt(streamID, 10)).
					CheckEqual("log_type", string(datastream.LogTypeEdgeWorkers)).
					CheckEqual("active", "false").
					CheckEqual("delivery_manager_support", "false").
					CheckEqual("contract_id", "test_contract").
					CheckEqual("group_id", "42").
					CheckEqual("stream_name", "test-edgeworkers-stream").
					CheckEqual("dataset_fields.#", "0").
					CheckEqual("properties.#", "0").
					CheckEqual("app_sec_configs.#", "0").
					CheckEqual("notification_emails.#", "1").
					CheckEqual("notification_emails.0", "nobody@akamai.com").
					CheckEqual("trafficpeak_connector.#", "1").
					CheckEqual("trafficpeak_connector.0.display_name", "TrafficPeakTest").
					Build(),
			},
			{
				Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/edgeworkers/update_edgeworkers_stream.tf"),
				Check: test.NewStateChecker("akamai_datastream.s").
					CheckEqual("id", strconv.FormatInt(streamID, 10)).
					CheckEqual("log_type", string(datastream.LogTypeEdgeWorkers)).
					CheckEqual("dataset_fields.#", "0").
					CheckEqual("properties.#", "0").
					CheckEqual("app_sec_configs.#", "0").
					CheckEqual("notification_emails.#", "1").
					CheckEqual("notification_emails.0", "updated@akamai.com").
					Build(),
			},
			{
				// The first plan after an import must be empty, so the imported state has to match the configuration.
				Config:            testutils.LoadFixtureString(t, "testdata/TestResourceStream/edgeworkers/update_edgeworkers_stream.tf"),
				ResourceName:      "akamai_datastream.s",
				ImportState:       true,
				ImportStateId:     strconv.FormatInt(streamID, 10),
				ImportStateVerify: true,
				// The API doesn't return the connector secrets.
				ImportStateVerifyIgnore: []string{"trafficpeak_connector.0.password", "trafficpeak_connector.0.user_name"},
			},
		},
	})

	client.AssertExpectations(t)
}

// statefulDataStreamTestClient serves a custom DataStream client instead of the mock of the embedded test client.
type statefulDataStreamTestClient struct {
	*edgegrid.TestClient
	ds datastream.DS
}

// GetDataStream returns the custom DataStream client.
func (c *statefulDataStreamTestClient) GetDataStream() datastream.DS {
	return c.ds
}

// activeEdgeWorkersClient is a stateful fake: the stream is activated at creation and reports DEACTIVATED once
// DeactivateStream was called.
type activeEdgeWorkersClient struct {
	*datastream.Mock
	deactivated atomic.Bool
	deactivates atomic.Int32
}

func (c *activeEdgeWorkersClient) GetStream(_ context.Context, params datastream.GetStreamRequest) (*datastream.DetailedStreamVersion, error) {
	if params.LogType != datastream.LogTypeEdgeWorkers || params.StreamID != streamID {
		return nil, fmt.Errorf("unexpected GetStream: %+v", params)
	}
	if c.deactivated.Load() {
		return edgeWorkersStream(datastream.StreamStatusDeactivated, "nobody@akamai.com"), nil
	}
	return edgeWorkersStream(datastream.StreamStatusActivated, "nobody@akamai.com"), nil
}

func (c *activeEdgeWorkersClient) DeactivateStream(_ context.Context, params datastream.DeactivateStreamRequest) (*datastream.DetailedStreamVersion, error) {
	if params != (datastream.DeactivateStreamRequest{StreamID: streamID, LogType: datastream.LogTypeEdgeWorkers}) {
		return nil, fmt.Errorf("unexpected DeactivateStream: %+v", params)
	}
	c.deactivates.Add(1)
	c.deactivated.Store(true)
	return edgeWorkersStream(datastream.StreamStatusDeactivating, "nobody@akamai.com"), nil
}

func TestResourceStreamEdgeWorkersActive(t *testing.T) {
	t.Parallel()
	baseClient := edgegrid.NewTestClient()
	mock := baseClient.DataStream
	client := &activeEdgeWorkersClient{Mock: mock}
	testClient := &statefulDataStreamTestClient{TestClient: baseClient, ds: client}
	configuration := edgeWorkersStreamConfiguration()

	// create.
	mock.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{
		StreamConfiguration: configuration,
		Activate:            true,
		LogType:             datastream.LogTypeEdgeWorkers,
	}).Return(&datastream.DetailedStreamVersion{StreamID: streamID, StreamVersion: 1, GroupID: configuration.GroupID}, nil).Once()

	// delete; reads and the deactivation are served by the stateful client.
	mock.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: streamID, LogType: datastream.LogTypeEdgeWorkers}).
		Return(nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{{
			Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/edgeworkers/create_active_edgeworkers_stream.tf"),
			Check: test.NewStateChecker("akamai_datastream.s").
				CheckEqual("log_type", "EDGEWORKERS").
				CheckEqual("active", "true").
				CheckEqual("dataset_fields.#", "0").
				Build(),
		}},
	})

	mock.AssertExpectations(t)
	assert.EqualValues(t, 1, client.deactivates.Load(), "an active stream is deactivated before it is deleted")
}

func TestResourceStreamEdgeWorkersRejectsDeliveryManagerSupport(t *testing.T) {
	t.Parallel()
	testClient := edgegrid.NewTestClient()
	v3Client := testClient.DataStream
	v4Client := testClient.DataStreamV4

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{{
			Config:      testutils.LoadFixtureString(t, "testdata/TestResourceStream/edgeworkers/edgeworkers_delivery_manager_support.tf"),
			ExpectError: regexp.MustCompile(regexp.QuoteMeta("log_type \"EDGEWORKERS\" isn't supported with `delivery_manager_support = true`")),
		}},
	})

	v3Client.AssertExpectations(t)
	v4Client.AssertExpectations(t)
}

func TestResourceImportEdgeWorkersLogTypeProbing(t *testing.T) {
	t.Parallel()
	notFound := edgeWorkersNotFound
	request := func(logType datastream.LogType) datastream.GetStreamRequest {
		return datastream.GetStreamRequest{StreamID: streamID, LogType: logType}
	}
	importStep := func(t *testing.T, expectError *regexp.Regexp) resource.TestStep {
		return resource.TestStep{
			Config:            testutils.LoadFixtureString(t, "testdata/TestResourceStream/edgeworkers/create_edgeworkers_stream.tf"),
			ImportState:       true,
			ImportStateId:     strconv.FormatInt(streamID, 10),
			ResourceName:      "akamai_datastream.s",
			ImportStateVerify: false,
			ExpectError:       expectError,
		}
	}

	t.Run("continues probing after CDN, APPSEC and ANSWERX return 404 and resolves EDGEWORKERS", func(t *testing.T) {
		testClient := edgegrid.NewTestClient()
		client := testClient.DataStream
		// read: probe CDN and APPSEC, then find the stream as EDGEWORKERS.
		client.On("GetStream", testutils.MockContext, request(datastream.LogTypeCDN)).Return(nil, notFound(datastream.LogTypeCDN)).Once()
		client.On("GetStream", testutils.MockContext, request(datastream.LogTypeAppSec)).Return(nil, notFound(datastream.LogTypeAppSec)).Once()
		client.On("GetStream", testutils.MockContext, request(datastream.LogTypeAnswerX)).Return(nil, notFound(datastream.LogTypeAnswerX)).Once()
		client.On("GetStream", testutils.MockContext, request(datastream.LogTypeEdgeWorkers)).
			Return(edgeWorkersStream(datastream.StreamStatusInactive, "nobody@akamai.com"), nil).Once()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
			Steps:                    []resource.TestStep{importStep(t, nil)},
		})

		client.AssertExpectations(t)
	})

	t.Run("stops probing at EDGEWORKERS on 5xx", func(t *testing.T) {
		testClient := edgegrid.NewTestClient()
		client := testClient.DataStream

		// read: the last probe fails with an unrecoverable error.
		client.On("GetStream", testutils.MockContext, request(datastream.LogTypeCDN)).Return(nil, notFound(datastream.LogTypeCDN)).Once()
		client.On("GetStream", testutils.MockContext, request(datastream.LogTypeAppSec)).Return(nil, notFound(datastream.LogTypeAppSec)).Once()
		client.On("GetStream", testutils.MockContext, request(datastream.LogTypeAnswerX)).Return(nil, notFound(datastream.LogTypeAnswerX)).Once()
		client.On("GetStream", testutils.MockContext, request(datastream.LogTypeEdgeWorkers)).
			Return(nil, fmt.Errorf("%w: %w", datastream.ErrGetStream, &datastream.Error{StatusCode: 503, Type: "internal-error", Title: "Service Unavailable"})).Once()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
			Steps:                    []resource.TestStep{importStep(t, regexp.MustCompile(`received unrecoverable error while probing for stream '12321' with log_type EDGEWORKERS`))},
		})

		client.AssertExpectations(t)
	})

	t.Run("rejects import when no log type matches", func(t *testing.T) {
		testClient := edgegrid.NewTestClient()
		client := testClient.DataStream

		// read: every probe returns 404.
		for _, logType := range []datastream.LogType{datastream.LogTypeCDN, datastream.LogTypeAppSec, datastream.LogTypeAnswerX, datastream.LogTypeEdgeWorkers, datastream.LogTypeEDNS, datastream.LogTypeGTM} {
			client.On("GetStream", testutils.MockContext, request(logType)).Return(nil, notFound(logType)).Once()
		}

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
			Steps:                    []resource.TestStep{importStep(t, regexp.MustCompile(`Cannot import non-existent remote object`))},
		})

		client.AssertExpectations(t)
	})
}

func TestStreamTypeConfigEdgeWorkers(t *testing.T) {
	t.Parallel()
	resourceSchema := datastreamResourceSchema
	require.Contains(t, resourceSchema, "log_type")

	// Every argument that is required for CDN streams is optional in the schema, so EdgeWorkers streams can omit them.
	for _, key := range []string{"dataset_fields", "properties", "app_sec_configs", "contract_id", "group_id"} {
		t.Run(key, func(t *testing.T) {
			assert.True(t, resourceSchema[key].Optional, "%s must be optional", key)
			assert.False(t, resourceSchema[key].Required, "%s must not be required", key)
		})
	}
}

func TestDataStreamsEdgeWorkers(t *testing.T) {
	t.Parallel()
	t.Run("list streams", func(t *testing.T) {
		testClient := edgegrid.NewTestClient()
		client := testClient.DataStream

		// read.
		client.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{LogType: datastream.LogTypeEdgeWorkers, GroupID: new(1234)}).
			Return([]datastream.StreamDetails{{
				StreamID:      99,
				StreamName:    "EdgeWorkersStream1",
				StreamStatus:  datastream.StreamStatusActivated,
				StreamVersion: 1,
				LatestVersion: 1,
				GroupID:       1234,
				ContractID:    "1-ABCDE",
				ProductID:     "EdgeWorkers",
			}}, nil).Times(3)

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_edgeworkers.tf"),
				Check: test.NewStateChecker("data.akamai_datastreams.test").
					CheckEqual("streams_details.#", "1").
					CheckEqual("streams_details.0.stream_id", "99").
					CheckEqual("streams_details.0.stream_name", "EdgeWorkersStream1").
					CheckEqual("streams_details.0.stream_status", string(datastream.StreamStatusActivated)).
					CheckEqual("streams_details.0.stream_version", "1").
					CheckEqual("streams_details.0.latest_version", "1").
					CheckEqual("streams_details.0.group_id", "1234").
					CheckEqual("streams_details.0.contract_id", "1-ABCDE").
					CheckEqual("streams_details.0.product_id", "EdgeWorkers").
					CheckEqual("streams_details.0.properties.#", "0").
					CheckEqual("streams_details.0.app_sec_configs.#", "0").
					Build(),
			}},
		})

		client.AssertExpectations(t)
	})

	t.Run("list streams requires a group", func(t *testing.T) {
		testClient := edgegrid.NewTestClient()
		client := testClient.DataStream

		// no API call is made without a group, because the API answers with an empty list.
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestDataDatastreams/list_streams_edgeworkers_without_group.tf"),
				ExpectError: regexp.MustCompile("`group_id` is required when log_type is \"EDGEWORKERS\", because the API lists the streams of this log type only for a group"),
			}},
		})

		client.AssertExpectations(t)
	})

	t.Run("activation history", func(t *testing.T) {
		testClient := edgegrid.NewTestClient()
		client := testClient.DataStream

		// read.
		client.On("GetActivationHistory", testutils.MockContext, datastream.GetActivationHistoryRequest{StreamID: 7050, LogType: datastream.LogTypeEdgeWorkers}).
			Return([]datastream.ActivationHistoryEntry{{
				ModifiedBy:    "user1",
				ModifiedDate:  "16-01-2020 11:07:12 GMT",
				Status:        datastream.StreamStatusActivated,
				StreamID:      7050,
				StreamVersion: 2,
			}}, nil).Times(3)

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestDataAkamaiDatastreamActivationHistoryRead/activation_history_edgeworkers.tf"),
				Check: test.NewStateChecker("data.akamai_datastream_activation_history.test").
					CheckEqual("activations.#", "1").
					CheckEqual("activations.0.modified_by", "user1").
					CheckEqual("activations.0.modified_date", "16-01-2020 11:07:12 GMT").
					CheckEqual("activations.0.stream_id", "7050").
					CheckEqual("activations.0.stream_version", "2").
					CheckEqual("activations.0.status", "ACTIVATED").
					Build(),
			}},
		})

		client.AssertExpectations(t)
	})
}
