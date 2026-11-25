package datastream

import (
	"fmt"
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

func TestGetConfigDelimiter(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		format, delimiter string
		expected          *datastream.DelimiterType
	}{
		"STRUCTURED with TAB":   {format: "STRUCTURED", delimiter: "TAB", expected: datastream.DelimiterTypePtr(datastream.DelimiterTypeTab)},
		"STRUCTURED with SPACE": {format: "STRUCTURED", delimiter: "SPACE", expected: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace)},
		// the provider passes the value as configured; the API client validates it.
		"STRUCTURED with tab in lower case": {format: "STRUCTURED", delimiter: "tab", expected: datastream.DelimiterTypePtr("tab")},
		"JSON without a delimiter":          {format: "JSON"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{
				"delivery_configuration": []any{map[string]any{
					"format": tc.format, "field_delimiter": tc.delimiter,
					"frequency": []any{map[string]any{"interval_in_secs": 30}},
				}},
			})
			config, err := GetConfig(d.Get("delivery_configuration").(*schema.Set))
			require.NoError(t, err)
			assert.Equal(t, tc.expected, config.Delimiter)
		})
	}
}

func TestConfigToSetDelimiter(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		delimiter *datastream.DelimiterType
		expected  string
	}{
		"TAB":          {delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeTab), expected: "TAB"},
		"SPACE":        {delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace), expected: "SPACE"},
		"no delimiter": {expected: ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			set := ConfigToSet(datastream.DeliveryConfiguration{Format: datastream.FormatTypeStructured, Delimiter: tc.delimiter})
			require.Len(t, set, 1)
			assert.Equal(t, tc.expected, set[0]["field_delimiter"])
		})
	}
}

// TestDeliveryConfigurationToV4Delimiter checks that the V3 delimiter names are sent to the V4 API in lower case.
func TestDeliveryConfigurationToV4Delimiter(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		delimiter *datastream.DelimiterType
		expected  v4.FieldDelimiter
	}{
		"TAB":          {delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeTab), expected: v4.FieldDelimiterTab},
		"SPACE":        {delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace), expected: v4.FieldDelimiterSpace},
		"no delimiter": {expected: ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			delivery := deliveryConfigurationToV4(datastream.DeliveryConfiguration{
				Format: datastream.FormatTypeStructured, Delimiter: tc.delimiter, Frequency: datastream.Frequency{IntervalInSeconds: 30},
			}, true)
			assert.Equal(t, tc.expected, delivery.FieldDelimiter)
			assert.Equal(t, v4.DeliveryFormatStructured, delivery.Format)
		})
	}
}

// TestV4StreamDelimiterRead checks that the delimiter that the V4 API returns in lower case is read as the V3 name.
func TestV4StreamDelimiterRead(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		delimiter *string
		expected  *datastream.DelimiterType
	}{
		"tab":          {delimiter: stringPtr("tab"), expected: datastream.DelimiterTypePtr(datastream.DelimiterTypeTab)},
		"TAB":          {delimiter: stringPtr("TAB"), expected: datastream.DelimiterTypePtr(datastream.DelimiterTypeTab)},
		"space":        {delimiter: stringPtr("space"), expected: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace)},
		"no delimiter": {},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := v4StreamToDetailedStreamVersion(v4.Stream{
				ID: 1, Name: "s", StreamType: "cdn",
				Delivery: &v4.DeliveryDetails{Format: stringPtr("structured"), FieldDelimiter: tc.delimiter, UploadIntervalSeconds: int64Ptr(30)},
			})
			require.NoError(t, err)
			assert.Equal(t, tc.expected, got.DeliveryConfiguration.Delimiter)
		})
	}
}

