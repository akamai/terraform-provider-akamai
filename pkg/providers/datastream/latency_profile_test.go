package datastream

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	v4 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream/v4"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestLatencyProfileFlags(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		profile              string
		faster, completeness *bool
	}{
		"faster latency":               {profile: "FASTER_LATENCY", faster: boolPtr(true)},
		"completeness":                 {profile: "COMPLETENESS", completeness: boolPtr(true)},
		"faster latency in lower case": {profile: "faster_latency", faster: boolPtr(true)},
		"completeness in mixed case":   {profile: "Completeness", completeness: boolPtr(true)},
		"not set":                      {profile: ""},
		"unknown value":                {profile: "FASTEST"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			faster, completeness := latencyProfileFlags(test.profile)
			assert.Equal(t, test.faster, faster)
			assert.Equal(t, test.completeness, completeness)
		})
	}
}

func TestLatencyProfileOf(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		stream   datastream.DetailedStreamVersion
		expected string
	}{
		"faster latency":  {stream: datastream.DetailedStreamVersion{EnableFasterLatency: boolPtr(true)}, expected: "FASTER_LATENCY"},
		"completeness":    {stream: datastream.DetailedStreamVersion{EnableCompleteness: boolPtr(true)}, expected: "COMPLETENESS"},
		"not reported":    {stream: datastream.DetailedStreamVersion{}, expected: ""},
		"both, as faster": {stream: datastream.DetailedStreamVersion{EnableFasterLatency: boolPtr(true), EnableCompleteness: boolPtr(true)}, expected: "FASTER_LATENCY"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.expected, latencyProfileOf(&test.stream))
		})
	}
}

func TestLatencyProfileForRead(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		logType  datastream.LogType
		state    string
		stream   datastream.DetailedStreamVersion
		expected string
		set      bool
	}{
		"reported profile":                    {logType: datastream.LogTypeCDN, stream: datastream.DetailedStreamVersion{EnableCompleteness: boolPtr(true)}, expected: "COMPLETENESS", set: true},
		"reported profile replaces the state": {logType: datastream.LogTypeCDN, state: "FASTER_LATENCY", stream: datastream.DetailedStreamVersion{EnableCompleteness: boolPtr(true)}, expected: "COMPLETENESS", set: true},
		"unreported profile keeps the state":  {logType: datastream.LogTypeCDN, state: "FASTER_LATENCY", expected: "FASTER_LATENCY", set: true},
		// a profile that is neither reported nor in the state isn't set, so it stays null.
		"unreported profile without a state": {logType: datastream.LogTypeCDN},
		// only CDN streams have a profile, whatever the API reports; a value in the state is cleared.
		"APPSEC stream with a reported profile": {logType: datastream.LogTypeAppSec, stream: datastream.DetailedStreamVersion{EnableFasterLatency: boolPtr(true)}},
		"EDGEWORKERS stream with a state":       {logType: datastream.LogTypeEdgeWorkers, state: "COMPLETENESS", expected: "", set: true},
		"ANSWERX stream":                        {logType: datastream.LogTypeAnswerX, stream: datastream.DetailedStreamVersion{EnableCompleteness: boolPtr(true)}},
		"EDNS stream":                           {logType: datastream.LogTypeEDNS, stream: datastream.DetailedStreamVersion{EnableFasterLatency: boolPtr(true)}},
		"GTM stream with a state":               {logType: datastream.LogTypeGTM, state: "FASTER_LATENCY", expected: "", set: true},
		"stream without a log type":             {logType: "", stream: datastream.DetailedStreamVersion{EnableFasterLatency: boolPtr(true)}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{"latency_profile": test.state})
			profile, set := latencyProfileForRead(d, test.logType, &test.stream)
			assert.Equal(t, test.expected, profile)
			assert.Equal(t, test.set, set)
		})
	}
}

