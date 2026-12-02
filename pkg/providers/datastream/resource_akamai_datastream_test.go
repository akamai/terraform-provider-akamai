package datastream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	v4 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream/v4"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/session"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	tst "github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/go-hclog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	sdkterraform "github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const deliveryManagerRejectionDetail = "The selected stream contains delivery manager configurations. Please use the V4 API to manage your streams."

func deliveryManagerRejection() error {
	return fmt.Errorf("%w: %w", datastream.ErrGetStream, &datastream.Error{
		Type: "bad-request", StatusCode: 400,
		Errors: []datastream.RequestErrors{{Type: "bad-request", Detail: deliveryManagerRejectionDetail}},
	})
}

func TestRequiresV4StreamRead(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		err  error
		want bool
	}{
		"observed nested rejection": {deliveryManagerRejection(), true},
		"top-level rejection": {&datastream.Error{
			Type: "bad-request", StatusCode: 400, Detail: deliveryManagerRejectionDetail,
		}, true},
		"unauthorized":          {&datastream.Error{Type: "bad-request", StatusCode: 401, Detail: deliveryManagerRejectionDetail}, false},
		"server error":          {&datastream.Error{Type: "bad-request", StatusCode: 500, Detail: deliveryManagerRejectionDetail}, false},
		"wrong error type":      {&datastream.Error{Type: "forbidden", StatusCode: 400, Detail: deliveryManagerRejectionDetail}, false},
		"unrelated bad request": {&datastream.Error{Type: "bad-request", StatusCode: 400, Detail: "Please use the V4 API."}, false},
		"mixed errors": {&datastream.Error{Type: "bad-request", StatusCode: 400, Errors: []datastream.RequestErrors{
			{Detail: deliveryManagerRejectionDetail}, {Detail: "Access denied."},
		}}, false},
		"V4 error":      {&v4.Error{Type: "bad-request", Status: 400, Detail: deliveryManagerRejectionDetail}, false},
		"untyped error": {errors.New(deliveryManagerRejectionDetail), false},
		"nil":           {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, requiresV4StreamRead(test.err))
		})
	}
}

// TestV3ReadRequiresV4 checks the decision to re-read a stream with the V4 API: a mixed stream that the V3 API
// returned with `environmentConfigsPresent`, or a DM-only stream that it rejected, needs the V4 API; any other
// result or error keeps the V3 API.
func TestV3ReadRequiresV4(t *testing.T) {
	t.Parallel()

	withFlag := func(flag *bool) *datastream.DetailedStreamVersion {
		return &datastream.DetailedStreamVersion{StreamID: 1, Properties: []datastream.Property{{PropertyID: 1}}, EnvironmentConfigsPresent: flag}
	}
	tests := map[string]struct {
		details *datastream.DetailedStreamVersion
		logType datastream.LogType
		err     error
		want    bool
	}{
		"PM-only stream": {details: withFlag(boolPtr(false)), logType: datastream.LogTypeCDN},
		"PM-only stream of an API without the flag": {details: withFlag(nil), logType: datastream.LogTypeCDN},
		"mixed stream":                         {details: withFlag(boolPtr(true)), logType: datastream.LogTypeCDN, want: true},
		"DM-only stream rejected by V3":        {err: deliveryManagerRejection(), want: true},
		"flag on a stream of another log type": {details: withFlag(boolPtr(true)), logType: datastream.LogTypeAppSec},
		"no details":                           {logType: datastream.LogTypeCDN},
		"missing stream":                       {err: datastream.ErrNotFound},
		"server error":                         {err: &datastream.Error{StatusCode: 500}},
		"other bad request":                    {err: &datastream.Error{Type: "bad-request", StatusCode: 400, Detail: "Invalid request."}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, v3ReadRequiresV4(tc.details, tc.logType, tc.err))
		})
	}
}

// mixedStreamV4 returns the stream that the V4 API returns for a stream that monitors property 1 and environment 42.
func mixedStreamV4() *v4.GetStreamResponse {
	return &v4.GetStreamResponse{
		ID: streamID, Name: "imported", StreamType: "cdn", Status: stringPtr("inactive"),
		Fields:   []v4.Field{{ID: 1001}},
		Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30), UploadFilePrefix: stringPtr(DefaultUploadFilePrefix), UploadFileSuffix: stringPtr(DefaultUploadFileSuffix)},
		Objects: []v4.StreamObjectDetails{
			{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1), IntegrationType: stringPtr("DS_MANAGED")},
			{ObjectType: stringPtr("Environment"), EnvironmentID: int64Ptr(42)},
		},
		Destination: &v4.StreamDestinationDetails{Details: map[string]any{
			"destinationType": "HTTPS", "displayName": "destination", "endpoint": "https://logs.example.test",
			"authenticationType": "NONE", "contentType": "application/json", "compressLogs": false,
		}},
	}
}

// TestResourceStreamMixedStreamDrift checks a stream without Delivery Manager support that gains an environment
// outside Terraform: the V3 API still returns it, without the environment but with environmentConfigsPresent, so the
// refresh reads it with the V4 API, records the environment and `delivery_manager_support = true`, and the plan shows
// the drift.
func TestResourceStreamMixedStreamDrift(t *testing.T) {
	t.Parallel()

	client := edgegrid.NewTestClient()
	stream := latencyProfileHTTPSStream()
	stream.EnvironmentConfigsPresent = boolPtr(false)

	// create.
	client.DataStream.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{
		StreamConfiguration: datastream.StreamConfiguration{
			ContractID: "test_contract", GroupID: 1337, StreamName: "imported",
			DeliveryConfiguration: datastream.DeliveryConfiguration{Format: datastream.FormatTypeJson, Frequency: datastream.Frequency{IntervalInSeconds: 30}},
			Destination: datastream.AbstractConnector(&datastream.CustomHTTPSConnector{
				AuthenticationType: datastream.AuthenticationTypeNone, DisplayName: "destination",
				Endpoint: "https://logs.example.test", ContentType: "application/json",
			}),
			DatasetFields: []datastream.DatasetFieldID{{DatasetFieldID: 1001}},
			Properties:    []datastream.PropertyID{{PropertyID: 1}},
		},
		LogType: datastream.LogTypeCDN,
	}).Return(stream, nil).Once()
	// read with the V3 API: after the create, during the post-apply and step-2 plans, and once the environment is
	// added outside Terraform, which only flags it. Once the state has Delivery Manager support, reads go to the V4
	// API directly.
	client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
		Return(stream, nil).Times(4)
	// read with the V4 API: once the V3 API flags the environment during the refresh, then during the follow-up plan,
	// the drift plan, and the refresh before the delete.
	client.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: streamID}).Return(mixedStreamV4(), nil).Times(4)
	// delete: the state now has Delivery Manager support, so the V4 API deletes the stream.
	client.DataStreamV4.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: streamID}).Return(nil).Once()

	config := latencyProfileHTTPSConfig("")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: tst.NewStateChecker("akamai_datastream.s").
					CheckEqual("delivery_manager_support", "false").
					CheckEqual("environments.#", "0").
					CheckEqual("properties.#", "1").Build(),
			},
			{
				// a PM-only stream keeps the V3 API, without a V4 request.
				Config:   config,
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				// the environment is added outside Terraform: the refresh reads the whole stream with the V4 API.
				PreConfig: func() {
					stream.EnvironmentConfigsPresent = boolPtr(true)
					stream.IntegrationType = "HYBRID"
				},
				// the follow-up plan after the refresh shows the drift, so it isn't empty.
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				Check: tst.NewStateChecker("akamai_datastream.s").
					CheckEqual("id", strconv.FormatInt(streamID, 10)).
					CheckEqual("delivery_manager_support", "true").
					CheckEqual("environments.#", "1").
					CheckEqual("environments.0", "42").
					CheckEqual("properties.#", "1").
					CheckEqual("properties.0", "1").Build(),
			},
			{
				// the configuration still has neither the environment nor Delivery Manager support, which is drift.
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})

	client.DataStream.AssertExpectations(t)
	client.DataStreamV4.AssertExpectations(t)
}

// TestResourceStreamImportMixedStream checks a plain-ID import of a stream that monitors both a property and an
// environment: the V3 API returns it without the environment but with environmentConfigsPresent, so the import reads
// it with the V4 API, and the plan of the matching configuration is empty.
func TestResourceStreamImportMixedStream(t *testing.T) {
	t.Parallel()

	client := edgegrid.NewTestClient()
	stream := latencyProfileHTTPSStream()
	stream.EnvironmentConfigsPresent = boolPtr(true)
	stream.IntegrationType = "HYBRID"

	// read with the V3 API, which only flags the environment: during the import.
	client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
		Return(stream, nil).Once()
	// read with the V4 API: during the import, the plan, and before the delete.
	client.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: streamID}).Return(mixedStreamV4(), nil).Times(3)
	// delete.
	client.DataStreamV4.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: streamID}).Return(nil).Once()

	config := latencyProfileHTTPSConfig("")
	config = strings.Replace(config, "  contract_id    = \"test_contract\"\n  group_id       = 1337\n", "", 1)
	config = strings.Replace(config, "  properties     = [1]\n", "  delivery_manager_support = true\n  properties     = [1]\n  environments   = [42]\n", 1)
	require.Contains(t, config, "environments")
	require.NotContains(t, config, "contract_id")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: config, ResourceName: "akamai_datastream.s", ImportState: true,
				ImportStateId: strconv.FormatInt(streamID, 10), ImportStatePersist: true,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					require.Len(t, states, 1)
					attributes := states[0].Attributes
					assert.Equal(t, "true", attributes["delivery_manager_support"])
					assert.Equal(t, "1", attributes["environments.#"])
					assert.Equal(t, "1", attributes["properties.#"])
					assert.Equal(t, "1", attributes["properties.0"])
					return nil
				},
			},
			{Config: config, PlanOnly: true},
		},
	})

	client.DataStream.AssertExpectations(t)
	client.DataStreamV4.AssertExpectations(t)
}

func TestResourceStreamImportV4Discovery(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		logType      string
		v3Err        error
		v4Err        error
		v4Type       string
		wantV4       bool
		wantError    bool
		wantMissing  bool
		wantFallback bool
		wantWarning  bool
		// v3EnvironmentConfigs is the `environmentConfigsPresent` flag of the stream that the V3 API returns, and mixed
		// tells that the V4 API returns the stream with a property next to its environment.
		v3EnvironmentConfigs *bool
		mixed                bool
	}{
		"environment-only CDN": {v3Err: deliveryManagerRejection(), v4Type: "cdn", wantV4: true, wantFallback: true},
		"mixed CDN":            {v3Err: deliveryManagerRejection(), v4Type: "cdn", wantV4: true, wantFallback: true, mixed: true},
		// the V3 API returns a stream that monitors both properties and environments without its environments, and
		// flags it with environmentConfigsPresent, so only the V4 API returns the whole stream.
		"mixed CDN returned by V3":             {v3EnvironmentConfigs: boolPtr(true), v4Type: "cdn", wantV4: true, wantFallback: true, mixed: true},
		"managed mixed CDN gains environment":  {logType: "CDN", v3EnvironmentConfigs: boolPtr(true), v4Type: "cdn", wantV4: true, wantFallback: true, wantWarning: true, mixed: true},
		"mixed CDN returned by V3, V4 server":  {v3EnvironmentConfigs: boolPtr(true), v4Err: &v4.Error{Status: 500}, wantError: true, wantFallback: true},
		"mixed CDN returned by V3, V4 missing": {v3EnvironmentConfigs: boolPtr(true), v4Err: v4.ErrNotFound, wantMissing: true, wantFallback: true},
		"V3 CDN without environments":          {v3EnvironmentConfigs: boolPtr(false)},
		"managed V3 CDN without environments":  {logType: "CDN", v3EnvironmentConfigs: boolPtr(false)},
		"EdgeWorkers stream with the flag":     {logType: "EDGEWORKERS", v3EnvironmentConfigs: boolPtr(true)},
		"V3 CDN":                               {},
		"missing ID":                           {v3Err: datastream.ErrNotFound, wantMissing: true},
		"authentication":                       {v3Err: &datastream.Error{StatusCode: 401}, wantError: true},
		"forbidden":                            {v3Err: &datastream.Error{StatusCode: 403}, wantError: true},
		"server":                               {v3Err: &datastream.Error{StatusCode: 500}, wantError: true},
		"other bad request":                    {v3Err: &datastream.Error{Type: "bad-request", StatusCode: 400, Detail: "Invalid request."}, wantError: true},
		"network":                              {v3Err: errors.New("connection refused"), wantError: true},
		"managed CDN gains environment":        {logType: "CDN", v3Err: deliveryManagerRejection(), v4Type: "cdn", wantV4: true, wantFallback: true, wantWarning: true},
		"managed CDN other bad request":        {logType: "CDN", v3Err: &datastream.Error{Type: "bad-request", StatusCode: 400, Detail: "Invalid request."}, wantError: true},
		"explicit EdgeWorkers unchanged":       {logType: "EDGEWORKERS", v3Err: deliveryManagerRejection(), wantError: true},
		"V4 authentication preserved":          {v3Err: deliveryManagerRejection(), v4Err: &v4.Error{Status: 401}, wantError: true, wantFallback: true},
		"V4 server preserved":                  {v3Err: deliveryManagerRejection(), v4Err: &v4.Error{Status: 500}, wantError: true, wantFallback: true},
		"V4 missing preserved":                 {v3Err: deliveryManagerRejection(), v4Err: v4.ErrNotFound, wantMissing: true, wantFallback: true},
		"unsupported V4 type":                  {v3Err: deliveryManagerRejection(), v4Type: "edgeworkers", wantError: true, wantFallback: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			logType := datastream.LogTypeCDN
			if test.logType != "" {
				logType = datastream.LogType(test.logType)
			}
			streamV3 := &datastream.DetailedStreamVersion{
				StreamID: streamID, StreamName: "imported", LogType: logType,
				StreamStatus:  datastream.StreamStatusInactive,
				DatasetFields: []datastream.DataSetField{{DatasetFieldID: 1001}},
				Properties:    []datastream.Property{{PropertyID: 1}},
				Destination: datastream.Destination{
					DestinationType: datastream.DestinationTypeS3, DisplayName: "destination", Bucket: "bucket", Region: "region",
				},
				DeliveryConfiguration: datastream.DeliveryConfiguration{
					Format: datastream.FormatTypeJson, Frequency: datastream.Frequency{IntervalInSeconds: 30},
				},
				EnvironmentConfigsPresent: test.v3EnvironmentConfigs,
			}
			if test.v3Err != nil {
				streamV3 = nil
			}
			client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: logType}).
				Return(streamV3, test.v3Err).Once()
			if test.logType == "" && test.v3Err != nil && !test.wantFallback && shouldContinueProbingForLogType(test.v3Err) {
				for _, logType := range []datastream.LogType{datastream.LogTypeAppSec, datastream.LogTypeAnswerX, datastream.LogTypeEdgeWorkers, datastream.LogTypeEDNS, datastream.LogTypeGTM} {
					client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: logType}).
						Return(nil, datastream.ErrNotFound).Once()
				}
			}
			if test.wantFallback {
				streamV4 := &v4.GetStreamResponse{
					ID: streamID, Name: "imported", StreamType: test.v4Type, Status: stringPtr("inactive"),
					Fields:   []v4.Field{{ID: 1001}},
					Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30)},
					Objects:  []v4.StreamObjectDetails{{EnvironmentID: int64Ptr(42)}},
					Destination: &v4.StreamDestinationDetails{Details: map[string]any{
						"destinationType": "S3", "displayName": "destination", "bucket": "bucket", "region": "region",
					}},
				}
				if test.mixed {
					streamV4.Objects = append(streamV4.Objects, v4.StreamObjectDetails{PropertyID: int64Ptr(1)})
				}
				client.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: streamID}).
					Return(streamV4, test.v4Err).Once()
			}
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{})
			require.NoError(t, d.Set("log_type", test.logType))
			d.SetId(strconv.FormatInt(streamID, 10))
			operationMeta, err := meta.New(session.Must(session.New()), hclog.NewNullLogger(), "test")
			require.NoError(t, err)
			operationMeta.SetClient(client)
			diags := resourceDatastreamRead(context.Background(), d, operationMeta)
			assert.Equal(t, test.wantError, diags.HasError(), "%v", diags)
			assert.Equal(t, test.wantV4, deliveryManagerSupport(d))
			if test.wantWarning {
				require.Len(t, diags, 1)
				assert.Equal(t, diag.Warning, diags[0].Severity)
				assert.Equal(t, "Stream requires Delivery Manager support", diags[0].Summary)
			}
			if test.wantMissing {
				assert.Empty(t, d.Id())
				require.Len(t, diags, 1)
				assert.Equal(t, "Stream not found", diags[0].Summary)
			} else {
				assert.Equal(t, strconv.FormatInt(streamID, 10), d.Id())
			}
			if test.wantError && test.v4Type != "edgeworkers" {
				expectedErr := test.v3Err
				if test.v4Err != nil {
					expectedErr = test.v4Err
				}
				require.Len(t, diags, 1)
				assert.Contains(t, diags[0].Summary, expectedErr.Error())
			}
			if test.wantV4 {
				assert.Equal(t, []any{42}, d.Get("environments").(*schema.Set).List())
				assert.Equal(t, "CDN", d.Get("log_type"))
				expectedProperties := []any{}
				if test.mixed {
					expectedProperties = []any{"1"}
				}
				assert.Equal(t, expectedProperties, d.Get("properties"))
			}
			client.DataStream.AssertExpectations(t)
			client.DataStreamV4.AssertExpectations(t)
		})
	}
}

func TestResourceStreamPlainIDDeliveryManagerImport(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()
	client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
		Return(nil, deliveryManagerRejection()).Once()
	client.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: streamID}).
		Return(&v4.GetStreamResponse{
			ID: streamID, Name: "imported", StreamType: "cdn", Status: stringPtr("inactive"),
			Fields:   []v4.Field{{ID: 1001}},
			Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30)},
			Objects:  []v4.StreamObjectDetails{{EnvironmentID: int64Ptr(42)}},
			Destination: &v4.StreamDestinationDetails{Details: map[string]any{
				"destinationType": "S3", "displayName": "destination", "bucket": "bucket", "region": "region",
			}},
		}, nil).Once()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{{
			Config:       testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_environment.tf"),
			ResourceName: "akamai_datastream.s", ImportState: true, ImportStateId: strconv.FormatInt(streamID, 10),
			ImportStateCheck: func(states []*terraform.InstanceState) error {
				require.Len(t, states, 1)
				assert.Equal(t, "true", states[0].Attributes["delivery_manager_support"])
				assert.Equal(t, "CDN", states[0].Attributes["log_type"])
				assert.Equal(t, "42", states[0].Attributes["environments.0"])
				assert.Equal(t, "0", states[0].Attributes["properties.#"])
				return nil
			},
		}},
	})
	client.DataStream.AssertExpectations(t)
	client.DataStreamV4.AssertExpectations(t)
}

// TestResourceStreamImportSuppliesDeliveryManagerSupport imports a property-only CDN stream, which the V3 API can read,
// with the mode in the import ID. Without it, the import records `delivery_manager_support = false` and the first plan
// of a configuration that enables it contains an update. With it, the stream is read with the V4 API and the plan is empty.
func TestResourceStreamImportSuppliesDeliveryManagerSupport(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()
	client.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: streamID}).
		Return(&v4.GetStreamResponse{
			ID: streamID, Name: "imported", StreamType: "cdn", Status: stringPtr("inactive"),
			Fields:   []v4.Field{{ID: 1001}},
			Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30)},
			Objects:  []v4.StreamObjectDetails{{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1)}},
			Destination: &v4.StreamDestinationDetails{Details: map[string]any{
				"destinationType": "HTTPS", "displayName": "destination", "endpoint": "https://logs.example.test",
				"authenticationType": "NONE", "contentType": "application/json", "compressLogs": false,
			}},
		}, nil)
	client.DataStreamV4.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}}}, nil).Maybe()
	client.DataStreamV4.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: streamID}).Return(nil).Maybe()

	config := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_import_property.tf")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: config, ResourceName: "akamai_datastream.s", ImportState: true,
				ImportStateId:      strconv.FormatInt(streamID, 10) + ",with_delivery_manager_support",
				ImportStatePersist: true,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					require.Len(t, states, 1)
					assert.Equal(t, strconv.FormatInt(streamID, 10), states[0].ID)
					assert.Equal(t, "true", states[0].Attributes["delivery_manager_support"])
					assert.Equal(t, "1", states[0].Attributes["properties.0"])
					return nil
				},
			},
			{Config: config, PlanOnly: true},
		},
	})
	client.DataStream.AssertExpectations(t)
}

func TestImportStream(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		id          string
		wantID      string
		wantSupport bool
		wantError   string
	}{
		"plain ID":                {id: "123", wantID: "123"},
		"enabled":                 {id: "123,with_delivery_manager_support", wantID: "123", wantSupport: true},
		"not a stream ID":         {id: "abc", wantError: "the import ID must be the stream ID"},
		"spaces around the comma": {id: " 123 , with_delivery_manager_support ", wantID: "123", wantSupport: true},
		"flag only":               {id: ",with_delivery_manager_support", wantError: "importID part 1 cannot be empty"},
		"empty":                   {id: "", wantError: "importID cannot be empty"},
		"unknown option":          {id: "123,log_type=CDN", wantError: "unsupported import option"},
		"old true form":           {id: "123,delivery_manager_support=true", wantError: "unsupported import option"},
		"old false form":          {id: "123,delivery_manager_support=false", wantError: "unsupported import option"},
		"other case":              {id: "123,WITH_DELIVERY_MANAGER_SUPPORT", wantError: "unsupported import option"},
		"empty option":            {id: "123,", wantError: "importID part 2 cannot be empty"},
		"several options":         {id: "123,with_delivery_manager_support,x", wantError: "invalid number of importID parts: 3"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{})
			d.SetId(test.id)
			imported, err := importStream(context.Background(), d, nil)
			if test.wantError != "" {
				require.ErrorContains(t, err, test.wantError)
				return
			}
			require.NoError(t, err)
			require.Len(t, imported, 1)
			assert.Equal(t, test.wantID, imported[0].Id())
			assert.Equal(t, test.wantSupport, deliveryManagerSupport(imported[0]))
		})
	}
}

// TestResourceStreamV4ImportPersistsState imports a stream that only the V4 API serves, keeps the imported state, and
// checks that the first plan of the matching configuration is empty. The connector has no secrets, which the API
// doesn't return.
func TestResourceStreamV4ImportPersistsState(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()
	client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
		Return(nil, deliveryManagerRejection()).Once()
	v4Stream := &v4.GetStreamResponse{
		ID: streamID, Name: "imported", StreamType: "cdn", Status: stringPtr("inactive"),
		Fields:   []v4.Field{{ID: 1001}},
		Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30)},
		Objects:  []v4.StreamObjectDetails{{ObjectType: stringPtr("Environment"), EnvironmentID: int64Ptr(42)}},
		Destination: &v4.StreamDestinationDetails{Details: map[string]any{
			"destinationType": "HTTPS", "displayName": "destination", "endpoint": "https://logs.example.test",
			"authenticationType": "NONE", "contentType": "application/json", "compressLogs": false,
		}},
	}
	client.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: streamID}).Return(v4Stream, nil)
	client.DataStreamV4.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}}}, nil).Maybe()
	client.DataStreamV4.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: streamID}).Return(nil).Maybe()

	config := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_import_https.tf")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: config, ResourceName: "akamai_datastream.s", ImportState: true, ImportStateId: strconv.FormatInt(streamID, 10),
				ImportStatePersist: true,
			},
			{Config: config, PlanOnly: true},
		},
	})
	client.DataStream.AssertExpectations(t)
}

func TestResourceStreamStructuredConfiguredReorderUpdates(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()
	config := testutils.LoadFixtureString(t, "testdata/TestResourceStream/dataset_ids_diff/structured_config.tf")
	reorderedConfig := strings.Replace(config, "[1001, 1002]", "[1002, 1001]", 1)
	require.NotEqual(t, config, reorderedConfig)
	configuration := datastream.StreamConfiguration{
		ContractID: "test_contract", GroupID: 1337, Properties: []datastream.PropertyID{{PropertyID: 1}},
		StreamName: "test_stream", DatasetFields: []datastream.DatasetFieldID{{DatasetFieldID: 1001}, {DatasetFieldID: 1002}},
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Format: datastream.FormatTypeStructured, Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
			Frequency: datastream.Frequency{IntervalInSeconds: 30},
		},
		Destination: &datastream.SplunkConnector{
			DisplayName: "splunk_test_connector_name", EventCollectorToken: "splunk_event_collector_token", Endpoint: "splunk_url",
		},
	}
	stream := &datastream.DetailedStreamVersion{
		StreamID: streamID, StreamName: configuration.StreamName, StreamStatus: datastream.StreamStatusInactive,
		ContractID: configuration.ContractID, GroupID: configuration.GroupID, Properties: []datastream.Property{{PropertyID: 1}},
		DatasetFields:         []datastream.DataSetField{{DatasetFieldID: 1001}, {DatasetFieldID: 1002}},
		DeliveryConfiguration: configuration.DeliveryConfiguration,
		Destination: datastream.Destination{DestinationType: datastream.DestinationTypeSplunk,
			DisplayName: "splunk_test_connector_name", Endpoint: "splunk_url"},
	}
	client.DataStream.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{StreamConfiguration: configuration, LogType: datastream.LogTypeCDN}).
		Return(stream, nil).Once()
	client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
		Return(stream, nil)
	configuration.DatasetFields = []datastream.DatasetFieldID{{DatasetFieldID: 1002}, {DatasetFieldID: 1001}}
	configuration.GroupID = 0
	configuration.NotificationEmails = []string{}
	client.DataStream.On("UpdateStream", testutils.MockContext, datastream.UpdateStreamRequest{
		StreamID: streamID, StreamConfiguration: configuration, LogType: datastream.LogTypeCDN,
	}).Run(func(mock.Arguments) {
		stream.DatasetFields = []datastream.DataSetField{{DatasetFieldID: 1002}, {DatasetFieldID: 1001}}
	}).Return(stream, nil).Once()
	client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
		Return(nil).Once()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{Config: config},
			{Config: reorderedConfig, Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("akamai_datastream.splunk_stream", "dataset_fields.0", "1002"),
				resource.TestCheckResourceAttr("akamai_datastream.splunk_stream", "dataset_fields.1", "1001"),
			)},
			{Config: reorderedConfig, PlanOnly: true},
		},
	})
	client.DataStream.AssertExpectations(t)
	client.DataStreamV4.AssertNumberOfCalls(t, "GetStream", 0)
}

func TestResourceStreamV3ReadOrderingAndMembership(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		fields     []datastream.DataSetField
		emails     []string
		wantFields []any
		wantEmails []any
	}{
		// the order of the fields of a STRUCTURED stream determines the log columns, so a reordering is drift.
		"reordered fields are read, reordered emails preserve state": {
			fields:     []datastream.DataSetField{{DatasetFieldID: 1002}, {DatasetFieldID: 1001}},
			emails:     []string{"second@example.com", "first@example.com"},
			wantFields: []any{1002, 1001}, wantEmails: []any{"first@example.com", "second@example.com"},
		},
		"membership drift is read": {
			fields:     []datastream.DataSetField{{DatasetFieldID: 1002}, {DatasetFieldID: 1003}},
			emails:     []string{"second@example.com", "third@example.com"},
			wantFields: []any{1002, 1003}, wantEmails: []any{"second@example.com", "third@example.com"},
		},
		"removed items are read": {
			fields:     []datastream.DataSetField{{DatasetFieldID: 1002}},
			emails:     []string{"second@example.com"},
			wantFields: []any{1002}, wantEmails: []any{"second@example.com"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{
				"log_type": "CDN", "delivery_manager_support": false,
				"dataset_fields": []any{1001, 1002}, "notification_emails": []any{"first@example.com", "second@example.com"},
				"stream_name": "old name",
			})
			d.SetId(strconv.FormatInt(streamID, 10))
			client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
				Return(&datastream.DetailedStreamVersion{
					StreamID: streamID, StreamName: "new name", StreamStatus: datastream.StreamStatusInactive,
					DatasetFields: test.fields, NotificationEmails: test.emails,
					Destination: datastream.Destination{DestinationType: datastream.DestinationTypeS3, Bucket: "bucket", Region: "region"},
					DeliveryConfiguration: datastream.DeliveryConfiguration{
						Format: datastream.FormatTypeStructured, Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
						Frequency: datastream.Frequency{IntervalInSeconds: 30},
					},
				}, nil).Once()
			operationMeta, err := meta.New(session.Must(session.New()), hclog.NewNullLogger(), "test")
			require.NoError(t, err)
			operationMeta.SetClient(client)
			require.Empty(t, resourceDatastreamRead(context.Background(), d, operationMeta))
			assert.Equal(t, test.wantFields, d.Get("dataset_fields"))
			assert.Equal(t, test.wantEmails, d.Get("notification_emails"))
			assert.Equal(t, "new name", d.Get("stream_name"))
			assert.False(t, deliveryManagerSupport(d))
			client.DataStream.AssertExpectations(t)
			client.DataStreamV4.AssertNumberOfCalls(t, "GetStream", 0)
		})
	}
}

func sameAnswerXServiceIDSet(actual, expected []datastream.AnswerXServiceID) bool {
	if len(actual) != len(expected) {
		return false
	}

	expectedSet := make(map[int64]struct{}, len(expected))
	for _, id := range expected {
		expectedSet[id.SSID] = struct{}{}
	}

	for _, id := range actual {
		if _, ok := expectedSet[id.SSID]; !ok {
			return false
		}
	}

	return true
}

const (
	streamID = int64(12321)
)

func TestResourceStream(t *testing.T) {
	t.Parallel()
	t.Run("lifecycle test", func(t *testing.T) {
		t.Parallel()
		client := edgegrid.NewTestClient()

		streamConfiguration := datastream.StreamConfiguration{
			CollectMidgress: false,
			DeliveryConfiguration: datastream.DeliveryConfiguration{
				Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
				Format:    datastream.FormatTypeStructured,
				Frequency: datastream.Frequency{
					IntervalInSeconds: datastream.IntervalInSeconds30,
				},
				UploadFilePrefix: "pre",
				UploadFileSuffix: "suf",
			},
			Destination: datastream.AbstractConnector(
				&datastream.S3Connector{
					AccessKey:       "s3_test_access_key",
					Bucket:          "s3_test_bucket",
					DisplayName:     "s3_test_connector_name",
					Path:            "s3_test_path",
					Region:          "s3_test_region",
					SecretAccessKey: "s3_test_secret_key",
				},
			),
			ContractID: "test_contract",
			DatasetFields: []datastream.DatasetFieldID{
				{
					DatasetFieldID: 1001,
				},
				{
					DatasetFieldID: 1002,
				},
				{
					DatasetFieldID: 2000,
				},
				{
					DatasetFieldID: 2001,
				},
			},
			NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
			GroupID:            1337,
			Properties: []datastream.PropertyID{
				{
					PropertyID: 1,
				},
				{
					PropertyID: 2,
				},
				{
					PropertyID: 3,
				},
			},
			StreamName: "test_stream",
		}

		createStreamRequest := datastream.CreateStreamRequest{
			StreamConfiguration: streamConfiguration,
			Activate:            true,
			LogType:             datastream.LogTypeCDN,
		}

		updateStreamResponse := &datastream.DetailedStreamVersion{
			StreamName:         streamConfiguration.StreamName,
			StreamID:           streamID,
			StreamVersion:      1,
			GroupID:            streamConfiguration.GroupID,
			ContractID:         streamConfiguration.ContractID,
			NotificationEmails: streamConfiguration.NotificationEmails,
			Properties: []datastream.Property{
				{
					PropertyID:      1,
					PropertyName:    "property_1",
					IntegrationType: "PM_DEPENDENT",
				},
				{
					PropertyID:      2,
					PropertyName:    "property_2",
					IntegrationType: "PM_DEPENDENT",
				},
				{
					PropertyID:      3,
					PropertyName:    "property_3",
					IntegrationType: "PM_DEPENDENT",
				},
			},
			DatasetFields: []datastream.DataSetField{
				{
					DatasetFieldID:          1001,
					DatasetFieldName:        "dataset_field_name_1",
					DatasetFieldDescription: "dataset_field_desc_1",
				},
				{
					DatasetFieldID:          1002,
					DatasetFieldName:        "dataset_field_name_2",
					DatasetFieldDescription: "dataset_field_desc_2",
				},
				{
					DatasetFieldID:          2000,
					DatasetFieldName:        "dataset_field_name_1",
					DatasetFieldDescription: "dataset_field_desc_1",
				},
				{
					DatasetFieldID:          2001,
					DatasetFieldName:        "dataset_field_name_2",
					DatasetFieldDescription: "dataset_field_desc_2",
				},
			},
			Destination: datastream.Destination{
				Bucket:          "s3_test_bucket",
				DestinationType: datastream.DestinationTypeS3,
				DisplayName:     "s3_test_connector_name",
				Path:            "s3_test_path",
				Region:          "s3_test_region",
			},
			DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
			LatestVersion:         1,
			ProductID:             "Download_Delivery",
			CreatedBy:             "johndoe",
			CreatedDate:           "10-07-2020 12:19:02 GMT",
			StreamStatus:          datastream.StreamStatusActivating,
			ModifiedBy:            "janesmith",
			ModifiedDate:          "15-07-2020 05:51:52 GMT",
			IntegrationType:       "PM_DEPENDENT",
		}

		updateStreamRequest := datastream.UpdateStreamRequest{
			StreamID: 12321,
			Activate: true,
			LogType:  datastream.LogTypeCDN,
			StreamConfiguration: datastream.StreamConfiguration{
				DeliveryConfiguration: datastream.DeliveryConfiguration{
					Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
					Format:    datastream.FormatTypeStructured,
					Frequency: datastream.Frequency{
						IntervalInSeconds: datastream.IntervalInSeconds30,
					},
					UploadFilePrefix: "prefix_updated",
					UploadFileSuffix: "suf_updated",
				},
				Destination: datastream.AbstractConnector(
					&datastream.S3Connector{
						AccessKey:       "s3_test_access_key",
						Bucket:          "s3_test_bucket_updated",
						DisplayName:     "s3_test_connector_name_updated",
						Path:            "s3_test_path",
						Region:          "s3_test_region",
						SecretAccessKey: "s3_test_secret_key",
					},
				),
				ContractID: streamConfiguration.ContractID,
				DatasetFields: []datastream.DatasetFieldID{
					{
						DatasetFieldID: 2000,
					},
					{
						DatasetFieldID: 1002,
					},
					{
						DatasetFieldID: 2001,
					},
					{
						DatasetFieldID: 1001,
					},
				},
				NotificationEmails: []string{"test_email1_updated@akamai.com", "test_email2@akamai.com"},
				Properties:         streamConfiguration.Properties,
				StreamName:         "test_stream_with_updated",
			},
		}

		modifyResponse := func(r datastream.DetailedStreamVersion, opt func(r *datastream.DetailedStreamVersion)) *datastream.DetailedStreamVersion {
			opt(&r)
			return &r
		}

		getStreamResponseActivated := &datastream.DetailedStreamVersion{
			StreamStatus:          datastream.StreamStatusActivated,
			DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
			Destination: datastream.Destination{
				Bucket:          "s3_test_bucket",
				DestinationType: datastream.DestinationTypeS3,
				DisplayName:     "s3_test_connector_name",
				Path:            "s3_test_path",
				Region:          "s3_test_region",
			},
			ContractID:  streamConfiguration.ContractID,
			CreatedBy:   "johndoe",
			CreatedDate: "10-07-2020 12:19:02 GMT",
			DatasetFields: []datastream.DataSetField{
				{
					DatasetFieldID:          1001,
					DatasetFieldName:        "dataset_field_name_1",
					DatasetFieldDescription: "dataset_field_desc_1",
				},
				{
					DatasetFieldID:          1002,
					DatasetFieldName:        "dataset_field_name_2",
					DatasetFieldDescription: "dataset_field_desc_2",
				},
				{
					DatasetFieldID:          2000,
					DatasetFieldName:        "dataset_field_name_1",
					DatasetFieldDescription: "dataset_field_desc_1",
				},
				{
					DatasetFieldID:          2001,
					DatasetFieldName:        "dataset_field_name_2",
					DatasetFieldDescription: "dataset_field_desc_2",
				},
			},
			NotificationEmails: streamConfiguration.NotificationEmails,
			GroupID:            streamConfiguration.GroupID,
			ModifiedBy:         "janesmith",
			ModifiedDate:       "15-07-2020 05:51:52 GMT",
			ProductID:          "Download_Delivery",
			Properties: []datastream.Property{
				{
					PropertyID:      1,
					PropertyName:    "property_1",
					IntegrationType: "PM_DEPENDENT",
				},
				{
					PropertyID:      2,
					PropertyName:    "property_2",
					IntegrationType: "PM_DEPENDENT",
				},
				{
					PropertyID:      3,
					PropertyName:    "property_3",
					IntegrationType: "PM_DEPENDENT",
				},
			},
			StreamID:        updateStreamResponse.StreamID,
			StreamName:      streamConfiguration.StreamName,
			StreamVersion:   updateStreamResponse.StreamVersion,
			IntegrationType: "PM_DEPENDENT",
		}

		getStreamResponseStreamActivating := modifyResponse(*getStreamResponseActivated, func(r *datastream.DetailedStreamVersion) {
			r.StreamStatus = datastream.StreamStatusActivating
		})

		getStreamResponseStreamActivatingAfterUpdate := modifyResponse(*getStreamResponseActivated, func(r *datastream.DetailedStreamVersion) {
			r.DeliveryConfiguration = datastream.DeliveryConfiguration{
				Delimiter:        updateStreamRequest.StreamConfiguration.DeliveryConfiguration.Delimiter,
				Format:           updateStreamRequest.StreamConfiguration.DeliveryConfiguration.Format,
				Frequency:        updateStreamRequest.StreamConfiguration.DeliveryConfiguration.Frequency,
				UploadFilePrefix: updateStreamRequest.StreamConfiguration.DeliveryConfiguration.UploadFilePrefix,
				UploadFileSuffix: updateStreamRequest.StreamConfiguration.DeliveryConfiguration.UploadFileSuffix,
			}
			r.NotificationEmails = updateStreamRequest.StreamConfiguration.NotificationEmails
			r.StreamName = updateStreamRequest.StreamConfiguration.StreamName
			r.Destination = datastream.Destination{

				Bucket:          "s3_test_bucket_updated",
				DestinationType: datastream.DestinationTypeS3,
				DisplayName:     "s3_test_connector_name_updated",
				Path:            "s3_test_path",
				Region:          "s3_test_region",
			}
			r.DatasetFields = []datastream.DataSetField{
				{
					DatasetFieldID:          2000,
					DatasetFieldName:        "dataset_field_name_1",
					DatasetFieldDescription: "dataset_field_desc_1",
				},
				{
					DatasetFieldID:          1002,
					DatasetFieldName:        "dataset_field_name_2",
					DatasetFieldDescription: "dataset_field_desc_2",
				},
				{
					DatasetFieldID:          2001,
					DatasetFieldName:        "dataset_field_name_2",
					DatasetFieldDescription: "dataset_field_desc_2",
				},
				{
					DatasetFieldID:          1001,
					DatasetFieldName:        "dataset_field_name_1",
					DatasetFieldDescription: "dataset_field_desc_1",
				},
			}
		})

		getStreamResponseStreamActivatedAfterUpdate := modifyResponse(*getStreamResponseStreamActivatingAfterUpdate, func(r *datastream.DetailedStreamVersion) {
			r.StreamStatus = datastream.StreamStatusActivated
		})

		getStreamResponseDeactivating := modifyResponse(*getStreamResponseStreamActivatedAfterUpdate, func(r *datastream.DetailedStreamVersion) {
			r.StreamStatus = datastream.StreamStatusDeactivating
		})

		getStreamResponseDeactivated := modifyResponse(*getStreamResponseStreamActivatedAfterUpdate, func(r *datastream.DetailedStreamVersion) {
			r.StreamStatus = datastream.StreamStatusDeactivated
		})

		getStreamRequest := datastream.GetStreamRequest{
			StreamID: streamID,
			LogType:  datastream.LogTypeCDN,
		}

		client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
			Return(updateStreamResponse, nil)

		// for waitForStreamStatusChange
		client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
			Return(getStreamResponseStreamActivating, nil).
			Times(3)

		// first for finishing waitForStreamStatusChange
		// second for complete CreateStream
		// third for reading resource state
		// fourth for reading stream status in UpdateStream
		client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
			Return(getStreamResponseActivated, nil).
			Times(4)

		client.DataStream.On("UpdateStream", testutils.MockContext, updateStreamRequest).
			Return(updateStreamResponse, nil).
			Once()

		// for waitForStreamStatusChange
		client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
			Return(getStreamResponseStreamActivatedAfterUpdate, nil).
			Times(3)

		// first for finishing waitForStreamStatusChange in UpdateStream
		// second for reading resource state after UpdateStream
		// third for reading stream status in DeleteStream
		client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
			Return(getStreamResponseStreamActivatedAfterUpdate, nil).
			Times(3)

		client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{
			StreamID: streamID,
			LogType:  datastream.LogTypeCDN,
		}).Return(' ', nil).Once()

		client.DataStream.On("DeactivateStream", testutils.MockContext, datastream.DeactivateStreamRequest{
			StreamID: 12321,
			LogType:  datastream.LogTypeCDN,
		}).Return(&datastream.DetailedStreamVersion{
			StreamID:      streamID,
			StreamVersion: 1,
		}, nil).Once()

		// for waitForStreamStatusChange
		client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
			Return(getStreamResponseDeactivating, nil).
			Times(3)

		// for finishing waitForStreamStatusChange
		client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
			Return(getStreamResponseDeactivated, nil).
			Once()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream.tf"),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_datastream.s", "id", strconv.FormatInt(streamID, 10)),
						resource.TestCheckResourceAttr("akamai_datastream.s", "active", "true"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "collect_midgress", "false"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.#", "1"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.field_delimiter", string(datastream.DelimiterTypeSpace)),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.format", string(datastream.FormatTypeStructured)),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.upload_file_prefix", "pre"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.upload_file_suffix", "suf"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.frequency.#", "1"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.frequency.0.interval_in_secs", "30"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", "test_contract"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.#", "4"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.0", "1001"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.1", "1002"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.2", "2000"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.3", "2001"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.#", "2"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.0", "test_email1@akamai.com"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.1", "test_email2@akamai.com"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", "1337"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "properties.#", "3"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "stream_name", "test_stream"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.#", "1"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.access_key", "s3_test_access_key"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.bucket", "s3_test_bucket"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.display_name", "s3_test_connector_name"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.path", "s3_test_path"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.region", "s3_test_region"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.secret_access_key", "s3_test_secret_key"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "integration_type", "PM_DEPENDENT"),
					),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/update_stream.tf"),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_datastream.s", "id", strconv.FormatInt(streamID, 10)),
						resource.TestCheckResourceAttr("akamai_datastream.s", "active", "true"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "collect_midgress", "false"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.#", "1"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.field_delimiter", string(datastream.DelimiterTypeSpace)),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.format", string(datastream.FormatTypeStructured)),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.upload_file_prefix", "prefix_updated"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.upload_file_suffix", "suf_updated"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.frequency.#", "1"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.frequency.0.interval_in_secs", "30"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", "test_contract"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.#", "4"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.0", "2000"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.1", "1002"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.2", "2001"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.3", "1001"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.#", "2"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.0", "test_email1_updated@akamai.com"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.1", "test_email2@akamai.com"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", "1337"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "properties.#", "3"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "stream_name", "test_stream_with_updated"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.#", "1"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.access_key", "s3_test_access_key"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.bucket", "s3_test_bucket_updated"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.display_name", "s3_test_connector_name_updated"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.path", "s3_test_path"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.region", "s3_test_region"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.secret_access_key", "s3_test_secret_key"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "integration_type", "PM_DEPENDENT"),
					),
				},
			},
		})

		client.DataStream.AssertExpectations(t)
	})
}

