package datastream

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	v4 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream/v4"
	sdkedgegrid "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/edgegrid"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/session"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newSet(items ...interface{}) *schema.Set {
	hashFunc := func(interface{}) int { return 4 } // works only for one element in set
	return schema.NewSet(hashFunc, items)
}

func TestGetConfig(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		configElements   *schema.Set
		expectedErrorMsg string
		expectedResult   datastream.DeliveryConfiguration
	}{
		"empty set": {
			configElements:   newSet(),
			expectedErrorMsg: "missing delivery configuration",
		},
		"invalid config type": {
			configElements:   newSet(1),
			expectedErrorMsg: "invalid structure",
		},
		"missing frequency": {
			configElements: newSet(
				map[string]interface{}{
					"field_delimiter":    "SPACE",
					"format":             "STRUCTURED",
					"upload_file_prefix": "pre",
					"upload_file_suffix": "suf",
				}),
			expectedErrorMsg: "missing frequency",
		},
		"proper config": {
			configElements: newSet(
				map[string]interface{}{
					"field_delimiter": "SPACE",
					"format":          "STRUCTURED",
					"frequency": newSet(
						map[string]interface{}{
							"interval_in_secs": 30,
						},
					),
					"upload_file_prefix": "pre",
					"upload_file_suffix": "suf",
				},
			),
			expectedResult: datastream.DeliveryConfiguration{
				Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
				Format:    datastream.FormatTypeStructured,
				Frequency: datastream.Frequency{
					IntervalInSeconds: datastream.IntervalInSeconds30,
				},
				UploadFilePrefix: "pre",
				UploadFileSuffix: "suf",
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			configStruct, err := GetConfig(test.configElements)
			if test.expectedErrorMsg != "" {
				assert.Contains(t, err.Error(), test.expectedErrorMsg)
			} else {
				require.NoError(t, err)
				assert.Equal(t, &test.expectedResult, configStruct)
			}
		})
	}
}

func TestConfigToSet(t *testing.T) {
	t.Parallel()

	config := datastream.DeliveryConfiguration{
		Delimiter: datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
		Format:    datastream.FormatTypeStructured,
		Frequency: datastream.Frequency{
			IntervalInSeconds: datastream.IntervalInSeconds30,
		},
		UploadFilePrefix: "pre",
		UploadFileSuffix: "suf",
	}
	expected := []map[string]interface{}{
		{
			"field_delimiter": "SPACE",
			"format":          "STRUCTURED",
			"frequency": []map[string]interface{}{
				{
					"interval_in_secs": 30,
				},
			},
			"upload_file_prefix": "pre",
			"upload_file_suffix": "suf",
		},
	}

	configSet := ConfigToSet(config)
	assert.Equal(t, expected, configSet)
}

func testResourceDataWithDeliveryConfig(t *testing.T, prefix, suffix string) *schema.ResourceData {
	t.Helper()

	d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]interface{}{
		"active":      true,
		"stream_name": "test_stream",
	})

	if err := d.Set("delivery_configuration", newSet(map[string]interface{}{
		"field_delimiter":    "SPACE",
		"format":             "STRUCTURED",
		"upload_file_prefix": prefix,
		"upload_file_suffix": suffix,
		"frequency": newSet(map[string]interface{}{
			"interval_in_secs": 30,
		}),
	})); err != nil {
		t.Fatalf("setting delivery_configuration: %v", err)
	}

	return d
}

func TestResolveUploadFilePrefixSuffixForRead(t *testing.T) {
	t.Parallel()

	d := testResourceDataWithDeliveryConfig(t, "pre", "suf")

	t.Run("prefers API values when present", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "api-pre", resolveUploadFilePrefixForRead("api-pre", d))
		assert.Equal(t, "api-suf", resolveUploadFileSuffixForRead("api-suf", d))
	})

	t.Run("preserves configured values when API omits prefix and suffix", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, "pre", resolveUploadFilePrefixForRead("", d))
		assert.Equal(t, "suf", resolveUploadFileSuffixForRead("", d))
	})

	t.Run("uses defaults when API and config omit prefix and suffix", func(t *testing.T) {
		t.Parallel()

		empty := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]interface{}{})
		assert.Equal(t, DefaultUploadFilePrefix, resolveUploadFilePrefixForRead("", empty))
		assert.Equal(t, DefaultUploadFileSuffix, resolveUploadFileSuffixForRead("", empty))
	})
}

func TestApplyDeliveryConfigurationForRead(t *testing.T) {
	t.Parallel()

	d := testResourceDataWithDeliveryConfig(t, "pre", "suf")

	cfg := datastream.DeliveryConfiguration{}
	applyDeliveryConfigurationForRead(&cfg, d, "s3_connector", false, false)
	assert.Equal(t, "pre", cfg.UploadFilePrefix)
	assert.Equal(t, "suf", cfg.UploadFileSuffix)

	sumologicCfg := datastream.DeliveryConfiguration{}
	applyDeliveryConfigurationForRead(&sumologicCfg, d, "sumologic_connector", false, false)
	assert.Equal(t, DefaultUploadFilePrefix, sumologicCfg.UploadFilePrefix)
	assert.Equal(t, DefaultUploadFileSuffix, sumologicCfg.UploadFileSuffix)
}

func TestGetFrequency(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		frequencyElements *schema.Set
		expectedErrorMsg  string
		expectedResult    datastream.Frequency
	}{
		"empty set": {
			frequencyElements: newSet(),
			expectedErrorMsg:  "missing frequency",
		},
		"invalid config type": {
			frequencyElements: newSet(1),
			expectedErrorMsg:  "invalid structure",
		},
		"proper frequency": {
			frequencyElements: newSet(
				map[string]interface{}{
					"interval_in_secs": 60,
				},
			),
			expectedResult: datastream.Frequency{
				IntervalInSeconds: datastream.IntervalInSeconds60,
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			frequencyStruct, err := GetFrequency(test.frequencyElements)
			if test.expectedErrorMsg != "" {
				assert.Contains(t, err.Error(), test.expectedErrorMsg)
			} else {
				require.NoError(t, err)
				assert.Equal(t, &test.expectedResult, frequencyStruct)
			}
		})
	}
}

func TestFrequencyToSet(t *testing.T) {
	t.Parallel()

	frequency := datastream.Frequency{
		IntervalInSeconds: datastream.IntervalInSeconds60,
	}
	expected := []map[string]interface{}{
		{
			"interval_in_secs": 60,
		},
	}

	frequencySet := FrequencyToSet(frequency)
	assert.Equal(t, expected, frequencySet)
}

func TestInterfaceSliceToIntSlice(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		input    []interface{}
		expected []int
	}{
		"empty list": {
			input:    []interface{}{},
			expected: []int{},
		},
		"list with values": {
			input:    []interface{}{1, 2, 3},
			expected: []int{1, 2, 3},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.expected, InterfaceSliceToIntSlice(test.input))
		})
	}
}

func TestInterfaceSliceToStringSlice(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		input    []interface{}
		expected []string
	}{
		"empty list": {
			input:    []interface{}{},
			expected: []string{},
		},
		"list with values": {
			input:    []interface{}{"a", "b", "c"},
			expected: []string{"a", "b", "c"},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.expected, tf.InterfaceSliceToStringSlice(test.input))
		})
	}
}

func TestDataSetFieldsToList(t *testing.T) {
	t.Parallel()

	datasets := datastream.DataSets{
		DataSetFields: []datastream.DataSetField{
			{
				DatasetFieldID: 1000,
			},
			{
				DatasetFieldID: 1002,
			},
			{
				DatasetFieldID: 1100,
			},
			{
				DatasetFieldID: 2000,
			},
			{
				DatasetFieldID: 2002,
			},
			{
				DatasetFieldID: 2100,
			},
		},
	}
	assert.Equal(t, []int{1000, 1002, 1100, 2000, 2002, 2100}, DataSetFieldsToList(datasets.DataSetFields))
}

func TestPropertyToList(t *testing.T) {
	t.Parallel()

	properties := []datastream.Property{
		{
			PropertyID:   1,
			PropertyName: "property_1",
		},
		{
			PropertyID:   2,
			PropertyName: "property_2",
		},
		{
			PropertyID:   3,
			PropertyName: "property_3",
		},
	}

	assert.Equal(t, []string{"1", "2", "3"}, PropertyToList(properties))
}

func TestGetPropertiesList(t *testing.T) {
	t.Parallel()

	properties := []interface{}{
		"1",
		"2",
		"prp_3",
		"4",
		"prp_5",
	}

	result, err := GetPropertiesList(properties)
	require.NoError(t, err)

	propertyIDs := make([]int, len(result))
	for i := 0; i < len(result); i++ {
		propertyIDs[i] = result[i].PropertyID
	}
	assert.Equal(t, []int{1, 2, 3, 4, 5}, propertyIDs)
}

func TestAppSecConfigsToList(t *testing.T) {
	t.Parallel()

	configs := []datastream.AppSecConfig{
		{AppSecID: 16536, AppSecName: "WAF Security File"},
		{AppSecID: 67890, AppSecName: "Bot Manager Config"},
	}

	assert.Equal(t, []int{16536, 67890}, AppSecConfigsToIDsList(configs))
}

func TestGetAppSecConfigIDs(t *testing.T) {
	t.Parallel()

	configs := []interface{}{16536, 67890}

	result, err := GetAppSecConfigIDs(configs)
	require.NoError(t, err)

	ids := make([]int, len(result))
	for i, r := range result {
		ids[i] = r.AppSecID
	}
	assert.Equal(t, []int{16536, 67890}, ids)
}

func TestNormalizePropertyID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "12345", normalizePropertyID("prp_12345"))
	assert.Equal(t, "prp_12345", normalizePropertyID("  prp_12345  "))
	assert.Equal(t, "42", normalizePropertyID("42"))
}

func TestPropertiesSameSet(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		old      []interface{}
		new      []interface{}
		expected bool
	}{
		"same order": {
			old:      []interface{}{"1", "2", "3"},
			new:      []interface{}{"1", "2", "3"},
			expected: true,
		},
		"different order": {
			old:      []interface{}{"1", "2", "3"},
			new:      []interface{}{"3", "1", "2"},
			expected: true,
		},
		"prp_ prefix normalized": {
			old:      []interface{}{"prp_1", "2"},
			new:      []interface{}{"1", "prp_2"},
			expected: true,
		},
		"different members": {
			old:      []interface{}{"1", "2"},
			new:      []interface{}{"1", "3"},
			expected: false,
		},
		"different lengths": {
			old:      []interface{}{"1", "2"},
			new:      []interface{}{"1"},
			expected: false,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			same, ok := propertiesSameSet(test.old, test.new)
			require.True(t, ok)
			assert.Equal(t, test.expected, same)
		})
	}
}

func TestPropertiesSameSet_invalidType(t *testing.T) {
	t.Parallel()

	same, ok := propertiesSameSet([]interface{}{1, "2"}, []interface{}{"1", "2"})
	assert.False(t, ok)
	assert.False(t, same)
}

func TestIsPropertiesOrderDifferent(t *testing.T) {
	t.Parallel()

	t.Run("falls back to hash comparison when properties attribute unchanged", func(t *testing.T) {
		t.Parallel()

		d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]interface{}{
			"log_type":    "CDN",
			"active":      false,
			"stream_name": "test_stream",
			"properties":  []interface{}{"1", "2"},
		})

		assert.True(t, isPropertiesOrderDifferent("properties", "same-hash", "same-hash", d))
		assert.False(t, isPropertiesOrderDifferent("properties", "old-hash", "new-hash", d))
	})
}

// Reordering coverage for DiffSuppressFunc is exercised by
// TestResourceStreamPropertiesOrderDiffSuppress (PlanOnly with reordered properties).

// fileDestinationTypes are the V4 destination types whose file names take a prefix and a suffix.
var fileDestinationTypes = map[v4.DestinationType]bool{"S3": true, "S3_COMPATIBLE": true, "ORACLE_CLOUD_STORAGE": true, "AZURE": true, "GCS": true}