func TestLatencyProfileForCreate(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		logType              datastream.LogType
		profile              string
		faster, completeness *bool
		withError            string
	}{
		"CDN with the faster latency profile": {logType: datastream.LogTypeCDN, profile: "FASTER_LATENCY", faster: boolPtr(true)},
		"CDN with the completeness profile":   {logType: datastream.LogTypeCDN, profile: "COMPLETENESS", completeness: boolPtr(true)},
		"CDN with a profile in lower case":    {logType: datastream.LogTypeCDN, profile: "completeness", completeness: boolPtr(true)},
		"CDN without a profile":               {logType: datastream.LogTypeCDN},
		"APPSEC without a profile":            {logType: datastream.LogTypeAppSec},
		"EDGEWORKERS without a profile":       {logType: datastream.LogTypeEdgeWorkers},
		"APPSEC with a profile":               {logType: datastream.LogTypeAppSec, profile: "FASTER_LATENCY", withError: "`latency_profile` is supported only for log_type \"CDN\", not \"APPSEC\""},
		"GTM with a profile":                  {logType: datastream.LogTypeGTM, profile: "COMPLETENESS", withError: "`latency_profile` is supported only for log_type \"CDN\", not \"GTM\""},
		"missing log type with a profile":     {logType: "", profile: "COMPLETENESS", withError: "`latency_profile` is supported only for log_type \"CDN\", not \"\""},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{"latency_profile": test.profile})
			faster, completeness, err := latencyProfileForCreate(d, test.logType)
			if test.withError != "" {
				require.EqualError(t, err, test.withError)
				assert.Nil(t, faster)
				assert.Nil(t, completeness)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.faster, faster)
			assert.Equal(t, test.completeness, completeness)
		})
	}
}

func TestSuppressLatencyProfileDiff(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		id, oldValue, newValue string
		suppressed             bool
	}{
		"same value":                                 {id: "1", oldValue: "COMPLETENESS", newValue: "COMPLETENESS", suppressed: true},
		"other case":                                 {id: "1", oldValue: "COMPLETENESS", newValue: "completeness", suppressed: true},
		"other profile":                              {id: "1", oldValue: "COMPLETENESS", newValue: "FASTER_LATENCY"},
		"profile of a new stream":                    {oldValue: "", newValue: "FASTER_LATENCY"},
		"profile that the API doesn't report":        {id: "1", oldValue: "", newValue: "FASTER_LATENCY", suppressed: true},
		"profile removed from the configuration":     {id: "1", oldValue: "FASTER_LATENCY", newValue: ""},
		"new stream without a profile in the config": {oldValue: "", newValue: "", suppressed: true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{})
			d.SetId(test.id)
			assert.Equal(t, test.suppressed, suppressLatencyProfileDiff("latency_profile", test.oldValue, test.newValue, d))
		})
	}
}