// delimiterV3Config returns the configuration of a STRUCTURED CDN stream without Delivery Manager support.
func delimiterV3Config(name, delimiter string) string {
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
  delivery_configuration {
    format          = "STRUCTURED"
    field_delimiter = %q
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
`, name, delimiter)
}

func delimiterV3StreamConfiguration(name string, delimiter datastream.DelimiterType, create bool) datastream.StreamConfiguration {
	config := latencyProfileV3StreamConfiguration(name)
	config.DeliveryConfiguration.Format = datastream.FormatTypeStructured
	config.DeliveryConfiguration.Delimiter = datastream.DelimiterTypePtr(delimiter)
	if !create {
		// an update doesn't send the group of the stream.
		config.GroupID = 0
		config.NotificationEmails = []string{}
	}
	return config
}

// TestResourceStreamV3DelimiterTab checks the TAB delimiter of a STRUCTURED stream without Delivery Manager support:
// it's sent on create and stored, kept by an unrelated update, and changed to SPACE and back in place.
func TestResourceStreamV3DelimiterTab(t *testing.T) {
	t.Parallel()

	client := edgegrid.NewTestClient()
	v3 := client.DataStream
	stream := latencyProfileV3Stream(101, "delimiter")
	stream.DeliveryConfiguration = delimiterV3StreamConfiguration("delimiter", datastream.DelimiterTypeTab, true).DeliveryConfiguration

	// create.
	v3.On("CreateStream", testutils.MockContext, datastream.CreateStreamRequest{
		StreamConfiguration: delimiterV3StreamConfiguration("delimiter", datastream.DelimiterTypeTab, true), LogType: datastream.LogTypeCDN,
	}).Return(stream, nil).Once()
	// read after the create, the refresh of the plan, and before the updates and the delete.
	v3.On("GetStream", testutils.MockContext, datastream.GetStreamRequest{StreamID: 101, LogType: datastream.LogTypeCDN}).Return(stream, nil).Times(16)

	// update: renaming the stream sends TAB again.
	v3.On("UpdateStream", testutils.MockContext, datastream.UpdateStreamRequest{
		StreamID: 101, StreamConfiguration: delimiterV3StreamConfiguration("delimiter_renamed", datastream.DelimiterTypeTab, false), LogType: datastream.LogTypeCDN,
	}).Run(func(mock.Arguments) {
		stream.StreamName = "delimiter_renamed"
	}).Return(stream, nil).Once()

	// update: TAB to SPACE, in place.
	v3.On("UpdateStream", testutils.MockContext, datastream.UpdateStreamRequest{
		StreamID: 101, StreamConfiguration: delimiterV3StreamConfiguration("delimiter_renamed", datastream.DelimiterTypeSpace, false), LogType: datastream.LogTypeCDN,
	}).Run(func(mock.Arguments) {
		stream.DeliveryConfiguration.Delimiter = datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace)
	}).Return(stream, nil).Once()

	// update: SPACE back to TAB, in place.
	v3.On("UpdateStream", testutils.MockContext, datastream.UpdateStreamRequest{
		StreamID: 101, StreamConfiguration: delimiterV3StreamConfiguration("delimiter_renamed", datastream.DelimiterTypeTab, false), LogType: datastream.LogTypeCDN,
	}).Run(func(mock.Arguments) {
		stream.DeliveryConfiguration.Delimiter = datastream.DelimiterTypePtr(datastream.DelimiterTypeTab)
	}).Return(stream, nil).Once()

	// delete.
	v3.On("DeleteStream", testutils.MockContext, datastream.DeleteStreamRequest{StreamID: 101, LogType: datastream.LogTypeCDN}).Return(nil).Once()

	checker := test.NewStateChecker("akamai_datastream.s").CheckEqual("id", "101").CheckEqual("delivery_configuration.0.format", "STRUCTURED")
	inPlace := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction("akamai_datastream.s", plancheck.ResourceActionUpdate)},
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: delimiterV3Config("delimiter", "TAB"),
				Check:  checker.CheckEqual("delivery_configuration.0.field_delimiter", "TAB").Build(),
			},
			{
				Config:   delimiterV3Config("delimiter", "TAB"),
				PlanOnly: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				Config:           delimiterV3Config("delimiter_renamed", "TAB"),
				ConfigPlanChecks: inPlace,
				Check:            checker.CheckEqual("stream_name", "delimiter_renamed").CheckEqual("delivery_configuration.0.field_delimiter", "TAB").Build(),
			},
			{
				Config:           delimiterV3Config("delimiter_renamed", "SPACE"),
				ConfigPlanChecks: inPlace,
				Check:            checker.CheckEqual("delivery_configuration.0.field_delimiter", "SPACE").Build(),
			},
			{
				Config:           delimiterV3Config("delimiter_renamed", "TAB"),
				ConfigPlanChecks: inPlace,
				Check:            checker.CheckEqual("delivery_configuration.0.field_delimiter", "TAB").Build(),
			},
		},
	})

	v3.AssertExpectations(t)
}

// TestResourceStreamV4DelimiterTab checks the TAB delimiter of a STRUCTURED stream with Delivery Manager support: it's
// sent to the V4 API as `tab`, and the `tab` that the API returns is stored as TAB, so the next plan is empty.
func TestResourceStreamV4DelimiterTab(t *testing.T) {
	t.Parallel()

	client := edgegrid.NewTestClient()
	v4Client := client.DataStreamV4
	connector := &datastream.S3Connector{AccessKey: "access_key", Bucket: "bucket", DisplayName: "destination", Path: "path", Region: "region", SecretAccessKey: "secret_access_key"}
	emails := []string{"one@example.com", "two@example.com"}
	fields := []v4.Field{{ID: 1001, Group: stringPtr("general")}, {ID: 1002, Group: stringPtr("general")}}
	apiObjects := []v4.StreamObjectDetails{{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(1), IntegrationType: stringPtr("DS_MANAGED")}}
	current := &v4.GetStreamResponse{
		ID: 123, Name: "lowercase_log_type", StreamType: "cdn", Status: stringPtr("inactive"),
		SamplingPercentage: int64Ptr(50), CollectMidgress: boolPtr(false), NotificationEmails: emails, Fields: fields,
		Destination: &v4.StreamDestinationDetails{Details: map[string]any{
			"destinationType": string(datastream.DestinationTypeS3), "displayName": "destination", "bucket": "bucket", "region": "region", "path": "path",
		}},
		Delivery: &v4.DeliveryDetails{Format: stringPtr("structured"), FieldDelimiter: stringPtr("tab"), UploadIntervalSeconds: int64Ptr(30),
			UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")},
		Objects: apiObjects,
	}

	// create.
	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).Return(&v4.ListFieldsResponse{Fields: fields}, nil).Once()
	v4Client.On("CreateStream", testutils.MockContext, v4.CreateStreamRequest{Body: v4.CreateStreamBody{
		StreamType: v4.StreamTypeCDN, Name: "lowercase_log_type", SamplingPercentage: 50, NotificationEmails: emails,
		Fields: map[string][]int64{"general": {1001, 1002}}, Destination: mustV3Destination(connector),
		Delivery: &v4.DeliveryConfiguration{Format: v4.DeliveryFormatStructured, FieldDelimiter: v4.FieldDelimiterTab, UploadIntervalSeconds: 30,
			UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr("suffix")},
		CollectMidgress: boolPtr(false), Objects: []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 1}},
	}}).Return(&v4.CreateStreamResponse{ID: 123, Name: "lowercase_log_type", StreamType: "cdn", Objects: apiObjects}, nil).Once()
	// read after the create, during the refresh of the plan, and before the delete.
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).Return(current, nil).Times(4)
	// delete.
	v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).Return(nil).Once()

	config := testutils.LoadFixtureString(t, "testdata/TestResourceStream/delivery_manager/lowercase_log_type.tf")
	config = replaceOnce(t, config, "    format = \"JSON\"\n", "    format          = \"STRUCTURED\"\n    field_delimiter = \"TAB\"\n")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, newSubproviderWithConfig(testSubproviderConfig())),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: test.NewStateChecker("akamai_datastream.s").
					CheckEqual("delivery_manager_support", "true").
					CheckEqual("delivery_configuration.0.format", "STRUCTURED").
					CheckEqual("delivery_configuration.0.field_delimiter", "TAB").Build(),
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
	client.DataStream.AssertExpectations(t)
}

// replaceOnce replaces the single occurrence of old in s, and fails the test when there isn't exactly one.
func replaceOnce(t *testing.T, s, old, replacement string) string {
	t.Helper()
	require.Equal(t, 1, strings.Count(s, old), "expected one %q", old)
	return strings.Replace(s, old, replacement, 1)
}
