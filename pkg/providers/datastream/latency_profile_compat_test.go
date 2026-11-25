package datastream

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	v4 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream/v4"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/session"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/go-hclog"
	sdkterraform "github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	testingterraform "github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// latencyProfileHTTPSConfig returns the configuration of a CDN stream with an HTTPS destination without secrets, so that
// an imported stream plans no change, with the extra arguments in extra.
func latencyProfileHTTPSConfig(extra string) string {
	return fmt.Sprintf(`
provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  active         = false
  contract_id    = "test_contract"
  group_id       = 1337
  properties     = [1]
  dataset_fields = [1001]
  stream_name    = "imported"
  %s
  delivery_configuration {
    format = "JSON"
    frequency {
      interval_in_secs = 30
    }
  }
  https_connector {
    authentication_type = "NONE"
    display_name        = "destination"
    endpoint            = "https://logs.example.test"
    content_type        = "application/json"
  }
}
`, extra)
}

func latencyProfileHTTPSStream() *datastream.DetailedStreamVersion {
	return &datastream.DetailedStreamVersion{
		StreamID: streamID, StreamName: "imported", StreamStatus: datastream.StreamStatusInactive,
		ContractID: "test_contract", GroupID: 1337, StreamVersion: 1, LatestVersion: 1,
		DatasetFields: []datastream.DataSetField{{DatasetFieldID: 1001}},
		Properties:    []datastream.Property{{PropertyID: 1}},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeHTTPS, AuthenticationType: datastream.AuthenticationTypeNone,
			DisplayName: "destination", Endpoint: "https://logs.example.test", ContentType: "application/json",
		},
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Format: datastream.FormatTypeJson, Frequency: datastream.Frequency{IntervalInSeconds: 30},
			UploadFilePrefix: DefaultUploadFilePrefix, UploadFileSuffix: DefaultUploadFileSuffix,
		},
	}
}

// TestResourceStreamImportLatencyProfile checks the latency profile of an imported stream: a reported profile is
// stored, the configured one plans no change when it matches in any case, a different one plans a replacement, and a
// profile that the API doesn't report doesn't plan one.
func TestResourceStreamImportLatencyProfile(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		faster, completeness bool
		config               string
		stored               string
		expectChange         bool
	}{
		"reported profile, configured":               {completeness: true, config: `latency_profile = "COMPLETENESS"`, stored: "COMPLETENESS"},
		"reported profile, configured in lower case": {faster: true, config: `latency_profile = "faster_latency"`, stored: "FASTER_LATENCY"},
		"reported profile, not configured":           {faster: true, stored: "FASTER_LATENCY"},
		"reported profile, another one configured":   {completeness: true, config: `latency_profile = "FASTER_LATENCY"`, stored: "COMPLETENESS", expectChange: true},
		"unreported profile, configured":             {config: `latency_profile = "FASTER_LATENCY"`, stored: ""},
		"unreported profile, not configured":         {stored: ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			stream := latencyProfileHTTPSStream()
			stream.EnableFasterLatency, stream.EnableCompleteness = boolPtr(tc.faster), boolPtr(tc.completeness)
			// read during the import, the refresh of the plan, and before the delete.
			client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
				Return(stream, nil).Times(3)
			// delete.
			client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
				Return(nil).Once()

			config := latencyProfileHTTPSConfig(tc.config)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config: config, ResourceName: "akamai_datastream.s", ImportState: true,
						ImportStateId: strconv.FormatInt(streamID, 10), ImportStatePersist: true,
						ImportStateCheck: func(states []*testingterraform.InstanceState) error {
							if len(states) != 1 {
								return fmt.Errorf("imported %d resources, want 1", len(states))
							}
							got, present := states[0].Attributes["latency_profile"]
							if tc.stored == "" && present && got != "" {
								// a profile that isn't known is null, which the state holds as a missing attribute.
								return fmt.Errorf("latency_profile = %q, want it null", got)
							}
							if got != tc.stored {
								return fmt.Errorf("latency_profile = %q, want %q", got, tc.stored)
							}
							return nil
						},
					},
					{Config: config, PlanOnly: true, ExpectNonEmptyPlan: tc.expectChange},
				},
			})
			client.DataStream.AssertExpectations(t)
			client.DataStreamV4.AssertExpectations(t)
		})
	}
}