func TestConnectorToV4Destination(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		connector           datastream.AbstractConnector
		wantDestinationType v4.DestinationType
		wantJSON            string
	}{
		"s3": {
			connector:           &datastream.S3Connector{DisplayName: "display", Bucket: "bucket", Region: "region", Path: "path", AccessKey: "access", SecretAccessKey: "secret"},
			wantDestinationType: "S3",
			wantJSON:            `{"destinationType":"S3","displayName":"display","bucket":"bucket","region":"region","path":"path","accessKey":"access","secretAccessKey":"secret"}`,
		},
		"s3 compatible": {
			connector:           &datastream.S3CompatibleConnector{DisplayName: "display", Endpoint: "https://s3.example.test", Bucket: "bucket", Path: "path", Region: "region", AccessKey: "access", SecretAccessKey: "secret"},
			wantDestinationType: "S3_COMPATIBLE",
			wantJSON:            `{"destinationType":"S3_COMPATIBLE","displayName":"display","endpoint":"https://s3.example.test","bucket":"bucket","path":"path","region":"region","accessKey":"access","secretAccessKey":"secret"}`,
		},
		"oracle": {
			connector:           &datastream.OracleCloudStorageConnector{DisplayName: "display", Namespace: "namespace", Bucket: "bucket", Path: "path", Region: "region", AccessKey: "access", SecretAccessKey: "secret"},
			wantDestinationType: "ORACLE_CLOUD_STORAGE",
			wantJSON:            `{"destinationType":"ORACLE_CLOUD_STORAGE","displayName":"display","namespace":"namespace","bucket":"bucket","path":"path","region":"region","accessKey":"access","secretAccessKey":"secret"}`,
		},
		"https with custom header and mTLS": {
			connector: &datastream.CustomHTTPSConnector{
				DisplayName: "display", AuthenticationType: datastream.AuthenticationTypeBasic, Endpoint: "https://example.test", UserName: "user", Password: "pass",
				ContentType: "application/json", CompressLogs: true, CustomHeaderName: "X-Test", CustomHeaderValue: "value",
				TLSHostname: "tls", CACert: "ca", ClientCert: "cert", ClientKey: "key",
			},
			wantDestinationType: "HTTPS",
			wantJSON: `{"destinationType":"HTTPS","authenticationType":"BASIC","compressLogs":true,"displayName":"display","endpoint":"https://example.test",
				"userName":"user","password":"pass","contentType":"application/json","customHeaderName":"X-Test","customHeaderValue":"value",
				"tlsHostname":"tls","caCert":"ca","clientCert":"cert","clientKey":"key"}`,
		},
		"sumologic with custom header and content type": {
			connector:           &datastream.SumoLogicConnector{DisplayName: "display", Endpoint: "https://example.test", CollectorCode: "collector", ContentType: "application/json", CustomHeaderName: "X-Test", CustomHeaderValue: "value"},
			wantDestinationType: "SUMO_LOGIC",
			wantJSON:            `{"destinationType":"SUMO_LOGIC","collectorCode":"collector","compressLogs":false,"displayName":"display","endpoint":"https://example.test","contentType":"application/json","customHeaderName":"X-Test","customHeaderValue":"value"}`,
		},
		"elasticsearch": {
			connector:           &datastream.ElasticsearchConnector{DisplayName: "display", Endpoint: "https://example.test", IndexName: "index", UserName: "user", Password: "pass", CustomHeaderName: "X-Test", CustomHeaderValue: "value"},
			wantDestinationType: "ELASTICSEARCH",
			wantJSON:            `{"destinationType":"ELASTICSEARCH","displayName":"display","endpoint":"https://example.test","indexName":"index","userName":"user","password":"pass","customHeaderName":"X-Test","customHeaderValue":"value"}`,
		},
		"trafficpeak": {
			connector:           &datastream.TrafficPeakConnector{DisplayName: "display", AuthenticationType: datastream.AuthenticationTypeBasic, Endpoint: "https://example.test", UserName: "user", Password: "pass", ContentType: datastream.TrafficPeakContentTypeJSON},
			wantDestinationType: "TRAFFICPEAK",
			wantJSON:            `{"destinationType":"TRAFFICPEAK","authenticationType":"BASIC","compressLogs":false,"displayName":"display","endpoint":"https://example.test","userName":"user","password":"pass","contentType":"application/json"}`,
		},
		"azure": {
			connector:           &datastream.AzureConnector{DisplayName: "display", ContainerName: "container", AccountName: "account", Path: "logs", AccessKey: "key"},
			wantDestinationType: "AZURE",
			wantJSON:            `{"destinationType":"AZURE","displayName":"display","containerName":"container","accountName":"account","path":"logs","accessKey":"key"}`,
		},
		"gcs": {
			connector:           &datastream.GCSConnector{DisplayName: "display", Bucket: "bucket", Path: "logs", ServiceAccountName: "account", ProjectID: "project", PrivateKey: "key"},
			wantDestinationType: "GCS",
			wantJSON:            `{"destinationType":"GCS","displayName":"display","bucket":"bucket","path":"logs","serviceAccountName":"account","projectId":"project","privateKey":"key"}`,
		},
		"datadog": {
			connector:           &datastream.DatadogConnector{DisplayName: "display", Endpoint: "https://example.test", AuthToken: "key", CompressLogs: true, Tags: "env:test", Source: "source", Service: "service"},
			wantDestinationType: "DATADOG",
			wantJSON:            `{"destinationType":"DATADOG","displayName":"display","endpoint":"https://example.test","authToken":"key","compressLogs":true,"tags":"env:test","source":"source","service":"service"}`,
		},
		"splunk": {
			connector:           &datastream.SplunkConnector{DisplayName: "display", Endpoint: "https://example.test", EventCollectorToken: "token", CustomHeaderName: "X-Test", CustomHeaderValue: "value"},
			wantDestinationType: "SPLUNK",
			wantJSON:            `{"destinationType":"SPLUNK","compressLogs":false,"displayName":"display","endpoint":"https://example.test","eventCollectorToken":"token","customHeaderName":"X-Test","customHeaderValue":"value"}`,
		},
		"loggly": {
			connector:           &datastream.LogglyConnector{DisplayName: "display", Endpoint: "https://example.test", AuthToken: "token", Tags: "tag", ContentType: "application/json"},
			wantDestinationType: "LOGGLY",
			wantJSON:            `{"destinationType":"LOGGLY","displayName":"display","endpoint":"https://example.test","authToken":"token","tags":"tag","contentType":"application/json"}`,
		},
		"new relic": {
			connector:           &datastream.NewRelicConnector{DisplayName: "display", Endpoint: "https://example.test", AuthToken: "token"},
			wantDestinationType: "NEWRELIC",
			wantJSON:            `{"destinationType":"NEWRELIC","displayName":"display","endpoint":"https://example.test","authToken":"token"}`,
		},
		"dynatrace": {
			connector:           &datastream.DynatraceConnector{DisplayName: "display", Endpoint: "https://example.test", AuthToken: "token", CustomHeaderName: "X-Test", CustomHeaderValue: "value"},
			wantDestinationType: "DYNATRACE",
			wantJSON:            `{"destinationType":"DYNATRACE","displayName":"display","endpoint":"https://example.test","authToken":"token","customHeaderName":"X-Test","customHeaderValue":"value"}`,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := connectorToV4Destination(test.connector)
			require.NoError(t, err)
			require.NoError(t, got.Validate())
			assert.Equal(t, test.wantDestinationType, got.DestinationType())
			// only the file destinations take a file name prefix and suffix. They are sent even when empty, and the
			// other destinations never get them.
			fileDestination := fileDestinationTypes[test.wantDestinationType]
			assert.Equal(t, fileDestination, connectorHasFilenameOptions(got))
			delivery := deliveryConfigurationToV4(datastream.DeliveryConfiguration{Format: datastream.FormatTypeJson}, connectorHasFilenameOptions(got))
			if fileDestination {
				assert.Equal(t, stringPtr(""), delivery.UploadFilePrefix)
				assert.Equal(t, stringPtr(""), delivery.UploadFileSuffix)
			} else {
				assert.Nil(t, delivery.UploadFilePrefix)
				assert.Nil(t, delivery.UploadFileSuffix)
			}
			data, err := json.Marshal(got)
			require.NoError(t, err)
			assert.JSONEq(t, test.wantJSON, string(data))
		})
	}

	// every connector of the provider is covered, so a new one has to be classified as a file or an HTTP destination.
	assert.Len(t, tests, len(connectorTypeToResourceName))

	t.Run("missing destination", func(t *testing.T) {
		t.Parallel()
		got, err := connectorToV4Destination(nil)
		require.EqualError(t, err, "stream destination is required with delivery_manager_support")
		assert.Nil(t, got)
	})
}

// mustV3Destination returns the inline V4 destination of a V3 connector.
func mustV3Destination(connector datastream.AbstractConnector) v4.Destination {
	destination, err := connectorToV4Destination(connector)
	if err != nil {
		panic(err)
	}
	return destination
}

func TestDeliveryConfigurationToV4(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		input           datastream.DeliveryConfiguration
		fileDestination bool
		want            *v4.DeliveryConfiguration
	}{
		"delimiter and file names": {
			input: datastream.DeliveryConfiguration{
				Delimiter:        datastream.DelimiterTypePtr(datastream.DelimiterTypeSpace),
				Format:           datastream.FormatTypeStructured,
				Frequency:        datastream.Frequency{IntervalInSeconds: 30},
				UploadFilePrefix: "prefix",
				UploadFileSuffix: "suffix",
			},
			want: &v4.DeliveryConfiguration{
				FieldDelimiter:        v4.FieldDelimiter("space"),
				Format:                v4.DeliveryFormat("structured"),
				UploadIntervalSeconds: 30,
				UploadFilePrefix:      stringPtr("prefix"),
				UploadFileSuffix:      stringPtr("suffix"),
			},
		},
		"optional values absent": {
			input: datastream.DeliveryConfiguration{Format: datastream.FormatTypeJson, Frequency: datastream.Frequency{IntervalInSeconds: 60}},
			want:  &v4.DeliveryConfiguration{Format: v4.DeliveryFormat("json"), UploadIntervalSeconds: 60},
		},
		"empty file names of a file destination are sent": {
			input:           datastream.DeliveryConfiguration{Format: datastream.FormatTypeJson, Frequency: datastream.Frequency{IntervalInSeconds: 60}},
			fileDestination: true,
			want: &v4.DeliveryConfiguration{
				Format: v4.DeliveryFormat("json"), UploadIntervalSeconds: 60,
				UploadFilePrefix: stringPtr(""), UploadFileSuffix: stringPtr(""),
			},
		},
		"only the empty file name of a file destination is sent empty": {
			input: datastream.DeliveryConfiguration{
				Format: datastream.FormatTypeJson, Frequency: datastream.Frequency{IntervalInSeconds: 60}, UploadFilePrefix: "prefix",
			},
			fileDestination: true,
			want: &v4.DeliveryConfiguration{
				Format: v4.DeliveryFormat("json"), UploadIntervalSeconds: 60,
				UploadFilePrefix: stringPtr("prefix"), UploadFileSuffix: stringPtr(""),
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, deliveryConfigurationToV4(test.input, test.fileDestination))
		})
	}
}

func TestV4StreamClientCompression(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		destination datastream.AbstractConnector
		want        v4.Compression
	}{
		"HTTPS compression disabled": {
			destination: &datastream.CustomHTTPSConnector{Endpoint: "https://example.test", CompressLogs: false},
			want:        v4.CompressionNone,
		},
		"Sumo Logic compression enabled": {
			destination: &datastream.SumoLogicConnector{Endpoint: "https://example.test", CollectorCode: "collector", CompressLogs: true},
			want:        v4.CompressionGzip,
		},
		"TrafficPeak compression enabled": {
			destination: &datastream.TrafficPeakConnector{
				AuthenticationType: datastream.AuthenticationTypeBasic,
				Endpoint:           "https://example.test",
				UserName:           "user",
				Password:           "password",
				ContentType:        datastream.TrafficPeakContentTypeJSON,
				CompressLogs:       true,
			},
			want: v4.CompressionGzip,
		},
		"S3-compatible compression is always enabled": {
			destination: &datastream.S3CompatibleConnector{},
			want:        v4.CompressionGzip,
		},
		"S3 compression uses the API default": {
			destination: &datastream.S3Connector{},
			want:        "",
		},
	}

	client := &v4StreamClient{}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			body, err := client.createStreamBody(context.Background(), datastream.LogTypeCDN, datastream.StreamConfiguration{
				StreamName:  "stream",
				Destination: test.destination,
			})
			require.NoError(t, err)
			require.NotNil(t, body.Delivery)
			assert.Equal(t, test.want, body.Delivery.Compression)
		})
	}
}

