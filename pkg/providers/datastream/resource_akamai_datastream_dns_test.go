package datastream

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/session"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	test "github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/go-hclog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func dnsStreamConfiguration(logType datastream.LogType) datastream.StreamConfiguration {
	config := datastream.StreamConfiguration{
		ContractID: "test_contract", GroupID: 42, StreamName: "dns-stream",
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Format: datastream.FormatTypeJson, Frequency: datastream.Frequency{IntervalInSeconds: datastream.IntervalInSeconds30},
			UploadFilePrefix: DefaultUploadFilePrefix, UploadFileSuffix: DefaultUploadFileSuffix,
		},
		Destination: &datastream.S3Connector{
			DisplayName: "dns-destination", Bucket: "dns-bucket", Path: "logs", Region: "us-east-1",
			AccessKey: "test-access", SecretAccessKey: "test-secret",
		},
	}
	if logType == datastream.LogTypeEDNS {
		config.DatasetFields = []datastream.DatasetFieldID{{DatasetFieldID: 4002}}
		config.Zones = []datastream.ZoneName{{ZoneName: "one.example.test"}}
	} else {
		config.DatasetFields = []datastream.DatasetFieldID{{DatasetFieldID: 5002}}
		config.GTMProperties = []datastream.PropertyName{{PropertyName: "www.one.example.test"}}
	}
	return config
}

// dnsStreamResponse is the API response for a stream that monitors the zone or GTM property of dnsStreamConfiguration.
func dnsStreamResponse(logType datastream.LogType, name string) *datastream.DetailedStreamVersion {
	return dnsStreamResponseFor(logType, name, dnsObjectName(logType, false))
}

// dnsObjectName returns the name of the zone or GTM property that the DNS tests monitor, before or after the update.
func dnsObjectName(logType datastream.LogType, updated bool) string {
	name := "one.example.test"
	if updated {
		name = "two.example.test"
	}
	if logType == datastream.LogTypeGTM {
		return "www." + name
	}
	return name
}

func dnsStreamResponseFor(logType datastream.LogType, name, object string) *datastream.DetailedStreamVersion {
	config := dnsStreamConfiguration(logType)
	stream := &datastream.DetailedStreamVersion{
		StreamID: streamID, StreamName: name, StreamVersion: 1, LatestVersion: 1,
		LogType: logType, StreamStatus: datastream.StreamStatusInactive,
		ContractID: config.ContractID, GroupID: config.GroupID, DeliveryConfiguration: config.DeliveryConfiguration,
		DatasetFields: []datastream.DataSetField{{DatasetFieldID: config.DatasetFields[0].DatasetFieldID}},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3, DisplayName: "dns-destination",
			Bucket: "dns-bucket", Path: "logs", Region: "us-east-1",
		},
	}
	if logType == datastream.LogTypeEDNS {
		stream.Zones = []datastream.Zone{{ZoneID: 11, ZoneName: object}}
	} else {
		stream.Properties = []datastream.Property{{PropertyID: 21, PropertyName: object}}
	}
	return stream
}

