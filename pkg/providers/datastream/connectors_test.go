package datastream

import (
	"strconv"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/assert"
)

var resourceSchema = map[string]*schema.Schema{
	"sumologic_connector": datastreamResourceSchema["sumologic_connector"],
	"invalid_connector": {
		Type:     schema.TypeSet,
		MaxItems: 1,
		Optional: true,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"display_name": {
					Type:     schema.TypeString,
					Required: true,
				},
			},
		},
	},
}

func TestConnectorToMap(t *testing.T) {
	t.Parallel()

	type expectedResult struct {
		key   string
		props map[string]interface{}
		error string
	}

	tests := map[string]struct {
		connectorDetails datastream.Destination
		resourceMap      map[string]interface{}
		expectedResult
	}{
		"empty connector details": {
			connectorDetails: datastream.Destination{},
			expectedResult: expectedResult{
				key:   "",
				props: nil,
				error: "",
			},
		},
		"no resource name for invalid connector type": {
			connectorDetails: datastream.Destination{

				DestinationType: datastream.DestinationType("invalid_connector"),
			},
			resourceMap: nil,
			expectedResult: expectedResult{
				error: "cannot find",
			},
		},
		"no connector in local resource": {
			connectorDetails: datastream.Destination{
				CompressLogs:      true,
				DisplayName:       "sumologic connector",
				DestinationType:   datastream.DestinationTypeSumoLogic,
				Endpoint:          "sumologic endpoint",
				ContentType:       "application/json",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			resourceMap: nil,
			expectedResult: expectedResult{
				key: "sumologic_connector",
				props: map[string]interface{}{
					"collector_code":      "",
					"compress_logs":       true,
					"display_name":        "sumologic connector",
					"endpoint":            "sumologic endpoint",
					"content_type":        "application/json",
					"custom_header_name":  "custom_header_name",
					"custom_header_value": "custom_header_value",
				},
			},
		},
		"proper configuration": {
			connectorDetails: datastream.Destination{
				CompressLogs:      true,
				DisplayName:       "sumologic connector",
				DestinationType:   datastream.DestinationTypeSumoLogic,
				Endpoint:          "sumologic endpoint",
				ContentType:       "application/json",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
			resourceMap: map[string]interface{}{
				"sumologic_connector": []interface{}{
					map[string]interface{}{
						"collector_code":      "sumologic_collector_code",
						"compress_logs":       true,
						"display_name":        "sumologic connector",
						"endpoint":            "sumologic endpoint",
						"content_type":        "application/json",
						"custom_header_name":  "custom_header_name",
						"custom_header_value": "custom_header_value",
					},
				},
			},
			expectedResult: expectedResult{
				key: "sumologic_connector",
				props: map[string]interface{}{
					"collector_code":      "sumologic_collector_code",
					"compress_logs":       true,
					"display_name":        "sumologic connector",
					"endpoint":            "sumologic endpoint",
					"content_type":        "application/json",
					"custom_header_name":  "custom_header_name",
					"custom_header_value": "custom_header_value",
				},
			},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			d := schema.TestResourceDataRaw(t, resourceSchema, test.resourceMap)
			resourceKey, properties, err := ConnectorToMap(test.connectorDetails, d)

			expectedResult := test.expectedResult
			errMessage := expectedResult.error
			if errMessage != "" {
				assert.Contains(t, err.Error(), errMessage)
			} else {
				assert.Equal(t, expectedResult.key, resourceKey)
				assert.Equal(t, expectedResult.props, properties)
			}
		})
	}
}

func TestGetConnectors(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		resourceMap    map[string]interface{}
		expectedResult datastream.AbstractConnector
		errorMessage   string
	}{
		"missing connector definition": {
			resourceMap:  nil,
			errorMessage: "missing connector",
		},
		"proper configuration": {
			resourceMap: map[string]interface{}{
				"sumologic_connector": []interface{}{
					map[string]interface{}{
						"collector_code":      "sumologic_collector_code",
						"compress_logs":       true,
						"display_name":        "sumologic connector",
						"endpoint":            "sumologic endpoint",
						"content_type":        "application/json",
						"custom_header_name":  "custom_header_name",
						"custom_header_value": "custom_header_value",
					},
				},
			},
			expectedResult: &datastream.SumoLogicConnector{
				CollectorCode:     "sumologic_collector_code",
				CompressLogs:      true,
				DisplayName:       "sumologic connector",
				Endpoint:          "sumologic endpoint",
				ContentType:       "application/json",
				CustomHeaderName:  "custom_header_name",
				CustomHeaderValue: "custom_header_value",
			},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			d := schema.TestResourceDataRaw(t, resourceSchema, test.resourceMap)
			connectors, err := GetConnectors(d, []string{"sumologic_connector", "invalid_connector"})

			errMessage := test.errorMessage
			if errMessage != "" {
				assert.Contains(t, err.Error(), errMessage)
			} else {
				assert.Equal(t, test.expectedResult, connectors)
			}
		})
	}
}