func TestV4StreamToDetailedStreamVersion(t *testing.T) {
	t.Parallel()

	streamID := int64(123)
	latestVersion := int64(2)
	sampling := int64(50)
	status := "inactive"
	streamType := "cdn"
	streamName := "stream"
	destinationType := "oracle_cloud_storage"
	bucket := "bucket"
	format := "json"
	interval := int64(30)
	fieldID := int64(1000)
	fieldName := "field"
	jsonKey := "field.key"
	fieldGroup := "group"
	fieldDescription := "description"
	collectMidgress := false
	integration := "DS_MANAGED"
	productID := "product"
	createdBy := "creator"
	compressionGzip := string(v4.CompressionGzip)
	compressionNone := string(v4.CompressionNone)

	tests := map[string]struct {
		stream v4.Stream
		check  func(*testing.T, *datastream.DetailedStreamVersion)
	}{
		"present response fields": {
			stream: v4.Stream{
				ID: streamID, Name: streamName, StreamType: streamType,
				SamplingPercentage: &sampling, Status: &status, LatestVersion: &latestVersion, CollectMidgress: &collectMidgress,
				IntegrationType: &integration, ProductID: &productID, CreatedBy: &createdBy,
				Destination: &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": destinationType, "bucket": bucket}},
				Delivery:    &v4.DeliveryDetails{Format: &format, Compression: &compressionGzip, UploadIntervalSeconds: &interval},
				Fields:      []v4.Field{{ID: fieldID, Name: &fieldName, JSONKey: &jsonKey, Group: &fieldGroup, Description: &fieldDescription}},
				Objects:     []v4.StreamObjectDetails{{PropertyID: &streamID}},
			},
			check: func(t *testing.T, result *datastream.DetailedStreamVersion) {
				assert.Equal(t, streamID, result.StreamID)
				assert.Equal(t, streamName, result.StreamName)
				assert.Equal(t, datastream.StreamStatusInactive, result.StreamStatus)
				assert.Equal(t, datastream.DestinationTypeOracle, result.Destination.DestinationType)
				assert.Equal(t, bucket, result.Destination.Bucket)
				assert.True(t, result.Destination.CompressLogs)
				assert.Equal(t, int(fieldID), result.DatasetFields[0].DatasetFieldID)
				assert.Equal(t, fieldGroup, result.DatasetFields[0].DatasetFieldGroup)
				assert.Equal(t, "JSON", string(result.DeliveryConfiguration.Format))
				assert.Equal(t, datastream.IntervalInSeconds(30), result.DeliveryConfiguration.Frequency.IntervalInSeconds)
			},
		},
		"absent and null optional fields": {
			stream: v4.Stream{ID: streamID, Name: streamName, StreamType: streamType},
			check: func(t *testing.T, result *datastream.DetailedStreamVersion) {
				assert.Zero(t, result.LatestVersion)
				assert.Zero(t, result.CollectMidgress)
				assert.Empty(t, result.Destination.DestinationType)
				assert.Empty(t, result.DeliveryConfiguration.Format)
				assert.Empty(t, result.DatasetFields)
			},
		},
		"none compression": {
			stream: v4.Stream{
				ID: streamID, Name: streamName, StreamType: streamType,
				Destination: &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": destinationType}},
				Delivery:    &v4.DeliveryDetails{Compression: &compressionNone},
			},
			check: func(t *testing.T, result *datastream.DetailedStreamVersion) {
				assert.False(t, result.Destination.CompressLogs)
			},
		},
		"destination compression when delivery compression is omitted": {
			stream: v4.Stream{
				ID: streamID, Name: streamName, StreamType: streamType,
				Destination: &v4.StreamDestinationDetails{Details: map[string]any{
					"destinationType": destinationType, "compressLogs": true,
				}},
				Delivery: &v4.DeliveryDetails{},
			},
			check: func(t *testing.T, result *datastream.DetailedStreamVersion) {
				assert.True(t, result.Destination.CompressLogs)
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			result, err := v4StreamToDetailedStreamVersion(test.stream)
			require.NoError(t, err)
			test.check(t, result)
		})
	}
}

func TestV4DestinationToV3(t *testing.T) {
	t.Parallel()

	t.Run("case-insensitive Oracle destination type", func(t *testing.T) {
		t.Parallel()
		destination, err := v4DestinationToV3(&v4.StreamDestinationDetails{
			Details: map[string]any{"destinationType": "ORACLE_CLOUD_STORAGE", "bucket": "bucket"},
		})
		require.NoError(t, err)
		assert.Equal(t, datastream.DestinationTypeOracle, destination.DestinationType)
		assert.Equal(t, "bucket", destination.Bucket)
	})

	t.Run("nil destination", func(t *testing.T) {
		t.Parallel()
		destination, err := v4DestinationToV3(nil)
		require.NoError(t, err)
		assert.Empty(t, destination.DestinationType)
	})
}

func TestV4StatusToStreamStatus(t *testing.T) {
	t.Parallel()

	tests := map[string]datastream.StreamStatus{
		"":             "",
		"active":       datastream.StreamStatusActivated,
		"activating":   datastream.StreamStatusActivating,
		"deactivating": datastream.StreamStatusDeactivating,
		"deactivated":  datastream.StreamStatusDeactivated,
		"inactive":     datastream.StreamStatusInactive,
	}
	for status, want := range tests {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			got, err := v4StatusToStreamStatus(status)
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}

	t.Run("an unknown status is an error", func(t *testing.T) {
		t.Parallel()
		_, err := v4StatusToStreamStatus("unknown")
		require.ErrorContains(t, err, `unsupported stream status "unknown"`)
	})
}

func TestFormatV4Time(t *testing.T) {
	t.Parallel()

	assert.Empty(t, formatV4Time(nil))
	date := time.Date(2020, time.July, 14, 9, 7, 40, 500, time.FixedZone("CEST", 2*60*60))
	assert.Equal(t, "14-07-2020 07:07:40 GMT", formatV4Time(&date))
}

func TestV4StreamTypeToLogType(t *testing.T) {
	t.Parallel()

	got, err := v4StreamTypeToLogType("cdn")
	require.NoError(t, err)
	assert.Equal(t, datastream.LogTypeCDN, got)

	// The V4 API serves only CDN streams.
	for _, streamType := range []string{"appsec", "answerx", "edgeworkers", "unsupported"} {
		t.Run(streamType, func(t *testing.T) {
			t.Parallel()
			_, err := v4StreamTypeToLogType(streamType)
			require.ErrorContains(t, err, "isn't supported")
		})
	}
}

func TestV4StreamClientCreatesStreams(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		logType        datastream.LogType
		activate       bool
		configuration  datastream.StreamConfiguration
		webSocketIDs   []int64
		expectedFields []v4.Field
		expectedBody   v4.CreateStreamBody
	}{
		"CDN fields are grouped": {
			logType: datastream.LogTypeCDN,
			configuration: datastream.StreamConfiguration{
				StreamName:         "cdn stream",
				SamplingPercentage: 50,
				NotificationEmails: []string{"one@example.test"},
				CollectMidgress:    true,
				DatasetFields: []datastream.DatasetFieldID{
					{DatasetFieldID: 1000},
					{DatasetFieldID: 2000},
				},
				Properties: []datastream.PropertyID{{PropertyID: 123}},
				Destination: &datastream.S3Connector{
					Bucket: "bucket", Region: "region", Path: "path", AccessKey: "access", SecretAccessKey: "secret",
				},
				DeliveryConfiguration: datastream.DeliveryConfiguration{
					Format:    datastream.FormatTypeJson,
					Frequency: datastream.Frequency{IntervalInSeconds: 30},
				},
			},
			webSocketIDs: []int64{3000},
			expectedFields: []v4.Field{
				{ID: 1000, Group: stringPtr("general"), Type: stringPtr("General")},
				{ID: 2000, Group: stringPtr("request"), Type: stringPtr("General")},
				// a WebSocket field goes under the `websocket` key, whatever its catalog group.
				{ID: 3000, Group: stringPtr("general"), Type: stringPtr("WebSocket")},
			},
			expectedBody: v4.CreateStreamBody{
				StreamType:         v4.StreamTypeCDN,
				Name:               "cdn stream",
				SamplingPercentage: 50,
				NotificationEmails: []string{"one@example.test"},
				Fields:             map[string][]int64{"general": {1000}, "request": {2000}, "websocket": {3000}},
				Destination:        mustV3Destination(&datastream.S3Connector{Bucket: "bucket", Region: "region", Path: "path", AccessKey: "access", SecretAccessKey: "secret"}),
				Delivery:           &v4.DeliveryConfiguration{Format: v4.DeliveryFormat("json"), UploadIntervalSeconds: 30, UploadFilePrefix: stringPtr(""), UploadFileSuffix: stringPtr("")},
				CollectMidgress:    boolPtr(true),
				Objects:            []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 123}},
			},
		},
		"active CDN create request": {
			logType:  datastream.LogTypeCDN,
			activate: true,
			configuration: datastream.StreamConfiguration{
				StreamName:         "active cdn stream",
				NotificationEmails: []string{},
				DatasetFields:      []datastream.DatasetFieldID{{DatasetFieldID: 1000}},
				Properties:         []datastream.PropertyID{{PropertyID: 123}},
				Destination:        &datastream.S3Connector{Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"},
			},
			expectedFields: []v4.Field{{ID: 1000, Group: stringPtr("general")}},
			expectedBody: v4.CreateStreamBody{
				StreamType:         v4.StreamTypeCDN,
				Name:               "active cdn stream",
				NotificationEmails: []string{},
				Fields:             map[string][]int64{"general": {1000}},
				Destination:        mustV3Destination(&datastream.S3Connector{Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"}),
				Delivery:           &v4.DeliveryConfiguration{UploadFilePrefix: stringPtr(""), UploadFileSuffix: stringPtr("")},
				CollectMidgress:    boolPtr(false),
				Objects:            []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 123}},
			},
		},
		"Splunk custom header and compression are sent": {
			logType: datastream.LogTypeCDN,
			configuration: datastream.StreamConfiguration{
				StreamName:    "splunk stream",
				DatasetFields: []datastream.DatasetFieldID{{DatasetFieldID: 1000}},
				Properties:    []datastream.PropertyID{{PropertyID: 123}},
				Destination: &datastream.SplunkConnector{
					DisplayName: "splunk", Endpoint: "https://example.test/collector", EventCollectorToken: "token",
					CompressLogs: true, CustomHeaderName: "X-Test", CustomHeaderValue: "value",
				},
			},
			expectedFields: []v4.Field{{ID: 1000, Group: stringPtr("general")}},
			expectedBody: v4.CreateStreamBody{
				StreamType: v4.StreamTypeCDN,
				Name:       "splunk stream",
				Fields:     map[string][]int64{"general": {1000}},
				Destination: mustV3Destination(&datastream.SplunkConnector{
					DisplayName: "splunk", Endpoint: "https://example.test/collector", EventCollectorToken: "token",
					CompressLogs: true, CustomHeaderName: "X-Test", CustomHeaderValue: "value",
				}),
				Delivery:        &v4.DeliveryConfiguration{Compression: v4.CompressionGzip},
				CollectMidgress: boolPtr(false),
				Objects:         []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 123}},
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			testClient := edgegrid.NewTestClient()
			v3Client := testClient.DataStream
			v4Client := testClient.DataStreamV4
			client := &v4StreamClient{DS: v3Client, v4: v4Client}
			client.withWebSocketFields(test.webSocketIDs)
			if test.logType == datastream.LogTypeCDN {
				v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
					Return(&v4.ListFieldsResponse{Fields: test.expectedFields}, nil).Once()
			}
			v4Client.On("CreateStream", testutils.MockContext, v4.CreateStreamRequest{Activate: test.activate, Body: test.expectedBody}).
				Return(&v4.CreateStreamResponse{ID: 123, Name: test.expectedBody.Name, StreamType: string(test.expectedBody.StreamType)}, nil).Once()

			result, err := client.CreateStream(context.Background(), datastream.CreateStreamRequest{
				Activate:            test.activate,
				LogType:             test.logType,
				StreamConfiguration: test.configuration,
			})
			require.NoError(t, err)
			assert.Equal(t, int64(123), result.StreamID)
			v4Client.AssertExpectations(t)
			v3Client.AssertExpectations(t)
		})
	}
}

