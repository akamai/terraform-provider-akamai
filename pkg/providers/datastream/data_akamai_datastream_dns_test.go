package datastream

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/session"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	test "github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/go-hclog"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDataDatastreamDNS(t *testing.T) {
	t.Parallel()
	for _, logType := range []datastream.LogType{datastream.LogTypeEDNS, datastream.LogTypeGTM} {
		t.Run(string(logType), func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			response := dnsStreamResponse(logType, "dns-stream")
			stream := datastream.StreamDetails{
				StreamID: 123, StreamName: response.StreamName, LogType: logType,
				StreamStatus: response.StreamStatus, StreamVersion: 1, LatestVersion: 1,
				GroupID: response.GroupID, ContractID: response.ContractID,
				Properties: response.Properties, Zones: response.Zones,
			}
			if logType == datastream.LogTypeEDNS {
				// the API can return the zones in any order.
				stream.Zones = []datastream.Zone{{ZoneID: 12, ZoneName: "two.example.test"}, {ZoneID: 11, ZoneName: "one.example.test"}}
			}
			// list, catalog and history are each read during plan, apply and refresh.
			client.DataStream.On("ListStreams", testutils.MockContext, datastream.ListStreamsRequest{LogType: logType}).
				Return([]datastream.StreamDetails{stream}, nil).Times(3)
			client.DataStream.On("GetDatasetFields", testutils.MockContext, datastream.GetDatasetFieldsRequest{LogType: logType}).
				Return(&datastream.DataSets{DataSetFields: []datastream.DataSetField{{
					DatasetFieldID: response.DatasetFields[0].DatasetFieldID, DatasetFieldName: "Timestamp",
					DatasetFieldDescription: "Request timestamp.", DatasetFieldJsonKey: "timestamp", DatasetFieldGroup: "Request",
				}}}, nil).Times(3)
			client.DataStream.On("GetActivationHistory", testutils.MockContext, datastream.GetActivationHistoryRequest{LogType: logType, StreamID: 123}).
				Return([]datastream.ActivationHistoryEntry{{
					StreamID: 123, StreamVersion: 1, Status: datastream.StreamStatusDeactivated,
					ModifiedBy: "test-user", ModifiedDate: "2026-01-01",
				}}, nil).Times(3)

			var fixture string
			if logType == datastream.LogTypeEDNS {
				fixture = testutils.LoadFixtureString(t, "testdata/TestDataDNS/edns.tf")
			} else {
				fixture = testutils.LoadFixtureString(t, "testdata/TestDataDNS/gtm.tf")
			}
			streamCheck := test.NewStateChecker("data.akamai_datastreams.test").
				CheckEqual("streams_details.#", "1").
				CheckEqual("streams_details.0.stream_id", "123").
				CheckEqual("streams_details.0.stream_name", "dns-stream").
				CheckEqual("streams_details.0.log_type", string(logType)).
				CheckEqual("streams_details.0.stream_status", string(datastream.StreamStatusInactive)).
				CheckEqual("streams_details.0.stream_version", "1").
				CheckEqual("streams_details.0.latest_version", "1").
				CheckEqual("streams_details.0.group_id", "42").
				CheckEqual("streams_details.0.contract_id", "test_contract").
				CheckEqual("streams_details.0.environments.#", "0").
				CheckEqual("streams_details.0.app_sec_configs.#", "0").
				CheckEqual("streams_details.0.service_ids.#", "0")
			if logType == datastream.LogTypeEDNS {
				streamCheck = streamCheck.CheckEqual("streams_details.0.properties.#", "0").
					CheckEqual("streams_details.0.zones.#", "2").
					CheckEqual("streams_details.0.zones.0.zone_id", "11").
					CheckEqual("streams_details.0.zones.0.zone_name", "one.example.test").
					CheckEqual("streams_details.0.zones.1.zone_id", "12").
					CheckEqual("streams_details.0.zones.1.zone_name", "two.example.test")
			} else {
				streamCheck = streamCheck.CheckEqual("streams_details.0.zones.#", "0").
					CheckEqual("streams_details.0.properties.#", "1").
					CheckEqual("streams_details.0.properties.0.property_id", "21").
					CheckEqual("streams_details.0.properties.0.property_name", "www.one.example.test")
			}
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{{
					Config: fixture,
					Check: resource.ComposeAggregateTestCheckFunc(
						streamCheck.Build(),
						test.NewStateChecker("data.akamai_datastream_dataset_fields.test").
							CheckEqual("dataset_fields.#", "1").
							CheckEqual("dataset_fields.0.dataset_field_id", strconv.Itoa(response.DatasetFields[0].DatasetFieldID)).
							CheckEqual("dataset_fields.0.dataset_field_name", "Timestamp").
							CheckEqual("dataset_fields.0.dataset_field_description", "Request timestamp.").
							CheckEqual("dataset_fields.0.dataset_field_json_key", "timestamp").
							CheckEqual("dataset_fields.0.dataset_field_group", "Request").Build(),
						test.NewStateChecker("data.akamai_datastream_activation_history.test").
							CheckEqual("activations.#", "1").
							CheckEqual("activations.0.stream_id", "123").
							CheckEqual("activations.0.stream_version", "1").
							CheckEqual("activations.0.status", string(datastream.StreamStatusDeactivated)).
							CheckEqual("activations.0.modified_by", "test-user").
							CheckEqual("activations.0.modified_date", "2026-01-01").Build(),
					),
				}},
			})
			client.DataStream.AssertExpectations(t)
		})
	}
}

func TestProbeForStreamPreservesOtherErrors(t *testing.T) {
	t.Parallel()
	for name, probeErr := range map[string]error{
		"all missing": datastream.ErrNotFound,
		"forbidden":   &datastream.Error{StatusCode: 403, Detail: "Access denied."},
		"network":     errors.New("connection refused"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN}).
				Return(nil, probeErr).Once()
			for _, logType := range []datastream.LogType{datastream.LogTypeAppSec, datastream.LogTypeAnswerX, datastream.LogTypeEdgeWorkers, datastream.LogTypeEDNS, datastream.LogTypeGTM} {
				client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 123, LogType: logType}).
					Return(nil, datastream.ErrNotFound).Once()
			}
			operationMeta, err := meta.New(session.Must(session.New()), hclog.NewNullLogger(), "test")
			require.NoError(t, err)
			_, _, err = probeForStream(context.Background(), client.DataStream, operationMeta.Log(), 123)
			assert.ErrorIs(t, err, probeErr)
			assert.Equal(t, name == "all missing", errors.Is(err, datastream.ErrNotFound))
			client.DataStream.AssertExpectations(t)
		})
	}
}