func TestResourceUpdate(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		CreateStreamActive bool
		UpdateStreamActive bool
	}{
		"create active, update active": {
			CreateStreamActive: true,
			UpdateStreamActive: true,
		},
		"create active, update inactive": {
			CreateStreamActive: true,
			UpdateStreamActive: false,
		},
		"create inactive, update active": {
			CreateStreamActive: false,
			UpdateStreamActive: true,
		},
	}
	streamConfiguration := datastream.StreamConfiguration{
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
			Format:    datastream.FormatTypeStructured,
			Frequency: datastream.Frequency{
				IntervalInSeconds: datastream.IntervalInSeconds30,
			},
			UploadFilePrefix: "pre",
			UploadFileSuffix: "suf",
		},
		Destination: datastream.AbstractConnector(
			&datastream.OracleCloudStorageConnector{
				AccessKey:       "access_key",
				Bucket:          "bucket",
				DisplayName:     "display_name",
				Namespace:       "namespace",
				Path:            "path",
				Region:          "region",
				SecretAccessKey: "secret_access_key",
			},
		),
		ContractID: "test_contract",
		DatasetFields: []datastream.DatasetFieldID{
			{
				DatasetFieldID: 1001,
			},
		},
		GroupID: 1337,
		Properties: []datastream.PropertyID{
			{
				PropertyID: 1,
			},
		},
		StreamName: "test_stream",
	}
	streamConfigurationFactory := func() datastream.StreamConfiguration {
		return streamConfiguration
	}

	createStreamRequestFactory := func(activateNow bool) datastream.CreateStreamRequest {
		return datastream.CreateStreamRequest{
			LogType:             datastream.LogTypeCDN,
			StreamConfiguration: streamConfigurationFactory(),
			Activate:            activateNow,
		}
	}

	updateStreamResponse := &datastream.DetailedStreamVersion{
		StreamName:    streamConfiguration.StreamName,
		StreamID:      streamID,
		StreamVersion: 2,
		GroupID:       streamConfiguration.GroupID,
		ContractID:    streamConfiguration.ContractID,
		Properties: []datastream.Property{
			{
				PropertyID:   1,
				PropertyName: "property_1",
			},
		},
		DatasetFields: []datastream.DataSetField{
			{
				DatasetFieldID:          1001,
				DatasetFieldName:        "dataset_field_name_1",
				DatasetFieldDescription: "dataset_field_desc_1",
			},
		},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeOracle,
			Bucket:          "bucket",
			DisplayName:     "display_name",
			Namespace:       "namespace",
			Path:            "path",
			Region:          "region",
		},
		DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
		LatestVersion:         2,
		ProductID:             "Download_Delivery",
		CreatedBy:             "johndoe",
		CreatedDate:           "10-07-2020 12:19:02 GMT",
		StreamStatus:          datastream.StreamStatusActivating,
		ModifiedBy:            "janesmith",
		ModifiedDate:          "15-07-2020 05:51:52 GMT",
	}

	responseFactory := func(activationStatus datastream.StreamStatus) *datastream.DetailedStreamVersion {
		return &datastream.DetailedStreamVersion{
			StreamStatus: activationStatus,
			DeliveryConfiguration: datastream.DeliveryConfiguration{
				Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
				Format:    datastream.FormatTypeStructured,
				Frequency: datastream.Frequency{
					IntervalInSeconds: datastream.IntervalInSeconds30,
				},
				UploadFilePrefix: "pre",
				UploadFileSuffix: "suf",
			},
			Destination: datastream.Destination{
				Bucket:          "bucket",
				DisplayName:     "display_name",
				DestinationType: datastream.DestinationTypeOracle,
				Namespace:       "namespace",
				Path:            "path",
				Region:          "region",
			},
			ContractID: "test_contract",
			DatasetFields: []datastream.DataSetField{
				{
					DatasetFieldID:          1001,
					DatasetFieldName:        "dataset_field_name_1",
					DatasetFieldDescription: "dataset_field_desc_1",
				},
			},
			GroupID: 1337,
			Properties: []datastream.Property{
				{
					PropertyID:   1,
					PropertyName: "property_1",
				},
			},
			StreamID:      streamID,
			StreamName:    "test_stream",
			StreamVersion: 1,
			LatestVersion: 1,
			ProductID:     "API_Acceleration",
		}
	}

	commonChecks := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr("akamai_datastream.s", "id", strconv.FormatInt(streamID, 10)),
		resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.#", "1"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.field_delimiter", string(datastream.DelimiterTypeSpace)),
		resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.format", string(datastream.FormatTypeStructured)),
		resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.upload_file_prefix", "pre"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.upload_file_suffix", "suf"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.frequency.#", "1"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.frequency.0.interval_in_secs", "30"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", "test_contract"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.#", "1"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", "1337"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "properties.#", "1"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "stream_name", "test_stream"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "oracle_connector.#", "1"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "oracle_connector.0.access_key", "access_key"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "oracle_connector.0.bucket", "bucket"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "oracle_connector.0.compress_logs", "false"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "oracle_connector.0.display_name", "display_name"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "oracle_connector.0.namespace", "namespace"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "oracle_connector.0.path", "path"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "oracle_connector.0.region", "region"),
		resource.TestCheckResourceAttr("akamai_datastream.s", "oracle_connector.0.secret_access_key", "secret_access_key"),
	)

	type mockConfig struct {
		status  datastream.StreamStatus
		repeats int
	}

	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	activateStreamRequest := datastream.ActivateStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deactivateStreamRequest := datastream.DeactivateStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deleteStreamRequest := datastream.DeleteStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	configureMock := func(m *datastream.Mock, statuses ...mockConfig) {
		for _, statusConfig := range statuses {
			m.On("GetStream", testutils.MockContext, getStreamRequest).
				Return(responseFactory(statusConfig.status), nil).
				Times(statusConfig.repeats)
		}
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := edgegrid.NewTestClient()
			m.DataStream.On("CreateStream", testutils.MockContext, createStreamRequestFactory(test.CreateStreamActive)).
				Return(updateStreamResponse, nil).
				Once()

			createStreamFilenameSuffix, updateStreamFilenameSuffix := "", ""
			if test.CreateStreamActive {
				createStreamFilenameSuffix = "active"

				configureMock(m.DataStream, []mockConfig{
					{status: datastream.StreamStatusActivating, repeats: 1},
					{status: datastream.StreamStatusActivated, repeats: 5},
				}...)
			} else {
				createStreamFilenameSuffix = "inactive"

				configureMock(m.DataStream, []mockConfig{
					{status: datastream.StreamStatusInactive, repeats: 6},
				}...)
			}

			if test.UpdateStreamActive {
				updateStreamFilenameSuffix = "active"

				if test.CreateStreamActive {
					configureMock(m.DataStream, []mockConfig{
						{status: datastream.StreamStatusActivated, repeats: 2},
						{status: datastream.StreamStatusActivating, repeats: 1},
						{status: datastream.StreamStatusActivated, repeats: 3},
					}...)
				} else {
					m.DataStream.On("ActivateStream", testutils.MockContext, activateStreamRequest).
						Return(&datastream.DetailedStreamVersion{
							StreamVersion: updateStreamResponse.StreamVersion,
						}, nil).
						Once()

					configureMock(m.DataStream, []mockConfig{
						{status: datastream.StreamStatusActivating, repeats: 1},
						{status: datastream.StreamStatusActivated, repeats: 5},
					}...)
				}
			} else {
				updateStreamFilenameSuffix = "inactive"

				if test.CreateStreamActive {
					configureMock(m.DataStream, []mockConfig{
						{status: datastream.StreamStatusActivated, repeats: 2},
						{status: datastream.StreamStatusDeactivating, repeats: 1},
						{status: datastream.StreamStatusDeactivated, repeats: 4},
					}...)
				}
			}

			// DeleteStream method will deactivate the stream
			m.DataStream.On("DeactivateStream", testutils.MockContext, deactivateStreamRequest).
				Return(&datastream.DetailedStreamVersion{
					StreamVersion: updateStreamResponse.StreamVersion,
				}, nil).
				Once()

			// waitForStreamStatusChange in DeleteStream
			configureMock(m.DataStream, []mockConfig{
				{status: datastream.StreamStatusDeactivating, repeats: 1},
				{status: datastream.StreamStatusDeactivated, repeats: 1},
			}...)

			m.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
				Return(' ', nil).
				Once()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(m, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config: testutils.LoadFixtureStringf(t, "testdata/TestResourceStream/update_resource/create_stream_%s.tf", createStreamFilenameSuffix),
						Check: resource.ComposeTestCheckFunc(
							commonChecks,
							resource.TestCheckResourceAttr("akamai_datastream.s", "active", strconv.FormatBool(test.CreateStreamActive)),
						),
					},
					{
						Config: testutils.LoadFixtureStringf(t, "testdata/TestResourceStream/update_resource/update_stream_%s.tf", updateStreamFilenameSuffix),
						Check: resource.ComposeTestCheckFunc(
							commonChecks,
							resource.TestCheckResourceAttr("akamai_datastream.s", "active", strconv.FormatBool(test.UpdateStreamActive)),
						),
					},
				},
			})

			m.DataStream.AssertExpectations(t)
		})
	}
}

func optionalCDNStreamConfiguration(streamName string) datastream.StreamConfiguration {
	return datastream.StreamConfiguration{
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
			Format:    datastream.FormatTypeStructured,
			Frequency: datastream.Frequency{
				IntervalInSeconds: datastream.IntervalInSeconds30,
			},
			UploadFilePrefix: "pre",
			UploadFileSuffix: "suf",
		},
		Destination: datastream.AbstractConnector(
			&datastream.S3Connector{
				AccessKey:       "s3_test_access_key",
				Bucket:          "s3_test_bucket",
				DisplayName:     "s3_test_connector_name",
				Path:            "s3_test_path",
				Region:          "s3_test_region",
				SecretAccessKey: "s3_test_secret_key",
			},
		),
		DatasetFields: []datastream.DatasetFieldID{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		Properties: []datastream.PropertyID{
			{PropertyID: 1},
			{PropertyID: 2},
			{PropertyID: 3},
		},
		StreamName: streamName,
	}
}

// TestResourceStreamDeletedOutsideTerraform checks that a stream that doesn't exist anymore is removed from the state
// when it is refreshed, instead of failing the plan.
func TestResourceStreamDeletedOutsideTerraform(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	// reusable response for GetStream – no contractId / groupId
	// fields must match the fixture exactly to produce an empty plan.
	getStreamResp := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamName:    "test_stream",
		StreamVersion: 1,
		LatestVersion: 1,
		StreamStatus:  datastream.StreamStatusDeactivated,
		CreatedBy:     "johndoe",
		CreatedDate:   "10-07-2020 12:19:02 GMT",
		ModifiedBy:    "janesmith",
		ModifiedDate:  "15-07-2020 05:51:52 GMT",
		ProductID:     "Download_Delivery",
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		Properties: []datastream.Property{
			{PropertyID: 1, PropertyName: "property_1"},
			{PropertyID: 2, PropertyName: "property_2"},
			{PropertyID: 3, PropertyName: "property_3"},
		},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3,
			DisplayName:     "s3_test_connector_name",
			Bucket:          "s3_test_bucket",
			Path:            "s3_test_path",
			Region:          "s3_test_region",
		},
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Delimiter:        datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
			Format:           datastream.FormatTypeStructured,
			Frequency:        datastream.Frequency{IntervalInSeconds: datastream.IntervalInSeconds30},
			UploadFilePrefix: "pre",
			UploadFileSuffix: "suf",
		},
	}

	createStreamRequest := datastream.CreateStreamRequest{
		LogType:             datastream.LogTypeCDN,
		Activate:            false,
		StreamConfiguration: optionalCDNStreamConfiguration("test_stream"),
	}
	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	// create.
	client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID}, nil).
		Once()

	// read (after create and post-apply refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)

	// read (refresh after the stream was deleted outside of Terraform)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return((*datastream.DetailedStreamVersion)(nil), fmt.Errorf("%w: %w: %w", datastream.ErrGetStream, datastream.ErrNotFound, &datastream.Error{
			Type:       "bad-request",
			Title:      "Bad Request",
			StatusCode: 400,
			Errors: []datastream.RequestErrors{{
				Type: "bad-request", Title: "Bad Request", Detail: "Stream is already deleted.Please provide valid stream.",
			}},
		})).
		Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_optional_ids.tf"),
				Check:  resource.TestCheckResourceAttr("akamai_datastream.s", "id", strconv.FormatInt(streamID, 10)),
			},
			{
				// the stream is removed from the state, so a plan would create it again.
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				RefreshPlanChecks: resource.RefreshPlanChecks{
					PostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("akamai_datastream.s", plancheck.ResourceActionCreate),
					},
				},
			},
		},
	})

	client.DataStream.AssertExpectations(t)
}

func TestResourceStreamOptionalContractAndGroup(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	// reusable response for GetStream – no contractId / groupId
	// fields must match the fixture exactly to produce an empty plan
	getStreamResp := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamName:    "test_stream",
		StreamVersion: 1,
		LatestVersion: 1,
		StreamStatus:  datastream.StreamStatusDeactivated,
		CreatedBy:     "johndoe",
		CreatedDate:   "10-07-2020 12:19:02 GMT",
		ModifiedBy:    "janesmith",
		ModifiedDate:  "15-07-2020 05:51:52 GMT",
		ProductID:     "Download_Delivery",
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		Properties: []datastream.Property{
			{PropertyID: 1, PropertyName: "property_1"},
			{PropertyID: 2, PropertyName: "property_2"},
			{PropertyID: 3, PropertyName: "property_3"},
		},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3,
			DisplayName:     "s3_test_connector_name",
			Bucket:          "s3_test_bucket",
			Path:            "s3_test_path",
			Region:          "s3_test_region",
		},
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Delimiter:        datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
			Format:           datastream.FormatTypeStructured,
			Frequency:        datastream.Frequency{IntervalInSeconds: datastream.IntervalInSeconds30},
			UploadFilePrefix: "pre",
			UploadFileSuffix: "suf",
		},
	}

	createStreamRequest := datastream.CreateStreamRequest{
		LogType:             datastream.LogTypeCDN,
		Activate:            false,
		StreamConfiguration: optionalCDNStreamConfiguration("test_stream"),
	}
	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deleteStreamRequest := datastream.DeleteStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	// create
	client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID}, nil).
		Once()

	// read (after create and post-apply refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)
	// read (delete pre-check)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Once()

	// delete
	client.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
		Return(nil).
		Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_optional_ids.tf"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", ""),
					resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", ""),
				),
			},
		},
	})

	client.DataStream.AssertExpectations(t)
}

func TestResourceStreamOptionalContractAndGroup_populatedFromAPI(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	// Config omits contract_id/group_id; API returns them — Computed must store API values.
	getStreamResp := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamName:    "test_stream",
		StreamVersion: 1,
		LatestVersion: 1,
		StreamStatus:  datastream.StreamStatusDeactivated,
		CreatedBy:     "johndoe",
		CreatedDate:   "10-07-2020 12:19:02 GMT",
		ModifiedBy:    "janesmith",
		ModifiedDate:  "15-07-2020 05:51:52 GMT",
		ProductID:     "Download_Delivery",
		ContractID:    "api_contract",
		GroupID:       1337,
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		Properties: []datastream.Property{
			{PropertyID: 1, PropertyName: "property_1"},
			{PropertyID: 2, PropertyName: "property_2"},
			{PropertyID: 3, PropertyName: "property_3"},
		},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3,
			DisplayName:     "s3_test_connector_name",
			Bucket:          "s3_test_bucket",
			Path:            "s3_test_path",
			Region:          "s3_test_region",
		},
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Delimiter:        datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
			Format:           datastream.FormatTypeStructured,
			Frequency:        datastream.Frequency{IntervalInSeconds: datastream.IntervalInSeconds30},
			UploadFilePrefix: "pre",
			UploadFileSuffix: "suf",
		},
	}

	createStreamRequest := datastream.CreateStreamRequest{
		LogType:             datastream.LogTypeCDN,
		Activate:            false,
		StreamConfiguration: optionalCDNStreamConfiguration("test_stream"),
	}
	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deleteStreamRequest := datastream.DeleteStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	// create
	client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID}, nil).
		Once()

	// read (after create and post-apply refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)
	// read (delete pre-check)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Once()

	// delete
	client.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
		Return(nil).
		Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_optional_ids.tf"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", "api_contract"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", "1337"),
				),
			},
		},
	})

	client.DataStream.AssertExpectations(t)
}

func TestResourceStreamContractAndGroupPreservedWhenAPIOmitsOnRead(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	streamConfiguration := optionalCDNStreamConfiguration("test_stream")
	streamConfiguration.ContractID = "test_contract"
	streamConfiguration.GroupID = 1337

	getStreamResp := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamName:    "test_stream",
		StreamVersion: 1,
		LatestVersion: 1,
		StreamStatus:  datastream.StreamStatusDeactivated,
		CreatedBy:     "johndoe",
		CreatedDate:   "10-07-2020 12:19:02 GMT",
		ModifiedBy:    "janesmith",
		ModifiedDate:  "15-07-2020 05:51:52 GMT",
		ProductID:     "Download_Delivery",
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		Properties: []datastream.Property{
			{PropertyID: 1, PropertyName: "property_1"},
			{PropertyID: 2, PropertyName: "property_2"},
			{PropertyID: 3, PropertyName: "property_3"},
		},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3,
			DisplayName:     "s3_test_connector_name",
			Bucket:          "s3_test_bucket",
			Path:            "s3_test_path",
			Region:          "s3_test_region",
		},
		DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
	}

	createStreamRequest := datastream.CreateStreamRequest{
		LogType:             datastream.LogTypeCDN,
		Activate:            false,
		StreamConfiguration: streamConfiguration,
	}
	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deleteStreamRequest := datastream.DeleteStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	// create
	client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID}, nil).
		Once()

	// read (after create and post-apply refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)
	// read (plan-only refresh and delete pre-check)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)

	// delete
	client.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
		Return(nil).
		Once()

	tfConfig := testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_inactive.tf")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: tfConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", "test_contract"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", "1337"),
				),
			},
			{
				Config:   tfConfig,
				PlanOnly: true,
			},
		},
	})

	client.DataStream.AssertExpectations(t)
}

func TestResourceImportContractAndGroupPreservedWhenAPIOmitsOnRead(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	streamConfiguration := optionalCDNStreamConfiguration("test_stream")
	streamConfiguration.ContractID = "test_contract"
	streamConfiguration.GroupID = 1337

	getStreamResp := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamName:    "test_stream",
		StreamVersion: 1,
		LatestVersion: 1,
		StreamStatus:  datastream.StreamStatusDeactivated,
		CreatedBy:     "johndoe",
		CreatedDate:   "10-07-2020 12:19:02 GMT",
		ModifiedBy:    "janesmith",
		ModifiedDate:  "15-07-2020 05:51:52 GMT",
		ProductID:     "Download_Delivery",
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		Properties: []datastream.Property{
			{PropertyID: 1, PropertyName: "property_1"},
			{PropertyID: 2, PropertyName: "property_2"},
			{PropertyID: 3, PropertyName: "property_3"},
		},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3,
			DisplayName:     "s3_test_connector_name",
			Bucket:          "s3_test_bucket",
			Path:            "s3_test_path",
			Region:          "s3_test_region",
		},
		DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
	}

	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deleteStreamRequest := datastream.DeleteStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	// read (import refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Once()
	// read (delete pre-check)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Once()
	client.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
		Return(nil).
		Once()

	tfConfig := testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_inactive.tf")

	// RES-10: import refresh must preserve contract_id/group_id from config when the API omits them.
	// Post-import empty plan is also covered by TestResourceStreamContractAndGroupPreservedWhenAPIOmitsOnRead
	// and TestResourceStreamI775NoDriftWhenAPIOmitsFieldsOnRefresh (apply + PlanOnly refresh path).
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config:             tfConfig,
				ResourceName:       "akamai_datastream.s",
				ImportState:        true,
				ImportStateId:      strconv.FormatInt(streamID, 10),
				ImportStateVerify:  false,
				ImportStatePersist: true,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "id", strconv.FormatInt(streamID, 10)),
					resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", "test_contract"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", "1337"),
				),
			},
		},
	})

	client.DataStream.AssertExpectations(t)
}

func TestResourceImportUploadFilePrefixPreservedWhenAPIOmitsOnRead(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	streamConfiguration := optionalCDNStreamConfiguration("test_stream")
	streamConfiguration.ContractID = "test_contract"
	streamConfiguration.GroupID = 1337

	getStreamResp := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamName:    "test_stream",
		StreamVersion: 1,
		LatestVersion: 1,
		StreamStatus:  datastream.StreamStatusDeactivated,
		CreatedBy:     "johndoe",
		CreatedDate:   "10-07-2020 12:19:02 GMT",
		ModifiedBy:    "janesmith",
		ModifiedDate:  "15-07-2020 05:51:52 GMT",
		ProductID:     "Download_Delivery",
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		Properties: []datastream.Property{
			{PropertyID: 1, PropertyName: "property_1"},
			{PropertyID: 2, PropertyName: "property_2"},
			{PropertyID: 3, PropertyName: "property_3"},
		},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3,
			DisplayName:     "s3_test_connector_name",
			Bucket:          "s3_test_bucket",
			Path:            "s3_test_path",
			Region:          "s3_test_region",
		},
		DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
	}
	// Import refresh must preserve configured prefix/suffix via RawConfig when state is empty.
	getStreamResp.DeliveryConfiguration.UploadFilePrefix = ""
	getStreamResp.DeliveryConfiguration.UploadFileSuffix = ""

	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deleteStreamRequest := datastream.DeleteStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	// read (import refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Once()
	// read (delete pre-check)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Once()
	client.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
		Return(nil).
		Once()

	tfConfig := testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_inactive.tf")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config:             tfConfig,
				ResourceName:       "akamai_datastream.s",
				ImportState:        true,
				ImportStateId:      strconv.FormatInt(streamID, 10),
				ImportStateVerify:  false,
				ImportStatePersist: true,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "id", strconv.FormatInt(streamID, 10)),
					resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.upload_file_prefix", "pre"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.upload_file_suffix", "suf"),
				),
			},
		},
	})

	client.DataStream.AssertExpectations(t)
}

// TestResourceStreamI775NoDriftWhenAPIOmitsFieldsOnRefresh reproduces
// https://github.com/akamai/terraform-provider-akamai/issues/775: after apply the
// API may omit contractId/groupId and later omit integration_type on refresh,
// which must not cause perpetual in-place updates.
func TestResourceStreamI775NoDriftWhenAPIOmitsFieldsOnRefresh(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	streamConfiguration := optionalCDNStreamConfiguration("test_stream")
	streamConfiguration.ContractID = "test_contract"
	streamConfiguration.GroupID = 1337

	baseGetStreamResp := func() *datastream.DetailedStreamVersion {
		return &datastream.DetailedStreamVersion{
			StreamID:      streamID,
			StreamName:    "test_stream",
			StreamVersion: 1,
			LatestVersion: 1,
			StreamStatus:  datastream.StreamStatusDeactivated,
			CreatedBy:     "johndoe",
			CreatedDate:   "10-07-2020 12:19:02 GMT",
			ModifiedBy:    "janesmith",
			ModifiedDate:  "15-07-2020 05:51:52 GMT",
			ProductID:     "Download_Delivery",
			DatasetFields: []datastream.DataSetField{
				{DatasetFieldID: 1001},
				{DatasetFieldID: 1002},
				{DatasetFieldID: 2000},
				{DatasetFieldID: 2001},
			},
			NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
			Properties: []datastream.Property{
				{PropertyID: 1, PropertyName: "property_1"},
				{PropertyID: 2, PropertyName: "property_2"},
				{PropertyID: 3, PropertyName: "property_3"},
			},
			Destination: datastream.Destination{
				DestinationType: datastream.DestinationTypeS3,
				DisplayName:     "s3_test_connector_name",
				Bucket:          "s3_test_bucket",
				Path:            "s3_test_path",
				Region:          "s3_test_region",
			},
			DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
		}
	}

	getStreamWithIntegrationType := baseGetStreamResp()
	getStreamWithIntegrationType.IntegrationType = "DS_MANAGED"

	getStreamOmittingIdentifiers := baseGetStreamResp()

	createStreamRequest := datastream.CreateStreamRequest{
		LogType:             datastream.LogTypeCDN,
		Activate:            false,
		StreamConfiguration: streamConfiguration,
	}
	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deleteStreamRequest := datastream.DeleteStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID}, nil).
		Once()
	// read after create (integration_type from API)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamWithIntegrationType, nil).
		Once()
	// read (plan-only refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamOmittingIdentifiers, nil).
		Once()
	// read (plan-only refresh and delete pre-check)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamOmittingIdentifiers, nil).
		Times(2)
	client.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
		Return(nil).
		Once()

	tfConfig := testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_inactive.tf")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: tfConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", "test_contract"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", "1337"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "integration_type", "DS_MANAGED"),
				),
			},
			{
				Config:   tfConfig,
				PlanOnly: true,
			},
		},
	})

	client.DataStream.AssertExpectations(t)
}

// TestResourceStreamI775ExactBugReportSymptoms reproduces the exact symptoms from
// https://github.com/akamai/terraform-provider-akamai/issues/775:
// config uses ctr_/grp_ prefixes; GET returns empty contractId and groupId 0;
// state must keep configured IDs and the next plan must be empty.
func TestResourceStreamI775ExactBugReportSymptoms(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	streamConfiguration := optionalCDNStreamConfiguration("test_stream")
	streamConfiguration.ContractID = "test_contract"
	streamConfiguration.GroupID = 1337

	getStreamResp := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamName:    "test_stream",
		StreamVersion: 1,
		LatestVersion: 1,
		StreamStatus:  datastream.StreamStatusDeactivated,
		CreatedBy:     "johndoe",
		CreatedDate:   "10-07-2020 12:19:02 GMT",
		ModifiedBy:    "janesmith",
		ModifiedDate:  "15-07-2020 05:51:52 GMT",
		ProductID:     "Download_Delivery",
		// Exact I#775 Read symptom: API omits/zeros identifiers.
		ContractID: "",
		GroupID:    0,
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		Properties: []datastream.Property{
			{PropertyID: 1, PropertyName: "property_1"},
			{PropertyID: 2, PropertyName: "property_2"},
			{PropertyID: 3, PropertyName: "property_3"},
		},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3,
			DisplayName:     "s3_test_connector_name",
			Bucket:          "s3_test_bucket",
			Path:            "s3_test_path",
			Region:          "s3_test_region",
		},
		DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
		IntegrationType:       "DS_MANAGED",
	}

	createStreamRequest := datastream.CreateStreamRequest{
		LogType:             datastream.LogTypeCDN,
		Activate:            false,
		StreamConfiguration: streamConfiguration,
	}
	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deleteStreamRequest := datastream.DeleteStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	// create
	client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID}, nil).
		Once()

	// read (after create and post-apply refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)
	// read (plan-only refresh and delete pre-check)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)

	// delete
	client.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
		Return(nil).
		Once()

	tfConfig := testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_inactive_prefixed_ids.tf")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: tfConfig,
				Check: resource.ComposeTestCheckFunc(
					// DiffSuppress strips prefixes; state stores unprefixed values.
					resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", "test_contract"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", "1337"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "integration_type", "DS_MANAGED"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "stream_version", "1"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "latest_version", "1"),
				),
			},
			{
				Config:   tfConfig,
				PlanOnly: true,
			},
		},
	})

	client.DataStream.AssertExpectations(t)
}

// TestResourceStreamI775NoDriftWhenAPIReturnsOnlyGroupZero covers the partial I#775 case
// where contractId is present on GET but groupId is 0.
func TestResourceStreamI775NoDriftWhenAPIReturnsOnlyGroupZero(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	streamConfiguration := optionalCDNStreamConfiguration("test_stream")
	streamConfiguration.ContractID = "test_contract"
	streamConfiguration.GroupID = 1337

	getStreamResp := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamName:    "test_stream",
		StreamVersion: 1,
		LatestVersion: 1,
		StreamStatus:  datastream.StreamStatusDeactivated,
		CreatedBy:     "johndoe",
		CreatedDate:   "10-07-2020 12:19:02 GMT",
		ModifiedBy:    "janesmith",
		ModifiedDate:  "15-07-2020 05:51:52 GMT",
		ProductID:     "Download_Delivery",
		ContractID:    "test_contract",
		GroupID:       0,
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		Properties: []datastream.Property{
			{PropertyID: 1, PropertyName: "property_1"},
			{PropertyID: 2, PropertyName: "property_2"},
			{PropertyID: 3, PropertyName: "property_3"},
		},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3,
			DisplayName:     "s3_test_connector_name",
			Bucket:          "s3_test_bucket",
			Path:            "s3_test_path",
			Region:          "s3_test_region",
		},
		DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
		IntegrationType:       "DS_MANAGED",
	}

	createStreamRequest := datastream.CreateStreamRequest{
		LogType:             datastream.LogTypeCDN,
		Activate:            false,
		StreamConfiguration: streamConfiguration,
	}
	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deleteStreamRequest := datastream.DeleteStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	// create
	client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID}, nil).
		Once()

	// read (after create and post-apply refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)
	// read (plan-only refresh and delete pre-check)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)

	// delete
	client.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
		Return(nil).
		Once()

	tfConfig := testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_inactive.tf")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: tfConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", "test_contract"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", "1337"),
				),
			},
			{
				Config:   tfConfig,
				PlanOnly: true,
			},
		},
	})

	client.DataStream.AssertExpectations(t)
}