func TestV4StreamClientLifecycleCalls(t *testing.T) {
	t.Parallel()

	t.Run("inactive replacement uses PUT semantics", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		v3Client := testClient.DataStream
		v4Client := testClient.DataStreamV4
		client := &v4StreamClient{DS: v3Client, v4: v4Client}
		cfg := datastream.StreamConfiguration{
			StreamName: "updated",
			Destination: &datastream.S3Connector{
				Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret",
			},
		}
		expected := v4.ReplaceStreamRequest{
			StreamID: 123,
			Body: v4.ReplaceStreamBody{
				StreamType:         v4.StreamTypeCDN,
				Name:               "updated",
				NotificationEmails: []string{},
				Fields:             map[string][]int64(nil),
				Destination:        mustV3Destination(&datastream.S3Connector{Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"}),
				Delivery:           &v4.DeliveryConfiguration{Compression: v4.CompressionGzip, UploadFilePrefix: stringPtr(""), UploadFileSuffix: stringPtr("")},
				CollectMidgress:    boolPtr(false),
			},
		}
		v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
			Return(&v4.GetStreamResponse{
				ID: 123, Name: "stream", StreamType: "cdn",
				Destination: &v4.StreamDestinationDetails{Details: map[string]any{
					"destinationType": string(datastream.DestinationTypeS3), "compressLogs": true,
				}},
				Delivery: &v4.DeliveryDetails{},
			}, nil).Once()
		v4Client.On("ReplaceStream", testutils.MockContext, expected).
			Return(&v4.ReplaceStreamResponse{ID: 123, Name: "updated", StreamType: "cdn"}, nil).Once()

		result, err := client.UpdateStream(context.Background(), datastream.UpdateStreamRequest{
			StreamID: 123, LogType: datastream.LogTypeCDN, StreamConfiguration: cfg,
		})
		require.NoError(t, err)
		assert.Equal(t, "updated", result.StreamName)
		v4Client.AssertExpectations(t)
		v3Client.AssertExpectations(t)
	})

	t.Run("compression is not inherited from another destination type", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		v3Client := testClient.DataStream
		v4Client := testClient.DataStreamV4
		client := &v4StreamClient{DS: v3Client, v4: v4Client}
		s3 := &datastream.S3Connector{Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"}
		expected := v4.ReplaceStreamRequest{
			StreamID: 123,
			Body: v4.ReplaceStreamBody{
				StreamType:         v4.StreamTypeCDN,
				Name:               "updated",
				NotificationEmails: []string{},
				Destination:        mustV3Destination(s3),
				// The API default of the new type applies, not the "none" of the HTTPS destination.
				Delivery:        &v4.DeliveryConfiguration{UploadFilePrefix: stringPtr(""), UploadFileSuffix: stringPtr("")},
				CollectMidgress: boolPtr(false),
			},
		}
		compressionNone := string(v4.CompressionNone)
		v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
			Return(&v4.GetStreamResponse{
				ID: 123, Name: "stream", StreamType: "cdn",
				Destination: &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": "HTTPS", "compressLogs": false}},
				Delivery:    &v4.DeliveryDetails{Compression: &compressionNone},
			}, nil).Once()
		v4Client.On("ReplaceStream", testutils.MockContext, expected).
			Return(&v4.ReplaceStreamResponse{ID: 123, Name: "updated", StreamType: "cdn"}, nil).Once()

		_, err := client.UpdateStream(context.Background(), datastream.UpdateStreamRequest{
			StreamID: 123, LogType: datastream.LogTypeCDN,
			StreamConfiguration: datastream.StreamConfiguration{StreamName: "updated", Destination: s3},
		})
		require.NoError(t, err)
		v4Client.AssertExpectations(t)
	})

	t.Run("replacement uses PUT semantics and clears absent emails", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		v3Client := testClient.DataStream
		v4Client := testClient.DataStreamV4
		client := &v4StreamClient{DS: v3Client, v4: v4Client}
		cfg := datastream.StreamConfiguration{
			StreamName: "updated",
			Destination: &datastream.S3CompatibleConnector{
				Endpoint: "https://s3.example.test", Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret",
			},
		}
		expected := v4.ReplaceStreamRequest{
			StreamID: 123,
			Activate: true,
			Body: v4.ReplaceStreamBody{
				StreamType:         v4.StreamTypeCDN,
				Name:               "updated",
				NotificationEmails: []string{},
				Destination:        mustV3Destination(&datastream.S3CompatibleConnector{Endpoint: "https://s3.example.test", Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"}),
				Delivery:           &v4.DeliveryConfiguration{Compression: v4.CompressionGzip, UploadFilePrefix: stringPtr(""), UploadFileSuffix: stringPtr("")},
				CollectMidgress:    boolPtr(false),
			},
		}
		v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
			Return(&v4.GetStreamResponse{ID: 123, Name: "stream", StreamType: "cdn"}, nil).Once()
		v4Client.On("ReplaceStream", testutils.MockContext, expected).
			Return(&v4.ReplaceStreamResponse{ID: 123, Name: "updated", StreamType: "cdn"}, nil).Once()

		result, err := client.UpdateStream(context.Background(), datastream.UpdateStreamRequest{
			StreamID: 123, Activate: true, LogType: datastream.LogTypeCDN, StreamConfiguration: cfg,
		})
		require.NoError(t, err)
		assert.Equal(t, "updated", result.StreamName)
		v4Client.AssertExpectations(t)
		v3Client.AssertExpectations(t)
	})

	t.Run("activation and deactivation are polled to their target status", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		v3Client := testClient.DataStream
		v4Client := testClient.DataStreamV4
		client := &v4StreamClient{DS: v3Client, v4: v4Client}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		v4Client.On("ActivateStream", testutils.MockContext, v4.ActivateStreamRequest{StreamID: 123}).
			Return(nil).Once()
		v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
			Return(&v4.GetStreamResponse{ID: 123, Status: stringPtr("active")}, nil).Once()
		_, err := client.ActivateStream(ctx, datastream.ActivateStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN})
		require.NoError(t, err)
		active, err := waitForStreamStatusChange(ctx, client, 123, datastream.LogTypeCDN, time.Millisecond, datastream.StreamStatusActivated)
		require.NoError(t, err)
		require.NotNil(t, active)
		assert.Equal(t, datastream.StreamStatusActivated, *active)

		v4Client.On("DeactivateStream", testutils.MockContext, v4.DeactivateStreamRequest{StreamID: 123}).
			Return(nil).Once()
		v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
			Return(&v4.GetStreamResponse{ID: 123, Status: stringPtr("inactive")}, nil).Once()
		_, err = client.DeactivateStream(ctx, datastream.DeactivateStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN})
		require.NoError(t, err)
		inactive, err := waitForStreamStatusChange(ctx, client, 123, datastream.LogTypeCDN, time.Millisecond, datastream.StreamStatusInactive)
		require.NoError(t, err)
		require.NotNil(t, inactive)
		assert.Equal(t, datastream.StreamStatusInactive, *inactive)
		v4Client.AssertExpectations(t)
		v3Client.AssertExpectations(t)
	})

	t.Run("delete uses V4", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		v3Client := testClient.DataStream
		v4Client := testClient.DataStreamV4
		client := &v4StreamClient{DS: v3Client, v4: v4Client}
		v4Client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).
			Return(nil).Once()
		require.NoError(t, client.DeleteStream(context.Background(), datastream.DeleteStreamRequest{StreamID: 123}))
		v4Client.AssertExpectations(t)
		v3Client.AssertExpectations(t)
	})
}

func TestV4StreamClientPropagatesAPIErrorMessages(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status int
		call   func(*v4.Mock, *v4StreamClient) error
	}{
		"400 create": {
			status: 400,
			call: func(client *v4.Mock, adapter *v4StreamClient) error {
				client.On("CreateStream", testutils.MockContext, v4.CreateStreamRequest{
					Body: v4.CreateStreamBody{
						StreamType: v4.StreamTypeCDN, Name: "stream", Destination: mustV3Destination(&datastream.S3Connector{}),
						Delivery: &v4.DeliveryConfiguration{UploadFilePrefix: stringPtr(""), UploadFileSuffix: stringPtr("")}, CollectMidgress: boolPtr(false),
					},
				}).Return((*v4.CreateStreamResponse)(nil), &v4.Error{Type: "bad-request", Status: 400, Title: "Bad Request", Detail: "invalid stream"}).Once()
				_, err := adapter.CreateStream(context.Background(), datastream.CreateStreamRequest{
					LogType: datastream.LogTypeCDN,
					StreamConfiguration: datastream.StreamConfiguration{
						StreamName: "stream", Destination: &datastream.S3Connector{},
					},
				})
				return err
			},
		},
		"404 read": {
			status: 404,
			call: func(client *v4.Mock, adapter *v4StreamClient) error {
				client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
					Return((*v4.GetStreamResponse)(nil), &v4.Error{Type: "resource-not-found", Status: 404, Title: "Not Found", Detail: "stream not found"}).Once()
				_, err := adapter.GetStream(context.Background(), datastream.GetStreamRequest{StreamID: 123})
				return err
			},
		},
		"503 delete": {
			status: 503,
			call: func(client *v4.Mock, adapter *v4StreamClient) error {
				client.On("DeleteStream", testutils.MockContext, v4.DeleteStreamRequest{StreamID: 123}).
					Return(&v4.Error{Type: "service-unavailable", Status: 503, Title: "Service Unavailable", Detail: "service unavailable"}).Once()
				return adapter.DeleteStream(context.Background(), datastream.DeleteStreamRequest{StreamID: 123})
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()
			v3Client := testClient.DataStream
			v4Client := testClient.DataStreamV4
			adapter := &v4StreamClient{DS: v3Client, v4: v4Client}
			err := test.call(v4Client, adapter)
			require.Error(t, err)
			assert.Equal(t, (&v4.Error{
				Type: map[int]string{
					400: "bad-request", 404: "resource-not-found", 503: "service-unavailable",
				}[test.status],
				Status: test.status,
				Title: map[int]string{
					400: "Bad Request", 404: "Not Found", 503: "Service Unavailable",
				}[test.status],
				Detail: map[int]string{
					400: "invalid stream", 404: "stream not found", 503: "service unavailable",
				}[test.status],
			}).Error(), err.Error())
			v4Client.AssertExpectations(t)
			v3Client.AssertExpectations(t)
		})
	}
}

func TestDeliveryManagerSupportDefaultsToOff(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		config map[string]any
		want   bool
	}{
		// a persisted state from the previous provider version is covered by TestResourceStreamUpgradeKeepsV3Mode.
		"omitted":        {config: map[string]any{}, want: false},
		"explicitly off": {config: map[string]any{"delivery_manager_support": false}, want: false},
		"explicitly on":  {config: map[string]any{"delivery_manager_support": true}, want: true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, test.config)
			assert.Equal(t, test.want, deliveryManagerSupport(d))
		})
	}
}

func TestKeepOrderIfSameItems(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		current []any
		api     []any
		want    []any
	}{
		"reordered values preserve configured order": {
			current: []any{"first", "second"},
			api:     []any{"second", "first"},
			want:    []any{"first", "second"},
		},
		"duplicate values are compared as a multiset": {
			current: []any{"first", "first", "second"},
			api:     []any{"first", "second", "first"},
			want:    []any{"first", "first", "second"},
		},
		"different duplicate counts use API order": {
			current: []any{"first", "first"},
			api:     []any{"first", "second"},
			want:    []any{"first", "second"},
		},
		"same distinct values with different counts use API order": {
			current: []any{"first", "first", "second"},
			api:     []any{"first", "second", "second"},
			want:    []any{"first", "second", "second"},
		},
		"empty lists": {
			current: []any{},
			api:     []any{},
			want:    []any{},
		},
		"nil API list": {
			current: []any{"first"},
			api:     nil,
			want:    nil,
		},
		"nil current list": {
			current: nil,
			api:     []any{"first"},
			want:    []any{"first"},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{
				"notification_emails": test.current,
			})
			assert.Equal(t, test.want, keepOrderIfSameItems(d, "notification_emails", test.api))
		})
	}
}