// TestResourceStreamV4ImportLatencyProfile checks that a stream imported with Delivery Manager support stores the
// profile that the V4 API reports, and plans no change for the configured one.
func TestResourceStreamV4ImportLatencyProfile(t *testing.T) {
	t.Parallel()

	client := edgegrid.NewTestClient()
	client.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: streamID}).Return(&v4.GetStreamResponse{
		ID: streamID, Name: "imported", StreamType: "cdn", Status: stringPtr("inactive"),
		Fields:   []v4.Field{{ID: 1001}},
		Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30)},
		Objects:  []v4.StreamObjectDetails{{ObjectType: stringPtr("Environment"), EnvironmentID: int64Ptr(42)}},
		Destination: &v4.StreamDestinationDetails{Details: map[string]any{
			"destinationType": "HTTPS", "displayName": "destination", "endpoint": "https://logs.example.test",
			"authenticationType": "NONE", "contentType": "application/json", "compressLogs": false,
		}},
		EnableFasterLatency: boolPtr(false), EnableCompleteness: boolPtr(true),
	}, nil).Times(3)
	// delete.
	client.DataStreamV4.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: streamID}).Return(nil).Once()

	config := strings.Replace(testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_import_https.tf"),
		"  stream_name              =", "  latency_profile          = \"completeness\"\n  stream_name              =", 1)
	require.Contains(t, config, "latency_profile")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: config, ResourceName: "akamai_datastream.s", ImportState: true,
				ImportStateId: strconv.FormatInt(streamID, 10) + ",with_delivery_manager_support", ImportStatePersist: true,
				ImportStateCheck: func(states []*testingterraform.InstanceState) error {
					if got := states[0].Attributes["latency_profile"]; got != "COMPLETENESS" {
						return fmt.Errorf("latency_profile = %q, want COMPLETENESS", got)
					}
					return nil
				},
			},
			{Config: config, PlanOnly: true},
		},
	})
	client.DataStream.AssertExpectations(t)
	client.DataStreamV4.AssertExpectations(t)
}

// TestResourceStreamLatencyProfileUpgrade checks the state of a stream that the previous provider version, which
// doesn't know `latency_profile`, created: the plan before and after the refresh neither replaces the stream nor
// changes it, whether the API reports its profile and whether the configuration sets one.
func TestResourceStreamLatencyProfileUpgrade(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		reported, configured string
		stored               string
	}{
		"reported, not configured":           {reported: "COMPLETENESS", stored: "COMPLETENESS"},
		"reported, configured":               {reported: "FASTER_LATENCY", configured: "FASTER_LATENCY", stored: "FASTER_LATENCY"},
		"reported, configured in lower case": {reported: "COMPLETENESS", configured: "completeness", stored: "COMPLETENESS"},
		"unreported, not configured":         {stored: ""},
		"unreported, configured":             {configured: "COMPLETENESS", stored: ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			stream := latencyProfileHTTPSStream()
			stream.EnableFasterLatency = boolPtr(tc.reported == latencyProfileFasterLatency)
			stream.EnableCompleteness = boolPtr(tc.reported == latencyProfileCompleteness)
			client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
				Return(stream, nil).Twice()

			operationMeta, err := meta.New(session.Must(session.New()), hclog.NewNullLogger(), "test")
			require.NoError(t, err)
			operationMeta.SetClient(client)
			ctx := context.Background()
			r := resourceDatastream(defaultDatastreamResourceConfig())

			raw := map[string]any{
				"stream_name": "imported", "contract_id": "test_contract", "group_id": "1337", "active": false,
				"properties": []any{1}, "dataset_fields": []any{1001},
				"delivery_configuration": []any{map[string]any{
					"format": "JSON", "frequency": []any{map[string]any{"interval_in_secs": 30}},
				}},
				"https_connector": []any{map[string]any{
					"authentication_type": "NONE", "display_name": "destination", "endpoint": "https://logs.example.test",
					"content_type": "application/json",
				}},
			}
			if tc.configured != "" {
				raw["latency_profile"] = tc.configured
			}
			config := sdkterraform.NewResourceConfigRaw(raw)

			// the persisted state of the previous provider version: the same stream without latency_profile.
			refreshed, diags := r.RefreshWithoutUpgrade(ctx, &sdkterraform.InstanceState{
				ID: strconv.FormatInt(streamID, 10), Attributes: map[string]string{"id": strconv.FormatInt(streamID, 10), "log_type": "CDN"},
			}, operationMeta)
			require.False(t, diags.HasError(), "%v", diags)
			previous := refreshed.DeepCopy()
			delete(previous.Attributes, "latency_profile")

			assertNoChange := func(t *testing.T, state *sdkterraform.InstanceState) {
				t.Helper()
				diff, err := r.Diff(ctx, state, config, operationMeta)
				require.NoError(t, err)
				if diff == nil {
					return
				}
				assert.False(t, diff.RequiresNew(), "the plan must not replace the stream")
				for attribute, change := range diff.Attributes {
					t.Errorf("the plan must not change %q: %q => %q", attribute, change.Old, change.New)
				}
			}

			t.Run("plan before the refresh", func(t *testing.T) {
				assertNoChange(t, previous)
			})

			t.Run("plan after the refresh", func(t *testing.T) {
				upgraded, diags := r.RefreshWithoutUpgrade(ctx, previous, operationMeta)
				require.False(t, diags.HasError(), "%v", diags)
				got, present := upgraded.Attributes["latency_profile"]
				if tc.stored == "" {
					assert.False(t, present && got != "", "a profile that isn't known must stay null, got %q", got)
				} else {
					assert.Equal(t, tc.stored, got)
				}
				assertNoChange(t, upgraded)
			})
			client.DataStream.AssertExpectations(t)
			client.DataStreamV4.AssertExpectations(t)
		})
	}
}