func TestResourceStreamUploadFilePrefixPreservedWhenAPIOmitsOnRead(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	streamConfiguration := optionalCDNStreamConfiguration("test_stream")
	streamConfiguration.ContractID = "test_contract"
	streamConfiguration.GroupID = 1337

	getStreamResp := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamName:    "test_stream",
		StreamVersion: 1,
		LatestVersion: 1,
		StreamStatus:  datastream.StreamStatusDeactivated,
		CreatedBy:     "johndoe",
		CreatedDate:   "10-07-2020 12:19:02 GMT",
		ModifiedBy:    "janesmith",
		ModifiedDate:  "15-07-2020 05:51:52 GMT",
		ProductID:     "Download_Delivery",
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		Properties: []datastream.Property{
			{PropertyID: 1, PropertyName: "property_1"},
			{PropertyID: 2, PropertyName: "property_2"},
			{PropertyID: 3, PropertyName: "property_3"},
		},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3,
			DisplayName:     "s3_test_connector_name",
			Bucket:          "s3_test_bucket",
			Path:            "s3_test_path",
			Region:          "s3_test_region",
		},
		DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
	}
	getStreamResp.DeliveryConfiguration.UploadFilePrefix = ""
	getStreamResp.DeliveryConfiguration.UploadFileSuffix = ""

	createStreamRequest := datastream.CreateStreamRequest{
		LogType:             datastream.LogTypeCDN,
		Activate:            false,
		StreamConfiguration: streamConfiguration,
	}
	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deleteStreamRequest := datastream.DeleteStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	// create
	client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID}, nil).
		Once()

	// read (after create and post-apply refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)
	// read (plan-only refresh and delete pre-check)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)

	// delete
	client.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
		Return(nil).
		Once()

	tfConfig := testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_inactive.tf")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: tfConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.upload_file_prefix", "pre"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_configuration.0.upload_file_suffix", "suf"),
				),
			},
			{
				Config:   tfConfig,
				PlanOnly: true,
			},
		},
	})

	client.DataStream.AssertExpectations(t)
}

func TestResourceStreamPropertiesOrderDiffSuppress(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	streamConfiguration := datastream.StreamConfiguration{
		CollectMidgress: false,
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
			Format:    datastream.FormatTypeStructured,
			Frequency: datastream.Frequency{
				IntervalInSeconds: 30,
			},
			UploadFilePrefix: "pre",
			UploadFileSuffix: "suf",
		},
		Destination: datastream.AbstractConnector(
			&datastream.S3Connector{
				AccessKey:       "s3_test_access_key",
				Bucket:          "s3_test_bucket",
				DisplayName:     "s3_test_connector_name",
				Path:            "s3_test_path",
				Region:          "s3_test_region",
				SecretAccessKey: "s3_test_secret_key",
			},
		),
		ContractID: "test_contract",
		DatasetFields: []datastream.DatasetFieldID{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		GroupID:            1337,
		Properties: []datastream.PropertyID{
			{PropertyID: 1},
			{PropertyID: 2},
			{PropertyID: 3},
		},
		StreamName: "test_stream",
	}

	getStreamResp := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamName:    "test_stream",
		StreamVersion: 1,
		LatestVersion: 1,
		StreamStatus:  datastream.StreamStatusDeactivated,
		CreatedBy:     "johndoe",
		CreatedDate:   "10-07-2020 12:19:02 GMT",
		ModifiedBy:    "janesmith",
		ModifiedDate:  "15-07-2020 05:51:52 GMT",
		ProductID:     "Download_Delivery",
		ContractID:    streamConfiguration.ContractID,
		GroupID:       streamConfiguration.GroupID,
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: streamConfiguration.NotificationEmails,
		Properties: []datastream.Property{
			{PropertyID: 1, PropertyName: "property_1"},
			{PropertyID: 2, PropertyName: "property_2"},
			{PropertyID: 3, PropertyName: "property_3"},
		},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3,
			DisplayName:     "s3_test_connector_name",
			Bucket:          "s3_test_bucket",
			Path:            "s3_test_path",
			Region:          "s3_test_region",
		},
		DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
	}

	createStreamRequest := datastream.CreateStreamRequest{
		LogType:             datastream.LogTypeCDN,
		Activate:            false,
		StreamConfiguration: streamConfiguration,
	}
	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deleteStreamRequest := datastream.DeleteStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	// create
	client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID}, nil).
		Once()

	// read (after create and post-apply refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)
	// read (plan-only refresh and delete pre-check)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)

	// delete
	client.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
		Return(nil).
		Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_inactive.tf"),
			},
			{
				// Reordered properties with the same membership must not produce a plan.
				Config:             testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_inactive_properties_reordered.tf"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})

	client.DataStream.AssertExpectations(t)
}

func TestResourceStreamOptionalContractAndGroup_update(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	getStreamResp := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamName:    "test_stream",
		StreamVersion: 1,
		LatestVersion: 1,
		StreamStatus:  datastream.StreamStatusDeactivated,
		CreatedBy:     "johndoe",
		CreatedDate:   "10-07-2020 12:19:02 GMT",
		ModifiedBy:    "janesmith",
		ModifiedDate:  "15-07-2020 05:51:52 GMT",
		ProductID:     "Download_Delivery",
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
			{DatasetFieldID: 2000},
			{DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		Properties: []datastream.Property{
			{PropertyID: 1, PropertyName: "property_1"},
			{PropertyID: 2, PropertyName: "property_2"},
			{PropertyID: 3, PropertyName: "property_3"},
		},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3,
			DisplayName:     "s3_test_connector_name",
			Bucket:          "s3_test_bucket",
			Path:            "s3_test_path",
			Region:          "s3_test_region",
		},
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Delimiter:        datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
			Format:           datastream.FormatTypeStructured,
			Frequency:        datastream.Frequency{IntervalInSeconds: datastream.IntervalInSeconds30},
			UploadFilePrefix: "pre",
			UploadFileSuffix: "suf",
		},
	}

	createStreamRequest := datastream.CreateStreamRequest{
		LogType:             datastream.LogTypeCDN,
		Activate:            false,
		StreamConfiguration: optionalCDNStreamConfiguration("test_stream"),
	}
	updateStreamRequest := datastream.UpdateStreamRequest{
		StreamID:            streamID,
		LogType:             datastream.LogTypeCDN,
		Activate:            false,
		StreamConfiguration: optionalCDNStreamConfiguration("test_stream_updated"),
	}
	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}
	deleteStreamRequest := datastream.DeleteStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	// create
	client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID}, nil).
		Once()
	// read (after create and post-apply refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(2)
	// update
	client.DataStream.On("UpdateStream", testutils.MockContext, updateStreamRequest).
		Run(func(_ mock.Arguments) {
			getStreamResp.StreamName = "test_stream_updated"
			getStreamResp.StreamVersion = 2
			getStreamResp.LatestVersion = 2
		}).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID, StreamVersion: 2}, nil).
		Once()
	// read (pre-update refresh, status gate, and post-update refresh)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Times(4)
	// read (delete pre-check)
	client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
		Return(getStreamResp, nil).
		Once()
	// delete
	client.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
		Return(nil).
		Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/create_stream_optional_ids.tf"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", ""),
					resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", ""),
				),
			},
			{
				Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/lifecycle/update_stream_optional_ids.tf"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "stream_name", "test_stream_updated"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", ""),
					resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", ""),
				),
			},
		},
	})

	client.DataStream.AssertExpectations(t)
}

func TestResourceStreamErrors(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		tfFile    string
		init      func(*datastream.Mock)
		withError *regexp.Regexp
	}{
		"missing required argument": {
			tfFile:    "testdata/TestResourceStream/errors/missing_required_argument/missing_required_argument.tf",
			withError: regexp.MustCompile("Missing required argument"),
		},
		"internal server error": {
			tfFile: "testdata/TestResourceStream/errors/internal_server_error/internal_server_error.tf",
			init: func(m *datastream.Mock) {
				m.On("CreateStream", testutils.MockContext, mock.Anything).
					Return(nil, fmt.Errorf("%w: request failed: %s", datastream.ErrCreateStream, errors.New("500")))
			},
			withError: regexp.MustCompile(datastream.ErrCreateStream.Error()),
		},
		"stream with this name already exists": {
			tfFile: "testdata/TestResourceStream/errors/stream_name_not_unique/stream_name_not_unique.tf",
			init: func(m *datastream.Mock) {
				m.On("CreateStream", testutils.MockContext, mock.Anything).
					Return(nil, fmt.Errorf("%w: %w", datastream.ErrCreateStream, &datastream.Error{
						Type:       "bad-request",
						Title:      "Bad Request",
						StatusCode: 400,
						Errors: []datastream.RequestErrors{
							{
								Type:   "bad-request",
								Title:  "Bad Request",
								Detail: "Stream with name test_stream already exists.",
							},
						},
					}))
			},
			withError: regexp.MustCompile("Stream with name test_stream already exists"),
		},
		"invalid email format": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_email/invalid_email.tf",
			withError: regexp.MustCompile("must be a valid email address"),
		},
		"2051 midgress field manually specified - json - splunk": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_dataset/json_config_midgress.tf",
			withError: regexp.MustCompile(`dataset field 2051 \(midgress\) cannot be manually specified in dataset_fields\. Use collect_midgress = true to enable midgress data collection`),
		},
		"2051 midgress field manually specified - structured - s3": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_dataset/structured_config_midgress.tf",
			withError: regexp.MustCompile(`dataset field 2051 \(midgress\) cannot be manually specified in dataset_fields\. Use collect_midgress = true to enable midgress data collection`),
		},
		"Only JSON supporting destination with STRUCTURED log format - TrafficPeak": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_log_format/trafficpeak_structured.tf",
			withError: regexp.MustCompile(`\'trafficpeak_connector\' supports only JSON log format`),
		},
		"Only JSON supporting destination with STRUCTURED log format - Dynatrace": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_log_format/dynatrace_structured.tf",
			withError: regexp.MustCompile(`\'dynatrace_connector\' supports only JSON log format`),
		},
		"Only JSON supporting destination with STRUCTURED log format - NewRelic": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_log_format/newrelic_structured.tf",
			withError: regexp.MustCompile(`\'new_relic_connector\' supports only JSON log format`),
		},
		"Only JSON supporting destination with STRUCTURED log format - Elasticsearch": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_log_format/elasticsearch_structured.tf",
			withError: regexp.MustCompile(`\'elasticsearch_connector\' supports only JSON log format`),
		},
		"missing required parameter in dynatrace connector": {
			tfFile:    "testdata/TestResourceStream/errors/missing_required_argument/dynatrace_missing_parameter.tf",
			withError: regexp.MustCompile(`The argument \"api_token\" is required, but no definition was found.`),
		},
		"missing required parameter in trafficpeak connector": {
			tfFile:    "testdata/TestResourceStream/errors/missing_required_argument/trafficpeak_missing_parameter.tf",
			withError: regexp.MustCompile(`The argument "content_type" is required, but no definition was found.`),
		},
		"missing required parameter in s3 compatible connector": {
			tfFile:    "testdata/TestResourceStream/errors/missing_required_argument/s3_compatible_missing_parameter.tf",
			withError: regexp.MustCompile(`The argument \"endpoint\" is required, but no definition was found.`),
		},
		"invalid custom header name format in trafficpeak": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_custom_header/invalid_custom_header_trafficpeak.tf",
			withError: regexp.MustCompile(`Error: invalid value for custom_header_name \(custom_header_name must contain only alphanumeric characters, dashes, and underscores\)`),
		},
		"invalid custom header name format in dynatrace": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_custom_header/invalid_custom_header_dynatrace.tf",
			withError: regexp.MustCompile(`Error: invalid value for custom_header_name \(custom_header_name must contain only alphanumeric characters, dashes, and underscores\)`),
		},
		"invalid endpoint format in dynatrace destination": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_field_format/dynatrace_invalid_endpoint.tf",
			withError: regexp.MustCompile(`Error: invalid value for endpoint \(endpoint must be in the format https://{dynatrace-environment-id}.live.dynatrace.com/api/v2/logs/ingest\)`),
		},
		"invalid endpoint format in trafficpeak destination": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_field_format/trafficpeak_invalid_endpoint.tf",
			withError: regexp.MustCompile(`Error: invalid value for endpoint \(endpoint must be in the format https://<host>/ingest/event\?table=<tablename>&token=<token>\)`),
		},
		"invalid content type in trafficpeak destination": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_field_format/invalid_trafficpeak_content_type.tf",
			withError: regexp.MustCompile(`Error: expected content_type to be one of \["application/json" "application/json; charset=utf-8"\], got content_type`),
		},
		"invalid authentication type in trafficpeak destination": {
			tfFile:    "testdata/TestResourceStream/errors/invalid_field_format/invalid_trafficpeak_authentication_type.tf",
			withError: regexp.MustCompile(`Error: expected authentication_type to be one of \["BASIC"\], got NONE`),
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
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config:      testutils.LoadFixtureString(t, test.tfFile),
						ExpectError: test.withError,
					},
				},
			})

			client.DataStream.AssertExpectations(t)
		})
	}
}

// TestResourceStreamV4Plan checks that delivery_manager_support accepts every connector, including custom headers and content types,
// without calling any API during the plan.
func TestResourceStreamV4Plan(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"S3 connector":                              "testdata/TestResourceStream/delivery_manager/v4_supported.tf",
		"S3-compatible connector":                   "testdata/TestResourceStream/delivery_manager/v4_s3_compatible_connector.tf",
		"API version from another resource":         "testdata/TestResourceStream/delivery_manager/v4_unknown_plan_value.tf",
		"unknown support with environments":         "testdata/TestResourceStream/delivery_manager/v4_unknown_support_with_environments.tf",
		"unknown environments":                      "testdata/TestResourceStream/delivery_manager/v4_unknown_environments.tf",
		"GCS connector":                             "testdata/TestResourceStream/delivery_manager/v4_gcs_connector.tf",
		"Splunk connector with a custom header":     "testdata/TestResourceStream/delivery_manager/v4_splunk_custom_header.tf",
		"Sumo Logic connector with a custom header": "testdata/TestResourceStream/delivery_manager/v4_sumologic_custom_header.tf",
		"Sumo Logic connector with a content type":  "testdata/TestResourceStream/delivery_manager/v4_sumologic_content_type.tf",
	}

	for name, fixture := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{{
					Config:             testutils.LoadFixtureString(t, fixture),
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
				}},
			})

			// no expectation is configured, so the mocks fail the test if the plan calls an API.
			testClient.DataStream.AssertExpectations(t)
			testClient.DataStreamV4.AssertExpectations(t)
		})
	}
}

func TestResourceStreamV3ToV4Migration(t *testing.T) {
	t.Parallel()

	for _, format := range []datastream.FormatType{datastream.FormatTypeJson, datastream.FormatTypeStructured} {
		t.Run(string(format), func(t *testing.T) {
			testResourceStreamV3ToV4Migration(t, format)
		})
	}
}

func testResourceStreamV3ToV4Migration(t *testing.T, format datastream.FormatType) {
	t.Parallel()

	testClient := edgegrid.NewTestClient()
	v3Client := testClient.DataStream
	v4Client := testClient.DataStreamV4
	var v3ReadCalls, v4ReadCalls atomic.Int32
	var stablePlanChecks atomic.Int32
	var v3ReadsAfterMigration, v4ReadsAfterMigration int32
	var v3ReadsAfterRollback, v4ReadsAfterRollback int32
	configV4 := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_supported.tf")
	if format == datastream.FormatTypeStructured {
		configV4 = strings.Replace(configV4, `format = "JSON"`, "format = \"STRUCTURED\"\n    field_delimiter = \"SPACE\"", 1)
	}
	configV3 := regexp.MustCompile(`(?m)^  delivery_manager_support[ \t]*=[ \t]*true[ \t]*\r?\n`).ReplaceAllString(configV4, "")
	require.NotEqual(t, configV4, configV3)
	// the V3 API takes the contract and the group, which the V4 configuration must not set because its streams are
	// account-wide. The stream keeps their values in the state after the migration.
	configV3 = strings.Replace(configV3, "  properties ", "  contract_id = \"test_contract\"\n  group_id = 1337\n  properties ", 1)
	require.Contains(t, configV3, "group_id")

	streamConfiguration := datastream.StreamConfiguration{
		CollectMidgress: false,
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Format:           format,
			Frequency:        datastream.Frequency{IntervalInSeconds: 30},
			UploadFilePrefix: "prefix",
			UploadFileSuffix: "suffix",
		},
		Destination: &datastream.S3Connector{
			AccessKey:       "access_key",
			Bucket:          "bucket",
			DisplayName:     "destination",
			Path:            "path",
			Region:          "region",
			SecretAccessKey: "secret_access_key",
		},
		ContractID: "test_contract",
		DatasetFields: []datastream.DatasetFieldID{
			{DatasetFieldID: 1001},
			{DatasetFieldID: 1002},
		},
		NotificationEmails: []string{"one@example.com", "two@example.com"},
		GroupID:            1337,
		Properties:         []datastream.PropertyID{{PropertyID: 1}},
		StreamName:         "v4_supported",
		SamplingPercentage: 50,
	}
	if format == datastream.FormatTypeStructured {
		streamConfiguration.DeliveryConfiguration.Delimiter = datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace)
	}
	createRequest := datastream.CreateStreamRequest{
		StreamConfiguration: streamConfiguration,
		LogType:             datastream.LogTypeCDN,
	}
	streamV3 := &datastream.DetailedStreamVersion{
		StreamID:              123,
		StreamName:            "v4_supported",
		StreamStatus:          datastream.StreamStatusDeactivated,
		ContractID:            "test_contract",
		GroupID:               1337,
		NotificationEmails:    []string{"one@example.com", "two@example.com"},
		DatasetFields:         []datastream.DataSetField{{DatasetFieldID: 1001}, {DatasetFieldID: 1002}},
		Properties:            []datastream.Property{{PropertyID: 1}},
		Destination:           datastream.Destination{DestinationType: datastream.DestinationTypeS3, Bucket: "bucket", DisplayName: "destination", Region: "region", Path: "path"},
		DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
		SamplingPercentage:    50,
	}
	streamV4 := &v4.GetStreamResponse{
		ID: 123, Name: "v4_supported", StreamType: "cdn", Status: stringPtr("inactive"),
		SamplingPercentage: int64Ptr(50), CollectMidgress: boolPtr(false),
		NotificationEmails: []string{"two@example.com", "one@example.com"},
		Fields: []v4.Field{
			{ID: 1002, Name: stringPtr("field 1002"), Description: stringPtr("field 1002"), JSONKey: stringPtr("field_1002"), Group: stringPtr("general")},
			{ID: 1001, Name: stringPtr("field 1001"), Description: stringPtr("field 1001"), JSONKey: stringPtr("field_1001"), Group: stringPtr("general")},
		},
		Destination: &v4.StreamDestinationDetails{Details: map[string]any{
			"destinationType": string(datastream.DestinationTypeS3), "displayName": "destination", "bucket": "bucket", "region": "region", "path": "path",
		}},
		Delivery: &v4.DeliveryDetails{
			Format: stringPtr(strings.ToLower(string(format))), UploadIntervalSeconds: int64Ptr(30),
			UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix"),
		},
		Objects: []v4.StreamObjectDetails{{PropertyID: int64Ptr(1)}},
	}
	if format == datastream.FormatTypeStructured {
		streamV4.Delivery.FieldDelimiter = stringPtr("space")
		// the order of the fields of a STRUCTURED stream determines the log columns, so the backend keeps it. A
		// reordering would be reported as drift.
		streamV4.Fields[0], streamV4.Fields[1] = streamV4.Fields[1], streamV4.Fields[0]
	}

	// Create.
	v3Client.On("CreateStream", testutils.MockContext, createRequest).
		Return(streamV3, nil).Once()
	// Read and refresh.
	v3Client.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN}).
		Run(func(mock.Arguments) {
			// After migration, V3 also returns the backend's reordered emails, and reordered fields of a JSON stream.
			if v4ReadCalls.Load() > 0 {
				if format != datastream.FormatTypeStructured {
					streamV3.DatasetFields = []datastream.DataSetField{{DatasetFieldID: 1002}, {DatasetFieldID: 1001}}
				}
				streamV3.NotificationEmails = []string{"two@example.com", "one@example.com"}
			}
			v3ReadCalls.Add(1)
		}).
		Return(streamV3, nil).Times(9)
	v4GetRequest := v4.GetStreamRequest{StreamID: 123}
	v4Client.On("GetStream", testutils.MockContext, v4GetRequest).
		Run(func(mock.Arguments) { v4ReadCalls.Add(1) }).
		Return(streamV4, nil).Times(5)
	// Delete.
	v3Client.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN}).
		Return(nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: configV3,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "id", "123"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_manager_support", "false"),
				),
			},
			{
				Config:   configV3,
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
						tst.PlanCheckFunc(func(_ context.Context, _ plancheck.CheckPlanRequest, _ *plancheck.CheckPlanResponse) {
							stablePlanChecks.Add(1)
							v3ReadsAfterMigration = v3ReadCalls.Load()
							v4ReadsAfterMigration = v4ReadCalls.Load()
						}),
					},
				},
			},
			{
				Config: configV4,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{deliveryManagerOnlyPlan(false, true)},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "id", "123"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_manager_support", "true"),
					// the V4 configuration doesn't set the contract and the group, and the state keeps the earlier values.
					resource.TestCheckResourceAttr("akamai_datastream.s", "contract_id", "test_contract"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "group_id", "1337"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.0", "1001"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "dataset_fields.1", "1002"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.0", "one@example.com"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.1", "two@example.com"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "s3_connector.0.display_name", "destination"),
					func(*terraform.State) error {
						assertNoMigrationMutations(t, v3Client, v4Client)
						if got := v4ReadCalls.Load(); got <= v4ReadsAfterMigration {
							return fmt.Errorf("expected a V4 stream read during migration, got %d before and %d after", v4ReadsAfterMigration, got)
						}
						v3ReadsAfterMigration = v3ReadCalls.Load()
						v4ReadsAfterMigration = v4ReadCalls.Load()
						return nil
					},
				),
			},
			{
				Config:   configV4,
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
						tst.PlanCheckFunc(func(_ context.Context, _ plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
							stablePlanChecks.Add(1)
							if got := v3ReadCalls.Load(); got != v3ReadsAfterMigration {
								resp.Error = fmt.Errorf("V3 client was unexpectedly used after migration: %d reads before and %d after", v3ReadsAfterMigration, got)
								return
							}
							if got := v4ReadCalls.Load(); got <= v4ReadsAfterMigration {
								resp.Error = fmt.Errorf("expected V4 reads in the stable post-migration plan, got %d before and %d after", v4ReadsAfterMigration, got)
								return
							}
							v3ReadsAfterMigration = v3ReadCalls.Load()
							v4ReadsAfterMigration = v4ReadCalls.Load()
						}),
					},
				},
			},
			{
				Config: configV3,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{deliveryManagerOnlyPlan(true, false)},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "id", "123"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_manager_support", "false"),
					func(*terraform.State) error {
						assertNoMigrationMutations(t, v3Client, v4Client)
						if got := v3ReadCalls.Load(); got <= v3ReadsAfterMigration {
							return fmt.Errorf("expected a V3 stream read during rollback, got %d before and %d after", v3ReadsAfterMigration, got)
						}
						v3ReadsAfterRollback = v3ReadCalls.Load()
						v4ReadsAfterRollback = v4ReadCalls.Load()
						return nil
					},
				),
			},
			{
				Config:   configV3,
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
						tst.PlanCheckFunc(func(_ context.Context, _ plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
							stablePlanChecks.Add(1)
							if got := v4ReadCalls.Load(); got != v4ReadsAfterRollback {
								resp.Error = fmt.Errorf("V4 client was unexpectedly used after rollback: %d reads before and %d after", v4ReadsAfterRollback, got)
								return
							}
							if got := v3ReadCalls.Load(); got <= v3ReadsAfterRollback {
								resp.Error = fmt.Errorf("expected V3 reads in the stable post-rollback plan, got %d before and %d after", v3ReadsAfterRollback, got)
							}
						}),
					},
				},
			},
		},
	})

	v3Client.AssertExpectations(t)
	v4Client.AssertExpectations(t)
	assert.Equal(t, int32(3), stablePlanChecks.Load())
	v3Client.AssertNumberOfCalls(t, "UpdateStream", 0)
	v3Client.AssertNumberOfCalls(t, "ActivateStream", 0)
	v3Client.AssertNumberOfCalls(t, "DeactivateStream", 0)
	v4Client.AssertNumberOfCalls(t, "CreateStream", 0)
	v4Client.AssertNumberOfCalls(t, "ReplaceStream", 0)
	v4Client.AssertNumberOfCalls(t, "DeleteStream", 0)
	v4Client.AssertNumberOfCalls(t, "ActivateStream", 0)
	v4Client.AssertNumberOfCalls(t, "DeactivateStream", 0)
}

func deliveryManagerOnlyPlan(from, to bool) plancheck.PlanCheck {
	return tst.PlanCheckFunc(func(_ context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
		if req.Plan == nil {
			resp.Error = fmt.Errorf("plan is nil")
			return
		}

		foundResource := false
		for _, resourceChange := range req.Plan.ResourceChanges {
			if resourceChange.Address != "akamai_datastream.s" {
				if resourceChange.Change != nil && !resourceChange.Change.Actions.NoOp() {
					resp.Error = fmt.Errorf("unexpected planned change for %s: %v", resourceChange.Address, resourceChange.Change.Actions)
					return
				}
				continue
			}

			if foundResource {
				resp.Error = fmt.Errorf("plan contains duplicate changes for akamai_datastream.s")
				return
			}
			foundResource = true
			if resourceChange.Change == nil || !resourceChange.Change.Actions.Update() {
				resp.Error = fmt.Errorf("expected an in-place update for akamai_datastream.s, got %#v", resourceChange.Change)
				return
			}

			before, ok := resourceChange.Change.Before.(map[string]any)
			if !ok {
				resp.Error = fmt.Errorf("plan has unexpected prior state type %T", resourceChange.Change.Before)
				return
			}
			after, ok := resourceChange.Change.After.(map[string]any)
			if !ok {
				resp.Error = fmt.Errorf("plan has unexpected planned state type %T", resourceChange.Change.After)
				return
			}
			if before["delivery_manager_support"] != from || after["delivery_manager_support"] != to {
				resp.Error = fmt.Errorf("expected delivery_manager_support to change from %v to %v, got %v to %v",
					from, to, before["delivery_manager_support"], after["delivery_manager_support"])
				return
			}

			beforeWithoutVersion := make(map[string]any, len(before)-1)
			for key, value := range before {
				if key != "delivery_manager_support" {
					beforeWithoutVersion[key] = value
				}
			}
			afterWithoutVersion := make(map[string]any, len(after)-1)
			for key, value := range after {
				if key != "delivery_manager_support" {
					afterWithoutVersion[key] = value
				}
			}
			afterUnknown, ok := resourceChange.Change.AfterUnknown.(map[string]any)
			if !ok {
				resp.Error = fmt.Errorf("plan has unexpected unknown-state type %T", resourceChange.Change.AfterUnknown)
				return
			}
			for key, value := range afterUnknown {
				if containsUnknown(value) {
					resp.Error = fmt.Errorf("delivery-manager-support-only plan marks attribute %q as unknown", key)
					return
				}
			}
			if !reflect.DeepEqual(beforeWithoutVersion, afterWithoutVersion) {
				resp.Error = fmt.Errorf("plan changed known attributes other than delivery_manager_support")
				return
			}
		}

		if !foundResource {
			resp.Error = fmt.Errorf("plan has no change for akamai_datastream.s")
		}
	})
}

// containsUnknown reports whether a value of the after_unknown plan attribute marks anything as unknown. Blocks and
// collections are nested maps and lists.
func containsUnknown(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case map[string]any:
		for _, nested := range v {
			if containsUnknown(nested) {
				return true
			}
		}
	case []any:
		for _, nested := range v {
			if containsUnknown(nested) {
				return true
			}
		}
	}
	return false
}

func assertNoMigrationMutations(t *testing.T, v3Client *datastream.Mock, v4Client *v4.Mock) {
	t.Helper()
	v3Client.AssertNumberOfCalls(t, "CreateStream", 1)
	v3Client.AssertNumberOfCalls(t, "UpdateStream", 0)
	v3Client.AssertNumberOfCalls(t, "ActivateStream", 0)
	v3Client.AssertNumberOfCalls(t, "DeactivateStream", 0)
	v3Client.AssertNumberOfCalls(t, "DeleteStream", 0)
	v4Client.AssertNumberOfCalls(t, "CreateStream", 0)
	v4Client.AssertNumberOfCalls(t, "ReplaceStream", 0)
	v4Client.AssertNumberOfCalls(t, "DeleteStream", 0)
	v4Client.AssertNumberOfCalls(t, "ActivateStream", 0)
	v4Client.AssertNumberOfCalls(t, "DeactivateStream", 0)
}

func TestResourceStreamImportThenV4(t *testing.T) {
	t.Parallel()

	testClient := edgegrid.NewTestClient()
	v3Client := testClient.DataStream
	v4Client := testClient.DataStreamV4
	configV3 := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v3_import.tf")
	configV4 := strings.Replace(configV3, "resource \"akamai_datastream\" \"s\" {\n", "resource \"akamai_datastream\" \"s\" {\n  delivery_manager_support = true\n", 1)
	// streams with Delivery Manager support are account-wide, so the configuration must not set the contract or the group.
	configV4 = regexp.MustCompile(`(?m)^[ \t]*(contract_id|group_id)[ \t]*=.*\n`).ReplaceAllString(configV4, "")
	require.NotContains(t, configV4, "group_id")

	streamV3 := &datastream.DetailedStreamVersion{
		StreamID: 123, StreamName: "v4_imported", StreamStatus: datastream.StreamStatusDeactivated,
		ContractID: "test_contract", GroupID: 1337, NotificationEmails: []string{"one@example.com", "two@example.com"},
		DatasetFields: []datastream.DataSetField{{DatasetFieldID: 1001}, {DatasetFieldID: 1002}},
		Properties:    []datastream.Property{{PropertyID: 1}},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeHTTPS, AuthenticationType: datastream.AuthenticationTypeNone,
			CompressLogs: true, ContentType: "application/json", DisplayName: "destination", Endpoint: "https://logs.example.com/ingest",
		},
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Format: datastream.FormatTypeJson, Frequency: datastream.Frequency{IntervalInSeconds: 30},
		},
		SamplingPercentage: 50,
	}
	streamV4 := &v4.GetStreamResponse{
		ID: 123, Name: "v4_imported", StreamType: "cdn", Status: stringPtr("inactive"),
		SamplingPercentage: int64Ptr(50), CollectMidgress: boolPtr(false),
		NotificationEmails: []string{"two@example.com", "one@example.com"},
		Fields: []v4.Field{
			{ID: 1002, Name: stringPtr("field 1002"), Description: stringPtr("field 1002"), JSONKey: stringPtr("field_1002"), Group: stringPtr("general")},
			{ID: 1001, Name: stringPtr("field 1001"), Description: stringPtr("field 1001"), JSONKey: stringPtr("field_1001"), Group: stringPtr("general")},
		},
		Destination: &v4.StreamDestinationDetails{Details: map[string]any{
			"destinationType": string(datastream.DestinationTypeHTTPS), "authenticationType": string(datastream.AuthenticationTypeNone),
			"compressLogs": true, "contentType": "application/json", "displayName": "destination", "endpoint": "https://logs.example.com/ingest",
		}},
		Delivery: &v4.DeliveryDetails{
			Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30),
		},
		Objects: []v4.StreamObjectDetails{{PropertyID: int64Ptr(1)}},
	}
	// Import and refresh.
	v3Client.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN}).
		Return(streamV3, nil).Times(2)
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
		Return(streamV4, nil).Times(5)
	// Delete.
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config:             configV3,
				ResourceName:       "akamai_datastream.s",
				ImportState:        true,
				ImportStateId:      "123",
				ImportStateVerify:  false,
				ImportStatePersist: true,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("expected one imported resource, got %d", len(states))
					}
					if got := states[0].Attributes["delivery_manager_support"]; got != "false" {
						return fmt.Errorf("expected an imported stream to have delivery_manager_support %q, got %q", "false", got)
					}
					return nil
				},
			},
			{
				Config: configV4,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{deliveryManagerOnlyPlan(false, true)},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "id", "123"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_manager_support", "true"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.display_name", "destination"),
				),
			},
			{
				Config:   configV4,
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})

	v3Client.AssertExpectations(t)
	v4Client.AssertExpectations(t)
}

func TestResourceStreamCustomDiff(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()

	tests := map[string]struct {
		tfFile    string
		withError *regexp.Regexp
	}{
		"prefix and suffix present with not allowed connector": {
			tfFile:    "testdata/TestResourceStream/custom_diff/custom_diff1.tf",
			withError: regexp.MustCompile("cannot be used with"),
		},
		"prefix present with not allowed connector": {
			tfFile:    "testdata/TestResourceStream/custom_diff/custom_diff2.tf",
			withError: regexp.MustCompile("cannot be used with"),
		},
		"suffix present with not allowed connector": {
			tfFile:    "testdata/TestResourceStream/custom_diff/custom_diff3.tf",
			withError: regexp.MustCompile("cannot be used with"),
		},
		"prefix and suffix present with allowed connector": {
			tfFile:    "testdata/TestResourceStream/custom_diff/custom_diff4.tf",
			withError: nil,
		},
		"prefix present with allowed connector": {
			tfFile:    "testdata/TestResourceStream/custom_diff/custom_diff5.tf",
			withError: nil,
		},
		"suffix present with allowed connector": {
			tfFile:    "testdata/TestResourceStream/custom_diff/custom_diff6.tf",
			withError: nil,
		},
		"prefix and suffix not present with not allowed connector": {
			tfFile:    "testdata/TestResourceStream/custom_diff/custom_diff7.tf",
			withError: nil,
		},
		"prefix and suffix not present with allowed connector": {
			tfFile:    "testdata/TestResourceStream/custom_diff/custom_diff8.tf",
			withError: nil,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config:             testutils.LoadFixtureString(t, test.tfFile),
						ExpectError:        test.withError,
						PlanOnly:           true,
						ExpectNonEmptyPlan: true,
					},
				},
			})
		})

		client.DataStream.AssertExpectations(t)
	}
}

func TestEmailIDs(t *testing.T) {
	t.Parallel()
	streamConfiguration := datastream.StreamConfiguration{
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
			Format:    datastream.FormatTypeStructured,
			Frequency: datastream.Frequency{
				IntervalInSeconds: datastream.IntervalInSeconds30,
			},
			//	UploadFilePrefix: DefaultUploadFilePrefix,
			//	UploadFileSuffix: DefaultUploadFileSuffix,
		},
		Destination: datastream.AbstractConnector(
			&datastream.SplunkConnector{
				CompressLogs:        false,
				DisplayName:         "splunk_test_connector_name",
				EventCollectorToken: "splunk_event_collector_token",
				Endpoint:            "splunk_url",
			},
		),
		ContractID: "test_contract",
		DatasetFields: []datastream.DatasetFieldID{
			{
				DatasetFieldID: 1001,
			},
		},
		GroupID: 1337,
		Properties: []datastream.PropertyID{
			{
				PropertyID: 1,
			},
		},
		StreamName: "test_stream",
	}

	createStreamRequestFactory := func(emailIDs []string) datastream.CreateStreamRequest {
		streamConfigurationWithEmailIDs := streamConfiguration
		if len(emailIDs) > 0 {
			streamConfigurationWithEmailIDs.NotificationEmails = emailIDs
		}
		return datastream.CreateStreamRequest{
			StreamConfiguration: streamConfigurationWithEmailIDs,
			Activate:            false,
			LogType:             datastream.LogTypeCDN,
		}
	}

	responseFactory := func(emailIDs []string) *datastream.DetailedStreamVersion {
		return &datastream.DetailedStreamVersion{
			StreamStatus:          datastream.StreamStatusInactive,
			DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
			Destination: datastream.Destination{
				DestinationType: datastream.DestinationTypeSplunk,
				CompressLogs:    false,
				DisplayName:     "splunk_test_connector_name",
				Endpoint:        "splunk_url",
			},
			ContractID: streamConfiguration.ContractID,
			DatasetFields: []datastream.DataSetField{
				{
					DatasetFieldID: 1001,
				},
			},
			NotificationEmails: emailIDs,
			GroupID:            streamConfiguration.GroupID,
			Properties: []datastream.Property{
				{
					PropertyID:   1,
					PropertyName: "property_1",
				},
			},
			StreamID:      streamID,
			StreamName:    streamConfiguration.StreamName,
			StreamVersion: 2,
		}
	}

	updateStreamResponse := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamVersion: 1,
	}

	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	tests := map[string]struct {
		Filename   string
		Response   *datastream.DetailedStreamVersion
		EmailIDs   []string
		TestChecks []resource.TestCheckFunc
	}{
		"two emails": {
			Filename: "two_emails.tf",
			EmailIDs: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.#", "2"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.0", "test_email1@akamai.com"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.1", "test_email2@akamai.com"),
			},
		},
		"one email": {
			Filename: "one_email.tf",
			EmailIDs: []string{"test_email1@akamai.com"},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.0", "test_email1@akamai.com"),
			},
		},
		"empty email": {
			Filename: "empty_email_ids.tf",
			EmailIDs: []string{},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.#", "0"),
			},
		},
		"no email_ids field": {
			Filename: "no_email_ids.tf",
			EmailIDs: []string{},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "notification_emails.#", "0"),
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()

			createStreamRequest := createStreamRequestFactory(test.EmailIDs)
			client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
				Return(updateStreamResponse, nil).Once()

			getStreamResponse := responseFactory(test.EmailIDs)
			client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
				Return(getStreamResponse, nil).Times(3)

			client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{
				StreamID: streamID,
				LogType:  datastream.LogTypeCDN,
			}).Return(' ', nil).Once()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config: testutils.LoadFixtureStringf(t, "testdata/TestResourceStream/email_ids/%s", test.Filename),
						Check:  resource.ComposeTestCheckFunc(test.TestChecks...),
					},
				},
			})

			client.DataStream.AssertExpectations(t)
		})
	}

}