func TestIsWebSocketField(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		field v4.Field
		want  bool
	}{
		"WebSocket type":                       {field: v4.Field{ID: 1, Type: stringPtr("WebSocket")}, want: true},
		"the type is compared ignoring case":   {field: v4.Field{ID: 1, Type: stringPtr("websocket")}, want: true},
		"general type":                         {field: v4.Field{ID: 1, Type: stringPtr("General")}, want: false},
		"no type is a general field":           {field: v4.Field{ID: 1}, want: false},
		"the group doesn't make a field typed": {field: v4.Field{ID: 1, Group: stringPtr("websocket")}, want: false},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, isWebSocketField(test.field))
		})
	}
}

func TestV4StreamToDetailedStreamVersionSplitsWebSocketFields(t *testing.T) {
	t.Parallel()

	stream := v4.Stream{
		ID: 123, Name: "stream", StreamType: "cdn",
		Fields: []v4.Field{
			{ID: 1000, Group: stringPtr("general"), Type: stringPtr("General"), Name: stringPtr("general 1000")},
			{ID: 2000, Group: stringPtr("general"), Type: stringPtr("WebSocket")},
			{ID: 1000, Group: stringPtr("general"), Type: stringPtr("WebSocket")},
			{ID: 1001, Group: stringPtr("request")},
		},
	}

	// the V3 representation holds only the general fields.
	result, err := v4StreamToDetailedStreamVersion(stream)
	require.NoError(t, err)
	assert.Equal(t, []int{1000, 1001}, DataSetFieldsToList(result.DatasetFields))
	assert.Equal(t, "general 1000", result.DatasetFields[0].DatasetFieldName, "the general entry of the shared field is kept")

	// the client records the WebSocket fields in the order of the response.
	client := &v4StreamClient{}
	_, err = client.toDetailedStreamVersion(stream)
	require.NoError(t, err)
	assert.Equal(t, []int64{2000, 1000}, client.webSocketFields())
	assert.Equal(t, []any{int64(2000), int64(1000)}, clientWebSocketFields(client))

	// a later response without WebSocket fields clears them.
	stream.Fields = stream.Fields[:1]
	_, err = client.toDetailedStreamVersion(stream)
	require.NoError(t, err)
	assert.Empty(t, client.webSocketFields())
	assert.Equal(t, []any{}, clientWebSocketFields(client))
}

func TestV4StreamClientGroupDatasetFields(t *testing.T) {
	t.Parallel()

	catalog := &v4.ListFieldsResponse{Fields: []v4.Field{
		{ID: 1000, Group: stringPtr("general"), Type: stringPtr("General")},
		{ID: 1000, Group: stringPtr("general"), Type: stringPtr("WebSocket")},
		{ID: 1001, Group: stringPtr("request")},
		{ID: 2000, Group: stringPtr("general"), Type: stringPtr("websocket")},
		{ID: 2001, Group: stringPtr("message"), Type: stringPtr("WebSocket")},
	}}
	tests := map[string]struct {
		general   []datastream.DatasetFieldID
		webSocket []int64
		want      map[string][]int64
	}{
		"general fields only": {
			general: []datastream.DatasetFieldID{{DatasetFieldID: 1000}, {DatasetFieldID: 1001}},
			want:    map[string][]int64{"general": {1000}, "request": {1001}},
		},
		"WebSocket fields only": {
			webSocket: []int64{2001, 2000},
			want:      map[string][]int64{"websocket": {2001, 2000}},
		},
		"a shared field selected for general logs only": {
			general: []datastream.DatasetFieldID{{DatasetFieldID: 1000}},
			want:    map[string][]int64{"general": {1000}},
		},
		"a shared field selected for WebSocket logs only": {
			general:   []datastream.DatasetFieldID{{DatasetFieldID: 1001}},
			webSocket: []int64{1000},
			want:      map[string][]int64{"request": {1001}, "websocket": {1000}},
		},
		"a shared field selected for both": {
			general:   []datastream.DatasetFieldID{{DatasetFieldID: 1000}},
			webSocket: []int64{2000, 1000},
			want:      map[string][]int64{"general": {1000}, "websocket": {2000, 1000}},
		},
		"WebSocket fields in other catalog groups all go under the websocket key": {
			general:   []datastream.DatasetFieldID{{DatasetFieldID: 1001}},
			webSocket: []int64{2001, 2000},
			want:      map[string][]int64{"request": {1001}, "websocket": {2001, 2000}},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()
			v4Client := testClient.DataStreamV4
			client := &v4StreamClient{DS: testClient.DataStream, v4: v4Client}
			v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).Return(catalog, nil).Once()
			got, err := client.groupDatasetFields(context.Background(), test.general, test.webSocket)
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
			v4Client.AssertExpectations(t)
		})
	}

	t.Run("a general field in the websocket catalog group is rejected", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		v4Client := testClient.DataStreamV4
		client := &v4StreamClient{DS: testClient.DataStream, v4: v4Client}
		v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
			Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1000, Group: stringPtr("WebSocket"), Type: stringPtr("General")}}}, nil).Once()
		_, err := client.groupDatasetFields(context.Background(), []datastream.DatasetFieldID{{DatasetFieldID: 1000}}, nil)
		assert.EqualError(t, err, `data set field 1000 is a general field in the "WebSocket" catalog group, which the API takes for WebSocket fields`)
	})

	t.Run("the catalog error is returned", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		v4Client := testClient.DataStreamV4
		client := &v4StreamClient{DS: testClient.DataStream, v4: v4Client}
		v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
			Return(nil, errors.New("catalog unavailable")).Once()
		_, err := client.groupDatasetFields(context.Background(), nil, []int64{2000})
		assert.EqualError(t, err, "catalog unavailable")
	})
}

// TestV4StreamClientCreateBodyWebSocketFields checks when the request asks the catalog: it is skipped only when the
// stream has neither general nor WebSocket fields.
func TestV4StreamClientCreateBodyWebSocketFields(t *testing.T) {
	t.Parallel()

	// Each subtest gets its own configuration, because the request build sets the destination type on the connector,
	// and the subtests run in parallel.
	newConfiguration := func() datastream.StreamConfiguration {
		return datastream.StreamConfiguration{
			StreamName:  "stream",
			Properties:  []datastream.PropertyID{{PropertyID: 123}},
			Destination: &datastream.S3Connector{Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"},
		}
	}

	t.Run("WebSocket fields without general fields", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		v4Client := testClient.DataStreamV4
		client := &v4StreamClient{DS: testClient.DataStream, v4: v4Client}
		client.withWebSocketFields([]int64{2000})
		v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
			Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 2000, Group: stringPtr("general"), Type: stringPtr("WebSocket")}}}, nil).Once()
		body, err := client.createStreamBody(context.Background(), datastream.LogTypeCDN, newConfiguration())
		require.NoError(t, err)
		assert.Equal(t, map[string][]int64{"websocket": {2000}}, body.Fields)
		v4Client.AssertExpectations(t)
	})

	t.Run("no fields at all", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		v4Client := testClient.DataStreamV4
		client := &v4StreamClient{DS: testClient.DataStream, v4: v4Client}
		client.withWebSocketFields(nil)
		body, err := client.createStreamBody(context.Background(), datastream.LogTypeCDN, newConfiguration())
		require.NoError(t, err)
		assert.Nil(t, body.Fields)
		// the catalog isn't read.
		v4Client.AssertExpectations(t)
	})

	t.Run("a WebSocket field in dataset_fields is rejected before the request", func(t *testing.T) {
		t.Parallel()
		testClient := edgegrid.NewTestClient()
		v4Client := testClient.DataStreamV4
		client := &v4StreamClient{DS: testClient.DataStream, v4: v4Client}
		v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
			Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 2000, Group: stringPtr("general"), Type: stringPtr("WebSocket")}}}, nil).Once()
		withWebSocketInGeneral := newConfiguration()
		withWebSocketInGeneral.DatasetFields = []datastream.DatasetFieldID{{DatasetFieldID: 2000}}
		_, err := client.CreateStream(context.Background(), datastream.CreateStreamRequest{LogType: datastream.LogTypeCDN, StreamConfiguration: withWebSocketInGeneral})
		assert.EqualError(t, err, "data set field 2000 is a WebSocket field, so list it in `websocket_dataset_fields` instead of `dataset_fields`")
		// CreateStream isn't called.
		v4Client.AssertExpectations(t)
	})
}

func TestWebSocketFieldsForRead(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		format  datastream.FormatType
		current []any
		api     []any
		want    []any
	}{
		"a JSON stream keeps the configured order": {
			format: datastream.FormatTypeJson, current: []any{1000, 2000}, api: []any{2000, 1000}, want: []any{1000, 2000},
		},
		"a JSON stream keeps the configured order of the int64 IDs of the API": {
			format: datastream.FormatTypeJson, current: []any{1000, 2000}, api: []any{int64(2000), int64(1000)}, want: []any{1000, 2000},
		},
		"a JSON stream reads a membership change of the int64 IDs of the API": {
			format: datastream.FormatTypeJson, current: []any{1000, 2000}, api: []any{int64(2000), int64(3000)}, want: []any{int64(2000), int64(3000)},
		},
		"a JSON stream reads a membership change": {
			format: datastream.FormatTypeJson, current: []any{1000, 2000}, api: []any{2000, 3000}, want: []any{2000, 3000},
		},
		"a STRUCTURED stream follows the API order": {
			format: datastream.FormatTypeStructured, current: []any{1000, 2000}, api: []any{2000, 1000}, want: []any{2000, 1000},
		},
		"no WebSocket fields": {
			format: datastream.FormatTypeJson, current: []any{1000}, api: []any{}, want: []any{},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{
				"websocket_dataset_fields": test.current,
			})
			stream := &datastream.DetailedStreamVersion{DeliveryConfiguration: datastream.DeliveryConfiguration{Format: test.format}}
			assert.Equal(t, test.want, webSocketFieldsForRead(d, stream, test.api))
		})
	}
}

func stringPtr(s string) *string {
	return &s
}

func boolPtr(b bool) *bool {
	return &b
}

func int64Ptr(i int64) *int64 {
	return &i
}