func TestResourceStreamDNSLifecycle(t *testing.T) {
	t.Parallel()
	for _, logType := range []datastream.LogType{datastream.LogTypeEDNS, datastream.LogTypeGTM} {
		t.Run(string(logType), func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			config := dnsStreamConfiguration(logType)
			get := datastream.GetStreamRequest{StreamID: streamID, LogType: logType}

			// create and read.
			client.DataStream.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{
				LogType: logType, StreamConfiguration: config,
			}).Return(dnsStreamResponse(logType, config.StreamName), nil).Once()
			client.DataStream.On("GetStream", testutils.MockContext, get).
				Return(dnsStreamResponse(logType, config.StreamName), nil).Times(3)

			// update.
			config.StreamName = "dns-updated"
			config.GroupID = 0
			config.NotificationEmails = []string{}
			// the update replaces the monitored zone or GTM property, so a request that keeps the old one fails the mock.
			updatedObject := dnsObjectName(logType, true)
			if logType == datastream.LogTypeEDNS {
				config.Zones = []datastream.ZoneName{{ZoneName: updatedObject}}
			} else {
				config.GTMProperties = []datastream.PropertyName{{PropertyName: updatedObject}}
			}
			client.DataStream.On("UpdateStream", testutils.MockContext, datastream.UpdateStreamRequest{
				StreamID: streamID, LogType: logType, StreamConfiguration: config,
			}).Return(dnsStreamResponseFor(logType, config.StreamName, updatedObject), nil).Once()
			client.DataStream.On("GetStream", testutils.MockContext, get).
				Return(dnsStreamResponseFor(logType, config.StreamName, updatedObject), nil).Times(5)

			// import probes the other paths before finding the DNS stream.
			for _, probeType := range []datastream.LogType{datastream.LogTypeCDN, datastream.LogTypeAppSec, datastream.LogTypeAnswerX, datastream.LogTypeEdgeWorkers, datastream.LogTypeEDNS} {
				if probeType == logType {
					break
				}
				client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: probeType}).
					Return(nil, datastream.ErrNotFound).Once()
			}

			// delete.
			client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: streamID, LogType: logType}).
				Return(nil).Once()

			var fixture string
			if logType == datastream.LogTypeEDNS {
				fixture = testutils.LoadFixtureString(t, "testdata/TestResourceStream/edns/create.tf")
			} else {
				fixture = testutils.LoadFixtureString(t, "testdata/TestResourceStream/gtm/create.tf")
			}
			check := test.NewStateChecker("akamai_datastream.s").
				CheckEqual("id", strconv.FormatInt(streamID, 10)).
				CheckEqual("log_type", string(logType)).
				CheckEqual("delivery_manager_support", "false").
				CheckEqual("contract_id", "test_contract").
				CheckEqual("group_id", "42").
				CheckEqual("active", "false").
				CheckEqual("dataset_fields.#", "1").
				CheckEqual("dataset_fields.0", strconv.Itoa(config.DatasetFields[0].DatasetFieldID)).
				CheckEqual("properties.#", "0").
				CheckEqual("environments.#", "0").
				CheckEqual("app_sec_configs.#", "0").
				CheckEqual("service_ids.#", "0").
				CheckEqual("notification_emails.#", "0").
				CheckEqual("s3_connector.#", "1").
				CheckEqual("s3_connector.0.display_name", "dns-destination")
			objectAttr := "gtm_properties"
			if logType == datastream.LogTypeEDNS {
				check = check.CheckEqual("zones.#", "1").CheckEqual("gtm_properties.#", "0")
				objectAttr = "zones"
			} else {
				check = check.CheckEqual("zones.#", "0").CheckEqual("gtm_properties.#", "1")
			}
			// the set has one element, so the new element in the state means that the old one was replaced.
			objectCheck := resource.TestCheckTypeSetElemAttr("akamai_datastream.s", objectAttr+".*", dnsObjectName(logType, false))
			updatedObjectCheck := resource.TestCheckTypeSetElemAttr("akamai_datastream.s", objectAttr+".*", updatedObject)
			updatedFixture := strings.ReplaceAll(strings.ReplaceAll(fixture, "dns-stream", "dns-updated"), "one.example.test", "two.example.test")
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{Config: fixture, Check: resource.ComposeAggregateTestCheckFunc(check.CheckEqual("stream_name", "dns-stream").Build(), objectCheck)},
					{Config: updatedFixture,
						Check: resource.ComposeAggregateTestCheckFunc(check.CheckEqual("stream_name", "dns-updated").Build(), updatedObjectCheck)},
					{Config: updatedFixture,
						ResourceName: "akamai_datastream.s", ImportState: true,
						ImportStateId: strconv.FormatInt(streamID, 10), ImportStateVerify: true,
						ImportStateVerifyIgnore: []string{"s3_connector.0.access_key", "s3_connector.0.secret_access_key"}},
				},
			})
			client.DataStream.AssertExpectations(t)
		})
	}
}

func TestResourceStreamDNSValidation(t *testing.T) {
	t.Parallel()
	for _, logType := range []datastream.LogType{datastream.LogTypeEDNS, datastream.LogTypeGTM} {
		t.Run(string(logType), func(t *testing.T) {
			t.Parallel()
			var fixture, objects string
			if logType == datastream.LogTypeEDNS {
				fixture = testutils.LoadFixtureString(t, "testdata/TestResourceStream/edns/create.tf")
				objects = `zones          = ["one.example.test"]`
			} else {
				fixture = testutils.LoadFixtureString(t, "testdata/TestResourceStream/gtm/create.tf")
				objects = `gtm_properties = ["www.one.example.test"]`
			}
			cases := map[string]struct{ config, message string }{
				"missing objects":   {strings.ReplaceAll(fixture, objects, ""), "are required for log_type"},
				"missing fields":    {strings.ReplaceAll(fixture, "dataset_fields", "# dataset_fields"), "`dataset_fields` are required"},
				"missing contract":  {strings.ReplaceAll(fixture, "contract_id", "# contract_id"), "`contract_id` is required"},
				"missing group":     {strings.ReplaceAll(fixture, "group_id", "# group_id"), "`group_id` is required"},
				"empty object name": {strings.ReplaceAll(fixture, objects, strings.Split(objects, "=")[0]+`= [" "]`), "to not be an empty string or whitespace"},
				"V4 not supported":  {strings.ReplaceAll(fixture, "active", "delivery_manager_support = true\n  active"), "isn't supported with `delivery_manager_support = true`"},
			}
			for _, forbidden := range []string{"properties", "environments", "app_sec_configs", "service_ids", "zones", "gtm_properties"} {
				if strings.HasPrefix(objects, forbidden+" ") {
					continue
				}
				value := "[1]"
				if forbidden == "zones" || forbidden == "gtm_properties" {
					value = `["other.example.test"]`
				}
				cases["forbidden "+forbidden] = struct{ config, message string }{
					strings.ReplaceAll(fixture, "active", forbidden+" = "+value+"\n  active"),
					"cannot set `" + forbidden + "`",
				}
			}
			for name, tc := range cases {
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					client := edgegrid.NewTestClient()
					resource.UnitTest(t, resource.TestCase{
						ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
						Steps:                    []resource.TestStep{{Config: tc.config, ExpectError: regexp.MustCompile(regexp.QuoteMeta(tc.message))}},
					})
					client.DataStream.AssertExpectations(t)
				})
			}
		})
	}
}