func TestDatasetIDsDiff(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		preConfig             string
		fileDatasetIDsOrder   []datastream.DatasetFieldID
		serverDatasetIDsOrder []int
		format                datastream.FormatType
		expectNonEmptyPlan    bool
	}{
		"no order mixed in json config": {
			preConfig: "testdata/TestResourceStream/dataset_ids_diff/json_config.tf",
			fileDatasetIDsOrder: []datastream.DatasetFieldID{
				{
					DatasetFieldID: 1001,
				}, {
					DatasetFieldID: 1002,
				},
			},
			serverDatasetIDsOrder: []int{1002, 1001},
			format:                datastream.FormatTypeJson,
			expectNonEmptyPlan:    false,
		},
		"id change in json config": {
			preConfig: "testdata/TestResourceStream/dataset_ids_diff/json_config.tf",
			fileDatasetIDsOrder: []datastream.DatasetFieldID{
				{
					DatasetFieldID: 1001,
				}, {
					DatasetFieldID: 1002,
				},
			},
			serverDatasetIDsOrder: []int{1002, 1003},
			format:                datastream.FormatTypeJson,
			expectNonEmptyPlan:    true,
		},
		"duplicates in server side json config": {
			preConfig: "testdata/TestResourceStream/dataset_ids_diff/json_config.tf",
			fileDatasetIDsOrder: []datastream.DatasetFieldID{
				{
					DatasetFieldID: 1001,
				}, {
					DatasetFieldID: 1002,
				},
			},
			serverDatasetIDsOrder: []int{1002, 1002},
			format:                datastream.FormatTypeJson,
			expectNonEmptyPlan:    true,
		},
		"2051 only from server side response - should be ignored - json": {
			preConfig: "testdata/TestResourceStream/dataset_ids_diff/json_config_midgress.tf",
			fileDatasetIDsOrder: []datastream.DatasetFieldID{
				{
					DatasetFieldID: 1001,
				}, {
					DatasetFieldID: 1002,
				},
			},
			serverDatasetIDsOrder: []int{2051, 1002, 1001},
			format:                datastream.FormatTypeJson,
			expectNonEmptyPlan:    false, // Should not expect plan changes since 2051 is filtered out
		},
		"duplicates in incoming json config": {
			preConfig: "testdata/TestResourceStream/dataset_ids_diff/json_config_duplicates.tf",
			fileDatasetIDsOrder: []datastream.DatasetFieldID{
				{
					DatasetFieldID: 1002,
				}, {
					DatasetFieldID: 1002,
				},
			},
			serverDatasetIDsOrder: []int{1001, 1002},
			format:                datastream.FormatTypeJson,
			expectNonEmptyPlan:    true,
		},
		"no order mixed in structured config": {
			preConfig: "testdata/TestResourceStream/dataset_ids_diff/structured_config.tf",
			fileDatasetIDsOrder: []datastream.DatasetFieldID{
				{
					DatasetFieldID: 1001,
				}, {
					DatasetFieldID: 1002,
				},
			},
			serverDatasetIDsOrder: []int{1002, 1001},
			format:                datastream.FormatTypeStructured,
			expectNonEmptyPlan:    true,
		},
		"id change in structured config": {
			preConfig: "testdata/TestResourceStream/dataset_ids_diff/structured_config.tf",
			fileDatasetIDsOrder: []datastream.DatasetFieldID{
				{
					DatasetFieldID: 1001,
				}, {
					DatasetFieldID: 1002,
				},
			},
			serverDatasetIDsOrder: []int{1002, 1003},
			format:                datastream.FormatTypeStructured,
			expectNonEmptyPlan:    true,
		},
		"2051 only from server side response - should be ignored - structured": {
			preConfig: "testdata/TestResourceStream/dataset_ids_diff/structured_config_midgress.tf",
			fileDatasetIDsOrder: []datastream.DatasetFieldID{
				{
					DatasetFieldID: 1001,
				}, {
					DatasetFieldID: 1002,
				},
			},
			serverDatasetIDsOrder: []int{2051, 1001, 1002},
			format:                datastream.FormatTypeStructured,
			expectNonEmptyPlan:    false, // Should not expect plan changes since 2051 is filtered out
		},
	}

	for name, test := range tests {

		streamConfiguration := datastream.StreamConfiguration{

			DeliveryConfiguration: datastream.DeliveryConfiguration{
				Format: test.format,
				Frequency: datastream.Frequency{
					IntervalInSeconds: datastream.IntervalInSeconds30,
				},
			},
			Destination: datastream.AbstractConnector(
				&datastream.SplunkConnector{
					CompressLogs:        false,
					DisplayName:         "splunk_test_connector_name",
					EventCollectorToken: "splunk_event_collector_token",
					Endpoint:            "splunk_url",
				},
			),
			ContractID:    "test_contract",
			DatasetFields: test.fileDatasetIDsOrder,
			GroupID:       1337,
			Properties: []datastream.PropertyID{
				{
					PropertyID: 1,
				},
			},
			StreamName: "test_stream",
		}

		if test.format == datastream.FormatTypeStructured {
			streamConfiguration.DeliveryConfiguration.Delimiter = datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace)
		}

		createStreamRequest := datastream.CreateStreamRequest{
			StreamConfiguration: streamConfiguration,
			Activate:            false,
			LogType:             datastream.LogTypeCDN,
		}

		createStreamResponse := &datastream.DetailedStreamVersion{
			StreamID:      streamID,
			StreamVersion: 1,
		}

		getStreamRequest := datastream.GetStreamRequest{
			StreamID: streamID,
			LogType:  datastream.LogTypeCDN,
		}

		// Build DatasetFields based on serverDatasetIDsOrder
		var datasetFields []datastream.DataSetField
		for _, fieldID := range test.serverDatasetIDsOrder {
			datasetFields = append(datasetFields, datastream.DataSetField{
				DatasetFieldID: fieldID,
			})
		}

		getStreamResponse := &datastream.DetailedStreamVersion{
			StreamStatus:          datastream.StreamStatusInactive,
			DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
			Destination: datastream.Destination{
				DestinationType: datastream.DestinationTypeSplunk,
				CompressLogs:    false,
				DisplayName:     "splunk_test_connector_name",
				Endpoint:        "splunk_url",
			},
			ContractID:    streamConfiguration.ContractID,
			DatasetFields: datasetFields,
			GroupID:       streamConfiguration.GroupID,
			Properties: []datastream.Property{
				{
					PropertyID:   1,
					PropertyName: "property_1",
				},
			},
			StreamID:      streamID,
			StreamName:    streamConfiguration.StreamName,
			StreamVersion: 2,
		}

		deleteStreamRequest := datastream.DeleteStreamRequest{
			StreamID: streamID,
			LogType:  datastream.LogTypeCDN,
		}

		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()

			client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
				Return(createStreamResponse, nil).Once()

			client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
				Return(getStreamResponse, nil).Times(3)

			client.DataStream.On("DeleteStream", testutils.MockContext, deleteStreamRequest).
				Return(' ', nil).Once()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config:             testutils.LoadFixtureString(t, test.preConfig),
						ExpectNonEmptyPlan: test.expectNonEmptyPlan,
						Check: resource.ComposeTestCheckFunc(
							// Build expectations based on what should be visible after filtering
							func() resource.TestCheckFunc {
								// Filter out field 2051 from expectations
								var filteredFields []int
								for _, fieldID := range test.serverDatasetIDsOrder {
									if fieldID != 2051 {
										filteredFields = append(filteredFields, fieldID)
									}
								}
								checkFuncs := []resource.TestCheckFunc{
									resource.TestCheckResourceAttr("akamai_datastream.splunk_stream", "dataset_fields.#", strconv.Itoa(len(filteredFields))),
								}

								for i, fieldID := range filteredFields {
									checkFuncs = append(checkFuncs,
										resource.TestCheckResourceAttr("akamai_datastream.splunk_stream", fmt.Sprintf("dataset_fields.%d", i), strconv.Itoa(fieldID)))
								}

								return resource.ComposeTestCheckFunc(checkFuncs...)
							}(),
						),
					},
				},
			})

			client.DataStream.AssertExpectations(t)
		})

	}
}

func TestServiceIDsDiff(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		preConfig          string
		fileServiceIDs     []datastream.AnswerXServiceID
		serverServiceIDs   []int64
		expectNonEmptyPlan bool
	}{
		"same IDs reordered - no plan expected": {
			preConfig: "testdata/TestResourceStream/service_ids_diff/answerx_three_ids.tf",
			fileServiceIDs: []datastream.AnswerXServiceID{
				{SSID: 2320}, {SSID: 510}, {SSID: 2925},
			},
			serverServiceIDs:   []int64{510, 2925, 2320},
			expectNonEmptyPlan: false,
		},
		"same IDs same order - no plan expected": {
			preConfig: "testdata/TestResourceStream/service_ids_diff/answerx_three_ids.tf",
			fileServiceIDs: []datastream.AnswerXServiceID{
				{SSID: 2320}, {SSID: 510}, {SSID: 2925},
			},
			serverServiceIDs:   []int64{2320, 510, 2925},
			expectNonEmptyPlan: false,
		},
		"different ID - plan expected": {
			preConfig: "testdata/TestResourceStream/service_ids_diff/answerx_three_ids.tf",
			fileServiceIDs: []datastream.AnswerXServiceID{
				{SSID: 2320}, {SSID: 510}, {SSID: 2925},
			},
			serverServiceIDs:   []int64{2320, 510, 9999},
			expectNonEmptyPlan: true,
		},
		"extra ID from server - plan expected": {
			preConfig: "testdata/TestResourceStream/service_ids_diff/answerx_three_ids.tf",
			fileServiceIDs: []datastream.AnswerXServiceID{
				{SSID: 2320}, {SSID: 510}, {SSID: 2925},
			},
			serverServiceIDs:   []int64{2320, 510, 2925, 9999},
			expectNonEmptyPlan: true,
		},
		"fewer IDs from server - plan expected": {
			preConfig: "testdata/TestResourceStream/service_ids_diff/answerx_three_ids.tf",
			fileServiceIDs: []datastream.AnswerXServiceID{
				{SSID: 2320}, {SSID: 510}, {SSID: 2925},
			},
			serverServiceIDs:   []int64{2320, 510},
			expectNonEmptyPlan: true,
		},
		"duplicate IDs from server - plan expected": {
			preConfig: "testdata/TestResourceStream/service_ids_diff/answerx_two_ids.tf",
			fileServiceIDs: []datastream.AnswerXServiceID{
				{SSID: 2320}, {SSID: 510},
			},
			serverServiceIDs:   []int64{2320, 2320},
			expectNonEmptyPlan: true,
		},
	}

	connector := datastream.AbstractConnector(
		&datastream.TrafficPeakConnector{
			ContentType:        "application/json",
			AuthenticationType: datastream.AuthenticationTypeBasic,
			CompressLogs:       true,
			DisplayName:        "tp_connector",
			Endpoint:           "https://example.com/ingest/event?table=test&token=tok",
			UserName:           "user",
			Password:           "pass",
		},
	)

	deliveryConfig := datastream.DeliveryConfiguration{
		Format: datastream.FormatTypeJson,
		Frequency: datastream.Frequency{
			IntervalInSeconds: datastream.IntervalInSeconds30,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()

			createStreamRequest := datastream.CreateStreamRequest{
				StreamConfiguration: datastream.StreamConfiguration{
					DeliveryConfiguration: deliveryConfig,
					Destination:           connector,
					ContractID:            "test_contract",
					DatasetFields:         []datastream.DatasetFieldID{{DatasetFieldID: 2000}},
					GroupID:               1337,
					StreamName:            "test_answerx_stream",
					AnswerXServiceIDs:     test.fileServiceIDs,
				},
				Activate: false,
				LogType:  datastream.LogTypeAnswerX,
			}

			getStreamRequest := datastream.GetStreamRequest{
				StreamID: streamID,
				LogType:  datastream.LogTypeAnswerX,
			}

			var answerXServiceIDs []datastream.AnswerXServiceDetail
			for _, ssid := range test.serverServiceIDs {
				answerXServiceIDs = append(answerXServiceIDs, datastream.AnswerXServiceDetail{
					SSID:    ssid,
					Name:    "ServiceName",
					Product: "AnswerX",
				})
			}

			getStreamResponse := &datastream.DetailedStreamVersion{
				LogType:               datastream.LogTypeAnswerX,
				StreamStatus:          datastream.StreamStatusInactive,
				DeliveryConfiguration: deliveryConfig,
				Destination: datastream.Destination{
					DestinationType:    datastream.DestinationTypeTrafficPeak,
					AuthenticationType: datastream.AuthenticationTypeBasic,
					CompressLogs:       true,
					DisplayName:        "tp_connector",
					Endpoint:           "https://example.com/ingest/event?table=test&token=tok",
					ContentType:        "application/json",
				},
				ContractID:        "test_contract",
				GroupID:           1337,
				DatasetFields:     []datastream.DataSetField{{DatasetFieldID: 2000}},
				AnswerXServiceIDs: answerXServiceIDs,
				StreamID:          streamID,
				StreamName:        "test_answerx_stream",
				StreamVersion:     1,
				LatestVersion:     1,
			}

			client.DataStream.On("CreateStream", testutils.MockContext, mock.MatchedBy(func(req datastream.CreateStreamRequest) bool {
				if req.Activate != createStreamRequest.Activate || req.LogType != createStreamRequest.LogType {
					return false
				}

				cfg := req.StreamConfiguration
				expectedCfg := createStreamRequest.StreamConfiguration

				if cfg.ContractID != expectedCfg.ContractID || cfg.GroupID != expectedCfg.GroupID || cfg.StreamName != expectedCfg.StreamName {
					return false
				}

				if !sameAnswerXServiceIDSet(cfg.AnswerXServiceIDs, expectedCfg.AnswerXServiceIDs) {
					return false
				}

				return true
			})).Return(&datastream.DetailedStreamVersion{StreamID: streamID, StreamVersion: 1}, nil).Once()

			client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
				Return(getStreamResponse, nil).Times(3)

			client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{
				StreamID: streamID,
				LogType:  datastream.LogTypeAnswerX,
			}).Return(nil).Once()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config:             testutils.LoadFixtureString(t, test.preConfig),
						ExpectNonEmptyPlan: test.expectNonEmptyPlan,
					},
				},
			})

			client.DataStream.AssertExpectations(t)
		})
	}
}

func TestCustomHeaders(t *testing.T) {
	t.Parallel()
	streamConfiguration := datastream.StreamConfiguration{
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Format: datastream.FormatTypeJson,
			Frequency: datastream.Frequency{
				IntervalInSeconds: datastream.IntervalInSeconds30,
			},
		},
		ContractID: "test_contract",
		DatasetFields: []datastream.DatasetFieldID{
			{
				DatasetFieldID: 1001,
			},
		},
		GroupID: 1337,
		Properties: []datastream.PropertyID{
			{
				PropertyID: 1,
			},
		},
		StreamName: "test_stream",
	}

	createStreamRequestFactory := func(connector datastream.AbstractConnector) datastream.CreateStreamRequest {
		streamConfigurationWithConnector := streamConfiguration
		streamConfigurationWithConnector.Destination = connector
		return datastream.CreateStreamRequest{
			StreamConfiguration: streamConfigurationWithConnector,
			Activate:            false,
			LogType:             datastream.LogTypeCDN,
		}
	}

	responseFactory := func(connector datastream.Destination) *datastream.DetailedStreamVersion {
		return &datastream.DetailedStreamVersion{
			StreamStatus:          datastream.StreamStatusInactive,
			DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
			Destination:           connector,
			ContractID:            streamConfiguration.ContractID,
			DatasetFields: []datastream.DataSetField{
				{
					DatasetFieldID:          1001,
					DatasetFieldName:        "dataset_field_name_1",
					DatasetFieldDescription: "dataset_field_desc_1",
				},
			},
			GroupID: streamConfiguration.GroupID,
			Properties: []datastream.Property{
				{
					PropertyID:   1,
					PropertyName: "property_1",
				},
			},
			StreamID:      streamID,
			StreamName:    streamConfiguration.StreamName,
			StreamVersion: 2,
		}
	}

	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	updateStreamResponse := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamVersion: 1,
	}

	tests := map[string]struct {
		Filename   string
		Response   datastream.Destination
		Connector  datastream.AbstractConnector
		TestChecks []resource.TestCheckFunc
	}{
		"splunk": {
			Filename: "custom_headers_splunk.tf",
			Connector: &datastream.SplunkConnector{
				CompressLogs:        false,
				DisplayName:         "splunk_test_connector_name",
				EventCollectorToken: "splunk_event_collector_token",
				Endpoint:            "splunk_url",
				CustomHeaderName:    "custom_header_name",
				CustomHeaderValue:   "custom_header_value",
			},
			Response: datastream.Destination{
				DestinationType:   datastream.DestinationTypeSplunk,
				CompressLogs:      false,
				DisplayName:       "splunk_test_connector_name",
				Endpoint:          "splunk_url",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.compress_logs", "false"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.display_name", "splunk_test_connector_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.event_collector_token", "splunk_event_collector_token"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.endpoint", "splunk_url"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.custom_header_name", "custom_header_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.custom_header_value", "custom_header_value"),
			},
		},
		"https": {
			Filename: "custom_headers_https.tf",
			Connector: &datastream.CustomHTTPSConnector{
				AuthenticationType: datastream.AuthenticationTypeBasic,
				CompressLogs:       true,
				DisplayName:        "HTTPS connector name",
				Password:           "password",
				Endpoint:           "https_connector_url",
				UserName:           "username",
				ContentType:        "content_type",
				CustomHeaderName:   "custom_header_name",
				CustomHeaderValue:  "custom_header_value",
			},
			Response: datastream.Destination{
				DestinationType:    datastream.DestinationTypeHTTPS,
				AuthenticationType: datastream.AuthenticationTypeBasic,
				CompressLogs:       true,
				DisplayName:        "HTTPS connector name",
				Endpoint:           "https_connector_url",
				ContentType:        "content_type",
				CustomHeaderName:   "custom_header_name",
				CustomHeaderValue:  "custom_header_value",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.authentication_type", "BASIC"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.display_name", "HTTPS connector name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.compress_logs", "true"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.content_type", "content_type"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.custom_header_name", "custom_header_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.custom_header_value", "custom_header_value"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.endpoint", "https_connector_url"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.user_name", "username"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.password", "password"),
			},
		},
		"sumologic": {
			Filename: "custom_headers_sumologic.tf",
			Connector: &datastream.SumoLogicConnector{
				CollectorCode:     "collector_code",
				CompressLogs:      true,
				DisplayName:       "Sumologic connector name",
				Endpoint:          "endpoint",
				ContentType:       "content_type",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			Response: datastream.Destination{
				DestinationType:   datastream.DestinationTypeSumoLogic,
				CompressLogs:      true,
				DisplayName:       "Sumologic connector name",
				Endpoint:          "endpoint",
				ContentType:       "content_type",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.collector_code", "collector_code"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.display_name", "Sumologic connector name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.compress_logs", "true"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.content_type", "content_type"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.custom_header_name", "custom_header_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.custom_header_value", "custom_header_value"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.endpoint", "endpoint"),
			},
		},
		"loggly": {
			Filename: "custom_headers_loggly.tf",
			Connector: &datastream.LogglyConnector{
				DisplayName:       "loggly_connector_name",
				Endpoint:          "endpoint",
				AuthToken:         "auth_token",
				Tags:              "tag1,tag2,tag3",
				ContentType:       "content_type",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			Response: datastream.Destination{
				DestinationType:   datastream.DestinationTypeLoggly,
				DisplayName:       "loggly_connector_name",
				Endpoint:          "endpoint",
				Tags:              "tag1,tag2,tag3",
				ContentType:       "content_type",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "loggly_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "loggly_connector.0.display_name", "loggly_connector_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "loggly_connector.0.endpoint", "endpoint"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "loggly_connector.0.auth_token", "auth_token"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "loggly_connector.0.tags", "tag1,tag2,tag3"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "loggly_connector.0.content_type", "content_type"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "loggly_connector.0.custom_header_name", "custom_header_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "loggly_connector.0.custom_header_value", "custom_header_value"),
			},
		},
		"new_relic": {
			Filename: "custom_headers_new_relic.tf",
			Connector: &datastream.NewRelicConnector{
				DisplayName:       "new_relic_connector_name",
				Endpoint:          "endpoint",
				AuthToken:         "auth_token",
				ContentType:       "content_type",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			Response: datastream.Destination{
				DestinationType:   datastream.DestinationTypeNewRelic,
				DisplayName:       "new_relic_connector_name",
				Endpoint:          "endpoint",
				ContentType:       "content_type",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "new_relic_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "new_relic_connector.0.display_name", "new_relic_connector_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "new_relic_connector.0.endpoint", "endpoint"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "new_relic_connector.0.auth_token", "auth_token"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "new_relic_connector.0.content_type", "content_type"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "new_relic_connector.0.custom_header_name", "custom_header_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "new_relic_connector.0.custom_header_value", "custom_header_value"),
			},
		},
		"elasticsearch": {
			Filename: "custom_headers_elasticsearch.tf",
			Connector: &datastream.ElasticsearchConnector{
				DisplayName:       "elasticsearch_connector_name",
				Endpoint:          "endpoint",
				IndexName:         "index_name",
				UserName:          "user_name",
				Password:          "password",
				ContentType:       "content_type",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			Response: datastream.Destination{
				DestinationType:   datastream.DestinationTypeElasticsearch,
				DisplayName:       "elasticsearch_connector_name",
				Endpoint:          "endpoint",
				IndexName:         "index_name",
				ContentType:       "content_type",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.display_name", "elasticsearch_connector_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.endpoint", "endpoint"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.content_type", "content_type"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.custom_header_name", "custom_header_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.custom_header_value", "custom_header_value"),
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := edgegrid.NewTestClient()

			createStreamRequest := createStreamRequestFactory(test.Connector)
			client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
				Return(updateStreamResponse, nil).Once()

			getStreamResponse := responseFactory(test.Response)
			client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
				Return(getStreamResponse, nil).Times(3)

			client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{
				StreamID: streamID,
				LogType:  datastream.LogTypeCDN,
			}).Return(' ', nil).Once()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config: testutils.LoadFixtureStringf(t, "testdata/TestResourceStream/custom_headers/%s", test.Filename),
						Check:  resource.ComposeTestCheckFunc(test.TestChecks...),
					},
				},
			})

			client.DataStream.AssertExpectations(t)
		})
	}
}

func TestMTLS(t *testing.T) {
	t.Parallel()
	streamID := int64(12321)

	streamConfiguration := datastream.StreamConfiguration{
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Format: datastream.FormatTypeJson,
			Frequency: datastream.Frequency{
				IntervalInSeconds: datastream.IntervalInSeconds30,
			},
			//UploadFilePrefix: DefaultUploadFilePrefix,
			//UploadFileSuffix: DefaultUploadFileSuffix,
		},
		ContractID: "test_contract",
		DatasetFields: []datastream.DatasetFieldID{
			{
				DatasetFieldID: 1001,
			},
		},
		GroupID: 1337,
		Properties: []datastream.PropertyID{
			{
				PropertyID: 1,
			},
		},
		StreamName: "test_stream",
	}

	createStreamRequestFactory := func(connector datastream.AbstractConnector) datastream.CreateStreamRequest {
		streamConfigurationWithConnector := streamConfiguration
		streamConfigurationWithConnector.Destination = connector
		return datastream.CreateStreamRequest{
			StreamConfiguration: streamConfigurationWithConnector,
			Activate:            false,
			LogType:             datastream.LogTypeCDN,
		}
	}

	responseFactory := func(connector datastream.Destination) *datastream.DetailedStreamVersion {
		return &datastream.DetailedStreamVersion{
			StreamStatus:          datastream.StreamStatusInactive,
			DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
			Destination:           connector,
			ContractID:            streamConfiguration.ContractID,
			DatasetFields: []datastream.DataSetField{
				{
					DatasetFieldID:          1001,
					DatasetFieldName:        "dataset_field_name_1",
					DatasetFieldDescription: "dataset_field_desc_1",
				},
			},
			GroupID: streamConfiguration.GroupID,
			Properties: []datastream.Property{
				{
					PropertyID:   1,
					PropertyName: "property_1",
				},
			},
			StreamID:      streamID,
			StreamName:    streamConfiguration.StreamName,
			StreamVersion: 2,
		}
	}

	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	updateStreamResponse := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamVersion: 1,
	}

	tests := map[string]struct {
		Filename   string
		Response   datastream.Destination
		Connector  datastream.AbstractConnector
		TestChecks []resource.TestCheckFunc
	}{
		"splunk_mtls": {
			Filename: "mtls_splunk.tf",
			Connector: &datastream.SplunkConnector{
				CompressLogs:        false,
				DisplayName:         "splunk_test_connector_name",
				EventCollectorToken: "splunk_event_collector_token",
				Endpoint:            "splunk_url",
				TLSHostname:         "tls_hostname",
				CACert:              "ca_cert",
				ClientCert:          "client_cert",
				ClientKey:           "client_key",
			},
			Response: datastream.Destination{
				DestinationType: datastream.DestinationTypeSplunk,
				CompressLogs:    false,
				DisplayName:     "splunk_test_connector_name",
				Endpoint:        "splunk_url",
				TLSHostname:     "tls_hostname",
				MTLS:            "Enabled",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.compress_logs", "false"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.display_name", "splunk_test_connector_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.event_collector_token", "splunk_event_collector_token"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.endpoint", "splunk_url"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.tls_hostname", "tls_hostname"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.ca_cert", "ca_cert"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.client_cert", "client_cert"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.client_key", "client_key"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "splunk_connector.0.m_tls", "true"),
			},
		},
		"https_mtls": {
			Filename: "mtls_https.tf",
			Connector: &datastream.CustomHTTPSConnector{
				AuthenticationType: datastream.AuthenticationTypeBasic,
				CompressLogs:       true,
				DisplayName:        "HTTPS connector name",
				Password:           "password",
				Endpoint:           "https_connector_url",
				UserName:           "username",
				ContentType:        "content_type",
				TLSHostname:        "tls_hostname",
				CACert:             "ca_cert",
				ClientCert:         "client_cert",
				ClientKey:          "client_key",
			},
			Response: datastream.Destination{
				DestinationType:    datastream.DestinationTypeHTTPS,
				AuthenticationType: datastream.AuthenticationTypeBasic,
				CompressLogs:       true,
				DisplayName:        "HTTPS connector name",
				Endpoint:           "https_connector_url",
				ContentType:        "content_type",
				TLSHostname:        "tls_hostname",
				MTLS:               "Enabled",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.authentication_type", "BASIC"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.display_name", "HTTPS connector name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.compress_logs", "true"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.content_type", "content_type"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.endpoint", "https_connector_url"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.user_name", "username"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.password", "password"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.tls_hostname", "tls_hostname"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.ca_cert", "ca_cert"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.client_cert", "client_cert"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.client_key", "client_key"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "https_connector.0.m_tls", "true"),
			},
		},
		"elasticsearch_mtls": {
			Filename: "mtls_elasticsearch.tf",
			Connector: &datastream.ElasticsearchConnector{
				DisplayName: "elasticsearch_connector_name",
				Endpoint:    "endpoint",
				IndexName:   "index_name",
				UserName:    "user_name",
				Password:    "password",
				ContentType: "content_type",
				TLSHostname: "tls_hostname",
				CACert:      "ca_cert",
				ClientCert:  "client_cert",
				ClientKey:   "client_key",
			},
			Response: datastream.Destination{
				DestinationType: datastream.DestinationTypeElasticsearch,
				CompressLogs:    true,
				DisplayName:     "elasticsearch_connector_name",
				Endpoint:        "endpoint",
				IndexName:       "index_name",
				ContentType:     "content_type",
				TLSHostname:     "tls_hostname",
				MTLS:            "Enabled",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.display_name", "elasticsearch_connector_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.content_type", "content_type"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.endpoint", "endpoint"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.index_name", "index_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.user_name", "user_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.password", "password"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.tls_hostname", "tls_hostname"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.ca_cert", "ca_cert"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.client_cert", "client_cert"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.client_key", "client_key"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "elasticsearch_connector.0.m_tls", "true"),
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()

			createStreamRequest := createStreamRequestFactory(test.Connector)
			client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequest).
				Return(updateStreamResponse, nil).Once()

			getStreamResponse := responseFactory(test.Response)
			client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
				Return(getStreamResponse, nil).Times(3)

			client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{
				StreamID: streamID,
				LogType:  datastream.LogTypeCDN,
			}).Return(' ', nil).Once()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config: testutils.LoadFixtureStringf(t, "testdata/TestResourceStream/mtls/%s", test.Filename),
						Check:  resource.ComposeTestCheckFunc(test.TestChecks...),
					},
				},
			})

			client.DataStream.AssertExpectations(t)
		})
	}
}

/* commenting this as it is not required in V2
func TestUrlSuppressor(t *testing.T) {

	streamConfigurationFactory := func(connector datastream.AbstractConnector) datastream.StreamConfiguration {
		return datastream.StreamConfiguration{
			DeliveryConfiguration: datastream.DeliveryConfiguration{
				Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
				Format:    datastream.FormatTypeStructured,
				Frequency: datastream.Frequency{
					IntervalInSeconds: datastream.IntervalInSeconds30,
				},
				UploadFilePrefix: "ak",
				UploadFileSuffix: "ds",
			},
			Destination: datastream.AbstractConnector(
				connector,
			),
			ContractID: "test_contract",
			DatasetFields: []datastream.DatasetFieldID{
				{
					DatasetFieldID: 1001,
				},
			},
			GroupID: 1337,
			Properties: []datastream.PropertyID{
				{
					PropertyID: 1,
				},
			},
			StreamName: "test_stream",
		}
	}

	createStreamRequestFactory := func(connector datastream.AbstractConnector) datastream.CreateStreamRequest {
		return datastream.CreateStreamRequest{
			StreamConfiguration: streamConfigurationFactory(connector),
			Activate:            false,
		LogType:             datastream.LogTypeCDN,
		}
	}

	updateStreamRequestFactory := func(connector datastream.AbstractConnector) datastream.UpdateStreamRequest {
		req := datastream.UpdateStreamRequest{
			StreamID:            streamID,
			LogType:             datastream.LogTypeCDN,
			StreamConfiguration: streamConfigurationFactory(connector),
		}
		req.StreamConfiguration.GroupID = 1337
		return req
	}

	updateStreamResponse := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamVersion: 1,
	}

	responseFactory := func(connector datastream.Destination) *datastream.DetailedStreamVersion {
		return &datastream.DetailedStreamVersion{
			StreamStatus: datastream.StreamStatusInactive,
			DeliveryConfiguration: datastream.DeliveryConfiguration{
				Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
				Format:    datastream.FormatTypeStructured,
				Frequency: datastream.Frequency{
					IntervalInSeconds: datastream.IntervalInSeconds30,
				},
			},
			Destination: connector,
			ContractID: "test_contract",
			DatasetFields: []datastream.DataSetField{
				{
					DatasetFieldID:          1001,
					DatasetFieldName:        "dataset_field_name_1",
					DatasetFieldDescription: "dataset_field_desc_1",
				},
			},
			GroupID: 1337,
			Properties: []datastream.Property{
				{
					PropertyID:   1,
					PropertyName: "property_1",
				},
			},
			StreamID:      streamID,
			StreamName:    "test_stream",
			StreamVersion: 1,
		}
	}

	tests := map[string]struct {
		Init  func(m *datastream.Mock)
		Steps []resource.TestStep
	}{
		"idempotent when endpoint is stripped by api": {
			Init: func(m *datastream.Mock) {
				m.On("CreateStream", testutils.MockContext, createStreamRequestFactory(&datastream.SumoLogicConnector{
					CollectorCode: "collector_code",
					CompressLogs:  true,
					DisplayName:   "display_name",
					Endpoint:      "endpoint/?/?",
				})).Return(updateStreamResponse, nil)

				m.On("GetStream", testutils.MockContext, mock.Anything).
					Return(responseFactory(datastream.Destination{
						DestinationType: datastream.DestinationTypeSumoLogic,
						CompressLogs:    true,
						DisplayName:     "display_name",
						Endpoint:        "endpoint", //api returns stripped url
					}), nil)
			},
			Steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/urlSuppressor/idempotency/create_stream.tf"),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.collector_code", "collector_code"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.display_name", "display_name"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.endpoint", "endpoint"),
					),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResourceStream/urlSuppressor/idempotency/create_stream.tf"),
					PlanOnly: true,
				},
			},
		},
		"update endpoint field": {
			Init: func(m *datastream.Mock) {
				m.On("CreateStream", testutils.MockContext, createStreamRequestFactory(&datastream.SumoLogicConnector{
					CollectorCode: "collector_code",
					CompressLogs:  true,
					DisplayName:   "display_name",
					Endpoint:      "endpoint",
				})).Return(updateStreamResponse, nil)

				m.On("GetStream", testutils.MockContext, mock.Anything).
					Return(responseFactory(datastream.Destination{
						DestinationType: datastream.DestinationTypeSumoLogic,
						CompressLogs:    true,
						DisplayName:     "display_name",
						Endpoint:        "endpoint",
					}), nil).Times(3)

				m.On("UpdateStream", testutils.MockContext, updateStreamRequestFactory(&datastream.SumoLogicConnector{
					CollectorCode: "collector_code",
					CompressLogs:  true,
					DisplayName:   "display_name",
					Endpoint:      "endpoint_updated",
				})).Return(updateStreamResponse, nil)

				m.On("GetStream", testutils.MockContext, mock.Anything).
					Return(responseFactory(datastream.Destination{
						DestinationType: datastream.DestinationTypeSumoLogic,
						CompressLogs:    true,
						DisplayName:     "display_name",
						Endpoint:        "endpoint_updated",
					}), nil)
			},
			Steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/urlSuppressor/update_endpoint_field/create_stream.tf"),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.collector_code", "collector_code"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.display_name", "display_name"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.endpoint", "endpoint"),
					),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/urlSuppressor/update_endpoint_field/update_stream.tf"),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.collector_code", "collector_code"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.display_name", "display_name"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.endpoint", "endpoint_updated"),
					),
				},
			},
		},
		"adding new fields": {
			Init: func(m *datastream.Mock) {
				m.On("CreateStream", testutils.MockContext, createStreamRequestFactory(&datastream.SumoLogicConnector{
					CollectorCode: "collector_code",
					CompressLogs:  true,
					DisplayName:   "display_name",
					Endpoint:      "endpoint",
				})).Return(updateStreamResponse, nil)

				m.On("GetStream", testutils.MockContext, mock.Anything).
					Return(responseFactory(datastream.Destination{
						DestinationType: datastream.DestinationTypeSumoLogic,
						CompressLogs:    true,
						DisplayName:     "display_name",
						Endpoint:        "endpoint",
					}), nil).Times(3)

				m.On("UpdateStream", testutils.MockContext, updateStreamRequestFactory(&datastream.SumoLogicConnector{
					CollectorCode:     "collector_code",
					CompressLogs:      true,
					DisplayName:       "display_name",
					Endpoint:          "endpoint",
					CustomHeaderName:  "custom_header_name",
					CustomHeaderValue: "custom_header_value",
				})).Return(updateStreamResponse, nil)

				m.On("GetStream", testutils.MockContext, mock.Anything).
					Return(responseFactory(datastream.Destination{
						DestinationType:   datastream.DestinationTypeSumoLogic,
						CompressLogs:      true,
						DisplayName:       "display_name",
						Endpoint:          "endpoint",
						CustomHeaderName:  "custom_header_name",
						CustomHeaderValue: "custom_header_value",
					}), nil)
			},
			Steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/urlSuppressor/adding_fields/create_stream.tf"),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.collector_code", "collector_code"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.display_name", "display_name"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.endpoint", "endpoint"),
					),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/urlSuppressor/adding_fields/update_stream.tf"),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.collector_code", "collector_code"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.display_name", "display_name"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.endpoint", "endpoint"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.custom_header_name", "custom_header_name"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.custom_header_value", "custom_header_value"),
					),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResourceStream/urlSuppressor/adding_fields/update_stream.tf"),
					PlanOnly: true,
				},
			},
		},
		"change connector": {
			Init: func(m *datastream.Mock) {
				m.On("CreateStream", testutils.MockContext, createStreamRequestFactory(&datastream.SumoLogicConnector{
					CollectorCode: "collector_code",
					CompressLogs:  true,
					DisplayName:   "display_name",
					Endpoint:      "endpoint",
				})).Return(updateStreamResponse, nil)

				m.On("GetStream", testutils.MockContext, mock.Anything).
					Return(responseFactory(datastream.Destination{
						DestinationType: datastream.DestinationTypeSumoLogic,
						CompressLogs:    true,
						DisplayName:     "display_name",
						Endpoint:        "endpoint",
					}), nil).Times(3)

				m.On("UpdateStream", testutils.MockContext, updateStreamRequestFactory(&datastream.DatadogConnector{
					AuthToken:   "auth_token",
					DisplayName: "display_name",
					Endpoint:    "endpoint",
				})).Return(updateStreamResponse, nil)

				m.On("GetStream", testutils.MockContext, mock.Anything).
					Return(responseFactory(datastream.Destination{
						DestinationType: datastream.DestinationTypeDataDog,
						DisplayName:     "display_name",
						Endpoint:        "endpoint",
					}), nil)
			},
			Steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/urlSuppressor/change_connector/create_stream.tf"),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.collector_code", "collector_code"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.display_name", "display_name"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "sumologic_connector.0.endpoint", "endpoint"),
					),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/urlSuppressor/change_connector/update_stream.tf"),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_datastream.s", "datadog_connector.0.display_name", "display_name"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "datadog_connector.0.auth_token", "auth_token"),
						resource.TestCheckResourceAttr("akamai_datastream.s", "datadog_connector.0.endpoint", "endpoint"),
					),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResourceStream/urlSuppressor/change_connector/update_stream.tf"),
					PlanOnly: true,
				},
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			m := &datastream.Mock{}
			test.Init(m)

			m.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{
				StreamID: streamID,
			}).Return(' ', nil)

			useClient(m, func() {
				resource.UnitTest(t, resource.TestCase{
					ProtoV6ProviderFactories: testutils.NewProtoV6ProviderFactory(NewSubprovider()),
					Steps:             test.Steps,
				})

				m.AssertExpectations(t)
			})
		})
	}
}*/