func TestSetNonNilItemsFromState(t *testing.T) {
	t.Parallel()

	defaultStateValues := map[string]interface{}{
		"a": 1,
		"b": 2,
		"c": nil,
		"d": 4,
		"e": nil,
	}
	tests := map[string]struct {
		expectedState map[string]interface{}
		stateValues   map[string]interface{}
		fields        []string
	}{
		"extract all existing": {
			expectedState: map[string]interface{}{
				"a": 1,
				"b": 2,
			},
			stateValues: defaultStateValues,
			fields:      []string{"a", "b"},
		},
		"extract not existing": {
			expectedState: map[string]interface{}{},
			stateValues:   defaultStateValues,
			fields:        []string{"aa", "bb"},
		},
		"empty fields to extract": {
			expectedState: map[string]interface{}{},
			stateValues:   defaultStateValues,
			fields:        []string{},
		},
		"empty state": {
			expectedState: map[string]interface{}{},
			stateValues:   map[string]interface{}{},
			fields:        []string{"a", "b"},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			state := map[string]interface{}{}
			setNonNilItemsFromState(test.stateValues, state, test.fields...)
			assert.Equal(t, test.expectedState, state)
		})
	}
}

func TestMapNewRelicConnectorContentType(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		state           map[string]any
		apiContentType  string
		expectedContent string
	}{
		"not configured, the API fills in its default": {
			state:           map[string]any{"content_type": "", "auth_token": "token"},
			apiContentType:  "application/json",
			expectedContent: "",
		},
		"configured with the default": {
			state:           map[string]any{"content_type": "application/json", "auth_token": "token"},
			apiContentType:  "application/json",
			expectedContent: "application/json",
		},
		"not configured, the API returns another value": {
			state:           map[string]any{"content_type": "", "auth_token": "token"},
			apiContentType:  "text/plain",
			expectedContent: "text/plain",
		},
		"configured with another value": {
			state:           map[string]any{"content_type": "text/plain", "auth_token": "token"},
			apiContentType:  "text/plain",
			expectedContent: "text/plain",
		},
		"import, no configuration yet": {
			state:           nil,
			apiContentType:  "application/json",
			expectedContent: "application/json",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			result := MapNewRelicConnector(datastream.Destination{
				DisplayName: "New Relic",
				Endpoint:    "https://log-api.newrelic.com/log/v1",
				ContentType: test.apiContentType,
			}, test.state)

			assert.Equal(t, test.expectedContent, result["content_type"])
			assert.Equal(t, "New Relic", result["display_name"])
			assert.Equal(t, "https://log-api.newrelic.com/log/v1", result["endpoint"])
			if test.state != nil {
				assert.Equal(t, "token", result["auth_token"], "the secret comes from the state")
			}
		})
	}
}