// TestResourceStreamLatencyProfileSurvivesDeliveryManagerSwitch checks that enabling, then disabling, Delivery Manager
// support on a stream with a latency profile keeps the stream and its profile: the switches don't send a configuration
// update, and both APIs report the same profile.
func TestResourceStreamLatencyProfileSurvivesDeliveryManagerSwitch(t *testing.T) {
	t.Parallel()

	client := edgegrid.NewTestClient()
	stream := latencyProfileHTTPSStream()
	stream.EnableFasterLatency = boolPtr(true)
	// the create sends the faster latency profile, and no completeness flag, for the CDN stream.
	client.DataStream.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{
		StreamConfiguration: datastream.StreamConfiguration{
			ContractID: "test_contract", GroupID: 1337, StreamName: "imported",
			DeliveryConfiguration: datastream.DeliveryConfiguration{Format: datastream.FormatTypeJson, Frequency: datastream.Frequency{IntervalInSeconds: 30}},
			Destination: datastream.AbstractConnector(&datastream.CustomHTTPSConnector{
				AuthenticationType: datastream.AuthenticationTypeNone, DisplayName: "destination",
				Endpoint: "https://logs.example.test", ContentType: "application/json",
			}),
			DatasetFields:       []datastream.DatasetFieldID{{DatasetFieldID: 1001}},
			Properties:          []datastream.PropertyID{{PropertyID: 1}},
			EnableFasterLatency: boolPtr(true),
		},
		LogType: datastream.LogTypeCDN,
	}).Return(stream, nil).Once()
	client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).Return(stream, nil).Times(8)
	client.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: streamID}).Return(&v4.GetStreamResponse{
		ID: streamID, Name: "imported", StreamType: "cdn", Status: stringPtr("inactive"),
		Fields:   []v4.Field{{ID: 1001}},
		Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30), UploadFilePrefix: stringPtr(DefaultUploadFilePrefix), UploadFileSuffix: stringPtr(DefaultUploadFileSuffix)},
		Objects:  []v4.StreamObjectDetails{{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1), IntegrationType: stringPtr("DS_MANAGED")}},
		Destination: &v4.StreamDestinationDetails{Details: map[string]any{
			"destinationType": "HTTPS", "displayName": "destination", "endpoint": "https://logs.example.test",
			"authenticationType": "NONE", "contentType": "application/json", "compressLogs": false,
		}},
		EnableFasterLatency: boolPtr(true), EnableCompleteness: boolPtr(false),
	}, nil).Times(5)
	// the stream is deleted with the API of its last mode, which is V3 again.
	client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).Return(nil).Once()

	v3Config := latencyProfileHTTPSConfig(`latency_profile = "FASTER_LATENCY"`)
	v4Config := strings.Replace(strings.Replace(v3Config, "  contract_id    = \"test_contract\"\n  group_id       = 1337\n", "", 1),
		"  active         = false\n", "  active         = false\n  delivery_manager_support = true\n", 1)
	require.NotContains(t, v4Config, "contract_id")
	checker := test.NewStateChecker("akamai_datastream.s").CheckEqual("id", strconv.FormatInt(streamID, 10)).CheckEqual("latency_profile", "FASTER_LATENCY")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{Config: v3Config, Check: checker.CheckEqual("delivery_manager_support", "false").Build()},
			{
				Config: v4Config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("akamai_datastream.s", plancheck.ResourceActionUpdate)},
				},
				Check: checker.CheckEqual("delivery_manager_support", "true").Build(),
			},
			{
				Config:   v4Config,
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				// disabling Delivery Manager support keeps the stream and its profile as well.
				Config: v3Config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("akamai_datastream.s", plancheck.ResourceActionUpdate)},
				},
				Check: checker.CheckEqual("delivery_manager_support", "false").Build(),
			},
			{
				Config:   v3Config,
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
	client.DataStream.AssertNotCalled(t, "UpdateStream")
	client.DataStreamV4.AssertNotCalled(t, "ReplaceStream")
	client.DataStreamV4.AssertNotCalled(t, "DeleteStream")
	client.DataStream.AssertExpectations(t)
	client.DataStreamV4.AssertExpectations(t)
}