// getConnectorTypeName returns the connector type name based on the connector instance
func getConnectorTypeName(connector datastream.AbstractConnector) string {
	switch connector.(type) {
	case *datastream.DynatraceConnector:
		return "dynatrace_connector"
	case *datastream.DatadogConnector:
		return "datadog_connector"
	case *datastream.ElasticsearchConnector:
		return "elasticsearch_connector"
	case *datastream.CustomHTTPSConnector:
		return "https_connector"
	case *datastream.LogglyConnector:
		return "loggly_connector"
	case *datastream.NewRelicConnector:
		return "new_relic_connector"
	case *datastream.SplunkConnector:
		return "splunk_connector"
	case *datastream.SumoLogicConnector:
		return "sumologic_connector"
	case *datastream.TrafficPeakConnector:
		return "trafficpeak_connector"
	default:
		return ""
	}
}

// isConnectorWithoutFilenameOptions checks if a connector type doesn't support filename options
func isConnectorWithoutFilenameOptions(connectorType string) bool {
	connectorsWithoutFilenameOptions := []string{
		"datadog_connector",
		"elasticsearch_connector",
		"https_connector",
		"loggly_connector",
		"new_relic_connector",
		"splunk_connector",
		"sumologic_connector",
		"trafficpeak_connector",
		"dynatrace_connector",
	}

	for _, c := range connectorsWithoutFilenameOptions {
		if c == connectorType {
			return true
		}
	}
	return false
}

func TestConnectors(t *testing.T) {
	t.Parallel()
	streamConfiguration := datastream.StreamConfiguration{
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Format: datastream.FormatTypeJson,
			Frequency: datastream.Frequency{
				IntervalInSeconds: datastream.IntervalInSeconds30,
			},
			UploadFilePrefix: DefaultUploadFilePrefix,
			UploadFileSuffix: DefaultUploadFileSuffix,
		},
		ContractID: "test_contract",
		DatasetFields: []datastream.DatasetFieldID{
			{
				DatasetFieldID: 1001,
			},
		},
		GroupID: 1337,
		Properties: []datastream.PropertyID{
			{
				PropertyID: 1,
			},
		},
		StreamName: "test_stream",
	}

	createStreamRequestFactory := func(connector datastream.AbstractConnector) datastream.CreateStreamRequest {
		streamConfigurationWithConnector := streamConfiguration
		streamConfigurationWithConnector.Destination = connector

		// For connectors that don't support filename options, set prefix/suffix to empty
		connectorType := getConnectorTypeName(connector)
		if isConnectorWithoutFilenameOptions(connectorType) {
			streamConfigurationWithConnector.DeliveryConfiguration.UploadFilePrefix = ""
			streamConfigurationWithConnector.DeliveryConfiguration.UploadFileSuffix = ""
		}

		return datastream.CreateStreamRequest{
			StreamConfiguration: streamConfigurationWithConnector,
			Activate:            false,
			LogType:             datastream.LogTypeCDN,
		}
	}

	responseFactory := func(connector datastream.Destination) *datastream.DetailedStreamVersion {
		return &datastream.DetailedStreamVersion{
			StreamStatus:          datastream.StreamStatusInactive,
			DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
			Destination:           connector,
			ContractID:            streamConfiguration.ContractID,
			DatasetFields: []datastream.DataSetField{
				{
					DatasetFieldID:          1001,
					DatasetFieldName:        "dataset_field_name_1",
					DatasetFieldDescription: "dataset_field_desc_1",
				},
			},
			GroupID: streamConfiguration.GroupID,
			Properties: []datastream.Property{
				{
					PropertyID:   1,
					PropertyName: "property_1",
				},
			},
			StreamID:      streamID,
			StreamName:    streamConfiguration.StreamName,
			StreamVersion: 2,
		}
	}

	getStreamRequest := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	updateStreamResponse := &datastream.DetailedStreamVersion{
		StreamID:      streamID,
		StreamVersion: 1,
	}

	tests := map[string]struct {
		Filename   string
		Response   datastream.Destination
		Connector  datastream.AbstractConnector
		TestChecks []resource.TestCheckFunc
	}{
		"azure": {
			Filename: "azure.tf",
			Connector: &datastream.AzureConnector{
				AccessKey:     "access_key",
				AccountName:   "account_name",
				DisplayName:   "connector_name",
				ContainerName: "container_name",
				Path:          "path",
			},
			Response: datastream.Destination{
				DestinationType: datastream.DestinationTypeAzure,
				AccountName:     "account_name",
				DisplayName:     "connector_name",
				ContainerName:   "container_name",
				Path:            "path",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "azure_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "azure_connector.0.account_name", "account_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "azure_connector.0.compress_logs", "false"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "azure_connector.0.display_name", "connector_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "azure_connector.0.container_name", "container_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "azure_connector.0.path", "path"),
			},
		},
		"gcs": {
			Filename: "gcs.tf",
			Connector: &datastream.GCSConnector{
				Bucket:             "bucket",
				DisplayName:        "connector_name",
				Path:               "path",
				PrivateKey:         "private_key",
				ProjectID:          "project_id",
				ServiceAccountName: "service_account_name",
			},
			Response: datastream.Destination{
				DestinationType:    datastream.DestinationTypeGcs,
				Bucket:             "bucket",
				DisplayName:        "connector_name",
				Path:               "path",
				ProjectID:          "project_id",
				ServiceAccountName: "service_account_name",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "gcs_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "gcs_connector.0.bucket", "bucket"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "gcs_connector.0.compress_logs", "false"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "gcs_connector.0.display_name", "connector_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "gcs_connector.0.path", "path"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "gcs_connector.0.project_id", "project_id"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "gcs_connector.0.service_account_name", "service_account_name"),
			},
		},
		"dynatrace": {
			Filename: "dynatrace.tf",
			Connector: &datastream.DynatraceConnector{
				Endpoint:          "https://abc.live.dynatrace.com/api/v2/logs/ingest",
				DisplayName:       "display_name",
				AuthToken:         "api_token",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			Response: datastream.Destination{
				DestinationType:   datastream.DestinationTypeDynatrace,
				Endpoint:          "https://abc.live.dynatrace.com/api/v2/logs/ingest",
				DisplayName:       "display_name",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "dynatrace_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "dynatrace_connector.0.endpoint", "https://abc.live.dynatrace.com/api/v2/logs/ingest"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "dynatrace_connector.0.api_token", "api_token"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "dynatrace_connector.0.custom_header_name", "custom_header_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "dynatrace_connector.0.custom_header_value", "custom_header_value"),
			},
		},
		"trafficpeak": {
			Filename: "trafficpeak.tf",
			Connector: &datastream.TrafficPeakConnector{
				AuthenticationType: datastream.AuthenticationTypeBasic,
				CompressLogs:       true,
				DisplayName:        "display_name",
				Endpoint:           "https://demo.trafficpeak.live/ingest/event?table=ABC&token=123",
				Password:           "password",
				UserName:           "user_name",
				ContentType:        "application/json",
				CustomHeaderName:   "custom_header_name",
				CustomHeaderValue:  "custom_header_value",
			},
			Response: datastream.Destination{
				DestinationType:    datastream.DestinationTypeTrafficPeak,
				AuthenticationType: datastream.AuthenticationTypeBasic,
				CompressLogs:       true,
				DisplayName:        "display_name",
				Endpoint:           "https://demo.trafficpeak.live/ingest/event?table=ABC&token=123",
				ContentType:        "application/json",
				CustomHeaderName:   "custom_header_name",
				CustomHeaderValue:  "custom_header_value",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "trafficpeak_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "trafficpeak_connector.0.endpoint", "https://demo.trafficpeak.live/ingest/event?table=ABC&token=123"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "trafficpeak_connector.0.user_name", "user_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "trafficpeak_connector.0.password", "password"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "trafficpeak_connector.0.content_type", "application/json"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "trafficpeak_connector.0.custom_header_name", "custom_header_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "trafficpeak_connector.0.custom_header_value", "custom_header_value"),
			},
		},
		"s3_compatible": {
			Filename: "s3_compatible.tf",
			Connector: &datastream.S3CompatibleConnector{
				AccessKey:       "access_key",
				Bucket:          "bucket",
				DisplayName:     "display_name",
				Path:            "path",
				Region:          "region",
				SecretAccessKey: "secret_access_key",
				Endpoint:        "endpoint",
			},
			Response: datastream.Destination{
				DestinationType: datastream.DestinationTypeS3Compatible,
				Bucket:          "bucket",
				DisplayName:     "display_name",
				Path:            "path",
				Region:          "region",
				Endpoint:        "endpoint",
			},
			TestChecks: []resource.TestCheckFunc{
				resource.TestCheckResourceAttr("akamai_datastream.s", "s3_compatible_connector.#", "1"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "s3_compatible_connector.0.bucket", "bucket"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "s3_compatible_connector.0.display_name", "display_name"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "s3_compatible_connector.0.path", "path"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "s3_compatible_connector.0.region", "region"),
				resource.TestCheckResourceAttr("akamai_datastream.s", "s3_compatible_connector.0.endpoint", "endpoint"),
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()

			client.DataStream.On("CreateStream", testutils.MockContext, createStreamRequestFactory(test.Connector)).
				Return(updateStreamResponse, nil).Once()

			client.DataStream.On("GetStream", testutils.MockContext, getStreamRequest).
				Return(responseFactory(test.Response), nil).Times(3)

			client.DataStream.On("DeleteStream", testutils.MockContext, mock.Anything).Return(' ', nil).Once()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config: testutils.LoadFixtureStringf(t, "testdata/TestResourceStream/connectors/%s", test.Filename),
						Check:  resource.ComposeTestCheckFunc(test.TestChecks...),
					},
				},
			})

			client.DataStream.AssertExpectations(t)
		})
	}
}

func TestEmptyFilePrefixSuffixSetForHttpsDestination(t *testing.T) {
	t.Parallel()

	configurationOfPrefixSuffixNotSupportedDest := datastream.DeliveryConfiguration{
		Format: datastream.FormatTypeJson,
		Frequency: datastream.Frequency{
			IntervalInSeconds: datastream.IntervalInSeconds30,
		},
		UploadFilePrefix: DefaultUploadFilePrefix,
		UploadFileSuffix: DefaultUploadFileSuffix,
	}

	result, err := FilePrefixSuffixSet(`splunk_connector`, &configurationOfPrefixSuffixNotSupportedDest)
	require.NoError(t, err)
	assert.Equal(t, "", result.UploadFilePrefix)
	assert.Equal(t, "", result.UploadFileSuffix)
}

func TestFilePrefixSuffixSetForObjectStorageDestination(t *testing.T) {
	t.Parallel()

	configurationOfPrefixSuffixSupportedDest := datastream.DeliveryConfiguration{
		Format: datastream.FormatTypeJson,
		Frequency: datastream.Frequency{
			IntervalInSeconds: datastream.IntervalInSeconds30,
		},
		UploadFilePrefix: "pre",
		UploadFileSuffix: "suf",
	}

	result, err := FilePrefixSuffixSet(`azure_connector`, &configurationOfPrefixSuffixSupportedDest)
	require.NoError(t, err)
	assert.Equal(t, configurationOfPrefixSuffixSupportedDest.UploadFilePrefix, result.UploadFilePrefix)
	assert.Equal(t, configurationOfPrefixSuffixSupportedDest.UploadFileSuffix, result.UploadFileSuffix)
}

// TestResourceStreamSamplingPercentage tests the sampling_percentage field
func TestResourceStreamSamplingPercentage(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		samplingPercentage int
		expectSampling     bool
		expectError        *regexp.Regexp
		integrationType    string
	}{
		"without sampling_percentage": {
			samplingPercentage: 0,
			expectSampling:     false,
			expectError:        nil,
			integrationType:    "",
		},
		"without sampling_percentage but with integration_type": {
			samplingPercentage: 0,
			expectSampling:     false,
			expectError:        nil,
			integrationType:    "PM_DEPENDENT",
		},
		"with sampling_percentage 10": {
			samplingPercentage: 10,
			expectSampling:     true,
			expectError:        nil,
			integrationType:    "PM_DEPENDENT",
		},
		"with sampling_percentage 50": {
			samplingPercentage: 50,
			expectSampling:     true,
			expectError:        nil,
			integrationType:    "PM_DEPENDENT",
		},
		"with sampling_percentage 100": {
			samplingPercentage: 100,
			expectSampling:     true,
			expectError:        nil,
			integrationType:    "PM_DEPENDENT",
		},
		"with invalid sampling_percentage 0": {
			samplingPercentage: 0,
			expectSampling:     true, // explicitly set to 0 in config
			expectError:        regexp.MustCompile(`expected sampling_percentage to be in the range \(1 - 100\), got 0`),
			integrationType:    "",
		},
		"with invalid sampling_percentage -1": {
			samplingPercentage: -1,
			expectSampling:     true,
			expectError:        regexp.MustCompile(`expected sampling_percentage to be in the range \(1 - 100\), got -1`),
			integrationType:    "",
		},
		"with invalid sampling_percentage 101": {
			samplingPercentage: 101,
			expectSampling:     true,
			expectError:        regexp.MustCompile(`expected sampling_percentage to be in the range \(1 - 100\), got 101`),
			integrationType:    "",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()

			streamConfig := datastream.StreamConfiguration{
				ContractID: "test_contract",
				DeliveryConfiguration: datastream.DeliveryConfiguration{
					Format: datastream.FormatTypeStructured,
					Frequency: datastream.Frequency{
						IntervalInSeconds: datastream.IntervalInSeconds30,
					},
					UploadFilePrefix: "ak",
					UploadFileSuffix: "ds",
				},
				Destination: datastream.AbstractConnector(
					&datastream.S3Connector{
						AccessKey:       "key",
						Bucket:          "bucket",
						DisplayName:     "connector",
						Path:            "path",
						Region:          "region",
						SecretAccessKey: "secret",
					},
				),
				DatasetFields: []datastream.DatasetFieldID{
					{DatasetFieldID: 1001},
				},
				GroupID:    1337,
				Properties: []datastream.PropertyID{{PropertyID: 1}},
				StreamName: "test_stream",
			}

			// Only set sampling_percentage in the request if expectSampling is true and value is valid
			// This ensures that when not set, the API request has SamplingPercentage = 0 (zero value)
			// The resource code always sets SamplingPercentage in the struct, but when not provided
			// in Terraform config, it will be 0, which the API should treat as "not set"
			if test.expectSampling && test.expectError == nil {
				streamConfig.SamplingPercentage = test.samplingPercentage
			}
			// When expectSampling is false, SamplingPercentage remains 0 (the zero value for int)
			// This matches what the resource code does when sampling_percentage is not set in Terraform

			createReq := datastream.CreateStreamRequest{
				StreamConfiguration: streamConfig,
				Activate:            false,
				LogType:             datastream.LogTypeCDN,
			}

			streamResponse := &datastream.DetailedStreamVersion{
				StreamID:           streamID,
				StreamVersion:      1,
				StreamName:         "test_stream",
				StreamStatus:       datastream.StreamStatusInactive,
				GroupID:            1337,
				ContractID:         "test_contract",
				SamplingPercentage: test.samplingPercentage,
				IntegrationType:    test.integrationType,
				Properties: []datastream.Property{
					{
						PropertyID:      1,
						PropertyName:    "property_1",
						IntegrationType: test.integrationType,
					},
				},
				DatasetFields: []datastream.DataSetField{
					{
						DatasetFieldID:          1001,
						DatasetFieldName:        "field_1",
						DatasetFieldDescription: "desc_1",
					},
				},
				Destination: datastream.Destination{
					Bucket:          "bucket",
					DestinationType: datastream.DestinationTypeS3,
					DisplayName:     "connector",
					Path:            "path",
					Region:          "region",
				},
				DeliveryConfiguration: streamConfig.DeliveryConfiguration,
				LatestVersion:         1,
				ProductID:             "Download_Delivery",
				CreatedBy:             "user",
				CreatedDate:           "01-01-2026 00:00:00 GMT",
				ModifiedBy:            "user",
				ModifiedDate:          "01-01-2026 00:00:00 GMT",
			}

			// Only set up mock expectations if we're not expecting a validation error
			// Validation errors occur before the API call, so no mocks are needed
			if test.expectError == nil {
				client.DataStream.On("CreateStream", testutils.MockContext, createReq).
					Return(streamResponse, nil).Once()

				client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{
					StreamID: streamID,
					LogType:  datastream.LogTypeCDN,
				}).Return(streamResponse, nil).Times(3)

				client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{
					StreamID: streamID,
					LogType:  datastream.LogTypeCDN,
				}).Return(' ', nil).Once()
			}

			// Build terraform config
			samplingPercentage := ""
			if test.expectSampling {
				samplingPercentage = fmt.Sprintf("sampling_percentage = %d", test.samplingPercentage)
			}
			tfConfig := fmt.Sprintf(`
provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  active = false
  delivery_configuration {
    format = "STRUCTURED"
    frequency {
      interval_in_secs = 30
    }
    upload_file_prefix = "ak"
    upload_file_suffix = "ds"
  }
  contract_id = "test_contract"
  dataset_fields = [1001]
  group_id = 1337
  properties = [1]
  stream_name = "test_stream"
  %s
  s3_connector {
    access_key = "key"
    bucket = "bucket"
    display_name = "connector"
    path = "path"
    region = "region"
    secret_access_key = "secret"
  }
}
`, samplingPercentage)

			// For validation error cases, expect error and don't run checks
			if test.expectError != nil {
				resource.UnitTest(t, resource.TestCase{
					ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
					Steps: []resource.TestStep{
						{
							Config:      tfConfig,
							ExpectError: test.expectError,
						},
					},
				})
				return
			}

			var checks []resource.TestCheckFunc
			checks = append(checks,
				resource.TestCheckResourceAttr("akamai_datastream.s", "stream_name", "test_stream"),
			)

			// When sampling_percentage is set, verify both sampling_percentage and integration_type are populated
			if test.expectSampling && test.samplingPercentage > 0 {
				checks = append(checks,
					resource.TestCheckResourceAttr("akamai_datastream.s", "sampling_percentage", strconv.Itoa(test.samplingPercentage)),
				)
			} else {
				// When sampling_percentage is not set, verify it's not in state
				checks = append(checks, resource.TestCheckNoResourceAttr("akamai_datastream.s", "sampling_percentage"))
			}

			// Verify integration_type: if present in API response, it should be in state; otherwise not
			if test.integrationType != "" {
				checks = append(checks,
					resource.TestCheckResourceAttr("akamai_datastream.s", "integration_type", test.integrationType),
				)
			} else {
				checks = append(checks, resource.TestCheckNoResourceAttr("akamai_datastream.s", "integration_type"))
			}

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config: tfConfig,
						Check:  resource.ComposeTestCheckFunc(checks...),
					},
				},
			})

			// Assert mock expectations for all cases
			client.DataStream.AssertExpectations(t)
		})
	}
}

// TestResourceStreamSamplingPercentageIdempotency tests that sampling_percentage with Computed: true
// is idempotent - no diff on subsequent applies when the API returns a default value
func TestResourceStreamSamplingPercentageIdempotency(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		configSamplingPercentage int  // value in terraform config (0 means not set)
		apiSamplingPercentage    int  // value returned by API
		expectInConfig           bool // whether sampling_percentage is in terraform config
	}{
		"idempotent when sampling_percentage not set and API returns default 100": {
			configSamplingPercentage: 0,
			apiSamplingPercentage:    100,
			expectInConfig:           false,
		},
		"idempotent when sampling_percentage set to 50": {
			configSamplingPercentage: 50,
			apiSamplingPercentage:    50,
			expectInConfig:           true,
		},
		"idempotent when sampling_percentage set to 100": {
			configSamplingPercentage: 100,
			apiSamplingPercentage:    100,
			expectInConfig:           true,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()

			streamConfig := datastream.StreamConfiguration{
				ContractID: "test_contract",
				DeliveryConfiguration: datastream.DeliveryConfiguration{
					Format: datastream.FormatTypeStructured,
					Frequency: datastream.Frequency{
						IntervalInSeconds: datastream.IntervalInSeconds30,
					},
					UploadFilePrefix: "ak",
					UploadFileSuffix: "ds",
				},
				Destination: datastream.AbstractConnector(
					&datastream.S3Connector{
						AccessKey:       "key",
						Bucket:          "bucket",
						DisplayName:     "connector",
						Path:            "path",
						Region:          "region",
						SecretAccessKey: "secret",
					},
				),
				DatasetFields: []datastream.DatasetFieldID{
					{DatasetFieldID: 1001},
				},
				GroupID:    1337,
				Properties: []datastream.PropertyID{{PropertyID: 1}},
				StreamName: "test_stream",
			}

			// Set sampling_percentage in request only if it's in the config
			if test.expectInConfig {
				streamConfig.SamplingPercentage = test.configSamplingPercentage
			}

			createReq := datastream.CreateStreamRequest{
				StreamConfiguration: streamConfig,
				Activate:            false,
				LogType:             datastream.LogTypeCDN,
			}

			// API response always includes sampling_percentage (either default or configured value)
			streamResponse := &datastream.DetailedStreamVersion{
				LogType:            datastream.LogTypeCDN,
				StreamID:           streamID,
				StreamVersion:      1,
				StreamName:         "test_stream",
				StreamStatus:       datastream.StreamStatusInactive,
				GroupID:            1337,
				ContractID:         "test_contract",
				SamplingPercentage: test.apiSamplingPercentage,
				Properties: []datastream.Property{
					{
						PropertyID:   1,
						PropertyName: "property_1",
					},
				},
				DatasetFields: []datastream.DataSetField{
					{
						DatasetFieldID:          1001,
						DatasetFieldName:        "field_1",
						DatasetFieldDescription: "desc_1",
					},
				},
				Destination: datastream.Destination{
					Bucket:          "bucket",
					DestinationType: datastream.DestinationTypeS3,
					DisplayName:     "connector",
					Path:            "path",
					Region:          "region",
				},
				DeliveryConfiguration: streamConfig.DeliveryConfiguration,
				LatestVersion:         1,
				ProductID:             "Download_Delivery",
				CreatedBy:             "user",
				CreatedDate:           "01-01-2026 00:00:00 GMT",
				ModifiedBy:            "user",
				ModifiedDate:          "01-01-2026 00:00:00 GMT",
			}

			client.DataStream.On("CreateStream", testutils.MockContext, createReq).
				Return(streamResponse, nil).Once()

			client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{
				StreamID: streamID,
				LogType:  datastream.LogTypeCDN,
			}).Return(streamResponse, nil).Times(4)

			client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{
				StreamID: streamID,
				LogType:  datastream.LogTypeCDN,
			}).Return(' ', nil).Once()

			// Build terraform config
			samplingPercentageConfig := ""
			if test.expectInConfig {
				samplingPercentageConfig = fmt.Sprintf("sampling_percentage = %d", test.configSamplingPercentage)
			}
			tfConfig := fmt.Sprintf(`
provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  active = false
  delivery_configuration {
    format = "STRUCTURED"
    frequency {
      interval_in_secs = 30
    }
    upload_file_prefix = "ak"
    upload_file_suffix = "ds"
  }
  contract_id = "test_contract"
  dataset_fields = [1001]
  group_id = 1337
  properties = [1]
  stream_name = "test_stream"
  %s
  s3_connector {
    access_key = "key"
    bucket = "bucket"
    display_name = "connector"
    path = "path"
    region = "region"
    secret_access_key = "secret"
  }
}
`, samplingPercentageConfig)

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config: tfConfig,
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("akamai_datastream.s", "stream_name", "test_stream"),
							// With Computed: true, the API's returned value should be in state
							resource.TestCheckResourceAttr("akamai_datastream.s", "sampling_percentage", strconv.Itoa(test.apiSamplingPercentage)),
						),
					},
					{
						// Second step with same config and PlanOnly verifies idempotency (no diff)
						Config:   tfConfig,
						PlanOnly: true,
					},
				},
			})

			client.DataStream.AssertExpectations(t)
		})
	}
}

// TestResourceStreamIntegrationType tests the integration_type field
func TestResourceStreamIntegrationType(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		integrationType    string
		expectInState      bool
		samplingPercentage int
		expectSampling     bool
	}{
		"integration_type PM_DEPENDENT present": {
			integrationType:    "PM_DEPENDENT",
			expectInState:      true,
			samplingPercentage: 0,
			expectSampling:     false,
		},
		"integration_type HYBRID present": {
			integrationType:    "HYBRID",
			expectInState:      true,
			samplingPercentage: 0,
			expectSampling:     false,
		},
		"integration_type DS_MANAGED present": {
			integrationType:    "DS_MANAGED",
			expectInState:      true,
			samplingPercentage: 0,
			expectSampling:     false,
		},
		"integration_type not present (empty)": {
			integrationType:    "",
			expectInState:      false,
			samplingPercentage: 0,
			expectSampling:     false,
		},
		"integration_type PM_DEPENDENT with sampling_percentage": {
			integrationType:    "PM_DEPENDENT",
			expectInState:      true,
			samplingPercentage: 50,
			expectSampling:     true,
		},
		"integration_type HYBRID with sampling_percentage": {
			integrationType:    "HYBRID",
			expectInState:      true,
			samplingPercentage: 75,
			expectSampling:     true,
		},
		"integration_type not present with sampling_percentage": {
			integrationType:    "",
			expectInState:      false,
			samplingPercentage: 25,
			expectSampling:     true,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()

			streamConfig := datastream.StreamConfiguration{
				ContractID: "test_contract",
				DeliveryConfiguration: datastream.DeliveryConfiguration{
					Format: datastream.FormatTypeStructured,
					Frequency: datastream.Frequency{
						IntervalInSeconds: datastream.IntervalInSeconds30,
					},
					UploadFilePrefix: "ak",
					UploadFileSuffix: "ds",
				},
				Destination: datastream.AbstractConnector(
					&datastream.S3Connector{
						AccessKey:       "key",
						Bucket:          "bucket",
						DisplayName:     "connector",
						Path:            "path",
						Region:          "region",
						SecretAccessKey: "secret",
					},
				),
				DatasetFields: []datastream.DatasetFieldID{
					{DatasetFieldID: 1001},
				},
				GroupID:    1337,
				Properties: []datastream.PropertyID{{PropertyID: 1}},
				StreamName: "test_stream",
			}

			// Set sampling_percentage if expected
			if test.expectSampling {
				streamConfig.SamplingPercentage = test.samplingPercentage
			}

			createReq := datastream.CreateStreamRequest{
				StreamConfiguration: streamConfig,
				Activate:            false,
				LogType:             datastream.LogTypeCDN,
			}

			streamResponse := &datastream.DetailedStreamVersion{
				StreamID:           streamID,
				StreamVersion:      1,
				StreamName:         "test_stream",
				StreamStatus:       datastream.StreamStatusInactive,
				GroupID:            1337,
				ContractID:         "test_contract",
				SamplingPercentage: test.samplingPercentage,
				IntegrationType:    test.integrationType,
				Properties: []datastream.Property{
					{
						PropertyID:      1,
						PropertyName:    "property_1",
						IntegrationType: test.integrationType,
					},
				},
				DatasetFields: []datastream.DataSetField{
					{
						DatasetFieldID:          1001,
						DatasetFieldName:        "field_1",
						DatasetFieldDescription: "desc_1",
					},
				},
				Destination: datastream.Destination{
					Bucket:          "bucket",
					DestinationType: datastream.DestinationTypeS3,
					DisplayName:     "connector",
					Path:            "path",
					Region:          "region",
				},
				DeliveryConfiguration: streamConfig.DeliveryConfiguration,
				LatestVersion:         1,
				ProductID:             "Download_Delivery",
				CreatedBy:             "user",
				CreatedDate:           "01-01-2026 00:00:00 GMT",
				ModifiedBy:            "user",
				ModifiedDate:          "01-01-2026 00:00:00 GMT",
			}

			client.DataStream.On("CreateStream", testutils.MockContext, createReq).
				Return(streamResponse, nil).Once()

			client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{
				StreamID: streamID,
				LogType:  datastream.LogTypeCDN,
			}).Return(streamResponse, nil).Times(3)

			client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{
				LogType:  datastream.LogTypeCDN,
				StreamID: streamID,
			}).Return(' ', nil).Once()

			// Build terraform config
			samplingPercentage := ""
			if test.expectSampling {
				samplingPercentage = fmt.Sprintf("sampling_percentage = %d", test.samplingPercentage)
			}
			tfConfig := fmt.Sprintf(`
provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  active = false
  delivery_configuration {
    format = "STRUCTURED"
    frequency {
      interval_in_secs = 30
    }
    upload_file_prefix = "ak"
    upload_file_suffix = "ds"
  }
  contract_id = "test_contract"
  dataset_fields = [1001]
  group_id = 1337
  properties = [1]
  stream_name = "test_stream"
  %s
  s3_connector {
    access_key = "key"
    bucket = "bucket"
    display_name = "connector"
    path = "path"
    region = "region"
    secret_access_key = "secret"
  }
}
`, samplingPercentage)

			var checks []resource.TestCheckFunc
			checks = append(checks,
				resource.TestCheckResourceAttr("akamai_datastream.s", "stream_name", "test_stream"),
			)

			// Verify sampling_percentage if set
			if test.expectSampling {
				checks = append(checks,
					resource.TestCheckResourceAttr("akamai_datastream.s", "sampling_percentage", strconv.Itoa(test.samplingPercentage)),
				)
			} else {
				checks = append(checks, resource.TestCheckNoResourceAttr("akamai_datastream.s", "sampling_percentage"))
			}

			// Verify integration_type: if present in API response, it should be in state; otherwise not
			if test.expectInState {
				require.NotEmpty(t, test.integrationType, "integration_type should not be empty when expectInState is true")
				checks = append(checks,
					resource.TestCheckResourceAttr("akamai_datastream.s", "integration_type", test.integrationType),
				)
			} else {
				checks = append(checks, resource.TestCheckNoResourceAttr("akamai_datastream.s", "integration_type"))
			}

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config: tfConfig,
						Check:  resource.ComposeTestCheckFunc(checks...),
					},
				},
			})

			client.DataStream.AssertExpectations(t)
		})
	}
}

func TestResourceImportLogTypeProbing(t *testing.T) {
	t.Parallel()
	streamConfiguration := datastream.StreamConfiguration{
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Format: datastream.FormatTypeJson,
			Frequency: datastream.Frequency{
				IntervalInSeconds: datastream.IntervalInSeconds30,
			},
		},
		Destination: datastream.AbstractConnector(
			&datastream.TrafficPeakConnector{
				ContentType:        "application/json",
				AuthenticationType: datastream.AuthenticationTypeBasic,
				CompressLogs:       true,
				DisplayName:        "TrafficPeakTest",
				Endpoint:           "https://example.com/ingest/event?table=unit_test&token=1234",
				UserName:           "username",
				Password:           "password",
			},
		),
		DatasetFields:      []datastream.DatasetFieldID{},
		ContractID:         "test_contract",
		GroupID:            42,
		AppSecConfigs:      []datastream.AppSecConfigID{{AppSecID: 16536}},
		StreamName:         "test-app-sec-stream-create",
		NotificationEmails: []string{"nobody@akamai.com"},
	}

	getReqAppSec := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeAppSec,
	}

	getReqCDN := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeCDN,
	}

	getReqAnswerX := datastream.GetStreamRequest{
		StreamID: streamID,
		LogType:  datastream.LogTypeAnswerX,
	}

	appSecResponse := func() *datastream.DetailedStreamVersion {
		return &datastream.DetailedStreamVersion{
			LogType:               datastream.LogTypeAppSec,
			StreamStatus:          datastream.StreamStatusInactive,
			DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
			Destination: datastream.Destination{
				DestinationType:    datastream.DestinationTypeTrafficPeak,
				AuthenticationType: datastream.AuthenticationTypeBasic,
				CompressLogs:       true,
				DisplayName:        "TrafficPeakTest",
				Endpoint:           "https://example.com/ingest/event?table=unit_test&token=1234",
				ContentType:        "application/json",
			},
			ContractID: streamConfiguration.ContractID,
			GroupID:    streamConfiguration.GroupID,
			AppSecConfigs: []datastream.AppSecConfig{
				{
					AppSecID:   16536,
					AppSecName: "WAF Security File",
				},
			},
			StreamID:           streamID,
			StreamName:         streamConfiguration.StreamName,
			StreamVersion:      1,
			LatestVersion:      1,
			NotificationEmails: streamConfiguration.NotificationEmails,
			ModifiedDate:       "01-01-2020 12:00:00 GMT",
		}
	}

	answerXResponse := func() *datastream.DetailedStreamVersion {
		return &datastream.DetailedStreamVersion{
			LogType:               datastream.LogTypeAnswerX,
			StreamStatus:          datastream.StreamStatusInactive,
			DeliveryConfiguration: streamConfiguration.DeliveryConfiguration,
			Destination: datastream.Destination{
				DestinationType:    datastream.DestinationTypeTrafficPeak,
				AuthenticationType: datastream.AuthenticationTypeBasic,
				CompressLogs:       true,
				DisplayName:        "TrafficPeakTest",
				Endpoint:           "https://example.com/ingest/event?table=unit_test&token=1234",
				ContentType:        "application/json",
			},
			ContractID: streamConfiguration.ContractID,
			GroupID:    streamConfiguration.GroupID,
			AnswerXServiceIDs: []datastream.AnswerXServiceDetail{
				{
					SSID:    12345,
					Name:    "AnswerX Service",
					Product: "AnswerX Cloud",
				},
			},
			StreamID:           streamID,
			StreamName:         streamConfiguration.StreamName,
			StreamVersion:      1,
			LatestVersion:      1,
			NotificationEmails: streamConfiguration.NotificationEmails,
			ModifiedDate:       "01-01-2020 12:00:00 GMT",
		}
	}

	t.Run("continues probing on 404 and resolves APPSEC", func(t *testing.T) {
		t.Parallel()
		client := edgegrid.NewTestClient()

		// Import path should attempt to GET the stream with our test id.
		client.DataStream.On("GetStream", testutils.MockContext, getReqAppSec).
			Return(appSecResponse(), nil)

		// Here's the initial CDN probe request, which fails with a recoverable error, then probing should continue to APPSEC.
		// Note: the error is wrapped the same way as in the datastream client code.
		client.DataStream.On("GetStream", testutils.MockContext, getReqCDN).
			Return(nil, fmt.Errorf("%w: %w", datastream.ErrGetStream, &datastream.Error{StatusCode: 404, Type: "not-found", Title: "Not Found", Detail: "stream not found for log type CDN"})).Once()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{
				{
					Config:            testutils.LoadFixtureString(t, "testdata/TestResourceStream/appsec/create_app_sec_stream.tf"),
					ImportState:       true,
					ImportStateId:     strconv.FormatInt(streamID, 10),
					ResourceName:      "akamai_datastream.s",
					ImportStateVerify: false,
				},
			},
		})

		client.DataStream.AssertExpectations(t)
	})

	t.Run("Continue probing on 404 and resolve ANSWERX", func(t *testing.T) {
		t.Parallel()
		client := edgegrid.NewTestClient()
		importStateCheck := tst.NewImportChecker().
			CheckEqual("log_type", string(datastream.LogTypeAnswerX)).
			CheckEqual("service_ids.#", "1").
			Build()
		stateCheck := resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr("akamai_datastream.s", "log_type", string(datastream.LogTypeAnswerX)),
			resource.TestCheckResourceAttr("akamai_datastream.s", "service_ids.#", "1"),
			resource.TestCheckTypeSetElemAttr("akamai_datastream.s", "service_ids.*", "12345"),
		)

		client.DataStream.On("GetStream", testutils.MockContext, getReqCDN).
			Return(nil, fmt.Errorf("%w: %w", datastream.ErrGetStream, &datastream.Error{StatusCode: 404, Type: "not-found", Title: "Not Found", Detail: "stream not found for log type CDN"})).Once()

		client.DataStream.On("GetStream", testutils.MockContext, getReqAppSec).
			Return(nil, fmt.Errorf("%w: %w", datastream.ErrGetStream, &datastream.Error{StatusCode: 404, Type: "not-found", Title: "Not Found", Detail: "stream not found for log type APPSEC"})).Once()

		// Import path should attempt to GET the stream with our test id.
		client.DataStream.On("GetStream", testutils.MockContext, getReqAnswerX).
			Return(answerXResponse(), nil).Twice()

		client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{
			StreamID: streamID,
			LogType:  datastream.LogTypeAnswerX,
		}).Return(nil).Once()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResourceStream/answerx/create_answerx_stream.tf"),
					ImportState:        true,
					ImportStateId:      strconv.FormatInt(streamID, 10),
					ResourceName:       "akamai_datastream.s",
					ImportStateVerify:  false,
					ImportStatePersist: true,
					ImportStateCheck:   importStateCheck,
					Check:              stateCheck,
				},
			},
		})

		client.DataStream.AssertExpectations(t)
	})

	t.Run("stops probing on 5xx", func(t *testing.T) {
		t.Parallel()
		client := edgegrid.NewTestClient()

		// In this case, the initial CDN probe request fails with an unrecoverable error, so probing should stop.
		// Note: the error is wrapped the same way as in the datastream client code.
		client.DataStream.On("GetStream", testutils.MockContext, getReqCDN).
			Return(nil, fmt.Errorf("%w: %w", datastream.ErrGetStream, &datastream.Error{StatusCode: 503, Type: "internal-error", Title: "Service Unavailable", Detail: "upstream unavailable"})).Once()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{
				{
					Config:        testutils.LoadFixtureString(t, "testdata/TestResourceStream/appsec/create_app_sec_stream.tf"),
					ImportState:   true,
					ImportStateId: strconv.FormatInt(streamID, 10),
					ResourceName:  "akamai_datastream.s",
					ExpectError:   regexp.MustCompile(`received unrecoverable error while probing for stream '12321' with log_type CDN`),
				},
			},
		})

		client.DataStream.AssertExpectations(t)
	})
}