func TestV4StreamClientObjectConfigurations(t *testing.T) {
	t.Parallel()

	connector := func() *datastream.S3CompatibleConnector {
		return &datastream.S3CompatibleConnector{Endpoint: "https://s3.example.test", Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"}
	}
	apiObjects := func(objects ...v4.StreamObject) []v4.StreamObjectDetails {
		details := make([]v4.StreamObjectDetails, 0, len(objects))
		for _, object := range objects {
			var detail v4.StreamObjectDetails
			switch object := object.(type) {
			case v4.StreamObjectProperty:
				detail = v4.StreamObjectDetails{ObjectType: stringPtr(string(v4.ObjectTypeProperty)), PropertyID: int64Ptr(object.PropertyID), IntegrationType: stringPtr("DS_MANAGED")}
			case v4.StreamObjectEnvironment:
				detail = v4.StreamObjectDetails{ObjectType: stringPtr(string(v4.ObjectTypeEnvironment)), EnvironmentID: int64Ptr(object.EnvironmentID)}
			}
			details = append(details, detail)
		}
		return details
	}
	property := func(id int64) v4.StreamObject {
		return v4.StreamObjectProperty{PropertyID: id}
	}
	environment := func(id int64) v4.StreamObject {
		return v4.StreamObjectEnvironment{EnvironmentID: id}
	}

	tests := map[string]struct {
		properties           []datastream.PropertyID
		environmentIDs       []int64
		expectedObjects      []v4.StreamObject
		expectedPropertyIDs  []int
		expectedEnvironments []int64
	}{
		"property only": {
			properties:          []datastream.PropertyID{{PropertyID: 123}},
			expectedObjects:     []v4.StreamObject{property(123)},
			expectedPropertyIDs: []int{123},
		},
		"environment only": {
			environmentIDs:       []int64{456},
			expectedObjects:      []v4.StreamObject{environment(456)},
			expectedEnvironments: []int64{456},
		},
		"property and environment": {
			properties:           []datastream.PropertyID{{PropertyID: 123}},
			environmentIDs:       []int64{456},
			expectedObjects:      []v4.StreamObject{property(123), environment(456)},
			expectedPropertyIDs:  []int{123},
			expectedEnvironments: []int64{456},
		},
		"several properties and environments": {
			properties:           []datastream.PropertyID{{PropertyID: 123}, {PropertyID: 124}},
			environmentIDs:       []int64{458, 456},
			expectedObjects:      []v4.StreamObject{property(123), property(124), environment(458), environment(456)},
			expectedPropertyIDs:  []int{123, 124},
			expectedEnvironments: []int64{456, 458},
		},
		"environment ID above the int32 range": {
			environmentIDs:       []int64{3000000000},
			expectedObjects:      []v4.StreamObject{environment(3000000000)},
			expectedEnvironments: []int64{3000000000},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			testClient := edgegrid.NewTestClient()
			v3Client := testClient.DataStream
			v4Client := testClient.DataStreamV4
			client := &v4StreamClient{DS: v3Client, v4: v4Client}
			client.withEnvironments(test.environmentIDs)

			configuration := datastream.StreamConfiguration{
				StreamName:         "stream",
				NotificationEmails: []string{},
				DatasetFields:      []datastream.DatasetFieldID{{DatasetFieldID: 1000}},
				Properties:         test.properties,
				Destination:        connector(),
			}
			createBody := v4.CreateStreamBody{
				StreamType:         v4.StreamTypeCDN,
				Name:               "stream",
				NotificationEmails: []string{},
				Fields:             map[string][]int64{"general": {1000}},
				Destination:        mustV3Destination(connector()),
				Delivery:           &v4.DeliveryConfiguration{Compression: v4.CompressionGzip, UploadFilePrefix: stringPtr(""), UploadFileSuffix: stringPtr("")},
				CollectMidgress:    boolPtr(false),
				Objects:            test.expectedObjects,
			}
			response := apiObjects(test.expectedObjects...)

			// create.
			v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
				Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1000, Group: stringPtr("general")}}}, nil).Once()
			v4Client.On("CreateStream", testutils.MockContext, v4.CreateStreamRequest{Body: createBody}).
				Return(&v4.CreateStreamResponse{ID: 123, Name: "stream", StreamType: "cdn", Objects: response}, nil).Once()
			created, err := client.CreateStream(context.Background(), datastream.CreateStreamRequest{LogType: datastream.LogTypeCDN, StreamConfiguration: configuration})
			require.NoError(t, err)
			assert.Equal(t, test.expectedPropertyIDs, propertyIDsOf(created))
			assert.Equal(t, test.expectedEnvironments, client.environments())

			// read: a client that doesn't know the environments reads them from the response.
			reader := &v4StreamClient{DS: v3Client, v4: v4Client}
			v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
				Return(&v4.GetStreamResponse{ID: 123, Name: "stream", StreamType: "cdn", Objects: response}, nil).Once()
			read, err := reader.GetStream(context.Background(), datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN})
			require.NoError(t, err)
			assert.Equal(t, test.expectedPropertyIDs, propertyIDsOf(read))
			assert.Equal(t, test.expectedEnvironments, reader.environments())

			// update: both kinds of objects are sent again, so that the replacement doesn't drop either of them.
			configuration.StreamName = "renamed"
			// the update reads the stream first, to find out whether it uses a saved destination.
			v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
				Return(&v4.GetStreamResponse{ID: 123, Name: "stream", StreamType: "cdn", Objects: response}, nil).Once()
			v4Client.On("ReplaceStream", testutils.MockContext, v4.ReplaceStreamRequest{StreamID: 123, Body: v4.ReplaceStreamBody{
				StreamType:         v4.StreamTypeCDN,
				Name:               "renamed",
				NotificationEmails: []string{},
				Fields:             map[string][]int64{"general": {1000}},
				Destination:        createBody.Destination,
				Delivery:           createBody.Delivery,
				CollectMidgress:    boolPtr(false),
				Objects:            test.expectedObjects,
			}}).Return(&v4.ReplaceStreamResponse{ID: 123, Name: "renamed", StreamType: "cdn", Objects: response}, nil).Once()
			v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
				Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1000, Group: stringPtr("general")}}}, nil).Once()
			updated, err := client.UpdateStream(context.Background(), datastream.UpdateStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN, StreamConfiguration: configuration})
			require.NoError(t, err)
			assert.Equal(t, test.expectedPropertyIDs, propertyIDsOf(updated))
			assert.Equal(t, test.expectedEnvironments, client.environments())

			v4Client.AssertExpectations(t)
			v3Client.AssertExpectations(t)
		})
	}
}

func TestV4StreamClientWithoutEnvironments(t *testing.T) {
	t.Parallel()

	testClient := edgegrid.NewTestClient()
	client := &v4StreamClient{DS: testClient.DataStream, v4: testClient.DataStreamV4}

	// a stream that has no environments reports none, and a response of another stream doesn't leak into the next one.
	testClient.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 1}).
		Return(&v4.GetStreamResponse{ID: 1, StreamType: "cdn", Objects: []v4.StreamObjectDetails{{ObjectType: stringPtr("Environment"), EnvironmentID: int64Ptr(9)}}}, nil).Once()
	testClient.DataStreamV4.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 2}).
		Return(&v4.GetStreamResponse{ID: 2, StreamType: "cdn", Objects: []v4.StreamObjectDetails{{ObjectType: stringPtr("Property"), PropertyID: int64Ptr(5)}}}, nil).Once()

	_, err := client.GetStream(context.Background(), datastream.GetStreamRequest{StreamID: 1, LogType: datastream.LogTypeCDN})
	require.NoError(t, err)
	assert.Equal(t, []int64{9}, client.environments())

	_, err = client.GetStream(context.Background(), datastream.GetStreamRequest{StreamID: 2, LogType: datastream.LogTypeCDN})
	require.NoError(t, err)
	assert.Empty(t, client.environments())

	testClient.DataStreamV4.AssertExpectations(t)
}

// TestEnvironmentIDsKeepInt64Values checks the conversions between the Terraform integers of `environments` and the
// int64 IDs of the provider: the IDs are sorted, and an ID above the int32 range isn't truncated either way.
func TestEnvironmentIDsKeepInt64Values(t *testing.T) {
	t.Parallel()

	set := schema.NewSet(schema.HashInt, []any{3000000000, 456})
	assert.Equal(t, []int64{456, 3000000000}, environmentIDsFromSet(set))

	client := &v4StreamClient{responseEnvironmentIDs: []int64{456, 3000000000}}
	assert.Equal(t, []any{int64(456), int64(3000000000)}, clientEnvironments(client))
}

func TestSetClientEnvironments(t *testing.T) {
	t.Parallel()

	testClient := edgegrid.NewTestClient()

	t.Run("V3 client without environments", func(t *testing.T) {
		t.Parallel()
		assert.NoError(t, setClientEnvironments(testClient.DataStream, nil))
		assert.Empty(t, clientEnvironments(testClient.DataStream))
	})

	t.Run("V3 client rejects environments", func(t *testing.T) {
		t.Parallel()
		err := setClientEnvironments(testClient.DataStream, []int64{1})
		assert.EqualError(t, err, "`environments` requires `delivery_manager_support = true`")
	})

	t.Run("V4 client keeps environments for the next request", func(t *testing.T) {
		t.Parallel()
		client := &v4StreamClient{DS: testClient.DataStream, v4: testClient.DataStreamV4}
		require.NoError(t, setClientEnvironments(client, []int64{1, 2}))
		assert.Equal(t, []int64{1, 2}, client.environmentIDs)
	})
}

func TestSetClientWebSocketFields(t *testing.T) {
	t.Parallel()

	testClient := edgegrid.NewTestClient()

	t.Run("V3 client without WebSocket fields", func(t *testing.T) {
		t.Parallel()
		assert.NoError(t, setClientWebSocketFields(testClient.DataStream, nil))
		assert.Empty(t, clientWebSocketFields(testClient.DataStream))
	})

	t.Run("V3 client rejects WebSocket fields", func(t *testing.T) {
		t.Parallel()
		err := setClientWebSocketFields(testClient.DataStream, []int64{1})
		assert.EqualError(t, err, "`websocket_dataset_fields` requires `delivery_manager_support = true`")
	})

	t.Run("V4 client keeps WebSocket fields for the next request", func(t *testing.T) {
		t.Parallel()
		client := &v4StreamClient{DS: testClient.DataStream, v4: testClient.DataStreamV4}
		require.NoError(t, setClientWebSocketFields(client, []int64{1, 2}))
		assert.Equal(t, []int64{1, 2}, client.webSocketFieldIDs)
		require.NoError(t, setClientWebSocketFields(client, nil))
		assert.Nil(t, client.webSocketFieldIDs)
	})
}

// TestV4StreamClientWebSocketFieldsRoundTrip checks that the WebSocket selection survives a create, a read by a client
// that doesn't know it, as after an import, and an unrelated update. Field 1000 is shared by general and WebSocket
// logs, and field 2000 is a WebSocket field in the `general` catalog group.
func TestV4StreamClientWebSocketFieldsRoundTrip(t *testing.T) {
	t.Parallel()

	connector := func() *datastream.S3CompatibleConnector {
		return &datastream.S3CompatibleConnector{Endpoint: "https://s3.example.test", Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"}
	}
	catalog := &v4.ListFieldsResponse{Fields: []v4.Field{
		{ID: 1000, Group: stringPtr("general"), Type: stringPtr("General")},
		{ID: 1000, Group: stringPtr("general"), Type: stringPtr("WebSocket")},
		{ID: 1001, Group: stringPtr("general"), Type: stringPtr("General")},
		{ID: 2000, Group: stringPtr("general"), Type: stringPtr("websocket")},
	}}
	responseFields := []v4.Field{
		{ID: 1000, Group: stringPtr("general"), Type: stringPtr("General")},
		{ID: 1001, Group: stringPtr("general"), Type: stringPtr("General")},
		{ID: 2000, Group: stringPtr("general"), Type: stringPtr("WebSocket")},
		{ID: 1000, Group: stringPtr("general"), Type: stringPtr("WebSocket")},
	}
	expectedFields := map[string][]int64{"general": {1000, 1001}, "websocket": {2000, 1000}}
	property := []v4.StreamObjectDetails{{ObjectType: stringPtr(string(v4.ObjectTypeProperty)), PropertyID: int64Ptr(123)}}
	generalIDs := func(stream *datastream.DetailedStreamVersion) []int {
		return DataSetFieldsToList(stream.DatasetFields)
	}

	testClient := edgegrid.NewTestClient()
	v3Client := testClient.DataStream
	v4Client := testClient.DataStreamV4

	configuration := datastream.StreamConfiguration{
		StreamName:         "stream",
		NotificationEmails: []string{},
		DatasetFields:      []datastream.DatasetFieldID{{DatasetFieldID: 1000}, {DatasetFieldID: 1001}},
		Properties:         []datastream.PropertyID{{PropertyID: 123}},
		Destination:        connector(),
	}
	createBody := v4.CreateStreamBody{
		StreamType:         v4.StreamTypeCDN,
		Name:               "stream",
		NotificationEmails: []string{},
		Fields:             expectedFields,
		Destination:        mustV3Destination(connector()),
		Delivery:           &v4.DeliveryConfiguration{Compression: v4.CompressionGzip, UploadFilePrefix: stringPtr(""), UploadFileSuffix: stringPtr("")},
		CollectMidgress:    boolPtr(false),
		Objects:            []v4.StreamObject{v4.StreamObjectProperty{PropertyID: 123}},
	}

	// create: the shared field is sent both under its group and under `websocket`.
	client := &v4StreamClient{DS: v3Client, v4: v4Client}
	client.withWebSocketFields([]int64{2000, 1000})
	v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).Return(catalog, nil).Twice()
	v4Client.On("CreateStream", testutils.MockContext, v4.CreateStreamRequest{Body: createBody}).
		Return(&v4.CreateStreamResponse{ID: 123, Name: "stream", StreamType: "cdn", Fields: responseFields, Objects: property}, nil).Once()
	created, err := client.CreateStream(context.Background(), datastream.CreateStreamRequest{LogType: datastream.LogTypeCDN, StreamConfiguration: configuration})
	require.NoError(t, err)
	assert.Equal(t, []int{1000, 1001}, generalIDs(created))
	assert.Equal(t, []int64{2000, 1000}, client.webSocketFields())

	// read: a client that doesn't know the WebSocket fields, as after an import, tells them apart by type.
	reader := &v4StreamClient{DS: v3Client, v4: v4Client}
	v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
		Return(&v4.GetStreamResponse{ID: 123, Name: "stream", StreamType: "cdn", Fields: responseFields, Objects: property}, nil).Twice()
	read, err := reader.GetStream(context.Background(), datastream.GetStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN})
	require.NoError(t, err)
	assert.Equal(t, []int{1000, 1001}, generalIDs(read))
	assert.Equal(t, []int64{2000, 1000}, reader.webSocketFields())

	// update: an unrelated change to the imported stream sends the WebSocket selection that was read back.
	updater := &v4StreamClient{DS: v3Client, v4: v4Client}
	updater.withWebSocketFields(reader.webSocketFields())
	configuration.StreamName = "renamed"
	configuration.DatasetFields = DatasetFieldListToDatasetFields([]any{1000, 1001})
	v4Client.On("ReplaceStream", testutils.MockContext, v4.ReplaceStreamRequest{StreamID: 123, Body: v4.ReplaceStreamBody{
		StreamType:         v4.StreamTypeCDN,
		Name:               "renamed",
		NotificationEmails: []string{},
		Fields:             expectedFields,
		Destination:        createBody.Destination,
		Delivery:           createBody.Delivery,
		CollectMidgress:    boolPtr(false),
		Objects:            createBody.Objects,
	}}).Return(&v4.ReplaceStreamResponse{ID: 123, Name: "renamed", StreamType: "cdn", Fields: responseFields, Objects: property}, nil).Once()
	updated, err := updater.UpdateStream(context.Background(), datastream.UpdateStreamRequest{StreamID: 123, LogType: datastream.LogTypeCDN, StreamConfiguration: configuration})
	require.NoError(t, err)
	assert.Equal(t, []int{1000, 1001}, generalIDs(updated))
	assert.Equal(t, []int64{2000, 1000}, updater.webSocketFields())

	v4Client.AssertExpectations(t)
	v3Client.AssertExpectations(t)
}