func TestSuppressNewRelicDefaultContentType(t *testing.T) {
	t.Parallel()

	// Without the configuration of the connector nothing is hidden: that is the removal of a connector.
	tests := map[string]struct{ key, oldValue, newValue string }{
		"default in the state, omitted, no configuration": {key: "new_relic_connector.123.content_type", oldValue: "application/json"},
		"default in both":                        {key: "new_relic_connector.123.content_type", oldValue: "application/json", newValue: "application/json"},
		"another value in the state, omitted":    {key: "new_relic_connector.123.content_type", oldValue: "text/plain"},
		"empty in the state, default configured": {key: "new_relic_connector.123.content_type", newValue: "application/json"},
		"another value configured":               {key: "new_relic_connector.123.content_type", oldValue: "application/json", newValue: "text/plain"},
		"unexpected key":                         {key: "content_type", oldValue: "application/json"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.False(t, suppressNewRelicDefaultContentType(test.key, test.oldValue, test.newValue, nil))
		})
	}

	// With the configuration of the connector, the default content type is hidden only for the element of the set
	// whose hash matches the configured connector.
	configured := map[string]string{"display_name": "name", "endpoint": "https://example.test", "auth_token": "token"}
	d := newRelicConfiguration(configured)
	element := map[string]any{}
	for _, name := range newRelicConnectorAttributes {
		element[name] = configured[name]
	}
	key := func(hash int) string { return "new_relic_connector." + strconv.Itoa(hash) + ".content_type" }
	hash := newRelicConnectorHash(element)

	t.Run("the configured connector hides the default content type", func(t *testing.T) {
		t.Parallel()
		assert.True(t, suppressNewRelicDefaultContentType(key(hash), newRelicDefaultContentType, "", d))
	})
	t.Run("another connector keeps the default content type visible", func(t *testing.T) {
		t.Parallel()
		assert.False(t, suppressNewRelicDefaultContentType(key(hash+1), newRelicDefaultContentType, "", d))
	})
	t.Run("the configured connector keeps another content type visible", func(t *testing.T) {
		t.Parallel()
		assert.False(t, suppressNewRelicDefaultContentType(key(hash), "text/plain", "", d))
	})
}

// newRelicConfiguration returns resource data whose raw configuration has a New Relic connector with the given
// attributes. Every other attribute is null.
func newRelicConfiguration(connector map[string]string) *schema.ResourceData {
	r := &schema.Resource{Schema: datastreamResourceSchema}
	configType := r.CoreConfigSchema().ImpliedType()
	attributes := make(map[string]cty.Value)
	for name, attributeType := range configType.AttributeTypes() {
		attributes[name] = cty.NullVal(attributeType)
	}
	elementType := configType.AttributeType("new_relic_connector").ElementType()
	element := make(map[string]cty.Value)
	for name, attributeType := range elementType.AttributeTypes() {
		element[name] = cty.NullVal(attributeType)
		if value, ok := connector[name]; ok {
			element[name] = cty.StringVal(value)
		}
	}
	attributes["new_relic_connector"] = cty.SetVal([]cty.Value{cty.ObjectVal(element)})
	return r.Data(&terraform.InstanceState{ID: "1", RawConfig: cty.ObjectVal(attributes)})
}

func TestNewRelicConnectorHash(t *testing.T) {
	t.Parallel()

	connector := func(contentType string) map[string]any {
		return map[string]any{
			"display_name": "name", "endpoint": "https://example.test", "auth_token": "token",
			"content_type": contentType, "custom_header_name": "", "custom_header_value": "",
		}
	}
	// An imported connector and one from a configuration without a content type are the same element of the set.
	assert.Equal(t, newRelicConnectorHash(connector("")), newRelicConnectorHash(connector("application/json")))
	// A different content type, and any other difference, still change the element.
	assert.NotEqual(t, newRelicConnectorHash(connector("")), newRelicConnectorHash(connector("text/plain")))
	other := connector("application/json")
	other["endpoint"] = "https://other.test"
	assert.NotEqual(t, newRelicConnectorHash(connector("application/json")), newRelicConnectorHash(other))
	// The input isn't changed.
	imported := connector("application/json")
	newRelicConnectorHash(imported)
	assert.Equal(t, "application/json", imported["content_type"])
	assert.Zero(t, newRelicConnectorHash("not a map"))
}