// TestResourceStreamV4Objects checks that a V4 stream keeps its property and environment objects through create, refresh
// and update, and that the plans in between are empty.
func TestResourceStreamV4Objects(t *testing.T) {
	t.Parallel()

	property := v4.StreamObjectDetails{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1), IntegrationType: stringPtr("DS_MANAGED")}
	environment := v4.StreamObjectDetails{ObjectType: stringPtr("Environment"), EnvironmentID: int64Ptr(2), IntegrationType: stringPtr("DS_MANAGED")}

	tests := map[string]struct {
		fixture        string
		updatedFixture string
		name           string
		objects        []v4.StreamObject
		apiObjects     []v4.StreamObjectDetails
		checks         func(prefix string) []resource.TestCheckFunc
		// The objects after the update. They are the same as before the update when they are nil.
		updatedObjects    []v4.StreamObject
		updatedAPIObjects []v4.StreamObjectDetails
		updatedChecks     func(prefix string) []resource.TestCheckFunc
	}{
		"property only": {
			fixture:        "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf",
			updatedFixture: "testdata/TestResourceStream/delivery_manager/v4_objects_property_updated.tf",
			name:           "v4_objects_property",
			objects:        []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 1}},
			apiObjects:     []v4.StreamObjectDetails{property},
			checks: func(prefix string) []resource.TestCheckFunc {
				return []resource.TestCheckFunc{
					resource.TestCheckResourceAttr(prefix, "properties.#", "1"),
					resource.TestCheckResourceAttr(prefix, "properties.0", "1"),
					resource.TestCheckResourceAttr(prefix, "environments.#", "0"),
				}
			},
		},
		"environment only": {
			fixture:        "testdata/TestResourceStream/delivery_manager/v4_objects_environment.tf",
			updatedFixture: "testdata/TestResourceStream/delivery_manager/v4_objects_environment_updated.tf",
			name:           "v4_objects_environment",
			objects:        []v4.StreamObject{v4.StreamObjectEnvironment{EnvironmentID: 2}},
			apiObjects:     []v4.StreamObjectDetails{environment},
			checks: func(prefix string) []resource.TestCheckFunc {
				return []resource.TestCheckFunc{
					resource.TestCheckResourceAttr(prefix, "properties.#", "0"),
					resource.TestCheckResourceAttr(prefix, "environments.#", "1"),
					resource.TestCheckTypeSetElemAttr(prefix, "environments.*", "2"),
				}
			},
		},
		"an environment is added to a property": {
			fixture:        "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf",
			updatedFixture: "testdata/TestResourceStream/delivery_manager/v4_objects_add_environment.tf",
			name:           "v4_objects_property",
			objects:        []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 1}},
			apiObjects:     []v4.StreamObjectDetails{property},
			checks: func(prefix string) []resource.TestCheckFunc {
				return []resource.TestCheckFunc{
					resource.TestCheckResourceAttr(prefix, "properties.#", "1"),
					resource.TestCheckResourceAttr(prefix, "environments.#", "0"),
				}
			},
			updatedObjects:    []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 1}, v4.StreamObjectEnvironment{EnvironmentID: 2}},
			updatedAPIObjects: []v4.StreamObjectDetails{property, environment},
			updatedChecks: func(prefix string) []resource.TestCheckFunc {
				return []resource.TestCheckFunc{
					resource.TestCheckResourceAttr(prefix, "properties.#", "1"),
					resource.TestCheckResourceAttr(prefix, "environments.#", "1"),
					resource.TestCheckTypeSetElemAttr(prefix, "environments.*", "2"),
				}
			},
		},
		"an environment is removed and the removed object isn't kept": {
			fixture:        "testdata/TestResourceStream/delivery_manager/v4_objects_both.tf",
			updatedFixture: "testdata/TestResourceStream/delivery_manager/v4_objects_remove_environment.tf",
			name:           "v4_objects_both",
			objects:        []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 1}, v4.StreamObjectEnvironment{EnvironmentID: 2}},
			apiObjects:     []v4.StreamObjectDetails{property, environment},
			checks: func(prefix string) []resource.TestCheckFunc {
				return []resource.TestCheckFunc{
					resource.TestCheckResourceAttr(prefix, "properties.#", "1"),
					resource.TestCheckResourceAttr(prefix, "environments.#", "1"),
				}
			},
			updatedObjects:    []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 1}},
			updatedAPIObjects: []v4.StreamObjectDetails{property},
			updatedChecks: func(prefix string) []resource.TestCheckFunc {
				return []resource.TestCheckFunc{
					resource.TestCheckResourceAttr(prefix, "properties.#", "1"),
					resource.TestCheckResourceAttr(prefix, "environments.#", "0"),
				}
			},
		},
		"an environment is replaced by another one": {
			fixture:        "testdata/TestResourceStream/delivery_manager/v4_objects_environment.tf",
			updatedFixture: "testdata/TestResourceStream/delivery_manager/v4_objects_replace_environment.tf",
			name:           "v4_objects_environment",
			objects:        []v4.StreamObject{v4.StreamObjectEnvironment{EnvironmentID: 2}},
			apiObjects:     []v4.StreamObjectDetails{environment},
			checks: func(prefix string) []resource.TestCheckFunc {
				return []resource.TestCheckFunc{
					resource.TestCheckResourceAttr(prefix, "environments.#", "1"),
					resource.TestCheckTypeSetElemAttr(prefix, "environments.*", "2"),
				}
			},
			updatedObjects:    []v4.StreamObject{v4.StreamObjectEnvironment{EnvironmentID: 3}},
			updatedAPIObjects: []v4.StreamObjectDetails{{ObjectType: stringPtr("Environment"), EnvironmentID: int64Ptr(3), IntegrationType: stringPtr("DS_MANAGED")}},
			updatedChecks: func(prefix string) []resource.TestCheckFunc {
				return []resource.TestCheckFunc{
					resource.TestCheckResourceAttr(prefix, "environments.#", "1"),
					resource.TestCheckTypeSetElemAttr(prefix, "environments.*", "3"),
				}
			},
		},
		"property and environment": {
			fixture:        "testdata/TestResourceStream/delivery_manager/v4_objects_both.tf",
			updatedFixture: "testdata/TestResourceStream/delivery_manager/v4_objects_both_updated.tf",
			name:           "v4_objects_both",
			objects: []v4.StreamObject{
				v4.StreamObjectProperty{PropertyID: 1},
				v4.StreamObjectEnvironment{EnvironmentID: 2},
			},
			// the API returns the objects in another order than they were sent.
			apiObjects: []v4.StreamObjectDetails{environment, property},
			checks: func(prefix string) []resource.TestCheckFunc {
				return []resource.TestCheckFunc{
					resource.TestCheckResourceAttr(prefix, "properties.#", "1"),
					resource.TestCheckResourceAttr(prefix, "properties.0", "1"),
					resource.TestCheckResourceAttr(prefix, "environments.#", "1"),
					resource.TestCheckTypeSetElemAttr(prefix, "environments.*", "2"),
				}
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			testClient := edgegrid.NewTestClient()
			v3Client := testClient.DataStream
			v4Client := testClient.DataStreamV4

			connector := &datastream.S3Connector{AccessKey: "access_key", Bucket: "bucket", DisplayName: "destination", Path: "path", Region: "region", SecretAccessKey: "secret_access_key"}
			delivery := &v4.DeliveryConfiguration{Format: v4.DeliveryFormatJSON, UploadIntervalSeconds: 30, UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")}
			emails := []string{"one@example.com", "two@example.com"}
			fields := map[string][]int64{"general": {1001, 1002}}
			updatedObjects, updatedAPIObjects, updatedChecks := test.updatedObjects, test.updatedAPIObjects, test.updatedChecks
			if updatedObjects == nil {
				updatedObjects, updatedAPIObjects, updatedChecks = test.objects, test.apiObjects, test.checks
			}
			stream := func(streamName string, apiObjects []v4.StreamObjectDetails) *v4.GetStreamResponse {
				return &v4.GetStreamResponse{
					ID: 123, Name: streamName, StreamType: "cdn", Status: stringPtr("inactive"),
					SamplingPercentage: int64Ptr(50), CollectMidgress: boolPtr(false), NotificationEmails: emails,
					Fields: []v4.Field{
						{ID: 1001, Name: stringPtr("field 1001"), JSONKey: stringPtr("field_1001"), Group: stringPtr("general")},
						{ID: 1002, Name: stringPtr("field 1002"), JSONKey: stringPtr("field_1002"), Group: stringPtr("general")},
					},
					Destination: &v4.StreamDestinationDetails{Details: map[string]any{
						"destinationType": string(datastream.DestinationTypeS3), "displayName": "destination", "bucket": "bucket", "region": "region", "path": "path",
					}},
					Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30), UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")},
					Objects:  apiObjects,
				}
			}

			// create.
			v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
				Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Times(2)
			v4Client.On("CreateStream", testutils.MockContext, v4.CreateStreamRequest{Body: v4.CreateStreamBody{
				StreamType: v4.StreamTypeCDN, Name: test.name, SamplingPercentage: 50, NotificationEmails: emails, Fields: fields,
				Destination: mustV3Destination(connector), Delivery: delivery, CollectMidgress: boolPtr(false), Objects: test.objects,
			}}).Return(&v4.CreateStreamResponse{ID: 123, Name: test.name, StreamType: "cdn", Objects: test.apiObjects}, nil).Once()

			// read after create, and during the refreshes of the plans before the update.
			v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
				Return(stream(test.name, test.apiObjects), nil).Times(4)

			// update: both kinds of objects are sent again.
			v4Client.On("ReplaceStream", testutils.MockContext, v4.ReplaceStreamRequest{StreamID: 123, Body: v4.ReplaceStreamBody{
				StreamType: v4.StreamTypeCDN, Name: test.name + "_updated", SamplingPercentage: 50, NotificationEmails: emails, Fields: fields,
				Destination: mustV3Destination(connector), Delivery: delivery, CollectMidgress: boolPtr(false), Objects: updatedObjects,
			}}).Return(&v4.ReplaceStreamResponse{ID: 123, Name: test.name + "_updated", StreamType: "cdn", Objects: updatedAPIObjects}, nil).Once()

			// read after update, and during the refreshes of the plans and the delete.
			v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
				Return(stream(test.name+"_updated", updatedAPIObjects), nil).Times(6)

			// delete.
			v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

			const resourceName = "akamai_datastream.s"
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config: testutils.LoadFixtureString(t, test.fixture),
						Check: resource.ComposeTestCheckFunc(append(test.checks(resourceName),
							resource.TestCheckResourceAttr(resourceName, "id", "123"),
							resource.TestCheckResourceAttr(resourceName, "delivery_manager_support", "true"),
							resource.TestCheckResourceAttr(resourceName, "stream_name", test.name),
						)...),
					},
					{
						// the refresh doesn't change what the configuration declares.
						Config:   testutils.LoadFixtureString(t, test.fixture),
						PlanOnly: true,
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
						},
					},
					{
						Config: testutils.LoadFixtureString(t, test.updatedFixture),
						Check: resource.ComposeTestCheckFunc(append(updatedChecks(resourceName),
							resource.TestCheckResourceAttr(resourceName, "stream_name", test.name+"_updated"),
						)...),
					},
					{
						Config:   testutils.LoadFixtureString(t, test.updatedFixture),
						PlanOnly: true,
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
						},
					},
				},
			})

			v3Client.AssertExpectations(t)
			v4Client.AssertExpectations(t)
		})
	}
}

func TestResourceStreamV4ObjectsValidation(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		fixture   string
		withError *regexp.Regexp
	}{
		"environments need delivery_manager_support": {
			fixture:   "testdata/TestResourceStream/delivery_manager/v4_environments_with_v3.tf",
			withError: regexp.MustCompile("`environments` requires `delivery_manager_support = true`"),
		},
		"v4 stream needs a property or an environment": {
			fixture:   "testdata/TestResourceStream/delivery_manager/v4_no_objects.tf",
			withError: regexp.MustCompile("at least one of `properties` or `environments` is required for log_type \"CDN\""),
		},
		"v3 stream still needs properties": {
			fixture:   "testdata/TestResourceStream/delivery_manager/v3_no_objects.tf",
			withError: regexp.MustCompile("`properties` are required for log_type \"CDN\""),
		},
		"environment ID must be positive": {
			fixture:   "testdata/TestResourceStream/delivery_manager/v4_environment_zero.tf",
			withError: regexp.MustCompile(`expected environments.* to be at least \(1\)`),
		},
		"empty environments don't replace the properties": {
			fixture:   "testdata/TestResourceStream/delivery_manager/v4_empty_environments.tf",
			withError: regexp.MustCompile("at least one of `properties` or `environments` is required for log_type \"CDN\""),
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{{
					Config:      testutils.LoadFixtureString(t, test.fixture),
					ExpectError: test.withError,
				}},
			})

			// no API is called while the configuration is validated.
			testClient.DataStream.AssertExpectations(t)
			testClient.DataStreamV4.AssertExpectations(t)
		})
	}
}

func TestResourceStreamDeliveryFormatValidation(t *testing.T) {
	t.Parallel()
	testClient := edgegrid.NewTestClient()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{{
			Config:      testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/invalid_format.tf"),
			ExpectError: regexp.MustCompile(`expected format to be one of \["STRUCTURED" "JSON"\], got OTEL`),
		}},
	})

	// no API is called while the configuration is validated.
	testClient.DataStream.AssertExpectations(t)
	testClient.DataStreamV4.AssertExpectations(t)
}

// TestResourceStreamLowercaseLogType checks that a log type in lower case doesn't plan a replacement of the stream, which
// the API returns in upper case.
func TestResourceStreamLowercaseLogType(t *testing.T) {
	t.Parallel()

	testClient := edgegrid.NewTestClient()
	v4Client := testClient.DataStreamV4
	connector := &datastream.S3Connector{AccessKey: "access_key", Bucket: "bucket", DisplayName: "destination", Path: "path", Region: "region", SecretAccessKey: "secret_access_key"}
	emails := []string{"one@example.com", "two@example.com"}
	objects := []v4.StreamObjectDetails{{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1), IntegrationType: stringPtr("DS_MANAGED")}}
	stream := &v4.GetStreamResponse{
		ID: 123, Name: "lowercase_log_type", StreamType: "cdn", Status: stringPtr("inactive"),
		SamplingPercentage: int64Ptr(50), CollectMidgress: boolPtr(false), NotificationEmails: emails,
		Fields: []v4.Field{
			{ID: 1001, Name: stringPtr("field 1001"), JSONKey: stringPtr("field_1001"), Group: stringPtr("general")},
			{ID: 1002, Name: stringPtr("field 1002"), JSONKey: stringPtr("field_1002"), Group: stringPtr("general")},
		},
		Destination: &v4.StreamDestinationDetails{Details: map[string]any{
			"destinationType": string(datastream.DestinationTypeS3), "displayName": "destination", "bucket": "bucket", "region": "region", "path": "path",
		}},
		Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30), UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")},
		Objects:  objects,
	}

	// create.
	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Once()
	v4Client.On("CreateStream", testutils.MockContext, v4.CreateStreamRequest{Body: v4.CreateStreamBody{
		StreamType: v4.StreamTypeCDN, Name: "lowercase_log_type", SamplingPercentage: 50, NotificationEmails: emails,
		Fields: map[string][]int64{"general": {1001, 1002}}, Destination: mustV3Destination(connector),
		Delivery:        &v4.DeliveryConfiguration{Format: v4.DeliveryFormatJSON, UploadIntervalSeconds: 30, UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")},
		CollectMidgress: boolPtr(false), Objects: []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 1}},
	}}).Return(&v4.CreateStreamResponse{ID: 123, Name: "lowercase_log_type", StreamType: "cdn", Objects: objects}, nil).Once()

	// read after create, during the refresh of the plan and before delete.
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(stream, nil).Times(4)

	// delete.
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	config := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/lowercase_log_type.tf")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  tst.NewStateChecker("akamai_datastream.s").CheckEqual("log_type", "CDN").Build(),
			},
			{
				Config:   config,
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})

	v4Client.AssertExpectations(t)
}

// TestResourceStreamV4SupportsOnlyCDN checks that the log types that the DataStream V4 API doesn't serve are rejected
// while the configuration is validated, without an API call.
func TestResourceStreamV4SupportsOnlyCDN(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"APPSEC":      "testdata/TestResourceStream/delivery_manager/v4_appsec.tf",
		"ANSWERX":     "testdata/TestResourceStream/delivery_manager/v4_answerx.tf",
		"EDGEWORKERS": "testdata/TestResourceStream/edgeworkers/edgeworkers_delivery_manager_support.tf",
	}

	for logType, fixture := range tests {
		t.Run(logType, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{{
					Config: testutils.LoadFixtureString(t, fixture),
					ExpectError: regexp.MustCompile(regexp.QuoteMeta(
						"log_type \"" + logType + "\" isn't supported with `delivery_manager_support = true`, which supports only the \"CDN\" log type")),
				}},
			})

			testClient.DataStream.AssertExpectations(t)
			testClient.DataStreamV4.AssertExpectations(t)
		})
	}
}

// TestResourceStreamEnvironmentsOnlyForCDN checks that environments are rejected for every log type but CDN while the
// configuration is validated, without an API call.
func TestResourceStreamWebSocketFieldsValidation(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		fixture   string
		withError *regexp.Regexp
	}{
		"WebSocket fields need delivery_manager_support": {
			fixture:   "testdata/TestResourceStream/delivery_manager/websocket_fields_with_v3.tf",
			withError: regexp.MustCompile(regexp.QuoteMeta("`websocket_dataset_fields` requires `delivery_manager_support = true`")),
		},
		"a WebSocket field can't be listed twice": {
			fixture:   "testdata/TestResourceStream/delivery_manager/v4_websocket_fields_duplicate.tf",
			withError: regexp.MustCompile(regexp.QuoteMeta("data set field 2001 is listed more than once in `websocket_dataset_fields`")),
		},
		"WebSocket field ID must be positive": {
			fixture:   "testdata/TestResourceStream/delivery_manager/v4_websocket_fields_zero.tf",
			withError: regexp.MustCompile(`expected websocket_dataset_fields.* to be at least \(1\)`),
		},
		"APPSEC": {
			fixture:   "testdata/TestResourceStream/delivery_manager/websocket_fields_appsec.tf",
			withError: regexp.MustCompile(regexp.QuoteMeta("cannot set `websocket_dataset_fields` when log_type is \"APPSEC\"")),
		},
		"ANSWERX": {
			fixture:   "testdata/TestResourceStream/delivery_manager/websocket_fields_answerx.tf",
			withError: regexp.MustCompile(regexp.QuoteMeta("cannot set `websocket_dataset_fields` when log_type is \"ANSWERX\"")),
		},
		"EDGEWORKERS": {
			fixture:   "testdata/TestResourceStream/delivery_manager/websocket_fields_edgeworkers.tf",
			withError: regexp.MustCompile(regexp.QuoteMeta("cannot set `websocket_dataset_fields` when log_type is \"EDGEWORKERS\"")),
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{{
					Config:      testutils.LoadFixtureString(t, test.fixture),
					ExpectError: test.withError,
				}},
			})

			// no API is called while the configuration is validated.
			testClient.DataStream.AssertExpectations(t)
			testClient.DataStreamV4.AssertExpectations(t)
		})
	}
}

// webSocketFieldsCatalog is a Delivery Manager field catalog where field 1001 is shared by general and WebSocket logs,
// and field 2001 is a WebSocket field in the `general` catalog group.
func webSocketFieldsCatalog() *v4.ListFieldsResponse {
	return &v4.ListFieldsResponse{Fields: []v4.Field{
		{ID: 1001, Group: stringPtr("general"), Type: stringPtr("General")},
		{ID: 1001, Group: stringPtr("general"), Type: stringPtr("WebSocket")},
		{ID: 1002, Group: stringPtr("general"), Type: stringPtr("General")},
		{ID: 2001, Group: stringPtr("general"), Type: stringPtr("WebSocket")},
		{ID: 3001, Group: stringPtr("general"), Type: stringPtr("WebSocket")},
	}}
}

// TestResourceStreamV4WebSocketFields checks the WebSocket fields through the lifecycle of a stream: they are sent
// under the `websocket` key next to the general fields, a shared field ID keeps both selections, a reordering of a
// JSON stream isn't a change, a WebSocket field added outside Terraform is drift, an unrelated update sends them again,
// and removing them from the configuration removes them from the stream.
func TestResourceStreamV4WebSocketFields(t *testing.T) {
	t.Parallel()

	testClient := edgegrid.NewTestClient()
	v3Client := testClient.DataStream
	v4Client := testClient.DataStreamV4

	config := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_websocket_fields.tf")
	reorderedConfig := strings.Replace(config, "websocket_dataset_fields = [2001, 1001]", "websocket_dataset_fields = [1001, 2001]", 1)
	renamedConfig := strings.Replace(config, `"v4_websocket_fields"`, `"v4_websocket_fields_renamed"`, 1)
	withoutWebSocketConfig := strings.Replace(renamedConfig, "  websocket_dataset_fields = [2001, 1001]\n", "", 1)
	require.NotEqual(t, config, reorderedConfig)
	require.NotEqual(t, config, renamedConfig)
	require.NotEqual(t, renamedConfig, withoutWebSocketConfig)

	connector := &datastream.S3Connector{AccessKey: "access_key", Bucket: "bucket", DisplayName: "destination", Path: "path", Region: "region", SecretAccessKey: "secret_access_key"}
	delivery := &v4.DeliveryConfiguration{Format: v4.DeliveryFormatJSON, UploadIntervalSeconds: 30, UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")}
	emails := []string{"one@example.com", "two@example.com"}
	objects := []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 1}}
	apiObjects := []v4.StreamObjectDetails{{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1), IntegrationType: stringPtr("DS_MANAGED")}}
	general := func(id int64) v4.Field {
		return v4.Field{ID: id, Group: stringPtr("general"), Type: stringPtr("General")}
	}
	webSocket := func(id int64) v4.Field {
		return v4.Field{ID: id, Group: stringPtr("general"), Type: stringPtr("WebSocket")}
	}
	selectedFields := []v4.Field{general(1001), general(1002), webSocket(2001), webSocket(1001)}

	current := &v4.GetStreamResponse{
		ID: 123, Name: "v4_websocket_fields", StreamType: "cdn", Status: stringPtr("inactive"),
		SamplingPercentage: int64Ptr(50), CollectMidgress: boolPtr(false), NotificationEmails: emails,
		Fields: selectedFields,
		Destination: &v4.StreamDestinationDetails{Details: map[string]any{
			"destinationType": string(datastream.DestinationTypeS3), "displayName": "destination", "bucket": "bucket", "region": "region", "path": "path",
		}},
		Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30), UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")},
		Objects:  apiObjects,
	}

	// create.
	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).Return(webSocketFieldsCatalog(), nil).Once()
	v4Client.On("CreateStream", testutils.MockContext, v4.CreateStreamRequest{Body: v4.CreateStreamBody{
		StreamType: v4.StreamTypeCDN, Name: "v4_websocket_fields", SamplingPercentage: 50, NotificationEmails: emails,
		Fields:      map[string][]int64{"general": {1001, 1002}, "websocket": {2001, 1001}},
		Destination: mustV3Destination(connector), Delivery: delivery, CollectMidgress: boolPtr(false), Objects: objects,
	}}).Return(&v4.CreateStreamResponse{ID: 123, Name: "v4_websocket_fields", StreamType: "cdn", Fields: selectedFields, Objects: apiObjects}, nil).Once()
	// read after create, during the refreshes of the plans, with the drift added outside Terraform, and before the first
	// replacement, which reads the stream to detect a saved destination.
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(current, nil).Times(8)

	// update: the unrelated update sends both selections again.
	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).Return(webSocketFieldsCatalog(), nil).Once()
	v4Client.On("ReplaceStream", testutils.MockContext, v4.ReplaceStreamRequest{StreamID: 123, Body: v4.ReplaceStreamBody{
		StreamType: v4.StreamTypeCDN, Name: "v4_websocket_fields_renamed", SamplingPercentage: 50, NotificationEmails: emails,
		Fields:      map[string][]int64{"general": {1001, 1002}, "websocket": {2001, 1001}},
		Destination: mustV3Destination(connector), Delivery: delivery, CollectMidgress: boolPtr(false), Objects: objects,
	}}).Run(func(mock.Arguments) {
		current.Name = "v4_websocket_fields_renamed"
	}).Return(&v4.ReplaceStreamResponse{ID: 123, Name: "v4_websocket_fields_renamed", StreamType: "cdn", Fields: selectedFields, Objects: apiObjects}, nil).Once()

	// read after the first update, during the refreshes of its plans, and before the second replacement.
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(current, nil).Times(5)

	// update: removing the WebSocket fields from the configuration sends only the general fields.
	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).Return(webSocketFieldsCatalog(), nil).Once()
	generalOnly := []v4.Field{general(1001), general(1002)}
	v4Client.On("ReplaceStream", testutils.MockContext, v4.ReplaceStreamRequest{StreamID: 123, Body: v4.ReplaceStreamBody{
		StreamType: v4.StreamTypeCDN, Name: "v4_websocket_fields_renamed", SamplingPercentage: 50, NotificationEmails: emails,
		Fields:      map[string][]int64{"general": {1001, 1002}},
		Destination: mustV3Destination(connector), Delivery: delivery, CollectMidgress: boolPtr(false), Objects: objects,
	}}).Run(func(mock.Arguments) {
		current.Fields = generalOnly
	}).Return(&v4.ReplaceStreamResponse{ID: 123, Name: "v4_websocket_fields_renamed", StreamType: "cdn", Fields: generalOnly, Objects: apiObjects}, nil).Once()

	// read after the second update, during the refreshes of its plans, and before the delete.
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(current, nil).Times(4)

	// delete.
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	// both selections of the shared field 1001 are kept, each in its own attribute.
	checker := tst.NewStateChecker("akamai_datastream.s").
		CheckEqual("id", "123").
		CheckEqual("delivery_manager_support", "true").
		CheckEqual("dataset_fields.#", "2").
		CheckEqual("dataset_fields.0", "1001").
		CheckEqual("dataset_fields.1", "1002").
		CheckEqual("websocket_dataset_fields.#", "2").
		CheckEqual("websocket_dataset_fields.0", "2001").
		CheckEqual("websocket_dataset_fields.1", "1001")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  checker.CheckEqual("stream_name", "v4_websocket_fields").Build(),
			},
			{
				// the refresh keeps both selections of the shared field.
				Config:   config,
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				// the order of the WebSocket fields of a JSON stream doesn't change the logs.
				Config:   reorderedConfig,
				PlanOnly: true,
			},
			{
				// a WebSocket field added outside Terraform is shown as drift.
				PreConfig: func() {
					current.Fields = append(slices.Clone(selectedFields), webSocket(3001))
				},
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				PreConfig: func() {
					current.Fields = selectedFields
				},
				Config: renamedConfig,
				Check:  checker.CheckEqual("stream_name", "v4_websocket_fields_renamed").Build(),
			},
			{
				Config: withoutWebSocketConfig,
				Check: checker.
					CheckEqual("stream_name", "v4_websocket_fields_renamed").
					CheckEqual("websocket_dataset_fields.#", "0").
					CheckMissing("websocket_dataset_fields.0").
					CheckMissing("websocket_dataset_fields.1").
					Build(),
			},
			{
				Config:   withoutWebSocketConfig,
				PlanOnly: true,
			},
		},
	})

	v3Client.AssertExpectations(t)
	v4Client.AssertExpectations(t)
}

// TestResourceStreamV4ImportKeepsWebSocketFields checks that an imported stream keeps its WebSocket fields, including
// a field ID that general and WebSocket logs share, and that a configuration without them shows their removal instead
// of dropping them silently.
func TestResourceStreamV4ImportKeepsWebSocketFields(t *testing.T) {
	t.Parallel()

	newClient := func() *edgegrid.TestClient {
		client := edgegrid.NewTestClient()
		// read: the V3 API rejects the stream, which only the V4 API serves, while it is imported.
		client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
			Return(nil, deliveryManagerRejection()).Once()
		// read: the import, and the refreshes of the plan that follows it.
		client.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: streamID}).Return(&v4.GetStreamResponse{
			ID: streamID, Name: "imported", StreamType: "cdn", Status: stringPtr("inactive"),
			Fields: []v4.Field{
				{ID: 1001, Group: stringPtr("general"), Type: stringPtr("General")},
				{ID: 2001, Group: stringPtr("general"), Type: stringPtr("WebSocket")},
				{ID: 1001, Group: stringPtr("general"), Type: stringPtr("websocket")},
			},
			Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30)},
			Objects:  []v4.StreamObjectDetails{{ObjectType: stringPtr("Environment"), EnvironmentID: int64Ptr(42)}},
			Destination: &v4.StreamDestinationDetails{Details: map[string]any{
				"destinationType": "HTTPS", "displayName": "destination", "endpoint": "https://logs.example.test",
				"authenticationType": "NONE", "contentType": "application/json", "compressLogs": false,
			}},
		}, nil).Times(3)
		// delete.
		client.DataStreamV4.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: streamID}).Return(nil).Once()
		return client
	}

	config := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_import_websocket.tf")
	withoutWebSocketConfig := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_import_https.tf")

	t.Run("the configuration with the WebSocket fields has no changes", func(t *testing.T) {
		t.Parallel()
		client := newClient()
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{
				{
					Config: config, ResourceName: "akamai_datastream.s", ImportState: true, ImportStateId: strconv.FormatInt(streamID, 10),
					ImportStatePersist: true,
					ImportStateCheck: tst.NewImportChecker().
						CheckEqual("delivery_manager_support", "true").
						CheckEqual("dataset_fields.#", "1").
						CheckEqual("dataset_fields.0", "1001").
						CheckEqual("websocket_dataset_fields.#", "2").
						CheckEqual("websocket_dataset_fields.0", "2001").
						CheckEqual("websocket_dataset_fields.1", "1001").
						Build(),
				},
				{Config: config, PlanOnly: true},
			},
		})
		client.DataStream.AssertExpectations(t)
		client.DataStreamV4.AssertExpectations(t)
	})

	t.Run("a configuration without the WebSocket fields shows their removal", func(t *testing.T) {
		t.Parallel()
		client := newClient()
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{
				{
					Config: withoutWebSocketConfig, ResourceName: "akamai_datastream.s", ImportState: true, ImportStateId: strconv.FormatInt(streamID, 10),
					ImportStatePersist: true,
				},
				{Config: withoutWebSocketConfig, PlanOnly: true, ExpectNonEmptyPlan: true},
			},
		})
		client.DataStream.AssertExpectations(t)
		client.DataStreamV4.AssertExpectations(t)
	})
}

func TestResourceStreamEnvironmentsOnlyForCDN(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"APPSEC":      "testdata/TestResourceStream/delivery_manager/environments_appsec.tf",
		"ANSWERX":     "testdata/TestResourceStream/delivery_manager/environments_answerx.tf",
		"EDGEWORKERS": "testdata/TestResourceStream/delivery_manager/environments_edgeworkers.tf",
	}

	for logType, fixture := range tests {
		t.Run(logType, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{{
					Config: testutils.LoadFixtureString(t, fixture),
					ExpectError: regexp.MustCompile(regexp.QuoteMeta(
						"cannot set `environments` when log_type is \"" + logType + "\"")),
				}},
			})

			testClient.DataStream.AssertExpectations(t)
			testClient.DataStreamV4.AssertExpectations(t)
		})
	}
}

// TestResourceStreamV4DeletedOutsideTerraform checks that a stream that doesn't exist anymore is removed from the state
// when it is refreshed, instead of failing the plan.
func TestResourceStreamV4DeletedOutsideTerraform(t *testing.T) {
	t.Parallel()

	testClient := edgegrid.NewTestClient()
	v4Client := testClient.DataStreamV4

	connector := &datastream.S3Connector{AccessKey: "access_key", Bucket: "bucket", DisplayName: "destination", Path: "path", Region: "region", SecretAccessKey: "secret_access_key"}
	emails := []string{"one@example.com", "two@example.com"}
	fields := map[string][]int64{"general": {1001, 1002}}
	objects := []v4.StreamObjectDetails{{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1), IntegrationType: stringPtr("DS_MANAGED")}}
	stream := &v4.GetStreamResponse{
		ID: 123, Name: "v4_objects_property", StreamType: "cdn", Status: stringPtr("inactive"),
		SamplingPercentage: int64Ptr(50), CollectMidgress: boolPtr(false), NotificationEmails: emails,
		Fields: []v4.Field{
			{ID: 1001, Name: stringPtr("field 1001"), JSONKey: stringPtr("field_1001"), Group: stringPtr("general")},
			{ID: 1002, Name: stringPtr("field 1002"), JSONKey: stringPtr("field_1002"), Group: stringPtr("general")},
		},
		Destination: &v4.StreamDestinationDetails{Details: map[string]any{
			"destinationType": string(datastream.DestinationTypeS3), "displayName": "destination", "bucket": "bucket", "region": "region", "path": "path",
		}},
		Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30), UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")},
		Objects:  objects,
	}

	// create.
	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Once()
	v4Client.On("CreateStream", testutils.MockContext, v4.CreateStreamRequest{Body: v4.CreateStreamBody{
		StreamType: v4.StreamTypeCDN, Name: "v4_objects_property", SamplingPercentage: 50, NotificationEmails: emails, Fields: fields,
		Destination:     mustV3Destination(connector),
		Delivery:        &v4.DeliveryConfiguration{Format: v4.DeliveryFormatJSON, UploadIntervalSeconds: 30, UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")},
		CollectMidgress: boolPtr(false), Objects: []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 1}},
	}}).Return(&v4.CreateStreamResponse{ID: 123, Name: "v4_objects_property", StreamType: "cdn", Objects: objects}, nil).Once()

	// read after create, and during the refresh of the plan that follows the apply.
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(stream, nil).Twice()

	// read during the refresh after the stream was deleted outside of Terraform.
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
		Return((*v4.GetStreamResponse)(nil), fmt.Errorf("%w: %w: %w", v4.ErrGetStream, v4.ErrNotFound, &v4.Error{Type: "bad-request", Status: 400, Title: "Bad Request",
			Errors: []v4.Error{{Type: "bad-request", Title: "Bad Request", Detail: "Stream is already deleted.Please provide valid stream."}}})).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf"),
				Check:  resource.TestCheckResourceAttr("akamai_datastream.s", "id", "123"),
			},
			{
				// the stream is removed from the state, so a plan would create it again.
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				RefreshPlanChecks: resource.RefreshPlanChecks{
					PostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("akamai_datastream.s", plancheck.ResourceActionCreate),
					},
				},
			},
		},
	})

	testClient.DataStream.AssertExpectations(t)
	v4Client.AssertExpectations(t)
}