func TestV4StreamClientGroupDatasetFieldsErrors(t *testing.T) {
	t.Parallel()

	catalog := &v4.ListFieldsResponse{Fields: []v4.Field{
		{ID: 1000, Group: stringPtr("general"), Type: stringPtr("General")},
		{ID: 2000, Group: stringPtr("general"), Type: stringPtr("WebSocket")},
		{ID: 3000, Group: nil, Type: stringPtr("General")},
	}}
	tests := map[string]struct {
		general       []datastream.DatasetFieldID
		webSocket     []int64
		expectedError string
	}{
		"WebSocket field in dataset_fields": {
			general:       []datastream.DatasetFieldID{{DatasetFieldID: 2000}},
			expectedError: "data set field 2000 is a WebSocket field, so list it in `websocket_dataset_fields` instead of `dataset_fields`",
		},
		"general field in websocket_dataset_fields": {
			general:       []datastream.DatasetFieldID{{DatasetFieldID: 1000}},
			webSocket:     []int64{1000},
			expectedError: "data set field 1000 isn't a WebSocket field, so list it in `dataset_fields` instead of `websocket_dataset_fields`",
		},
		"unknown WebSocket field": {
			webSocket:     []int64{9999},
			expectedError: `data set field 9999 isn't available for log_type "CDN"`,
		},
		"unknown general field": {
			general:       []datastream.DatasetFieldID{{DatasetFieldID: 9999}},
			expectedError: `data set field 9999 isn't available for log_type "CDN"`,
		},
		"general field without group": {
			general:       []datastream.DatasetFieldID{{DatasetFieldID: 3000}},
			expectedError: "data set field 3000 has no group in the catalog, which Delivery Manager support requires",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()
			v4Client := testClient.DataStreamV4
			client := &v4StreamClient{DS: testClient.DataStream, v4: v4Client}
			v4Client.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).Return(catalog, nil).Once()
			_, err := client.groupDatasetFields(context.Background(), test.general, test.webSocket)
			assert.EqualError(t, err, test.expectedError)
			v4Client.AssertExpectations(t)
		})
	}
}

func propertyIDsOf(stream *datastream.DetailedStreamVersion) []int {
	var ids []int
	for _, property := range stream.Properties {
		ids = append(ids, property.PropertyID)
	}
	return ids
}

// TestV4CreateBodySerialization pins the request body as the API receives it: the V4 API requires `streamType`, which
// the provider derives from the `log_type` argument, and doesn't know a `logType` field. The body is sent through the
// SDK to a test server, because the SDK adds the objectType of each object only when it sends a request, and the
// captured objects are compared with JSON written out by hand.
func TestV4CreateBodySerialization(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		logType          datastream.LogType
		expectedType     string
		expectedObjects  string
		configuration    datastream.StreamConfiguration
		environmentIDs   []int64
		expectedFieldMap string
	}{
		"CDN": {
			logType:      datastream.LogTypeCDN,
			expectedType: "cdn",
			configuration: datastream.StreamConfiguration{
				StreamName:            "cdn",
				DatasetFields:         []datastream.DatasetFieldID{{DatasetFieldID: 1000}},
				Properties:            []datastream.PropertyID{{PropertyID: 1}},
				DeliveryConfiguration: datastream.DeliveryConfiguration{Format: datastream.FormatTypeJson, Frequency: datastream.Frequency{IntervalInSeconds: datastream.IntervalInSeconds30}},
				Destination:           &datastream.S3CompatibleConnector{DisplayName: "destination", Endpoint: "s3.example.test", Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"},
			},
			environmentIDs:   []int64{2},
			expectedObjects:  `[{"objectType":"Property","propertyId":1},{"objectType":"Environment","environmentId":2}]`,
			expectedFieldMap: `{"general":[1000]}`,
		},
		"CDN with properties only": {
			logType:      datastream.LogTypeCDN,
			expectedType: "cdn",
			configuration: datastream.StreamConfiguration{
				StreamName:            "cdn",
				DatasetFields:         []datastream.DatasetFieldID{{DatasetFieldID: 1000}},
				Properties:            []datastream.PropertyID{{PropertyID: 11}, {PropertyID: 12}},
				DeliveryConfiguration: datastream.DeliveryConfiguration{Format: datastream.FormatTypeJson, Frequency: datastream.Frequency{IntervalInSeconds: datastream.IntervalInSeconds30}},
				Destination:           &datastream.S3CompatibleConnector{DisplayName: "destination", Endpoint: "s3.example.test", Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"},
			},
			expectedObjects:  `[{"objectType":"Property","propertyId":11},{"objectType":"Property","propertyId":12}]`,
			expectedFieldMap: `{"general":[1000]}`,
		},
		"CDN with environments only": {
			logType:      datastream.LogTypeCDN,
			expectedType: "cdn",
			configuration: datastream.StreamConfiguration{
				StreamName:            "cdn",
				DatasetFields:         []datastream.DatasetFieldID{{DatasetFieldID: 1000}},
				DeliveryConfiguration: datastream.DeliveryConfiguration{Format: datastream.FormatTypeJson, Frequency: datastream.Frequency{IntervalInSeconds: datastream.IntervalInSeconds30}},
				Destination:           &datastream.S3CompatibleConnector{DisplayName: "destination", Endpoint: "s3.example.test", Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"},
			},
			environmentIDs:   []int64{21, 22},
			expectedObjects:  `[{"objectType":"Environment","environmentId":21},{"objectType":"Environment","environmentId":22}]`,
			expectedFieldMap: `{"general":[1000]}`,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			testClient := edgegrid.NewTestClient()
			client := &v4StreamClient{DS: testClient.DataStream, v4: testClient.DataStreamV4}
			client.withEnvironments(test.environmentIDs)
			if test.logType == datastream.LogTypeCDN {
				testClient.DataStreamV4.On("ListFields", testutils.MockContext, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN}).
					Return(&v4.ListFieldsResponse{Fields: []v4.Field{{ID: 1000, Group: stringPtr("general")}}}, nil).Once()
			}

			body, err := client.createStreamBody(context.Background(), test.logType, test.configuration)
			require.NoError(t, err)

			var payload map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(sentCreateStreamBody(t, body), &payload))
			assert.JSONEq(t, `"`+test.expectedType+`"`, string(payload["streamType"]))
			assert.NotContains(t, payload, "logType")
			assert.JSONEq(t, test.expectedObjects, string(payload["objects"]))
			if test.expectedFieldMap != "" {
				assert.JSONEq(t, test.expectedFieldMap, string(payload["fields"]))
			}
			testClient.DataStreamV4.AssertExpectations(t)
		})
	}
}

// sentCreateStreamBody sends body with the SDK's CreateStream to a test server and returns the request body that the
// server received.
func sentCreateStreamBody(t *testing.T, body v4.CreateStreamBody) []byte {
	t.Helper()

	var received []byte
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/datastream-config-api/v4/streams" {
			http.Error(w, "unexpected request "+r.Method+" "+r.URL.Path, http.StatusNotFound)
			return
		}
		var err error
		if received, err = io.ReadAll(r.Body); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":1,"name":"stream","streamType":"cdn"}`))
	}))
	t.Cleanup(server.Close)

	serverURL, err := url.Parse(server.URL)
	require.NoError(t, err)
	certPool := x509.NewCertPool()
	certPool.AddCert(server.Certificate())
	sess, err := session.New(
		session.WithClient(&http.Client{
			Timeout:   10 * time.Second,
			Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: certPool}},
		}),
		session.WithSigner(&sdkedgegrid.Config{Host: serverURL.Host}),
	)
	require.NoError(t, err)

	_, err = v4.Client(sess).CreateStream(context.Background(), v4.CreateStreamRequest{Body: body})
	require.NoError(t, err)
	// Close waits for the handler to return, so received is safe to read.
	server.Close()
	require.NotEmpty(t, received, "the server didn't receive a request body")
	return received
}

func TestV4CreateBodyRejectsOtherLogTypes(t *testing.T) {
	t.Parallel()

	client := &v4StreamClient{}
	for _, logType := range []datastream.LogType{datastream.LogTypeAppSec, datastream.LogTypeAnswerX, datastream.LogTypeEdgeWorkers} {
		t.Run(string(logType), func(t *testing.T) {
			t.Parallel()
			_, err := client.createStreamBody(context.Background(), logType, datastream.StreamConfiguration{
				StreamName:  "stream",
				Destination: &datastream.S3Connector{Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"},
			})
			require.EqualError(t, err, fmt.Sprintf("log_type %q isn't supported with `delivery_manager_support = true`, which supports only the \"CDN\" log type", logType))
		})
	}
}

func TestAPIErrorStatusCode(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		err        error
		statusCode int
		ok         bool
	}{
		"V3 API error":         {err: &datastream.Error{StatusCode: 503}, statusCode: 503, ok: true},
		"wrapped V3 API error": {err: fmt.Errorf("read: %w", &datastream.Error{StatusCode: 404}), statusCode: 404, ok: true},
		"V4 API error":         {err: &v4.Error{Type: "service-unavailable", Status: 503}, statusCode: 503, ok: true},
		"wrapped V4 API error": {err: fmt.Errorf("get stream: %w", &v4.Error{Type: "resource-not-found", Status: 404}), statusCode: 404, ok: true},
		"other error":          {err: errors.New("connection failed")},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			statusCode, ok := apiErrorStatusCode(test.err)
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.statusCode, statusCode)
		})
	}
}

func TestShouldContinueProbingForLogTypeV4(t *testing.T) {
	t.Parallel()

	assert.True(t, shouldContinueProbingForLogType(&v4.Error{Type: "resource-not-found", Status: 404}))
	assert.False(t, shouldContinueProbingForLogType(&v4.Error{Type: "service-unavailable", Status: 503}))
}