// latencyProfileV3Config returns the configuration of a CDN stream without Delivery Manager support, with the extra
// arguments in extra.
func latencyProfileV3Config(name, extra string) string {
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
  stream_name    = %q
  %s
  delivery_configuration {
    format = "JSON"
    frequency {
      interval_in_secs = 30
    }
    upload_file_prefix = "ak"
    upload_file_suffix = "ds"
  }
  s3_connector {
    access_key        = "key"
    bucket            = "bucket"
    display_name      = "connector"
    path              = "path"
    region            = "region"
    secret_access_key = "secret"
  }
}
`, name, extra)
}

func latencyProfileV3StreamConfiguration(name string) datastream.StreamConfiguration {
	return datastream.StreamConfiguration{
		ContractID: "test_contract",
		GroupID:    1337,
		DeliveryConfiguration: datastream.DeliveryConfiguration{
			Format:           datastream.FormatTypeJson,
			Frequency:        datastream.Frequency{IntervalInSeconds: datastream.IntervalInSeconds30},
			UploadFilePrefix: "ak",
			UploadFileSuffix: "ds",
		},
		Destination: datastream.AbstractConnector(&datastream.S3Connector{
			AccessKey: "key", Bucket: "bucket", DisplayName: "connector", Path: "path", Region: "region", SecretAccessKey: "secret",
		}),
		DatasetFields: []datastream.DatasetFieldID{{DatasetFieldID: 1001}},
		Properties:    []datastream.PropertyID{{PropertyID: 1}},
		StreamName:    name,
	}
}

func latencyProfileV3Stream(id int64, name string) *datastream.DetailedStreamVersion {
	return &datastream.DetailedStreamVersion{
		StreamID: id, StreamVersion: 1, LatestVersion: 1, StreamName: name, StreamStatus: datastream.StreamStatusInactive,
		ContractID: "test_contract", GroupID: 1337, ProductID: "Download_Delivery",
		Properties:    []datastream.Property{{PropertyID: 1, PropertyName: "property_1"}},
		DatasetFields: []datastream.DataSetField{{DatasetFieldID: 1001}},
		Destination: datastream.Destination{
			Bucket: "bucket", DestinationType: datastream.DestinationTypeS3, DisplayName: "connector", Path: "path", Region: "region",
		},
		DeliveryConfiguration: latencyProfileV3StreamConfiguration(name).DeliveryConfiguration,
	}
}

// TestResourceStreamV3LatencyProfile checks the latency profile of a stream without Delivery Manager support through
// its lifecycle: the profile is sent on create and stored in any case, an update doesn't send it, a profile changed
// outside Terraform is drift, and a new profile replaces the stream.
func TestResourceStreamV3LatencyProfile(t *testing.T) {
	t.Parallel()

	client := edgegrid.NewTestClient()
	v3 := client.DataStream

	first := latencyProfileV3Stream(101, "latency")
	first.EnableFasterLatency = boolPtr(true)
	second := latencyProfileV3Stream(102, "latency_renamed")
	second.EnableCompleteness = boolPtr(true)

	// create with the faster latency profile.
	created := latencyProfileV3StreamConfiguration("latency")
	created.EnableFasterLatency = boolPtr(true)
	v3.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{StreamConfiguration: created, LogType: datastream.LogTypeCDN}).
		Return(first, nil).Once()
	v3.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 101, LogType: datastream.LogTypeCDN}).Return(first, nil).Times(11)

	// update: renaming the stream doesn't send its latency profile. An update doesn't send the group of the stream.
	updated := latencyProfileV3StreamConfiguration("latency_renamed")
	updated.GroupID = 0
	updated.NotificationEmails = []string{}
	v3.On("UpdateStream", testutils.MockContext, datastream.UpdateStreamRequest{
		StreamID: 101, StreamConfiguration: updated, LogType: datastream.LogTypeCDN,
	}).Run(func(mock.Arguments) {
		first.StreamName = "latency_renamed"
	}).Return(first, nil).Once()

	// replace: a new latency profile deletes the stream and creates it again with the new profile.
	v3.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: 101, LogType: datastream.LogTypeCDN}).Return(nil).Once()
	replaced := latencyProfileV3StreamConfiguration("latency_renamed")
	replaced.EnableCompleteness = boolPtr(true)
	v3.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{StreamConfiguration: replaced, LogType: datastream.LogTypeCDN}).
		Return(second, nil).Once()
	v3.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 102, LogType: datastream.LogTypeCDN}).Return(second, nil).Times(4)
	v3.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: 102, LogType: datastream.LogTypeCDN}).Return(nil).Once()

	checker := test.NewStateChecker("akamai_datastream.s")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: latencyProfileV3Config("latency", `latency_profile = "FASTER_LATENCY"`),
				Check:  checker.CheckEqual("id", "101").CheckEqual("latency_profile", "FASTER_LATENCY").Build(),
			},
			{
				// the value is case-insensitive.
				Config:   latencyProfileV3Config("latency", `latency_profile = "faster_latency"`),
				PlanOnly: true,
			},
			{
				// omitting the profile keeps the profile of the stream.
				Config:   latencyProfileV3Config("latency", ""),
				PlanOnly: true,
			},
			{
				// a profile changed outside Terraform is drift, which only a replacement can correct.
				PreConfig: func() {
					first.EnableFasterLatency, first.EnableCompleteness = boolPtr(false), boolPtr(true)
				},
				Config:             latencyProfileV3Config("latency", `latency_profile = "FASTER_LATENCY"`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("akamai_datastream.s", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
			},
			{
				PreConfig: func() {
					first.EnableFasterLatency, first.EnableCompleteness = boolPtr(true), boolPtr(false)
				},
				Config: latencyProfileV3Config("latency_renamed", `latency_profile = "FASTER_LATENCY"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("akamai_datastream.s", plancheck.ResourceActionUpdate)},
				},
				Check: checker.CheckEqual("id", "101").CheckEqual("stream_name", "latency_renamed").Build(),
			},
			{
				Config: latencyProfileV3Config("latency_renamed", `latency_profile = "COMPLETENESS"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("akamai_datastream.s", plancheck.ResourceActionDestroyBeforeCreate)},
				},
				Check: checker.CheckEqual("id", "102").CheckEqual("latency_profile", "COMPLETENESS").Build(),
			},
			{
				Config:   latencyProfileV3Config("latency_renamed", `latency_profile = "COMPLETENESS"`),
				PlanOnly: true,
			},
		},
	})

	v3.AssertExpectations(t)
}

// TestResourceStreamLatencyProfileNotReported checks the streams whose latency profile the API doesn't report: the
// configured profile is kept in the state, and a profile configured for an existing stream doesn't replace it.
func TestResourceStreamLatencyProfileNotReported(t *testing.T) {
	t.Parallel()

	t.Run("configured profile is kept", func(t *testing.T) {
		t.Parallel()
		client := edgegrid.NewTestClient()
		created := latencyProfileV3StreamConfiguration("latency")
		created.EnableCompleteness = boolPtr(true)
		stream := latencyProfileV3Stream(101, "latency")
		client.DataStream.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{StreamConfiguration: created, LogType: datastream.LogTypeCDN}).
			Return(stream, nil).Once()
		client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 101, LogType: datastream.LogTypeCDN}).Return(stream, nil).Times(4)
		client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: 101, LogType: datastream.LogTypeCDN}).Return(nil).Once()

		config := latencyProfileV3Config("latency", `latency_profile = "COMPLETENESS"`)
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{
				{
					Config: config,
					Check:  test.NewStateChecker("akamai_datastream.s").CheckEqual("latency_profile", "COMPLETENESS").Build(),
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
		client.DataStream.AssertExpectations(t)
	})

	t.Run("profile added to an existing stream", func(t *testing.T) {
		t.Parallel()
		client := edgegrid.NewTestClient()
		stream := latencyProfileV3Stream(101, "latency")
		client.DataStream.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{
			StreamConfiguration: latencyProfileV3StreamConfiguration("latency"), LogType: datastream.LogTypeCDN,
		}).Return(stream, nil).Once()
		client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 101, LogType: datastream.LogTypeCDN}).Return(stream, nil).Times(4)
		client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: 101, LogType: datastream.LogTypeCDN}).Return(nil).Once()

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
			Steps: []resource.TestStep{
				{
					Config: latencyProfileV3Config("latency", ""),
					Check:  test.NewStateChecker("akamai_datastream.s").CheckMissing("latency_profile").Build(),
				},
				{
					Config:   latencyProfileV3Config("latency", `latency_profile = "FASTER_LATENCY"`),
					PlanOnly: true,
				},
			},
		})
		client.DataStream.AssertExpectations(t)
	})
}

// TestResourceStreamV4LatencyProfile checks the latency profile of a stream with Delivery Manager support: the profile
// is sent on create, read from the stream, and not sent by an update.
func TestResourceStreamV4LatencyProfile(t *testing.T) {
	t.Parallel()

	client := edgegrid.NewTestClient()
	v4Client := client.DataStreamV4
	connector := &datastream.S3Connector{AccessKey: "access_key", Bucket: "bucket", DisplayName: "destination", Path: "path", Region: "region", SecretAccessKey: "secret_access_key"}
	delivery := &v4.DeliveryConfiguration{Format: v4.DeliveryFormatJSON, UploadIntervalSeconds: 30, UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")}
	emails := []string{"one@example.com", "two@example.com"}
	objects := []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 1}}
	apiObjects := []v4.StreamObjectDetails{{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1), IntegrationType: stringPtr("DS_MANAGED")}}
	fields := []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}
	current := &v4.GetStreamResponse{
		ID: 123, Name: "lowercase_log_type", StreamType: "cdn", Status: stringPtr("inactive"),
		SamplingPercentage: int64Ptr(50), CollectMidgress: boolPtr(false), NotificationEmails: emails, Fields: fields,
		Destination: &v4.StreamDestinationDetails{Details: map[string]any{
			"destinationType": string(datastream.DestinationTypeS3), "displayName": "destination", "bucket": "bucket", "region": "region", "path": "path",
		}},
		Delivery:            &v4.DeliveryDetails{Format: stringPtr("json"), UploadIntervalSeconds: int64Ptr(30), UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")},
		Objects:             apiObjects,
		EnableFasterLatency: boolPtr(true),
		EnableCompleteness:  boolPtr(false),
	}

	// create with the faster latency profile.
	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).Return(&v4.ListFieldsResponse{Fields: fields}, nil).Times(2)
	v4Client.On("CreateStream", testutils.MockContext, v4.CreateStreamRequest{Body: v4.CreateStreamBody{
		StreamType: v4.StreamTypeCDN, Name: "lowercase_log_type", SamplingPercentage: 50, NotificationEmails: emails,
		Fields: map[string][]int64{"general": {1001, 1002}}, Destination: mustV3Destination(connector), Delivery: delivery,
		EnableFasterLatency: boolPtr(true), CollectMidgress: boolPtr(false), Objects: objects,
	}}).Return(&v4.CreateStreamResponse{ID: 123, Name: "lowercase_log_type", StreamType: "cdn", Objects: apiObjects}, nil).Once()
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(current, nil).Times(9)

	// update: renaming the stream doesn't send its latency profile.
	v4Client.On("ReplaceStream", testutils.MockContext, v4.ReplaceStreamRequest{StreamID: 123, Body: v4.ReplaceStreamBody{
		StreamType: v4.StreamTypeCDN, Name: "latency_renamed", SamplingPercentage: 50, NotificationEmails: emails,
		Fields: map[string][]int64{"general": {1001, 1002}}, Destination: mustV3Destination(connector), Delivery: delivery,
		CollectMidgress: boolPtr(false), Objects: objects,
	}}).Run(func(mock.Arguments) {
		current.Name = "latency_renamed"
	}).Return(&v4.ReplaceStreamResponse{ID: 123, Name: "latency_renamed", StreamType: "cdn", Objects: apiObjects}, nil).Once()

	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	config := strings.Replace(testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/lowercase_log_type.tf"),
		"  stream_name         =", "  latency_profile     = \"FASTER_LATENCY\"\n  stream_name         =", 1)
	renamed := strings.Replace(config, `"lowercase_log_type"`, `"latency_renamed"`, 1)
	checker := test.NewStateChecker("akamai_datastream.s")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  checker.CheckEqual("delivery_manager_support", "true").CheckEqual("latency_profile", "FASTER_LATENCY").Build(),
			},
			{
				Config:   config,
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				Config: renamed,
				Check:  checker.CheckEqual("stream_name", "latency_renamed").Build(),
			},
		},
	})

	v4Client.AssertExpectations(t)
}

// TestResourceStreamLatencyProfileValidation checks the values and log types that `latency_profile` rejects while the
// configuration is validated, without an API call.
func TestResourceStreamLatencyProfileValidation(t *testing.T) {
	t.Parallel()

	withLogType := func(logType, profile string) string {
		return latencyProfileV3Config("latency", fmt.Sprintf("log_type = %q\n  latency_profile = %q", logType, profile))
	}
	tests := map[string]struct {
		config    string
		withError string
	}{
		"unknown value": {
			config:    latencyProfileV3Config("latency", `latency_profile = "FASTEST"`),
			withError: `expected latency_profile to be one of ["FASTER_LATENCY" "COMPLETENESS"], got FASTEST`,
		},
		"empty value": {
			config:    latencyProfileV3Config("latency", `latency_profile = ""`),
			withError: `expected latency_profile to be one of ["FASTER_LATENCY" "COMPLETENESS"], got `,
		},
		"APPSEC":               {config: withLogType("APPSEC", "FASTER_LATENCY"), withError: "`latency_profile` is supported only for log_type \"CDN\", not \"APPSEC\""},
		"ANSWERX":              {config: withLogType("ANSWERX", "COMPLETENESS"), withError: "`latency_profile` is supported only for log_type \"CDN\", not \"ANSWERX\""},
		"EDGEWORKERS":          {config: withLogType("EDGEWORKERS", "FASTER_LATENCY"), withError: "`latency_profile` is supported only for log_type \"CDN\", not \"EDGEWORKERS\""},
		"EDNS":                 {config: withLogType("EDNS", "COMPLETENESS"), withError: "`latency_profile` is supported only for log_type \"CDN\", not \"EDNS\""},
		"GTM":                  {config: withLogType("GTM", "FASTER_LATENCY"), withError: "`latency_profile` is supported only for log_type \"CDN\", not \"GTM\""},
		"APPSEC in lower case": {config: withLogType("appsec", "FASTER_LATENCY"), withError: "`latency_profile` is supported only for log_type \"CDN\", not \"APPSEC\""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps: []resource.TestStep{{
					Config:      tc.config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(regexp.QuoteMeta(tc.withError)),
				}},
			})
			client.DataStream.AssertExpectations(t)
			client.DataStreamV4.AssertExpectations(t)
		})
	}
}

// TestResourceStreamLatencyProfileAcceptedForCDN checks the configurations of a CDN stream that `latency_profile`
// accepts while planning, without an API call: the default log type, `CDN` in any case, either profile in any case, and
// with or without Delivery Manager support.
func TestResourceStreamLatencyProfileAcceptedForCDN(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"default log type":              latencyProfileV3Config("latency", `latency_profile = "FASTER_LATENCY"`),
		"CDN log type":                  latencyProfileV3Config("latency", "log_type = \"CDN\"\n  latency_profile = \"COMPLETENESS\""),
		"cdn log type in lower case":    latencyProfileV3Config("latency", "log_type = \"cdn\"\n  latency_profile = \"FASTER_LATENCY\""),
		"profile in lower case":         latencyProfileV3Config("latency", `latency_profile = "completeness"`),
		"no profile":                    latencyProfileV3Config("latency", ""),
		"with Delivery Manager support": strings.Replace(testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/lowercase_log_type.tf"), "  stream_name         =", "  latency_profile     = \"COMPLETENESS\"\n  stream_name         =", 1),
	}
	for name, config := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps:                    []resource.TestStep{{Config: config, PlanOnly: true, ExpectNonEmptyPlan: true}},
			})
			client.DataStream.AssertExpectations(t)
			client.DataStreamV4.AssertExpectations(t)
		})
	}
}

// TestResourceStreamLatencyProfileValidationIsDeferredForUnknownValues checks that the plan doesn't reject a profile
// or a log type that comes from another resource, which is unknown while planning. The create checks them again.
func TestResourceStreamLatencyProfileValidationIsDeferredForUnknownValues(t *testing.T) {
	t.Parallel()

	fixture := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/v4_unknown_environments.tf")
	target := "  delivery_manager_support = true\n  active                   = false\n  environments             = [length(akamai_datastream.source.created_by)]\n"
	require.Contains(t, fixture, target)
	tests := map[string]string{
		"unknown log type": "  log_type        = length(akamai_datastream.source.created_by) > 0 ? \"CDN\" : \"APPSEC\"\n  latency_profile = \"FASTER_LATENCY\"\n",

		"unknown profile for CDN": "  latency_profile = length(akamai_datastream.source.created_by) > 0 ? \"FASTER_LATENCY\" : \"COMPLETENESS\"\n",
	}
	// an APPSEC stream with a profile from another resource: the plan can't tell the profile, so it doesn't reject it.
	appsec := strings.Replace(fixture, target, "  active          = false\n  log_type        = \"APPSEC\"\n  contract_id     = \"test_contract\"\n  group_id        = 1337\n"+
		"  app_sec_configs = [1]\n  latency_profile = length(akamai_datastream.source.created_by) > 0 ? \"FASTER_LATENCY\" : \"COMPLETENESS\"\n", 1)
	i := strings.LastIndex(appsec, "  dataset_fields = [\n    1001\n  ]\n")
	require.Positive(t, i)
	appsec = appsec[:i] + appsec[i+len("  dataset_fields = [\n    1001\n  ]\n"):]
	configs := map[string]string{"unknown profile for APPSEC": appsec}
	for name, replacement := range tests {
		configs[name] = strings.Replace(fixture, target, "  active     = false\n  properties = [1]\n"+replacement, 1)
	}
	for name, config := range configs {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
				Steps:                    []resource.TestStep{{Config: config, PlanOnly: true, ExpectNonEmptyPlan: true}},
			})
			client.DataStream.AssertExpectations(t)
			client.DataStreamV4.AssertExpectations(t)
		})
	}
}

// TestResourceStreamLatencyProfileNotAppliedToOtherLogTypes checks that an APPSEC stream, which has no latency profile,
// is created without the flags and keeps an empty profile even when the API reports one.
func TestResourceStreamLatencyProfileNotAppliedToOtherLogTypes(t *testing.T) {
	t.Parallel()

	client := edgegrid.NewTestClient()
	stream := latencyProfileV3Stream(101, "latency")
	stream.DatasetFields, stream.Properties = nil, nil
	stream.AppSecConfigs = []datastream.AppSecConfig{{AppSecID: 1}}
	stream.EnableFasterLatency = boolPtr(true)
	// create: an APPSEC stream is created without the latency profile flags.
	created := latencyProfileV3StreamConfiguration("latency")
	created.DatasetFields, created.Properties = []datastream.DatasetFieldID{}, nil
	created.AppSecConfigs = []datastream.AppSecConfigID{{AppSecID: 1}}
	client.DataStream.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{StreamConfiguration: created, LogType: datastream.LogTypeAppSec}).
		Return(stream, nil).Once()
	client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 101, LogType: datastream.LogTypeAppSec}).Return(stream, nil).Times(4)
	client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: 101, LogType: datastream.LogTypeAppSec}).Return(nil).Once()

	config := strings.Replace(latencyProfileV3Config("latency", "log_type = \"APPSEC\""),
		"  properties     = [1]\n  dataset_fields = [1001]\n", "  app_sec_configs = [1]\n", 1)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  test.NewStateChecker("akamai_datastream.s").CheckEqual("log_type", "APPSEC").CheckMissing("latency_profile").Build(),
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
	client.DataStream.AssertExpectations(t)
}

// TestResourceStreamLatencyProfileOnReplacement checks that a stream whose profile the API doesn't report, and that is
// replaced for another reason, here a taint, is created again with the configured profile.
func TestResourceStreamLatencyProfileOnReplacement(t *testing.T) {
	t.Parallel()

	client := edgegrid.NewTestClient()
	first := latencyProfileV3Stream(101, "latency")
	second := latencyProfileV3Stream(102, "latency")
	client.DataStream.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{
		StreamConfiguration: latencyProfileV3StreamConfiguration("latency"), LogType: datastream.LogTypeCDN,
	}).Return(first, nil).Once()
	client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 101, LogType: datastream.LogTypeCDN}).Return(first, nil).Times(5)
	client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: 101, LogType: datastream.LogTypeCDN}).Return(nil).Once()
	replaced := latencyProfileV3StreamConfiguration("latency")
	replaced.EnableFasterLatency = boolPtr(true)
	client.DataStream.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{StreamConfiguration: replaced, LogType: datastream.LogTypeCDN}).
		Return(second, nil).Once()
	client.DataStream.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 102, LogType: datastream.LogTypeCDN}).Return(second, nil).Times(3)
	client.DataStream.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: 102, LogType: datastream.LogTypeCDN}).Return(nil).Once()

	withProfile := latencyProfileV3Config("latency", `latency_profile = "FASTER_LATENCY"`)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: latencyProfileV3Config("latency", ""),
				Check:  test.NewStateChecker("akamai_datastream.s").CheckEqual("id", "101").CheckMissing("latency_profile").Build(),
			},
			{
				// the profile that the API doesn't report doesn't replace the stream by itself.
				Config:   withProfile,
				PlanOnly: true,
			},
			{
				Config: withProfile,
				Taint:  []string{"akamai_datastream.s"},
				Check:  test.NewStateChecker("akamai_datastream.s").CheckEqual("id", "102").CheckEqual("latency_profile", "FASTER_LATENCY").Build(),
			},
		},
	})
	client.DataStream.AssertExpectations(t)
}