func TestDatasetFieldsForRead(t *testing.T) {
	t.Parallel()
	field := func(id int, group string) datastream.DataSetField {
		return datastream.DataSetField{DatasetFieldID: id, DatasetFieldGroup: group}
	}
	for name, test := range map[string]struct {
		deliveryManager bool
		format          datastream.FormatType
		state           []any
		api             []datastream.DataSetField
		want            []any
	}{
		"V3 reads the API order": {
			format: datastream.FormatTypeStructured, state: []any{1001, 1002},
			api: []datastream.DataSetField{field(1002, "a"), field(1001, "a")}, want: []any{1002, 1001},
		},
		"V4 JSON keeps the configured order": {
			deliveryManager: true, format: datastream.FormatTypeJson, state: []any{1001, 1002},
			api: []datastream.DataSetField{field(1002, "a"), field(1001, "a")}, want: []any{1001, 1002},
		},
		"V4 STRUCTURED keeps the configured order across groups": {
			deliveryManager: true, format: datastream.FormatTypeStructured, state: []any{1, 3, 2},
			api: []datastream.DataSetField{field(1, "a"), field(2, "a"), field(3, "b")}, want: []any{1, 3, 2},
		},
		"V4 STRUCTURED reports a reordering within a group": {
			deliveryManager: true, format: datastream.FormatTypeStructured, state: []any{1, 2, 3},
			api: []datastream.DataSetField{field(2, "a"), field(1, "a"), field(3, "b")}, want: []any{2, 1, 3},
		},
		"V4 STRUCTURED reports a membership change": {
			deliveryManager: true, format: datastream.FormatTypeStructured, state: []any{1, 2},
			api: []datastream.DataSetField{field(1, "a"), field(3, "a")}, want: []any{1, 3},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{"dataset_fields": test.state})
			stream := &datastream.DetailedStreamVersion{
				DatasetFields:         test.api,
				DeliveryConfiguration: datastream.DeliveryConfiguration{Format: test.format},
			}
			apiFields := make([]any, 0, len(test.api))
			for _, f := range test.api {
				apiFields = append(apiFields, f.DatasetFieldID)
			}
			assert.Equal(t, test.want, datasetFieldsForRead(d, stream, test.deliveryManager, apiFields))
		})
	}
}

const planProviderBlock = `provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}
`

const planS3Connector = `  s3_connector {
    access_key        = "access_key"
    bucket            = "bucket"
    display_name      = "destination"
    path              = "path"
    region            = "region"
    secret_access_key = "secret_access_key"
  }
`

const planCDNObjects = `  contract_id    = "test_contract"
  group_id       = 1337
  properties     = [1]
  dataset_fields = [1001, 1002]
`

// planV4CDNObjects are the objects of a CDN stream with Delivery Manager support: its streams are account-wide, so the
// configuration sets neither the contract nor the group.
const planV4CDNObjects = `  properties     = [1]
  dataset_fields = [1001, 1002]
`

const planEdgeWorkersObjects = `  log_type    = "EDGEWORKERS"
  contract_id = "test_contract"
  group_id    = 1337
`

// planStream returns a stream configuration. attributes are the lines that select the log type and its objects, and
// connector is the connector block, or blocks.
func planStream(attributes, connector string) string {
	return planProviderBlock + `
resource "akamai_datastream" "s" {
  active              = false
  notification_emails = ["one@example.com"]
  stream_name         = "plan-validation"
` + attributes + `
  delivery_configuration {
    format = "JSON"
    frequency {
      interval_in_secs = 30
    }
  }
` + connector + `}
`
}

// TestResourceStreamPlanTimeValidation checks the plan-time validation: the configuration is validated while Terraform
// plans, so no API call may be made. A valid configuration plans a create.
func TestResourceStreamPlanTimeValidation(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		config    string
		withError string
	}{
		"delivery_manager_support omitted is valid and uses the existing behavior": {
			config: planStream(planCDNObjects, planS3Connector),
		},
		"delivery_manager_support = false is valid": {
			config: planStream("  delivery_manager_support = false\n"+planCDNObjects, planS3Connector),
		},
		"delivery_manager_support = true is valid": {
			config: planStream("  delivery_manager_support = true\n"+planV4CDNObjects, planS3Connector),
		},
		"delivery_manager_support must be a bool": {
			config:    planStream("  delivery_manager_support = \"maybe\"\n"+planCDNObjects, planS3Connector),
			withError: "delivery_manager_support",
		},
		"delivery_manager_support must be a bool, in another spelling": {
			config:    planStream("  delivery_manager_support = \"yes\"\n"+planCDNObjects, planS3Connector),
			withError: "delivery_manager_support",
		},
		"EDGEWORKERS is rejected with delivery_manager_support": {
			config:    planStream("  delivery_manager_support = true\n"+planEdgeWorkersObjects, planS3Connector),
			withError: "log_type \"EDGEWORKERS\" isn't supported with `delivery_manager_support = true`",
		},
		"APPSEC is rejected with delivery_manager_support": {
			config:    planStream("  delivery_manager_support = true\n  log_type = \"APPSEC\"\n  contract_id = \"test_contract\"\n  group_id = 1337\n  app_sec_configs = [1]\n", planS3Connector),
			withError: "log_type \"APPSEC\" isn't supported with `delivery_manager_support = true`",
		},
		"ANSWERX is rejected with delivery_manager_support": {
			config:    planStream("  delivery_manager_support = true\n  log_type = \"ANSWERX\"\n  contract_id = \"test_contract\"\n  group_id = 1337\n  dataset_fields = [2000]\n  service_ids = [1]\n", planS3Connector),
			withError: "log_type \"ANSWERX\" isn't supported with `delivery_manager_support = true`",
		},
		"EDGEWORKERS with dataset_fields": {
			config:    planStream(planEdgeWorkersObjects+"  dataset_fields = [1001]\n", planS3Connector),
			withError: "cannot set `dataset_fields`",
		},
		"EDGEWORKERS with properties": {
			config:    planStream(planEdgeWorkersObjects+"  properties = [1]\n", planS3Connector),
			withError: "cannot set `properties`",
		},
		"EDGEWORKERS with app_sec_configs": {
			config:    planStream(planEdgeWorkersObjects+"  app_sec_configs = [1]\n", planS3Connector),
			withError: "cannot set `app_sec_configs`",
		},
		"EDGEWORKERS with the OTEL delivery format": {
			config:    strings.Replace(planStream(planEdgeWorkersObjects, planS3Connector), `format = "JSON"`, `format = "OTEL"`, 1),
			withError: "expected format to be one of",
		},
		"CDN with the OTEL delivery format": {
			config:    strings.Replace(planStream(planCDNObjects, planS3Connector), `format = "JSON"`, `format = "OTEL"`, 1),
			withError: "expected format to be one of",
		},
		"EDGEWORKERS without contract_id": {
			config:    planStream("  log_type = \"EDGEWORKERS\"\n  group_id = 1337\n", planS3Connector),
			withError: "contract_id",
		},
		"EDGEWORKERS without group_id": {
			config:    planStream("  log_type = \"EDGEWORKERS\"\n  contract_id = \"test_contract\"\n", planS3Connector),
			withError: "group_id",
		},
		"EDGEWORKERS without dataset_fields and properties is valid": {
			config: planStream(planEdgeWorkersObjects, planS3Connector),
		},
		"CDN without dataset_fields": {
			config:    planStream("  contract_id = \"test_contract\"\n  group_id = 1337\n  properties = [1]\n", planS3Connector),
			withError: "`dataset_fields` are required",
		},
		"CDN without properties": {
			config:    planStream("  contract_id = \"test_contract\"\n  group_id = 1337\n  dataset_fields = [1001]\n", planS3Connector),
			withError: "`properties` are required",
		},
		"no connector block": {
			config:    planStream(planCDNObjects, ""),
			withError: "one of",
		},
		"two connector blocks": {
			config: planStream(planCDNObjects, planS3Connector+`  datadog_connector {
    auth_token   = "token"
    display_name = "datadog"
    endpoint     = "https://example.com"
  }
`),
			withError: "Invalid combination of arguments",
		},
		"connector without a required attribute": {
			config:    planStream(planCDNObjects, strings.Replace(planS3Connector, "    bucket            = \"bucket\"\n", "", 1)),
			withError: "bucket",
		},
		"m_tls can't be configured": {
			config:    planStream(planCDNObjects, strings.Replace(planS3Connector, "  }\n", "    m_tls = \"true\"\n  }\n", 1)),
			withError: "m_tls",
		},
		"lower-case log_type is valid": {
			config: planStream("  log_type = \"cdn\"\n"+planCDNObjects, planS3Connector),
		},
		"environments without delivery_manager_support": {
			config:    planStream(planCDNObjects+"  environments = [2]\n", planS3Connector),
			withError: "`environments` requires `delivery_manager_support = true`",
		},
		"environments with delivery_manager_support = false": {
			config:    planStream("  delivery_manager_support = false\n"+planCDNObjects+"  environments = [2]\n", planS3Connector),
			withError: "`environments` requires `delivery_manager_support = true`",
		},
		"environment ID of zero": {
			config:    planStream("  delivery_manager_support = true\n  dataset_fields = [1001]\n  environments = [0]\n", planS3Connector),
			withError: "at least",
		},
		"environments without properties": {
			config: planStream("  delivery_manager_support = true\n  dataset_fields = [1001]\n  environments = [2]\n", planS3Connector),
		},
		"group_id with delivery_manager_support": {
			config:    planStream("  delivery_manager_support = true\n  group_id = 1337\n"+planV4CDNObjects, planS3Connector),
			withError: "`group_id` isn't supported with `delivery_manager_support = true`",
		},
		"contract_id with delivery_manager_support": {
			config:    planStream("  delivery_manager_support = true\n  contract_id = \"test_contract\"\n"+planV4CDNObjects, planS3Connector),
			withError: "`contract_id` isn't supported with `delivery_manager_support = true`",
		},
		"blank contract_id with delivery_manager_support is omitted": {
			config: planStream("  delivery_manager_support = true\n  contract_id = \" \"\n"+planV4CDNObjects, planS3Connector),
		},
		"blank group_id with delivery_manager_support is omitted": {
			config: planStream("  delivery_manager_support = true\n  group_id = \" \"\n"+planV4CDNObjects, planS3Connector),
		},
		"contract_id and group_id together with delivery_manager_support": {
			config:    planStream("  delivery_manager_support = true\n  contract_id = \"test_contract\"\n  group_id = 1337\n"+planV4CDNObjects, planS3Connector),
			withError: "isn't supported with `delivery_manager_support = true`, because the streams are account-wide",
		},
		"prefixed group_id with delivery_manager_support": {
			config:    planStream("  delivery_manager_support = true\n  group_id = \"grp_1337\"\n"+planV4CDNObjects, planS3Connector),
			withError: "`group_id` isn't supported with `delivery_manager_support = true`",
		},
		"prefixed contract_id with delivery_manager_support": {
			config:    planStream("  delivery_manager_support = true\n  contract_id = \"ctr_test_contract\"\n"+planV4CDNObjects, planS3Connector),
			withError: "`contract_id` isn't supported with `delivery_manager_support = true`",
		},
		"contract_id and group_id with delivery_manager_support disabled": {
			config: planStream("  delivery_manager_support = false\n"+planCDNObjects, planS3Connector),
		},
		"contract_id and group_id with delivery_manager_support disabled and a prefix": {
			config: planStream("  delivery_manager_support = false\n  contract_id = \"ctr_test_contract\"\n  group_id = \"grp_1337\"\n"+planV4CDNObjects, planS3Connector),
		},
		"properties and environments": {
			config: planStream("  delivery_manager_support = true\n"+planV4CDNObjects+"  environments = [2]\n", planS3Connector),
		},
		"delivery_manager_support without properties and environments": {
			config:    planStream("  delivery_manager_support = true\n  dataset_fields = [1001]\n", planS3Connector),
			withError: "at least one of `properties` or `environments` is required",
		},
		"environments with EDGEWORKERS": {
			config:    planStream(planEdgeWorkersObjects+"  environments = [2]\n", planS3Connector),
			withError: "cannot set `environments`",
		},
		"environments with APPSEC": {
			config:    planStream("  log_type = \"APPSEC\"\n  contract_id = \"test_contract\"\n  group_id = 1337\n  app_sec_configs = [1]\n  environments = [2]\n", planS3Connector),
			withError: "cannot set `environments`",
		},
		"environments with ANSWERX": {
			config:    planStream("  log_type = \"ANSWERX\"\n  contract_id = \"test_contract\"\n  group_id = 1337\n  dataset_fields = [2000]\n  service_ids = [1]\n  environments = [2]\n", planS3Connector),
			withError: "cannot set `environments`",
		},
		"a stream without objects": {
			config:    planStream("  delivery_manager_support = true\n  dataset_fields = [1001]\n", planS3Connector),
			withError: "at least one of `properties` or `environments`",
		},
		"a stream without dataset_fields": {
			config:    planStream("  delivery_manager_support = true\n  environments = [2]\n", planS3Connector),
			withError: "`dataset_fields` are required",
		},
		"two connector blocks with delivery_manager_support": {
			config: planStream("  delivery_manager_support = true\n"+planV4CDNObjects, planS3Connector+`  datadog_connector {
    auth_token   = "token"
    display_name = "datadog"
    endpoint     = "https://example.com"
  }
`),
			withError: "Invalid combination of arguments",
		},
		"an environment without an ID": {
			config: planStream("  delivery_manager_support = true\n  dataset_fields = [1001]\n  environments = [null]\n", planS3Connector),
			// A null element is not a value of a set of numbers: Terraform rejects it before the provider is asked.
			withError: "null|Null|invalid|Invalid",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()
			step := resource.TestStep{Config: test.config, PlanOnly: true}
			if test.withError != "" {
				step.ExpectError = regexp.MustCompile(test.withError)
			} else {
				step.ExpectNonEmptyPlan = true
			}
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps:                    []resource.TestStep{step},
			})

			// no API is called while the configuration is validated.
			assert.Empty(t, testClient.DataStream.Calls, "plan-time validation must not call the V3 API")
			assert.Empty(t, testClient.DataStreamV4.Calls, "plan-time validation must not call the V4 API")
		})
	}
}

// v4FlowStream is the V4 property stream of the flow tests: the stream of the fixture v4_objects_property.tf.
type v4FlowStream struct {
	connector datastream.AbstractConnector
	delivery  *v4.DeliveryConfiguration
	emails    []string
	fields    map[string][]int64
	objects   []v4.StreamObject
	apiObject []v4.StreamObjectDetails
}

func newV4FlowStream() v4FlowStream {
	return v4FlowStream{
		connector: &datastream.S3Connector{AccessKey: "access_key", Bucket: "bucket", DisplayName: "destination", Path: "path", Region: "region", SecretAccessKey: "secret_access_key"},
		delivery:  &v4.DeliveryConfiguration{Format: v4.DeliveryFormatJSON, UploadIntervalSeconds: 30, UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")},
		emails:    []string{"one@example.com", "two@example.com"},
		fields:    map[string][]int64{"general": {1001, 1002}},
		objects:   []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 1}},
		apiObject: []v4.StreamObjectDetails{{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1), IntegrationType: stringPtr("DS_MANAGED")}},
	}
}

func (s v4FlowStream) response(name string) *v4.GetStreamResponse {
	return &v4.GetStreamResponse{
		ID: 123, Name: name, StreamType: "cdn", Status: stringPtr("inactive"),
		SamplingPercentage: int64Ptr(50), CollectMidgress: boolPtr(false), NotificationEmails: s.emails,
		Fields: []v4.Field{
			{ID: 1001, Name: stringPtr("field 1001"), JSONKey: stringPtr("field_1001"), Group: stringPtr("general")},
			{ID: 1002, Name: stringPtr("field 1002"), JSONKey: stringPtr("field_1002"), Group: stringPtr("general")},
		},
		Destination: &v4.StreamDestinationDetails{Details: map[string]any{
			"destinationType": string(datastream.DestinationTypeS3), "displayName": "destination", "bucket": "bucket", "region": "region", "path": "path",
		}},
		Delivery: &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30), UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")},
		Objects:  s.apiObject,
	}
}

func (s v4FlowStream) createRequest(name string) v4.CreateStreamRequest {
	return v4.CreateStreamRequest{Body: v4.CreateStreamBody{
		StreamType: v4.StreamTypeCDN, Name: name, SamplingPercentage: 50, NotificationEmails: s.emails, Fields: s.fields,
		Destination: mustV3Destination(s.connector), Delivery: s.delivery, CollectMidgress: boolPtr(false), Objects: s.objects,
	}}
}

func (s v4FlowStream) replaceRequest(name string) v4.ReplaceStreamRequest {
	return v4.ReplaceStreamRequest{StreamID: 123, Body: v4.ReplaceStreamBody{
		StreamType: v4.StreamTypeCDN, Name: name, SamplingPercentage: 50, NotificationEmails: s.emails, Fields: s.fields,
		Destination: mustV3Destination(s.connector), Delivery: s.delivery, CollectMidgress: boolPtr(false), Objects: s.objects,
	}}
}

// TestResourceStreamV4DriftIsShownAndCorrected checks that a change made outside Terraform is shown by the
// plan, and the next apply restores the configuration.
func TestResourceStreamV4DriftIsShownAndCorrected(t *testing.T) {
	t.Parallel()

	const name = "v4_objects_property"
	testClient := edgegrid.NewTestClient()
	v4Client := testClient.DataStreamV4
	s := newV4FlowStream()
	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf")

	// the response of the API, which a step changes to simulate a change made outside Terraform.
	current := s.response(name)

	// create, and the replacement that corrects the drift.
	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Times(2)
	v4Client.On("CreateStream", testutils.MockContext, s.createRequest(name)).
		Return(&v4.CreateStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("ReplaceStream", testutils.MockContext, s.replaceRequest(name)).
		Run(func(_ mock.Arguments) { current.Name = name }).
		Return(&v4.ReplaceStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()

	// every read returns the current response of the API.
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(current, nil).Times(9)

	// delete.
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{Config: fixture, Check: tst.NewStateChecker("akamai_datastream.s").CheckEqual("stream_name", name).Build()},
			{
				// the stream was renamed outside Terraform: the plan shows the drift.
				PreConfig:          func() { current.Name = "renamed-outside-terraform" },
				Config:             fixture,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				// the apply restores the configured name, and the plan is empty afterwards.
				Config: fixture,
				Check:  tst.NewStateChecker("akamai_datastream.s").CheckEqual("stream_name", name).Build(),
			},
		},
	})

	v4Client.AssertExpectations(t)
	testClient.DataStream.AssertExpectations(t)
}

// TestResourceStreamV4RejectedUpdateKeepsTheOldValues checks that, when the API rejects an update, the apply
// fails with the text of the API, and the state keeps the old values.
func TestResourceStreamV4RejectedUpdateKeepsTheOldValues(t *testing.T) {
	t.Parallel()

	const name = "v4_objects_property"
	testClient := edgegrid.NewTestClient()
	v4Client := testClient.DataStreamV4
	s := newV4FlowStream()
	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf")
	updated := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property_updated.tf")

	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Times(2)
	v4Client.On("CreateStream", testutils.MockContext, s.createRequest(name)).
		Return(&v4.CreateStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("ReplaceStream", testutils.MockContext, s.replaceRequest(name+"_updated")).
		Return((*v4.ReplaceStreamResponse)(nil), &v4.Error{Type: "bad-request", Status: 400, Title: "Bad Request", Detail: "Unable to resolve endpoint host"}).Once()
	// the stream keeps its old values on the API side.
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(s.response(name), nil).Times(7)
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{Config: fixture, Check: tst.NewStateChecker("akamai_datastream.s").CheckEqual("stream_name", name).Build()},
			{
				Config:      updated,
				ExpectError: regexp.MustCompile(`Unable to resolve endpoint host`),
			},
			{
				// the state still has the old name: the plan proposes the update again.
				Config:             updated,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					// This plan is made from the persisted state, before the refresh could restore the old name from
					// the API. If the failed update had written the new name into the state, there would be no update.
					PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("akamai_datastream.s", plancheck.ResourceActionUpdate),
					},
				},
			},
		},
	})

	v4Client.AssertExpectations(t)
	testClient.DataStream.AssertExpectations(t)
}

// TestResourceStreamV4PartialCreateIsTainted checks the partial failure of a create: the API creates the stream, but its
// response can't be used. The resource keeps the ID of the stream, so that it is tainted and the next plan replaces it
// instead of leaving an unmanaged stream.
func TestResourceStreamV4PartialCreateIsTainted(t *testing.T) {
	t.Parallel()

	const name = "v4_objects_property"
	testClient := edgegrid.NewTestClient()
	v4Client := testClient.DataStreamV4
	s := newV4FlowStream()
	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf")

	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Maybe()
	v4Client.On("CreateStream", testutils.MockContext, s.createRequest(name)).
		Return(&v4.CreateStreamResponse{ID: 123, Name: name, StreamType: "unexpected"}, nil).Once()
	// the refresh of the tainted resource and the delete of the destroy.
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(s.response(name), nil).Maybe()
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config:      fixture,
				ExpectError: regexp.MustCompile(`unexpected`),
			},
			{
				// The persisted state must require replacement before refresh.
				Config:             fixture,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPreRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("akamai_datastream.s", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
			},
		},
	})

	v4Client.AssertExpectations(t)
}

// TestResourceStreamV4DeleteWithUnconvertibleResponse checks that a stream whose GET response keeps failing the
// conversion, here because of an unsupported stream type, can still be deactivated and deleted. The delete reads only the
// status of the stream, so it doesn't depend on the conversion.
func TestResourceStreamV4DeleteWithUnconvertibleResponse(t *testing.T) {
	t.Parallel()
	for name, status := range map[string]string{"active stream": "active", "inactive stream": "inactive"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()
			v4Client := testClient.DataStreamV4
			get := v4.GetStreamRequest{StreamID: 123}
			unconvertible := func(status string) *v4.GetStreamResponse {
				return &v4.GetStreamResponse{ID: 123, Name: "stream", StreamType: "unexpected", Status: stringPtr(status)}
			}
			lastRead := v4Client.On("GetStream", testutils.MockContext, get).Return(unconvertible(status), nil).Once()
			if status == "active" {
				deactivate := v4Client.On("DeactivateStream", testutils.MockContext, v4.DeactivateStreamRequest{StreamID: 123}).Return(nil).Once().NotBefore(lastRead)
				// the status read after the deactivation, and the first read of the wait.
				stillActive := v4Client.On("GetStream", testutils.MockContext, get).Return(unconvertible("active"), nil).Once().NotBefore(deactivate)
				lastRead = v4Client.On("GetStream", testutils.MockContext, get).Return(unconvertible("inactive"), nil).Once().NotBefore(stillActive)
			}
			v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once().NotBefore(lastRead)

			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{
				"log_type": "CDN", "delivery_manager_support": true,
			})
			d.SetId("123")
			operationMeta, err := meta.New(session.Must(session.New()), hclog.NewNullLogger(), "test")
			require.NoError(t, err)
			operationMeta.SetClient(testClient)

			diags := resourceDatastreamDelete(datastreamResourceConfig{pollForActivationStatusChangeInterval: time.Millisecond})(context.Background(), d, operationMeta)
			require.Empty(t, diags)
			assert.Empty(t, d.Id())
			v4Client.AssertExpectations(t)
		})
	}
}

// TestResourceStreamV4CreateFollowUpFailureIsTainted checks the calls that follow a successful create: the API creates the
// stream, but the wait for its activation or the read of its state fails. The resource keeps the ID of the stream, so that
// it is tainted and the next plan replaces it instead of leaving an unmanaged stream.
func TestResourceStreamV4CreateFollowUpFailureIsTainted(t *testing.T) {
	t.Parallel()

	const name = "v4_objects_property"
	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf")
	for testName, active := range map[string]bool{"the state read fails": false, "the activation wait fails": true} {
		t.Run(testName, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()
			v4Client := testClient.DataStreamV4
			s := newV4FlowStream()
			config := fixture
			createRequest := s.createRequest(name)
			if active {
				config = strings.Replace(fixture, "active                   = false", "active                   = true", 1)
				require.NotEqual(t, fixture, config)
				createRequest.Activate = true
			}

			v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
				Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Maybe()
			v4Client.On("CreateStream", testutils.MockContext, createRequest).
				Return(&v4.CreateStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
			// the first read after the create fails. The refresh of the next plan and the destroy read the stream normally.
			v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
				Return(nil, &v4.Error{Status: 500, Title: "Internal Server Error"}).Once()
			v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(s.response(name), nil).Maybe()
			v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{Config: config, ExpectError: regexp.MustCompile(`500`)},
					{
						// The persisted state must require replacement before refresh.
						Config:             config,
						PlanOnly:           true,
						ExpectNonEmptyPlan: true,
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PostApplyPreRefresh: []plancheck.PlanCheck{
								plancheck.ExpectResourceAction("akamai_datastream.s", plancheck.ResourceActionDestroyBeforeCreate),
							},
						},
					},
				},
			})

			v4Client.AssertExpectations(t)
		})
	}
}

// fixtureResource returns the resource of a fixture without its provider block, under another resource name.
func fixtureResource(t *testing.T, path, resourceName string) string {
	t.Helper()
	config := testutils.LoadFixtureString(t, path)
	end := strings.Index(config, "}\n")
	if !strings.HasPrefix(config, "provider ") || end < 0 {
		t.Fatalf("fixture %s must start with the provider block", path)
	}
	return strings.Replace(config[end+2:], `resource "akamai_datastream" "s"`, `resource "akamai_datastream" "`+resourceName+`"`, 1)
}

// TestResourceStreamMixedConfigurationRoutesEachStreamToItsAPI checks that a stream without
// Delivery Manager support, a stream with it and an EdgeWorkers stream in one configuration are created in one apply.
// Each goes through its own API, and the plan that follows is empty.
func TestResourceStreamMixedConfigurationRoutesEachStreamToItsAPI(t *testing.T) {
	t.Parallel()

	testClient := edgegrid.NewTestClient()
	v3Client := testClient.DataStream
	v4Client := testClient.DataStreamV4
	s := newV4FlowStream()

	// the stream without Delivery Manager support.
	cdnGetRequest := datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}
	cdnResponse := &datastream.DetailedStreamVersion{
		StreamID: streamID, StreamName: "test_stream", StreamVersion: 1, LatestVersion: 1, StreamStatus: datastream.StreamStatusDeactivated,
		CreatedBy: "johndoe", CreatedDate: "10-07-2020 12:19:02 GMT", ModifiedBy: "janesmith", ModifiedDate: "15-07-2020 05:51:52 GMT",
		ProductID: "Download_Delivery",
		DatasetFields: []datastream.DataSetField{
			{DatasetFieldID: 1001}, {DatasetFieldID: 1002}, {DatasetFieldID: 2000}, {DatasetFieldID: 2001},
		},
		NotificationEmails: []string{"test_email1@akamai.com", "test_email2@akamai.com"},
		Properties:         []datastream.Property{{PropertyID: 1, PropertyName: "property_1"}, {PropertyID: 2, PropertyName: "property_2"}, {PropertyID: 3, PropertyName: "property_3"}},
		Destination: datastream.Destination{
			DestinationType: datastream.DestinationTypeS3, DisplayName: "s3_test_connector_name", Bucket: "s3_test_bucket", Path: "s3_test_path", Region: "s3_test_region",
		},
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace), Format: datastream.FormatTypeStructured,
			Frequency: datastream.Frequency{IntervalInSeconds: datastream.IntervalInSeconds30}, UploadFilePrefix: "pre", UploadFileSuffix: "suf",
		},
	}
	v3Client.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{LogType: datastream.LogTypeCDN, StreamConfiguration: optionalCDNStreamConfiguration("test_stream")}).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID}, nil).Once()
	v3Client.On("GetStream", testutils.MockContext, cdnGetRequest).Return(cdnResponse, nil).Times(3)
	v3Client.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).Return(nil).Once()

	// the stream with Delivery Manager support.
	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Once()
	v4Client.On("CreateStream", testutils.MockContext, s.createRequest("v4_objects_property")).
		Return(&v4.CreateStreamResponse{ID: 123, Name: "v4_objects_property", StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(s.response("v4_objects_property"), nil).Times(3)
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	// the EdgeWorkers stream.
	ewConfiguration := edgeWorkersStreamConfiguration()
	v3Client.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{LogType: datastream.LogTypeEdgeWorkers, StreamConfiguration: ewConfiguration}).
		Return(&datastream.DetailedStreamVersion{StreamID: streamID, StreamVersion: 1, GroupID: ewConfiguration.GroupID}, nil).Once()
	v3Client.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeEdgeWorkers}).
		Return(edgeWorkersStream(datastream.StreamStatusInactive, "nobody@akamai.com"), nil).Times(3)
	v3Client.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: streamID, LogType: datastream.LogTypeEdgeWorkers}).Return(nil).Once()

	config := planProviderBlock +
		fixtureResource(t, "testdata/TestResourceStream/lifecycle/create_stream_optional_ids.tf", "cdn") +
		fixtureResource(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf", "delivery_manager") +
		fixtureResource(t, "testdata/TestResourceStream/edgeworkers/create_edgeworkers_stream.tf", "edgeworkers")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{{
			Config: config,
			Check: resource.ComposeAggregateTestCheckFunc(
				tst.NewStateChecker("akamai_datastream.cdn").CheckEqual("delivery_manager_support", "false").Build(),
				tst.NewStateChecker("akamai_datastream.delivery_manager").
					CheckEqual("delivery_manager_support", "true").
					CheckEqual("id", "123").
					Build(),
				tst.NewStateChecker("akamai_datastream.edgeworkers").CheckEqual("log_type", "EDGEWORKERS").Build(),
			),
		}},
	})

	v3Client.AssertExpectations(t)
	v4Client.AssertExpectations(t)
}

// TestResourceStreamV4ActivationLifecycle covers the activation transitions of a V4 stream: the stream is created
// inactive, activated by an update, and deactivated by the destroy before the delete. The status mapping of V4 ("active"
// and "inactive") and the wait for the change are exercised through the resource.
func TestResourceStreamV4ActivationLifecycle(t *testing.T) {
	t.Parallel()

	const name = "v4_objects_property"
	testClient := edgegrid.NewTestClient()
	v4Client := testClient.DataStreamV4
	s := newV4FlowStream()
	inactive := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf")
	active := strings.Replace(inactive, "active                   = false", "active                   = true", 1)
	require.NotEqual(t, inactive, active)

	current := s.response(name)

	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Maybe()
	v4Client.On("CreateStream", testutils.MockContext, s.createRequest(name)).
		Return(&v4.CreateStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(current, nil).Maybe()
	v4Client.On("ActivateStream", testutils.MockContext, v4.ActivateStreamRequest{StreamID: 123}).
		Run(func(_ mock.Arguments) { current.Status = stringPtr("active") }).Return(nil).Once()
	v4Client.On("DeactivateStream", testutils.MockContext, v4.DeactivateStreamRequest{StreamID: 123}).
		Run(func(_ mock.Arguments) { current.Status = stringPtr("inactive") }).Return(nil).Once()
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{Config: inactive, Check: tst.NewStateChecker("akamai_datastream.s").CheckEqual("active", "false").Build()},
			{Config: active, Check: tst.NewStateChecker("akamai_datastream.s").CheckEqual("active", "true").Build()},
		},
	})

	v4Client.AssertExpectations(t)
}

// TestResourceStreamV4DeferredSupportResolves checks the validation and the API routing after delivery_manager_support
// is known: the value depends on another resource, so it is unknown while Terraform plans and is resolved during the
// apply. A stream with environments is created with the V4 API when the value is true, and is rejected without any
// API call when it is false.
func TestResourceStreamV4DeferredSupportResolves(t *testing.T) {
	t.Parallel()

	const name = "v4_deferred_support"
	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_deferred_support.tf")

	t.Run("resolves to true", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		v4Client := testClient.DataStreamV4
		s := newV4FlowStream()
		s.objects = []v4.StreamObject{v4.StreamObjectEnvironment{EnvironmentID: 2}}
		s.apiObject = []v4.StreamObjectDetails{{ObjectType: stringPtr("Environment"), EnvironmentID: int64Ptr(2)}}

		v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
			Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Maybe()
		v4Client.On("CreateStream", testutils.MockContext, s.createRequest(name)).
			Return(&v4.CreateStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
		v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(s.response(name), nil).Maybe()
		v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{{
				Config: fixture,
				Check: tst.NewStateChecker("akamai_datastream.s").
					CheckEqual("delivery_manager_support", "true").
					CheckEqual("environments.#", "1").
					CheckEqual("properties.#", "0").
					Build(),
			}},
		})

		v4Client.AssertExpectations(t)
		assert.Empty(t, testClient.DataStream.Calls, "the stream must not be created with the V3 API")
	})

	t.Run("resolves to false", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{{
				Config:      strings.Replace(fixture, `== "go"`, `== "stop"`, 1),
				ExpectError: regexp.MustCompile("`environments` requires `delivery_manager_support = true`"),
			}},
		})

		assert.Empty(t, testClient.DataStream.Calls, "no stream may be created")
		assert.Empty(t, testClient.DataStreamV4.Calls, "no stream may be created")
	})
}

// TestResourceStreamDeleteOfMissingStream checks that the delete of a stream that doesn't exist anymore succeeds,
// whether the API reports it while the status is read or while the stream is deleted.
func TestResourceStreamDeleteOfMissingStream(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		deliveryManager bool
		setup           func(*edgegrid.TestClient)
	}{
		"V3 status read": {
			setup: func(c *edgegrid.TestClient) {
				c.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN}).
					Return(nil, datastream.ErrNotFound).Once()
			},
		},
		"V4 status read": {
			deliveryManager: true,
			setup: func(c *edgegrid.TestClient) {
				c.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(nil, v4.ErrNotFound).Once()
			},
		},
		"V4 delete": {
			deliveryManager: true,
			setup: func(c *edgegrid.TestClient) {
				c.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
					Return(&v4.GetStreamResponse{ID: 123, StreamType: "cdn", Status: stringPtr("inactive")}, nil).Once()
				c.DataStreamV4.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(v4.ErrNotFound).Once()
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			test.setup(client)
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{
				"log_type": "CDN", "delivery_manager_support": test.deliveryManager,
			})
			d.SetId("123")
			operationMeta, err := meta.New(session.Must(session.New()), hclog.NewNullLogger(), "test")
			require.NoError(t, err)
			operationMeta.SetClient(client)

			diags := resourceDatastreamDelete(datastreamResourceConfig{pollForActivationStatusChangeInterval: time.Millisecond})(context.Background(), d, operationMeta)
			require.Empty(t, diags)
			assert.Empty(t, d.Id())
			client.DataStream.AssertExpectations(t)
			client.DataStreamV4.AssertExpectations(t)
		})
	}
}

// TestResourceStreamDeferredScopeIsCheckedWhenResolved checks that a contract_id that isn't known while Terraform plans
// isn't rejected as if it were set: it can still resolve to null, so the plan succeeds. Once it is known during the
// apply, the stream with Delivery Manager support rejects it.
func TestResourceStreamDeferredScopeIsCheckedWhenResolved(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()
	config := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_deferred_scope.tf")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				// the value is unknown, so the plan succeeds.
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config:      config,
				ExpectError: regexp.MustCompile("`contract_id` isn't supported with `delivery_manager_support = true`"),
			},
		},
	})
	assert.Empty(t, client.DataStream.Calls, "no stream may be created")
	assert.Empty(t, client.DataStreamV4.Calls, "no stream may be created")
}

// TestResourceStreamV4RejectsScopeAddedLater checks that adding a contract_id or a group_id to the configuration of an
// existing stream with Delivery Manager support is rejected while planning, and that the stream is left untouched.
func TestResourceStreamV4RejectsScopeAddedLater(t *testing.T) {
	t.Parallel()

	const name = "v4_objects_property"
	testClient := edgegrid.NewTestClient()
	v4Client := testClient.DataStreamV4
	s := newV4FlowStream()
	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf")

	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Maybe()
	v4Client.On("CreateStream", testutils.MockContext, s.createRequest(name)).
		Return(&v4.CreateStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(s.response(name), nil).Maybe()
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{Config: fixture, Check: tst.NewStateChecker("akamai_datastream.s").CheckEqual("delivery_manager_support", "true").Build()},
			{
				Config:      strings.Replace(fixture, "  properties ", "  group_id = 1337\n  properties ", 1),
				ExpectError: regexp.MustCompile("`group_id` isn't supported with `delivery_manager_support = true`"),
			},
			{
				Config:      strings.Replace(fixture, "  properties ", "  contract_id = \"test_contract\"\n  properties ", 1),
				ExpectError: regexp.MustCompile("`contract_id` isn't supported with `delivery_manager_support = true`"),
			},
		},
	})

	v4Client.AssertNotCalled(t, "ReplaceStream")
	v4Client.AssertExpectations(t)
}