// TestV4StreamTypes pins the single table that decides which log types use the DataStream V4 API.
func TestV4StreamTypes(t *testing.T) {
	t.Parallel()

	streamType, supported := v4StreamTypeFor(datastream.LogTypeCDN)
	assert.True(t, supported)
	assert.Equal(t, v4.StreamTypeCDN, streamType)

	for _, logType := range []datastream.LogType{datastream.LogTypeAppSec, datastream.LogTypeAnswerX, datastream.LogTypeEdgeWorkers} {
		_, supported := v4StreamTypeFor(logType)
		assert.False(t, supported, logType)
		assert.EqualError(t, logTypeNotSupportedByV4(logType),
			fmt.Sprintf("log_type %q isn't supported with `delivery_manager_support = true`, which supports only the \"CDN\" log type", logType))
	}

	logType, err := v4StreamTypeToLogType("cdn")
	require.NoError(t, err)
	assert.Equal(t, datastream.LogTypeCDN, logType)

	_, err = v4StreamTypeToLogType("appsec")
	assert.EqualError(t, err, `stream type "appsec" isn't supported by the akamai_datastream resource`)
}

// TestConnectorHasFilenameOptions checks which destinations take a file name prefix and suffix: the file destinations do,
// and the HTTP destinations don't.
func TestConnectorHasFilenameOptions(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		connector datastream.AbstractConnector
		want      bool
	}{
		"S3":            {connector: &datastream.S3Connector{Bucket: "b", Region: "r", AccessKey: "a", SecretAccessKey: "s"}, want: true},
		"S3 compatible": {connector: &datastream.S3CompatibleConnector{Endpoint: "https://s3.example.test", Bucket: "b", Region: "r", AccessKey: "a", SecretAccessKey: "s"}, want: true},
		"GCS":           {connector: &datastream.GCSConnector{Bucket: "b", ProjectID: "p", PrivateKey: "k", ServiceAccountName: "n"}, want: true},
		"HTTPS":         {connector: &datastream.CustomHTTPSConnector{Endpoint: "https://logs.example.test", AuthenticationType: datastream.AuthenticationTypeNone}, want: false},
		"Splunk":        {connector: &datastream.SplunkConnector{Endpoint: "https://splunk.example.test", EventCollectorToken: "t"}, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			destination, err := connectorToV4Destination(test.connector)
			require.NoError(t, err)
			assert.Equal(t, test.want, connectorHasFilenameOptions(destination))
		})
	}
	assert.False(t, connectorHasFilenameOptions(nil))
}

// TestApplyDeliveryConfigurationForReadKeepsExplicitEmptyFileNames checks the read of the file name prefix and suffix:
// a value that the V4 API returned stays as it is, including an empty one, while a missing value falls back to the
// default. The HTTP destinations always get the defaults.
func TestApplyDeliveryConfigurationForReadKeepsExplicitEmptyFileNames(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		connectorKey                   string
		prefixReturned, suffixReturned bool
		wantPrefix, wantSuffix         string
	}{
		"file destination, empty values returned":    {connectorKey: "s3_connector", prefixReturned: true, suffixReturned: true, wantPrefix: "", wantSuffix: ""},
		"file destination, only the prefix returned": {connectorKey: "s3_connector", prefixReturned: true, wantPrefix: "", wantSuffix: DefaultUploadFileSuffix},
		"file destination, nothing returned":         {connectorKey: "s3_connector", wantPrefix: DefaultUploadFilePrefix, wantSuffix: DefaultUploadFileSuffix},
		"HTTP destination, empty values returned":    {connectorKey: "https_connector", prefixReturned: true, suffixReturned: true, wantPrefix: DefaultUploadFilePrefix, wantSuffix: DefaultUploadFileSuffix},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := schema.TestResourceDataRaw(t, datastreamResourceSchema, map[string]any{})
			cfg := datastream.DeliveryConfiguration{Format: datastream.FormatTypeJson}
			applyDeliveryConfigurationForRead(&cfg, d, test.connectorKey, test.prefixReturned, test.suffixReturned)
			assert.Equal(t, test.wantPrefix, cfg.UploadFilePrefix)
			assert.Equal(t, test.wantSuffix, cfg.UploadFileSuffix)
		})
	}
}

// TestConnectorHasFilenameOptionsIgnoresTypeCase is the regression test for Oracle: its V3 destination type is mixed case
// (Oracle_Cloud_Storage), while the type that the V4 destination reports is upper case. The classification of every
// destination as a file or an HTTP destination must not depend on the case of the type.
func TestConnectorHasFilenameOptionsIgnoresTypeCase(t *testing.T) {
	t.Parallel()

	for destinationType, resourceName := range connectorTypeToResourceName {
		want := !slices.Contains(ConnectorsWithoutFilenameOptionsConfig, resourceName)
		for caseName, variant := range map[string]string{
			"as defined": string(destinationType),
			"upper case": strings.ToUpper(string(destinationType)),
			"lower case": strings.ToLower(string(destinationType)),
		} {
			t.Run(resourceName+" "+caseName, func(t *testing.T) {
				t.Parallel()
				destination := v3ConnectorDestination{destinationType: v4.DestinationType(variant)}
				assert.Equal(t, want, connectorHasFilenameOptions(destination))
			})
		}
	}

	t.Run("Oracle is a file destination", func(t *testing.T) {
		t.Parallel()
		assert.True(t, connectorHasFilenameOptions(v3ConnectorDestination{destinationType: v4.DestinationTypeOracleCloudStorage}))
	})
	t.Run("unknown type", func(t *testing.T) {
		t.Parallel()
		assert.False(t, connectorHasFilenameOptions(v3ConnectorDestination{destinationType: "UNKNOWN"}))
	})
	t.Run("destination that isn't a V3 connector", func(t *testing.T) {
		t.Parallel()
		assert.False(t, connectorHasFilenameOptions(&v4.S3Destination{}))
	})
}

// TestV4DestinationToV3RestoresTheV3Type checks that the upper-case destination type that the V4 API returns becomes the V3
// type of the connector for every destination, including Oracle with its mixed-case type, because the resource finds the
// connector block by that type.
func TestV4DestinationToV3RestoresTheV3Type(t *testing.T) {
	t.Parallel()

	for destinationType, resourceName := range connectorTypeToResourceName {
		t.Run(resourceName, func(t *testing.T) {
			t.Parallel()
			destination, err := v4DestinationToV3(&v4.StreamDestinationDetails{
				Details: map[string]any{"destinationType": strings.ToUpper(string(destinationType)), "displayName": "destination"},
			})
			require.NoError(t, err)
			assert.Equal(t, destinationType, destination.DestinationType)
			assert.Equal(t, resourceName, connectorTypeToResourceName[destination.DestinationType])
		})
	}
}

// TestV4StreamToDetailedStreamVersionSortsProperties checks that the properties of a stream are sorted by ID, whatever
// the order of the objects in the response, while the environments don't appear among them.
func TestV4StreamToDetailedStreamVersionSortsProperties(t *testing.T) {
	t.Parallel()

	stream, err := v4StreamToDetailedStreamVersion(v4.Stream{ID: 7, StreamType: "cdn", Objects: []v4.StreamObjectDetails{
		{PropertyID: int64Ptr(30), Name: stringPtr("thirty")},
		{EnvironmentID: int64Ptr(5)},
		{PropertyID: int64Ptr(10), Name: stringPtr("ten")},
		{PropertyID: int64Ptr(20), Name: stringPtr("twenty")},
	}})
	require.NoError(t, err)
	var ids []int
	var names []string
	for _, property := range stream.Properties {
		ids = append(ids, property.PropertyID)
		names = append(names, property.PropertyName)
	}
	assert.Equal(t, []int{10, 20, 30}, ids)
	assert.Equal(t, []string{"ten", "twenty", "thirty"}, names, "the names stay with their IDs")
}

func TestSameDestinationType(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		current  *v4.StreamDestinationDetails
		given    v4.DestinationType
		expected bool
	}{
		"same type":              {current: &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": "S3"}}, given: v4.DestinationTypeS3, expected: true},
		"different case":         {current: &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": "s3"}}, given: v4.DestinationTypeS3, expected: true},
		"different type":         {current: &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": "HTTPS"}}, given: v4.DestinationTypeS3},
		"no destination":         {given: v4.DestinationTypeS3},
		"no type in the details": {current: &v4.StreamDestinationDetails{Details: map[string]any{}}, given: v4.DestinationTypeS3},
		"type is not a string":   {current: &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": 3}}, given: v4.DestinationTypeS3},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.expected, sameDestinationType(test.current, test.given))
		})
	}
}

func TestV4StreamClientUpdateCompressionByDestinationType(t *testing.T) {
	t.Parallel()

	none, gzip := string(v4.CompressionNone), string(v4.CompressionGzip)
	s3 := &datastream.S3Connector{Bucket: "bucket", Region: "region", AccessKey: "access", SecretAccessKey: "secret"}

	tests := map[string]struct {
		current     *v4.StreamDestinationDetails
		delivery    *v4.DeliveryDetails
		destination datastream.AbstractConnector
		want        v4.Compression
	}{
		"same type keeps the delivery compression": {
			current:     &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": "S3"}},
			delivery:    &v4.DeliveryDetails{Compression: &none},
			destination: s3,
			want:        v4.CompressionNone,
		},
		"same type with another case keeps the compression": {
			current:     &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": "s3"}},
			delivery:    &v4.DeliveryDetails{Compression: &none},
			destination: s3,
			want:        v4.CompressionNone,
		},
		"another type drops the delivery compression": {
			current:     &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": "HTTPS"}},
			delivery:    &v4.DeliveryDetails{Compression: &none},
			destination: s3,
		},
		"same type keeps the destination compression when delivery omits it": {
			current:     &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": "S3", "compressLogs": true}},
			delivery:    &v4.DeliveryDetails{},
			destination: s3,
			want:        v4.CompressionGzip,
		},
		"another type drops the destination compression": {
			current:     &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": "S3", "compressLogs": true}},
			delivery:    &v4.DeliveryDetails{},
			destination: &datastream.GCSConnector{Bucket: "bucket", ProjectID: "project", PrivateKey: "key", ServiceAccountName: "account"},
		},
		"compression set in the configuration wins over the same type": {
			current:     &v4.StreamDestinationDetails{Details: map[string]any{"destinationType": "HTTPS"}},
			delivery:    &v4.DeliveryDetails{Compression: &gzip},
			destination: &datastream.CustomHTTPSConnector{Endpoint: "https://example.test", AuthenticationType: datastream.AuthenticationTypeNone, CompressLogs: false},
			want:        v4.CompressionNone,
		},
		"a stream without a destination": {
			delivery:    &v4.DeliveryDetails{Compression: &none},
			destination: s3,
		},
	}
	for name, test := range tests {
		// UpdateStream sets the destination type of the connector, so parallel cases get a copy of it.
		if connector, ok := test.destination.(*datastream.S3Connector); ok {
			cloned := *connector
			test.destination = &cloned
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testClient := edgegrid.NewTestClient()
			v4Client := testClient.DataStreamV4
			client := &v4StreamClient{DS: testClient.DataStream, v4: v4Client}
			v4Client.On("GetStream", testutils.MockContext, v4.GetStreamRequest{StreamID: 123}).
				Return(&v4.GetStreamResponse{ID: 123, Name: "stream", StreamType: "cdn", Destination: test.current, Delivery: test.delivery}, nil).Once()
			delivery := &v4.DeliveryConfiguration{Compression: test.want}
			switch test.destination.(type) {
			case *datastream.S3Connector, *datastream.GCSConnector:
				delivery.UploadFilePrefix, delivery.UploadFileSuffix = stringPtr(""), stringPtr("")
			}
			v4Client.On("ReplaceStream", testutils.MockContext, v4.ReplaceStreamRequest{
				StreamID: 123,
				Body: v4.ReplaceStreamBody{
					StreamType: v4.StreamTypeCDN, Name: "updated", NotificationEmails: []string{},
					Destination: mustV3Destination(test.destination), Delivery: delivery, CollectMidgress: boolPtr(false),
				},
			}).Return(&v4.ReplaceStreamResponse{ID: 123, Name: "updated", StreamType: "cdn"}, nil).Once()

			_, err := client.UpdateStream(context.Background(), datastream.UpdateStreamRequest{
				StreamID: 123, LogType: datastream.LogTypeCDN,
				StreamConfiguration: datastream.StreamConfiguration{StreamName: "updated", Destination: test.destination},
			})
			require.NoError(t, err)
			v4Client.AssertExpectations(t)
		})
	}
}