func TestResourceStreamV3NotFoundDiagnostics(t *testing.T) {
	t.Parallel()
	for name, apiErr := range map[string]error{
		"404":                   &datastream.Error{StatusCode: http.StatusNotFound},
		"missing":               &datastream.Error{Type: "bad-request", StatusCode: http.StatusBadRequest, Detail: "The stream does not exist."},
		"deleted":               &datastream.Error{Type: "bad-request", StatusCode: http.StatusBadRequest, Errors: []datastream.RequestErrors{{Detail: "Stream is already deleted."}}},
		"unrelated bad request": &datastream.Error{Type: "bad-request", StatusCode: http.StatusBadRequest, Detail: "The zone does not exist."},
		"server failure":        &datastream.Error{StatusCode: http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			notFound := name == "404" || name == "missing" || name == "deleted"
			// GetStream adds ErrNotFound to the errors of a stream that doesn't exist.
			getErr := fmt.Errorf("%w: %w", datastream.ErrGetStream, apiErr)
			if notFound {
				getErr = fmt.Errorf("%w: %w: %w", datastream.ErrGetStream, datastream.ErrNotFound, apiErr)
			}
			client := edgegrid.NewTestClient()
			client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
				Return(nil, getErr).Once()
			rd := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{"log_type": "CDN"})
			rd.SetId(strconv.FormatInt(streamID, 10))
			operationMeta, err := meta.New(session.Must(session.New()), hclog.NewNullLogger(), "test")
			require.NoError(t, err)
			operationMeta.SetClient(client)
			diags := resourceDatastreamRead(context.Background(), rd, operationMeta)
			if notFound {
				assert.Empty(t, rd.Id())
				require.Len(t, diags, 1)
				assert.Equal(t, diag.Warning, diags[0].Severity)
				assert.Equal(t, "Stream not found", diags[0].Summary)
				assert.Equal(t, fmt.Sprintf("The stream %d doesn't exist anymore, so the provider removed it from the state.", streamID), diags[0].Detail)
			} else {
				assert.Equal(t, strconv.FormatInt(streamID, 10), rd.Id())
				assert.True(t, diags.HasError())
			}

			client.DataStream.AssertExpectations(t)
		})
	}
}

func TestResourceStreamDNSUnknownPlanValues(t *testing.T) {
	t.Parallel()
	for _, logType := range []datastream.LogType{datastream.LogTypeEDNS, datastream.LogTypeGTM} {
		t.Run(string(logType), func(t *testing.T) {
			t.Parallel()
			var fixture, objects string
			if logType == datastream.LogTypeEDNS {
				fixture = testutils.LoadFixtureString(t, "testdata/TestResourceStream/edns/create.tf")
				objects = "zones"
			} else {
				fixture = testutils.LoadFixtureString(t, "testdata/TestResourceStream/gtm/create.tf")
				objects = "gtm_properties"
			}
			for _, attribute := range []string{"log_type", "contract_id", "group_id", "dataset_fields", objects} {
				t.Run(attribute, func(t *testing.T) {
					t.Parallel()
					client := edgegrid.NewTestClient()
					attributeLine := regexp.MustCompile(`(?m)^  ` + attribute + `\s*=\s*(.*)$`)
					value := attributeLine.FindStringSubmatch(fixture)
					require.Len(t, value, 2)
					config := attributeLine.ReplaceAllString(fixture, "  "+attribute+" = terraform_data.source.output")
					config += "\nresource \"terraform_data\" \"source\" { input = " + value[1] + " }\n"
					resource.UnitTest(t, resource.TestCase{
						ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
						Steps:                    []resource.TestStep{{Config: config, PlanOnly: true, ExpectNonEmptyPlan: true}},
					})
					client.DataStream.AssertExpectations(t)
				})
			}
		})
	}
}