// TestResourceStreamDeferredSupportRejectsScope checks that a delivery_manager_support that isn't known while Terraform
// plans is checked once it is resolved: the plan succeeds, and the apply rejects the contract_id because the mode
// resolves to true.
func TestResourceStreamDeferredSupportRejectsScope(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()
	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_deferred_support.tf")
	config := strings.Replace(fixture, "  sampling_percentage", "  contract_id = \"test_contract\"\n  sampling_percentage", 1)
	require.NotEqual(t, fixture, config)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{Config: config, PlanOnly: true, ExpectNonEmptyPlan: true},
			{Config: config, ExpectError: regexp.MustCompile("`contract_id` isn't supported with `delivery_manager_support = true`")},
		},
	})
	assert.Empty(t, client.DataStream.Calls, "no stream may be created")
	assert.Empty(t, client.DataStreamV4.Calls, "no stream may be created")
}

// TestResourceStreamUpgradeKeepsV3Mode checks a stream that the previous provider version created: its persisted state
// has no delivery_manager_support. The refresh must read the stream with the V3 API and store the V3 mode, and neither
// the plan before the refresh nor the plan after it may update or replace the stream. The V4 API is never called.
func TestResourceStreamUpgradeKeepsV3Mode(t *testing.T) {
	t.Parallel()

	client := edgegrid.NewTestClient()
	stream := &datastream.DetailedStreamVersion{
		StreamID: streamID, StreamName: "upgrade_stream", StreamStatus: datastream.StreamStatusInactive,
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
	client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: streamID, LogType: datastream.LogTypeCDN}).
		Return(stream, nil)

	operationMeta, err := meta.New(session.Must(session.New()), hclog.NewNullLogger(), "test")
	require.NoError(t, err)
	operationMeta.SetClient(client)
	ctx := context.Background()
	r := resourceDatastream(defaultDatastreamResourceConfig())

	// the configuration of the previous provider version, which doesn't know delivery_manager_support.
	config := sdkterraform.NewResourceConfigRaw(map[string]any{
		"stream_name": "upgrade_stream", "contract_id": "test_contract", "group_id": "1337", "active": false,
		"properties": []any{1}, "dataset_fields": []any{1001},
		"delivery_configuration": []any{map[string]any{
			"format": "JSON", "frequency": []any{map[string]any{"interval_in_secs": 30}},
		}},
		"https_connector": []any{map[string]any{
			"authentication_type": "NONE", "display_name": "destination", "endpoint": "https://logs.example.test",
			"content_type": "application/json",
		}},
	})

	// the persisted state of the previous provider version: the same stream without delivery_manager_support.
	refreshed, diags := r.RefreshWithoutUpgrade(ctx, &sdkterraform.InstanceState{
		ID: strconv.FormatInt(streamID, 10), Attributes: map[string]string{"id": strconv.FormatInt(streamID, 10), "log_type": "CDN"},
	}, operationMeta)
	require.False(t, diags.HasError(), "%v", diags)
	previous := refreshed.DeepCopy()
	delete(previous.Attributes, "delivery_manager_support")
	require.NotContains(t, previous.Attributes, "delivery_manager_support")

	// assertNoStreamChange checks that the plan neither replaces the stream nor changes any attribute but the mode.
	assertNoStreamChange := func(t *testing.T, state *sdkterraform.InstanceState) {
		t.Helper()
		diff, err := r.Diff(ctx, state, config, operationMeta)
		require.NoError(t, err)
		if diff == nil {
			return
		}
		assert.False(t, diff.RequiresNew(), "the plan must not replace the stream")
		for attribute, change := range diff.Attributes {
			if attribute == "delivery_manager_support" {
				assert.Equal(t, "false", change.New, "the plan must keep the V3 mode")
				continue
			}
			t.Errorf("the plan must not change %q: %q => %q", attribute, change.Old, change.New)
		}
	}

	t.Run("plan before the refresh", func(t *testing.T) {
		assertNoStreamChange(t, previous)
	})

	t.Run("refresh stores the V3 mode", func(t *testing.T) {
		upgraded, diags := r.RefreshWithoutUpgrade(ctx, previous, operationMeta)
		require.False(t, diags.HasError(), "%v", diags)
		assert.Equal(t, "false", upgraded.Attributes["delivery_manager_support"])
		assert.Equal(t, "CDN", upgraded.Attributes["log_type"])
		assert.Equal(t, strconv.FormatInt(streamID, 10), upgraded.ID)
	})

	t.Run("plan after the refresh is empty", func(t *testing.T) {
		upgraded, diags := r.RefreshWithoutUpgrade(ctx, previous, operationMeta)
		require.False(t, diags.HasError(), "%v", diags)
		diff, err := r.Diff(ctx, upgraded, config, operationMeta)
		require.NoError(t, err)
		if diff != nil {
			assert.Empty(t, diff.Attributes, "the plan after the refresh must be empty")
		}
	})

	client.DataStreamV4.AssertNotCalled(t, "GetStream")
	assert.Empty(t, client.DataStreamV4.Calls, "the V4 API must not be called")
}

// TestResourceStreamV4ClearsFileNames checks that clearing the file name prefix and suffix of a file destination sends
// them explicitly empty, because the V4 API takes a missing value as unchanged, and that the state keeps the empty
// values when the API returns them, so the next plan is empty.
func TestResourceStreamV4ClearsFileNames(t *testing.T) {
	t.Parallel()

	const name = "v4_objects_property"
	testClient := edgegrid.NewTestClient()
	v4Client := testClient.DataStreamV4
	s := newV4FlowStream()
	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf")
	cleared := strings.NewReplacer(`upload_file_prefix = "prefix"`, `upload_file_prefix = ""`, `upload_file_suffix = "suffix"`, `upload_file_suffix = ""`).Replace(fixture)
	require.NotEqual(t, fixture, cleared)

	// the API returns the values that it stores, and an empty one after the stream was cleared.
	current := s.response(name)
	clearedDelivery := *s.delivery
	clearedDelivery.UploadFilePrefix, clearedDelivery.UploadFileSuffix = stringPtr(""), stringPtr("")
	clearedStream := s
	clearedStream.delivery = &clearedDelivery

	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Maybe()
	v4Client.On("CreateStream", testutils.MockContext, s.createRequest(name)).
		Return(&v4.CreateStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(current, nil).Maybe()
	// the replacement must carry both values explicitly empty.
	v4Client.On("ReplaceStream", testutils.MockContext, clearedStream.replaceRequest(name)).
		Run(func(mock.Arguments) {
			current.Delivery.UploadFilePrefix, current.Delivery.UploadFileSuffix = stringPtr(""), stringPtr("")
		}).
		Return(&v4.ReplaceStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: fixture,
				Check: resource.TestCheckTypeSetElemNestedAttrs("akamai_datastream.s", "delivery_configuration.*", map[string]string{
					"upload_file_prefix": "prefix", "upload_file_suffix": "suffix",
				}),
			},
			{
				Config: cleared,
				Check:  checkDeliveryFileNames("", ""),
			},
			// the state keeps the empty values, so nothing is left to change.
			{Config: cleared, PlanOnly: true},
		},
	})

	v4Client.AssertExpectations(t)
}

// checkDeliveryFileNames checks the file name prefix and suffix in the state, including empty ones, which the nested
// attribute checks of the testing framework can't express.
func checkDeliveryFileNames(prefix, suffix string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		attributes := state.RootModule().Resources["akamai_datastream.s"].Primary.Attributes
		expected := map[string]string{".upload_file_prefix": prefix, ".upload_file_suffix": suffix}
		found := 0
		for key, value := range attributes {
			if !strings.HasPrefix(key, "delivery_configuration.") {
				continue
			}
			for suffixKey, want := range expected {
				if strings.HasSuffix(key, suffixKey) {
					found++
					if value != want {
						return fmt.Errorf("%s = %q, expected %q", key, value, want)
					}
				}
			}
		}
		if found != len(expected) {
			return fmt.Errorf("expected the prefix and the suffix in the state, found %d attributes", found)
		}
		return nil
	}
}

// fileNamesFixture sets the file name prefix and suffix of the fixture.
func fileNamesFixture(fixture, prefix, suffix string) string {
	return strings.NewReplacer(
		`upload_file_prefix = "prefix"`, fmt.Sprintf("upload_file_prefix = %q", prefix),
		`upload_file_suffix = "suffix"`, fmt.Sprintf("upload_file_suffix = %q", suffix),
	).Replace(fixture)
}

// TestResourceStreamV4FileNames checks the file names of a file destination on create: every value, including an empty one,
// is sent, and the state keeps what the API returns. An API that doesn't return the values leaves the configured ones in
// the state, so the next plan is empty in every case.
func TestResourceStreamV4FileNames(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		prefix, suffix string
		apiOmitsValues bool
	}{
		"custom values":                    {prefix: "logs", suffix: "gz"},
		"empty prefix":                     {prefix: "", suffix: "suffix"},
		"empty suffix":                     {prefix: "prefix", suffix: ""},
		"empty prefix and suffix":          {prefix: "", suffix: ""},
		"API doesn't return custom values": {prefix: "logs", suffix: "gz", apiOmitsValues: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			const streamName = "v4_objects_property"
			testClient := edgegrid.NewTestClient()
			v4Client := testClient.DataStreamV4
			s := newV4FlowStream()
			delivery := *s.delivery
			delivery.UploadFilePrefix, delivery.UploadFileSuffix = stringPtr(test.prefix), stringPtr(test.suffix)
			s.delivery = &delivery
			response := s.response(streamName)
			if test.apiOmitsValues {
				response.Delivery.UploadFilePrefix, response.Delivery.UploadFileSuffix = nil, nil
			} else {
				response.Delivery.UploadFilePrefix, response.Delivery.UploadFileSuffix = stringPtr(test.prefix), stringPtr(test.suffix)
			}

			v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
				Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Maybe()
			v4Client.On("CreateStream", testutils.MockContext, s.createRequest(streamName)).
				Return(&v4.CreateStreamResponse{ID: 123, Name: streamName, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
			v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(response, nil).Maybe()
			v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config: fileNamesFixture(testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf"), test.prefix, test.suffix),
						Check:  checkDeliveryFileNames(test.prefix, test.suffix),
					},
				},
			})
			v4Client.AssertExpectations(t)
		})
	}
}

// TestResourceStreamV4ClearsOneFileName checks that clearing only the prefix of a file destination sends the empty prefix
// together with the unchanged suffix, and then the other way round.
func TestResourceStreamV4ClearsOneFileName(t *testing.T) {
	t.Parallel()

	const name = "v4_objects_property"
	testClient := edgegrid.NewTestClient()
	v4Client := testClient.DataStreamV4
	s := newV4FlowStream()
	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf")
	current := s.response(name)

	replaceRequest := func(prefix, suffix string) v4.ReplaceStreamRequest {
		delivery := *s.delivery
		delivery.UploadFilePrefix, delivery.UploadFileSuffix = stringPtr(prefix), stringPtr(suffix)
		stream := s
		stream.delivery = &delivery
		return stream.replaceRequest(name)
	}
	storeAfter := func(prefix, suffix string) func(mock.Arguments) {
		return func(mock.Arguments) {
			current.Delivery.UploadFilePrefix, current.Delivery.UploadFileSuffix = stringPtr(prefix), stringPtr(suffix)
		}
	}

	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Maybe()
	v4Client.On("CreateStream", testutils.MockContext, s.createRequest(name)).
		Return(&v4.CreateStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(current, nil).Maybe()
	v4Client.On("ReplaceStream", testutils.MockContext, replaceRequest("", "suffix")).Run(storeAfter("", "suffix")).
		Return(&v4.ReplaceStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("ReplaceStream", testutils.MockContext, replaceRequest("", "")).Run(storeAfter("", "")).
		Return(&v4.ReplaceStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("ReplaceStream", testutils.MockContext, replaceRequest("prefix", "")).Run(storeAfter("prefix", "")).
		Return(&v4.ReplaceStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{Config: fixture, Check: checkDeliveryFileNames("prefix", "suffix")},
			// the prefix is cleared and the suffix stays.
			{Config: fileNamesFixture(fixture, "", "suffix"), Check: checkDeliveryFileNames("", "suffix")},
			// the suffix is cleared as well.
			{Config: fileNamesFixture(fixture, "", ""), Check: checkDeliveryFileNames("", "")},
			// the prefix is set again and the suffix stays cleared.
			{Config: fileNamesFixture(fixture, "prefix", ""), Check: checkDeliveryFileNames("prefix", "")},
			{Config: fileNamesFixture(fixture, "prefix", ""), PlanOnly: true},
		},
	})

	v4Client.AssertExpectations(t)
}

// oracleFixture returns the fixture of a property stream with an Oracle Cloud Storage destination instead of the S3 one.
func oracleFixture(t *testing.T) string {
	t.Helper()
	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf")
	start := strings.Index(fixture, "  s3_connector {")
	require.GreaterOrEqual(t, start, 0)
	end := start + strings.Index(fixture[start:], "\n  }\n") + len("\n  }\n")
	return fixture[:start] + `  oracle_connector {
    access_key        = "access_key"
    bucket            = "bucket"
    display_name      = "destination"
    namespace         = "namespace"
    path              = "path"
    region            = "region"
    secret_access_key = "secret_access_key"
  }
` + fixture[end:]
}

// TestResourceStreamV4OracleFileNames is the lifecycle regression test for the Oracle Cloud Storage destination, the only
// one whose V3 type is mixed case (Oracle_Cloud_Storage) while the type of the V4 destination is upper case. It is a file
// destination, so its prefix and suffix are always sent, including empty ones, and the state keeps what the API returns.
func TestResourceStreamV4OracleFileNames(t *testing.T) {
	t.Parallel()

	const name = "v4_objects_property"
	testClient := edgegrid.NewTestClient()
	v4Client := testClient.DataStreamV4
	s := newV4FlowStream()
	s.connector = &datastream.OracleCloudStorageConnector{
		AccessKey: "access_key", Bucket: "bucket", DisplayName: "destination", Namespace: "namespace",
		Path: "path", Region: "region", SecretAccessKey: "secret_access_key",
	}
	fixture := oracleFixture(t)
	require.Contains(t, fixture, "oracle_connector")
	require.NotContains(t, fixture, "s3_connector")

	current := s.response(name)
	current.Destination = &v4.StreamDestinationDetails{Details: map[string]any{
		"destinationType": "ORACLE_CLOUD_STORAGE", "displayName": "destination", "bucket": "bucket",
		"namespace": "namespace", "region": "region", "path": "path",
	}}
	clearedDelivery := *s.delivery
	clearedDelivery.UploadFilePrefix, clearedDelivery.UploadFileSuffix = stringPtr(""), stringPtr("")
	cleared := s
	cleared.delivery = &clearedDelivery

	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Maybe()
	v4Client.On("CreateStream", testutils.MockContext, s.createRequest(name)).
		Return(&v4.CreateStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(current, nil).Maybe()
	v4Client.On("ReplaceStream", testutils.MockContext, cleared.replaceRequest(name)).
		Run(func(mock.Arguments) {
			current.Delivery.UploadFilePrefix, current.Delivery.UploadFileSuffix = stringPtr(""), stringPtr("")
		}).
		Return(&v4.ReplaceStreamResponse{ID: 123, Name: name, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: fixture,
				Check: resource.ComposeTestCheckFunc(
					checkDeliveryFileNames("prefix", "suffix"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "oracle_connector.#", "1"),
				),
			},
			{Config: fileNamesFixture(fixture, "", ""), Check: checkDeliveryFileNames("", "")},
			{Config: fileNamesFixture(fixture, "", ""), PlanOnly: true},
		},
	})

	v4Client.AssertExpectations(t)
}

// TestResourceStreamV4ConnectorLifecycle runs the GCS, Splunk and Sumo Logic fixtures of the plan test through the whole
// lifecycle with the V4 API: the create request is built from the Terraform configuration, the refresh reads the destination
// that the API returns without its secrets, and the secrets and the custom options of the configuration survive the read, so
// the replacement sends them again and the plan after each step is empty.
func TestResourceStreamV4ConnectorLifecycle(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		fixture   string
		streamID  string
		connector datastream.AbstractConnector
		// stored are the settings of the destination that the API returns, which never include the secrets.
		stored map[string]any
		// compression is the compression of the delivery that the connector sends.
		compression v4.Compression
		// fileDestination tells whether the file name prefix and suffix are sent.
		fileDestination bool
		stateKey        string
		stateAttributes map[string]string
		// destinationJSON is the destination that the provider sends, written out independently of the conversion code.
		destinationJSON string
	}{
		"GCS connector": {
			fixture: "v4_gcs_connector.tf", streamID: "v4_gcs", fileDestination: true,
			connector: &datastream.GCSConnector{
				Bucket: "bucket", DisplayName: "connector_name", Path: "path", PrivateKey: "private_key",
				ProjectID: "project_id", ServiceAccountName: "service_account_name",
			},
			stored: map[string]any{
				"destinationType": "GCS", "displayName": "connector_name", "bucket": "bucket", "path": "path",
				"projectId": "project_id", "serviceAccountName": "service_account_name",
			},
			destinationJSON: `{"destinationType":"GCS","displayName":"connector_name","bucket":"bucket","path":"path","privateKey":"private_key","projectId":"project_id","serviceAccountName":"service_account_name"}`,
			stateKey:        "gcs_connector",
			stateAttributes: map[string]string{
				"private_key": "private_key", "project_id": "project_id", "service_account_name": "service_account_name",
			},
		},
		"Splunk connector with a custom header": {
			fixture: "v4_splunk_custom_header.tf", streamID: "v4_splunk_custom_header",
			connector: &datastream.SplunkConnector{
				DisplayName: "destination", Endpoint: "https://example.test/services/collector/raw", EventCollectorToken: "token",
				CustomHeaderName: "X-Test", CustomHeaderValue: "value", CompressLogs: true,
			},
			stored: map[string]any{
				"destinationType": "SPLUNK", "displayName": "destination", "endpoint": "https://example.test/services/collector/raw",
				"customHeaderName": "X-Test", "customHeaderValue": "value", "compressLogs": true,
			},
			compression: v4.CompressionGzip, stateKey: "splunk_connector",
			destinationJSON: `{"destinationType":"SPLUNK","displayName":"destination","endpoint":"https://example.test/services/collector/raw","eventCollectorToken":"token","customHeaderName":"X-Test","customHeaderValue":"value","compressLogs":true}`,
			stateAttributes: map[string]string{
				"event_collector_token": "token", "custom_header_name": "X-Test", "custom_header_value": "value",
			},
		},
		"Sumo Logic connector with a custom header": {
			fixture: "v4_sumologic_custom_header.tf", streamID: "v4_custom_header",
			connector: &datastream.SumoLogicConnector{
				CollectorCode: "collector", DisplayName: "destination", Endpoint: "https://example.test/collector",
				CustomHeaderName: "X-Test", CustomHeaderValue: "value", CompressLogs: true,
			},
			stored: map[string]any{
				"destinationType": "SUMO_LOGIC", "displayName": "destination", "endpoint": "https://example.test/collector",
				"collectorCode": "collector", "customHeaderName": "X-Test", "customHeaderValue": "value", "compressLogs": true,
			},
			compression: v4.CompressionGzip, stateKey: "sumologic_connector",
			destinationJSON: `{"destinationType":"SUMO_LOGIC","displayName":"destination","endpoint":"https://example.test/collector","collectorCode":"collector","customHeaderName":"X-Test","customHeaderValue":"value","compressLogs":true}`,
			stateAttributes: map[string]string{
				"collector_code": "collector", "custom_header_name": "X-Test", "custom_header_value": "value",
			},
		},
		"Sumo Logic connector with a content type": {
			fixture: "v4_sumologic_content_type.tf", streamID: "v4_custom_content_type",
			connector: &datastream.SumoLogicConnector{
				CollectorCode: "collector", DisplayName: "destination", Endpoint: "https://example.test/collector",
				ContentType: "application/json", CompressLogs: true,
			},
			stored: map[string]any{
				"destinationType": "SUMO_LOGIC", "displayName": "destination", "endpoint": "https://example.test/collector",
				"collectorCode": "collector", "contentType": "application/json", "compressLogs": true,
			},
			compression: v4.CompressionGzip, stateKey: "sumologic_connector",
			destinationJSON: `{"destinationType":"SUMO_LOGIC","displayName":"destination","endpoint":"https://example.test/collector","collectorCode":"collector","contentType":"application/json","compressLogs":true}`,
			stateAttributes: map[string]string{"collector_code": "collector", "content_type": "application/json"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			testClient := edgegrid.NewTestClient()
			v4Client := testClient.DataStreamV4
			fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/"+test.fixture)
			updated := strings.Replace(fixture, test.streamID, test.streamID+"_updated", 1)
			require.NotEqual(t, fixture, updated)

			delivery := &v4.DeliveryConfiguration{
				Format: v4.DeliveryFormat("json"), UploadIntervalSeconds: 30, Compression: test.compression,
			}
			if test.fileDestination {
				delivery.UploadFilePrefix, delivery.UploadFileSuffix = stringPtr(DefaultUploadFilePrefix), stringPtr(DefaultUploadFileSuffix)
			}
			body := func(streamName string) v4.CreateStreamBody {
				return v4.CreateStreamBody{
					StreamType: v4.StreamTypeCDN, Name: streamName, Fields: map[string][]int64{"general": {1001}},
					Destination: mustV3Destination(test.connector), Delivery: delivery, CollectMidgress: boolPtr(false),
					Objects: []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 1}},
				}
			}
			objects := []v4.StreamObjectDetails{{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1), IntegrationType: stringPtr("DS_MANAGED")}}
			current := &v4.GetStreamResponse{
				ID: 123, Name: test.streamID, StreamType: "cdn", Status: stringPtr("inactive"), CollectMidgress: boolPtr(false),
				Fields:      []v4.Field{{ID: 1001, Name: stringPtr("field 1001"), JSONKey: stringPtr("field_1001"), Group: stringPtr("general")}},
				Destination: &v4.StreamDestinationDetails{Details: test.stored},
				Delivery:    &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30)},
				Objects:     objects,
			}
			if test.compression != "" {
				current.Delivery.Compression = stringPtr(string(test.compression))
			}
			if test.fileDestination {
				current.Delivery.UploadFilePrefix, current.Delivery.UploadFileSuffix = stringPtr(DefaultUploadFilePrefix), stringPtr(DefaultUploadFileSuffix)
			}

			v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
				Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}}}, nil).Maybe()
			var sentDestinations []v4.Destination
			v4Client.On("CreateStream", testutils.MockContext, v4.CreateStreamRequest{Body: body(test.streamID)}).
				Run(func(args mock.Arguments) {
					sentDestinations = append(sentDestinations, args.Get(1).(v4.CreateStreamRequest).Body.Destination)
				}).
				Return(&v4.CreateStreamResponse{ID: 123, Name: test.streamID, StreamType: "cdn", Objects: objects}, nil).Once()
			v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(current, nil).Maybe()
			// the replacement carries the destination again, with the secrets and the custom options of the configuration.
			replace := body(test.streamID + "_updated")
			v4Client.On("ReplaceStream", testutils.MockContext, v4.ReplaceStreamRequest{StreamID: 123, Body: v4.ReplaceStreamBody{
				StreamType: replace.StreamType, Name: replace.Name, NotificationEmails: []string{}, Fields: replace.Fields,
				Destination: replace.Destination, Delivery: replace.Delivery, CollectMidgress: replace.CollectMidgress, Objects: replace.Objects,
			}}).
				Run(func(args mock.Arguments) {
					sentDestinations = append(sentDestinations, args.Get(1).(v4.ReplaceStreamRequest).Body.Destination)
					current.Name = test.streamID + "_updated"
				}).
				Return(&v4.ReplaceStreamResponse{ID: 123, Name: test.streamID + "_updated", StreamType: "cdn", Objects: objects}, nil).Once()
			v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

			stateCheck := func(streamName string) resource.TestCheckFunc {
				return resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "stream_name", streamName),
					resource.TestCheckResourceAttr("akamai_datastream.s", "delivery_manager_support", "true"),
					resource.TestCheckTypeSetElemNestedAttrs("akamai_datastream.s", test.stateKey+".*", test.stateAttributes),
				)
			}
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{Config: fixture, Check: stateCheck(test.streamID)},
					{Config: fixture, PlanOnly: true},
					{Config: updated, Check: stateCheck(test.streamID + "_updated")},
					{Config: updated, PlanOnly: true},
				},
			})
			v4Client.AssertExpectations(t)

			// the create and the replacement send the secrets and the custom options of the configuration.
			require.Len(t, sentDestinations, 2)
			for _, destination := range sentDestinations {
				data, err := json.Marshal(destination)
				require.NoError(t, err)
				assert.JSONEq(t, test.destinationJSON, string(data))
			}
		})
	}
}

// TestResourceStreamV4PropertiesOrder checks that a stream whose properties the API returns in another order than the
// configuration lists them keeps a stable state: the state holds them sorted by ID, and the plan is empty for a
// configuration in any order.
func TestResourceStreamV4PropertiesOrder(t *testing.T) {
	t.Parallel()

	for name, configured := range map[string]string{
		"sorted configuration":   "[1, 2, 3]",
		"unsorted configuration": "[3, 1, 2]",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			const streamName = "v4_objects_property"
			testClient := edgegrid.NewTestClient()
			v4Client := testClient.DataStreamV4
			s := newV4FlowStream()
			property := func(id int64) v4.StreamObject { return v4.StreamObjectProperty{PropertyID: id} }
			s.objects = []v4.StreamObject{property(3), property(1), property(2)}
			if configured == "[1, 2, 3]" {
				s.objects = []v4.StreamObject{property(1), property(2), property(3)}
			}
			// the API returns the objects in yet another order.
			s.apiObject = []v4.StreamObjectDetails{
				{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(2), IntegrationType: stringPtr("DS_MANAGED")},
				{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(3), IntegrationType: stringPtr("DS_MANAGED")},
				{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1), IntegrationType: stringPtr("DS_MANAGED")},
			}
			fixture := strings.Replace(testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_property.tf"),
				"properties               = [1]", "properties               = "+configured, 1)
			require.Contains(t, fixture, configured)

			v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
				Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Maybe()
			v4Client.On("CreateStream", testutils.MockContext, s.createRequest(streamName)).
				Return(&v4.CreateStreamResponse{ID: 123, Name: streamName, StreamType: "cdn", Objects: s.apiObject}, nil).Once()
			v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(s.response(streamName), nil).Maybe()
			v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(testClient, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{
					{
						Config: fixture,
						Check: resource.ComposeTestCheckFunc(
							resource.TestCheckResourceAttr("akamai_datastream.s", "properties.#", "3"),
							resource.TestCheckResourceAttr("akamai_datastream.s", "properties.0", "1"),
							resource.TestCheckResourceAttr("akamai_datastream.s", "properties.1", "2"),
							resource.TestCheckResourceAttr("akamai_datastream.s", "properties.2", "3"),
						),
					},
					{Config: fixture, PlanOnly: true},
				},
			})
			v4Client.AssertExpectations(t)
		})
	}
}

// TestResourceStreamImportKeepsNewRelicDefaultContentType checks that a New Relic stream imported with delivery_manager_support
// doesn't get a content type update for a configuration that omits it, because the API fills in its default.
func TestResourceStreamImportKeepsNewRelicDefaultContentType(t *testing.T) {
	t.Parallel()
	client := edgegrid.NewTestClient()
	destination := map[string]any{
		"destinationType": "NEWRELIC", "displayName": "destination", "endpoint": "https://log-api.newrelic.test/log/v1",
		"contentType": "application/json", "compressLogs": true,
	}
	var replaced []v4.ReplaceStreamRequest
	client.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: streamID}).
		Return(&v4.GetStreamResponse{
			ID: streamID, Name: "imported", StreamType: "cdn", Status: stringPtr("inactive"),
			Fields:      []v4.Field{{ID: 1001}},
			Delivery:    &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30)},
			Objects:     []v4.StreamObjectDetails{{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1)}},
			Destination: &v4.StreamDestinationDetails{Details: destination},
		}, nil)
	client.DataStreamV4.On("ReplaceStream", testutils.MockContext, mock.Anything).
		Run(func(args mock.Arguments) { replaced = append(replaced, args.Get(1).(v4.ReplaceStreamRequest)) }).
		Return(&v4.ReplaceStreamResponse{ID: streamID, Name: "imported", StreamType: "cdn"}, nil).Once()
	client.DataStreamV4.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}}}, nil).Maybe()
	client.DataStreamV4.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: streamID}).Return(nil).Maybe()

	config := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_import_new_relic.tf")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: config, ResourceName: "akamai_datastream.s", ImportState: true,
				ImportStateId:      strconv.FormatInt(streamID, 10) + ",with_delivery_manager_support",
				ImportStatePersist: true,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					require.Len(t, states, 1)
					assert.Equal(t, "application/json", states[0].Attributes["new_relic_connector.0.content_type"])
					return nil
				},
			},
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("akamai_datastream.s", "new_relic_connector.#", "1"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "new_relic_connector.0.auth_token", "token"),
					resource.TestCheckResourceAttr("akamai_datastream.s", "new_relic_connector.0.content_type", ""),
				),
			},
			{Config: config, PlanOnly: true},
		},
	})
	require.Len(t, replaced, 1, "the imported stream is updated once, to set the token")
	// The whole stream is sent with the token. The content type is left out, so the API keeps its default; the New
	// Relic connector doesn't model compressLogs.
	encoded, err := json.Marshal(replaced[0])
	require.NoError(t, err)
	assert.JSONEq(t, `{"StreamID": `+strconv.FormatInt(streamID, 10)+`, "Activate": false, "Body": {
		"streamType": "cdn", "name": "imported", "notificationEmails": [], "fields": {"general": [1001]},
		"destination": {"destinationType": "NEWRELIC", "displayName": "destination",
			"endpoint": "https://log-api.newrelic.test/log/v1", "authToken": "token"},
		"delivery": {"format": "json", "compression": "gzip", "uploadIntervalSeconds": 30},
		"collectMidgress": false, "objects": [{"propertyId": 1}]}}`, string(encoded))
	client.DataStreamV4.AssertExpectations(t)
}

// TestResourceStreamObjectLimit checks the combined limit of properties and environments at its boundary during the plan.
func TestResourceStreamObjectLimit(t *testing.T) {
	t.Parallel()

	numbers := func(from, to int) string {
		values := make([]string, 0, to-from+1)
		for i := from; i <= to; i++ {
			values = append(values, strconv.Itoa(i))
		}
		return "[" + strings.Join(values, ", ") + "]"
	}
	tests := map[string]struct {
		properties, environments string
		expectedError            *regexp.Regexp
	}{
		"1000 properties":                  {properties: numbers(1, 1000), environments: "[]"},
		"1000 environments":                {properties: "[]", environments: numbers(1, 1000)},
		"600 properties, 400 environments": {properties: numbers(1, 600), environments: numbers(1, 400)},
		"1001 properties":                  {properties: numbers(1, 1001), environments: "[]", expectedError: regexp.MustCompile("at most 1000 properties and environments together, got 1001 properties and 0 environments")},
		"1001 environments":                {properties: "[]", environments: numbers(1, 1001), expectedError: regexp.MustCompile("got 0 properties and 1001 environments")},
		"600 properties, 401 environments": {properties: numbers(1, 600), environments: numbers(1, 401), expectedError: regexp.MustCompile("got 600 properties and 401 environments")},
	}
	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_objects_both.tf")
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			client.DataStreamV4.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
				Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}}, nil).Maybe()
			config := strings.Replace(fixture, "properties               = [1]", "properties               = "+test.properties, 1)
			config = strings.Replace(config, "environments             = [2]", "environments             = "+test.environments, 1)
			require.NotEqual(t, fixture, config)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps:                    []resource.TestStep{{Config: config, PlanOnly: true, ExpectNonEmptyPlan: test.expectedError == nil, ExpectError: test.expectedError}},
			})
			client.DataStreamV4.AssertNotCalled(t, "CreateStream")
		})
	}
}

// TestResourceStreamObjectLimitIsDeferredForUnknownEnvironments checks that the limit isn't applied while the
// environments are unknown: 1000 properties and a known environment next to an unknown one pass the plan.
func TestResourceStreamObjectLimitIsDeferredForUnknownEnvironments(t *testing.T) {
	t.Parallel()

	client := edgegrid.NewTestClient()
	client.DataStreamV4.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
		Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1001, Group: stringPtr("general")}}}, nil).Maybe()
	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_unknown_environments.tf")
	properties := make([]string, 0, 1000)
	for i := 1; i <= 1000; i++ {
		properties = append(properties, strconv.Itoa(i))
	}
	config := strings.Replace(fixture, "  environments             = [length(akamai_datastream.source.created_by)]\n",
		"  environments             = [1, length(akamai_datastream.source.created_by)]\n  properties               = ["+strings.Join(properties, ", ")+"]\n", 1)
	require.NotEqual(t, fixture, config)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps:                    []resource.TestStep{{Config: config, PlanOnly: true, ExpectNonEmptyPlan: true}},
	})
}

// TestResourceStreamWebSocketFieldsValidationIsDeferredForUnknownValues checks that the plan-time validation of
// `websocket_dataset_fields` doesn't reject values that come from another resource, which are unknown while planning.
func TestResourceStreamWebSocketFieldsValidationIsDeferredForUnknownValues(t *testing.T) {
	t.Parallel()

	const (
		support      = "  delivery_manager_support = true\n"
		environments = "  environments             = [length(akamai_datastream.source.created_by)]\n"
	)
	tests := map[string]map[string]string{
		"WebSocket fields from another resource without Delivery Manager support": {
			support:      "",
			environments: "  properties               = [1]\n  websocket_dataset_fields = [length(akamai_datastream.source.created_by)]\n",
		},
		"an unknown WebSocket field next to a known one": {
			environments: environments + "  websocket_dataset_fields = [2001, length(akamai_datastream.source.created_by)]\n",
		},
		"two unknown WebSocket fields": {
			environments: environments + "  websocket_dataset_fields = [length(akamai_datastream.source.created_by), length(akamai_datastream.source.dataset_fields)]\n",
		},
		"delivery_manager_support from another resource": {
			support:      "  delivery_manager_support = length(akamai_datastream.source.created_by) > 0\n",
			environments: environments + "  websocket_dataset_fields = [2001]\n",
		},
	}

	for name, replacements := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_unknown_environments.tf")
			config := fixture
			for old, replacement := range replacements {
				config = strings.Replace(config, old, replacement, 1)
			}
			require.NotEqual(t, fixture, config)
			require.Contains(t, config, "websocket_dataset_fields")

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps:                    []resource.TestStep{{Config: config, PlanOnly: true, ExpectNonEmptyPlan: true}},
			})

			// no API is called while planning.
			client.DataStream.AssertExpectations(t)
			client.DataStreamV4.AssertExpectations(t)
		})
	}
}

func TestValidateTrafficPeakEndpoint(t *testing.T) {
	const invalid = "invalid value for endpoint (endpoint must be in the format https://<host>/ingest/event?table=<tablename>&token=<token>)"
	tests := map[string]struct {
		endpoint  string
		withError string
	}{
		"table and token":                         {endpoint: "https://example.com/ingest/event?table=unit_test&token=1234"},
		"token before table":                      {endpoint: "https://example.com/ingest/event?token=1234&table=unit_test"},
		"other parameter between table and token": {endpoint: "https://example.com/ingest/event?table=unit_test&transform=default&token=1234"},
		"dotted table name":                       {endpoint: "https://example.com/ingest/event?table=project.table&token=1234"},
		"missing token":                           {endpoint: "https://example.com/ingest/event?table=unit_test", withError: invalid},
		"empty token":                             {endpoint: "https://example.com/ingest/event?table=unit_test&token=", withError: invalid},
		"missing table":                           {endpoint: "https://example.com/ingest/event?token=1234", withError: invalid},
		"empty table":                             {endpoint: "https://example.com/ingest/event?table=&token=1234", withError: invalid},
		"http scheme":                             {endpoint: "http://example.com/ingest/event?table=unit_test&token=1234", withError: invalid},
		"no host":                                 {endpoint: "https:///ingest/event?table=unit_test&token=1234", withError: invalid},
		"other path":                              {endpoint: "https://example.com/ingest/events?table=unit_test&token=1234", withError: invalid},
		"not a URL":                               {endpoint: "not a url", withError: invalid},
		"empty":                                   {endpoint: "", withError: invalid},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			warnings, errs := validateTrafficPeakEndpoint(test.endpoint, "endpoint")
			assert.Empty(t, warnings)
			if test.withError == "" {
				assert.Empty(t, errs)
				return
			}
			require.Len(t, errs, 1)
			assert.EqualError(t, errs[0], test.withError)
		})
	}

	t.Run("value that isn't a string", func(t *testing.T) {
		warnings, errs := validateTrafficPeakEndpoint(5, "endpoint")
		assert.Empty(t, warnings)
		require.Len(t, errs, 1)
		assert.EqualError(t, errs[0], "expected type of endpoint to be string")
	})
}
