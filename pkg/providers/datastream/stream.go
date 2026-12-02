package datastream

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	v4 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream/v4"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/collections"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// GetConfig builds Config structure
func GetConfig(set *schema.Set) (*datastream.DeliveryConfiguration, error) {
	if set.Len() != 1 {
		return nil, fmt.Errorf("missing delivery configuration definition")
	}

	configList := set.List()
	configMap, ok := configList[0].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("delivery configuration has invalid structure")
	}

	frequencySet, ok := configMap["frequency"]
	if !ok {
		return nil, fmt.Errorf("missing frequency block in configuration")
	}

	frequency, err := GetFrequency(frequencySet.(*schema.Set))
	if err != nil {
		return nil, err
	}

	var delimiterPtr *datastream.DelimiterType
	if delimiterStr := configMap["field_delimiter"].(string); delimiterStr != "" {
		delimiterPtr = datastream.DelimiterTypePtr(datastream.DelimiterType(delimiterStr))
	}

	return &datastream.DeliveryConfiguration{
		Delimiter:        delimiterPtr,
		Format:           datastream.FormatType(configMap["format"].(string)),
		Frequency:        *frequency,
		UploadFilePrefix: configMap["upload_file_prefix"].(string),
		UploadFileSuffix: configMap["upload_file_suffix"].(string),
	}, nil
}

// ConfigToSet converts Config struct to set
func ConfigToSet(cfg datastream.DeliveryConfiguration) []map[string]interface{} {
	delimiter := *datastream.DelimiterTypePtr("")
	if cfg.Delimiter != nil {
		delimiter = *cfg.Delimiter
	}

	return []map[string]interface{}{{
		"field_delimiter":    string(delimiter),
		"format":             string(cfg.Format),
		"frequency":          FrequencyToSet(cfg.Frequency),
		"upload_file_prefix": cfg.UploadFilePrefix,
		"upload_file_suffix": cfg.UploadFileSuffix,
	}}
}

// GetFrequency builds Frequency structure
func GetFrequency(set *schema.Set) (*datastream.Frequency, error) {
	if set.Len() != 1 {
		return nil, fmt.Errorf("missing frequency definition")
	}

	freqList := set.List()
	freqMap, ok := freqList[0].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("frequency has invalid structure")
	}

	return &datastream.Frequency{
		IntervalInSeconds: datastream.IntervalInSeconds(freqMap["interval_in_secs"].(int)),
	}, nil
}

// FrequencyToSet converts Frequency struct to map
func FrequencyToSet(freq datastream.Frequency) []map[string]interface{} {
	return []map[string]interface{}{{
		"interval_in_secs": int(freq.IntervalInSeconds),
	}}
}

// InterfaceSliceToIntSlice converts schema.Set to slice of ints
func InterfaceSliceToIntSlice(list []interface{}) []int {
	intList := make([]int, len(list))
	for i, v := range list {
		intList[i] = v.(int)
	}
	return intList
}

// DatasetFieldListToDatasetFields converts schema.Set to slice of DatasetFieldId
func DatasetFieldListToDatasetFields(list []interface{}) []datastream.DatasetFieldID {

	datasetFields := make([]datastream.DatasetFieldID, 0)

	for _, v := range list {
		datasetFields = append(datasetFields, datastream.DatasetFieldID{DatasetFieldID: v.(int)})
	}
	return datasetFields
}

// DataSetFieldsToList converts slice of dataSetFields to slice of ints
func DataSetFieldsToList(dataSetFields []datastream.DataSetField) []int {

	ids := make([]int, 0, len(dataSetFields))

	for _, field := range dataSetFields {
		ids = append(ids, field.DatasetFieldID)
	}

	return ids
}

// PropertyToList converts slice of Properties to slice of ints
func PropertyToList(properties []datastream.Property) []string {
	ids := make([]string, 0, len(properties))

	for _, property := range properties {
		ids = append(ids, strconv.Itoa(property.PropertyID))
	}

	return ids
}

// AppSecConfigsToIDsList converts a list of AppSecConfig structs to a list of IDs
func AppSecConfigsToIDsList(configs []datastream.AppSecConfig) []int {
	ids := make([]int, 0, len(configs))

	for _, config := range configs {
		ids = append(ids, config.AppSecID)
	}

	return ids
}

// AnswerXServiceIDsToList converts a list of AnswerXServiceDetail structs to a list of IDs.
func AnswerXServiceIDsToList(answerXServiceIDs []datastream.AnswerXServiceDetail) []int {
	ids := make([]int, 0, len(answerXServiceIDs))

	for _, service := range answerXServiceIDs {
		ids = append(ids, int(service.SSID))
	}

	return ids
}

// GetPropertiesList converts propertyIDs with and without "prp_" prefix to slice of ints
func GetPropertiesList(properties []any) ([]datastream.PropertyID, error) {
	ids := make([]datastream.PropertyID, 0, len(properties))

	for _, property := range properties {
		propertyID, err := strconv.Atoi(strings.TrimPrefix(property.(string), "prp_"))
		if err != nil {
			return nil, err
		}
		ids = append(ids, datastream.PropertyID{PropertyID: propertyID})
	}

	return ids, nil
}

// GetAppSecConfigIDs converts a list of AppSec config IDs to a slice of AppSecConfigID types
func GetAppSecConfigIDs(appSecConfigs []any) ([]datastream.AppSecConfigID, error) {
	ids := make([]datastream.AppSecConfigID, 0, len(appSecConfigs))

	for _, config := range appSecConfigs {
		appSecID, ok := config.(int)
		if !ok {
			return nil, fmt.Errorf("expected `app_sec_id` to be an integer but got %T", config)
		}
		ids = append(ids, datastream.AppSecConfigID{AppSecID: appSecID})
	}
	return ids, nil
}

// GetAnswerXServiceIDsFromSet converts a set of service ID integers to a slice of AnswerXServiceID types.
func GetAnswerXServiceIDsFromSet(serviceIDs *schema.Set) ([]datastream.AnswerXServiceID, error) {
	if serviceIDs == nil {
		return nil, nil
	}

	ids := make([]datastream.AnswerXServiceID, 0, serviceIDs.Len())

	for _, id := range serviceIDs.List() {
		ssid, ok := id.(int)
		if !ok {
			return nil, fmt.Errorf("expected `service_id` to be an integer, but got %T", id)
		}
		ids = append(ids, datastream.AnswerXServiceID{SSID: int64(ssid)})
	}
	return ids, nil
}

// StreamIDToPapiJSON generates PAPI JSON with given id of a stream
func StreamIDToPapiJSON(id int64) string {
	return fmt.Sprintf(
		`
{
    "name": "Datastream Rule",
    "children": [],
    "behaviors": [
        {
            "name": "datastream",
            "options": {
                "streamType": "LOG",
                "logEnabled": true,
                "logStreamName": %d,
                "samplingPercentage": 100
            }
        }
    ],
    "criteria": [],
    "criteriaMustSatisfy": "all"
}
`, id)
}

// v4StreamClient manages streams with the DataStream V4 API behind the DataStream V3 client interface, so that
// the resource logic is shared by both API versions. Methods it doesn't override use the V3 client.
type v4StreamClient struct {
	datastream.DS
	v4 v4.DS

	// environmentIDs are the environments to send as stream objects with the next create or replace request. The V3
	// stream configuration has no environments, so the resource passes them through the client.
	environmentIDs []int64

	// webSocketFieldIDs are the WebSocket data set fields to send with the next create or replace request. The V3
	// stream configuration can't tell a WebSocket field from a general one, and a field ID can be both, so the resource
	// passes them through the client.
	webSocketFieldIDs []int64

	// responseWebSocketFieldIDs are the WebSocket data set fields of the stream in the last response of the API, in
	// the order of the response.
	responseWebSocketFieldIDs []int64

	// responseEnvironmentIDs are the environments of the stream in the last response of the API, which the V3 stream
	// model can't hold either.
	responseEnvironmentIDs []int64

	// responseUploadFilePrefixSet and responseUploadFileSuffixSet tell whether the last response of the API returned the
	// upload file prefix and suffix. The V3 stream model can't tell an empty value from a missing one, and the V4 API
	// can: an empty value is an explicit choice for a stream with a file destination.
	responseUploadFilePrefixSet, responseUploadFileSuffixSet bool
}

var _ datastream.DS = &v4StreamClient{}

// withEnvironments sets the environments that the next create or replace request sends, next to the properties.
func (c *v4StreamClient) withEnvironments(environmentIDs []int64) {
	c.environmentIDs = environmentIDs
}

// withWebSocketFields sets the WebSocket data set fields that the next create or replace request sends.
func (c *v4StreamClient) withWebSocketFields(fieldIDs []int64) {
	c.webSocketFieldIDs = fieldIDs
}

// webSocketFields returns the WebSocket data set fields in the last response of the API.
func (c *v4StreamClient) webSocketFields() []int64 {
	return c.responseWebSocketFieldIDs
}

// uploadFilePartsSet tells whether the last response of the API returned the upload file prefix and suffix.
func (c *v4StreamClient) uploadFilePartsSet() (prefix, suffix bool) {
	return c.responseUploadFilePrefixSet, c.responseUploadFileSuffixSet
}

// environments returns the IDs of the environments in the last response of the API in ascending order.
func (c *v4StreamClient) environments() []int64 {
	return c.responseEnvironmentIDs
}

// errObjectWithoutID is the error for a stream object that is neither a property nor an environment, which the provider
// can't represent.
func errObjectWithoutID(streamID int64) error {
	return fmt.Errorf("stream %d has an object with neither a property ID nor an environment ID", streamID)
}

// StreamStatus returns the status of the stream from the raw V4 response, which doesn't have to be convertible.
func (c *v4StreamClient) StreamStatus(ctx context.Context, params datastream.GetStreamRequest) (datastream.StreamStatus, error) {
	stream, err := c.v4.GetStream(ctx, v4.GetStreamRequest{StreamID: params.StreamID, Version: params.Version})
	if err != nil {
		return "", err
	}
	if stream == nil {
		return "", fmt.Errorf("the API returned no stream %d", params.StreamID)
	}
	if stream.Status == nil {
		return "", fmt.Errorf("the API returned no status for stream %d", params.StreamID)
	}
	return v4StatusToStreamStatus(*stream.Status)
}

// toDetailedStreamVersion converts a stream returned by the API and records its environments and WebSocket fields.
func (c *v4StreamClient) toDetailedStreamVersion(stream v4.Stream) (*datastream.DetailedStreamVersion, error) {
	c.responseEnvironmentIDs = environmentIDsOfStream(stream)
	c.responseWebSocketFieldIDs = webSocketFieldIDsOfStream(stream)
	c.responseUploadFilePrefixSet = stream.Delivery != nil && stream.Delivery.UploadFilePrefix != nil
	c.responseUploadFileSuffixSet = stream.Delivery != nil && stream.Delivery.UploadFileSuffix != nil
	return v4StreamToDetailedStreamVersion(stream)
}

// environmentIDsOfStream returns the IDs of the environment objects of the stream in ascending order.
func environmentIDsOfStream(stream v4.Stream) []int64 {
	var ids []int64
	for _, object := range stream.Objects {
		if object.EnvironmentID != nil {
			ids = append(ids, *object.EnvironmentID)
		}
	}
	slices.Sort(ids)
	return ids
}

// webSocketFieldIDsOfStream returns the IDs of the WebSocket fields of the stream in the order of the response.
func webSocketFieldIDsOfStream(stream v4.Stream) []int64 {
	var ids []int64
	for _, field := range stream.Fields {
		if isWebSocketField(field) {
			ids = append(ids, field.ID)
		}
	}
	return ids
}

const (
	// v4FieldTypeWebSocket is the type of a WebSocket data set field. The API compares it case-insensitively.
	v4FieldTypeWebSocket = "WebSocket"

	// v4WebSocketFieldsKey is the key of the WebSocket fields in the fields of a request. The API delivers a field as
	// a WebSocket field only when it's listed under this key, whatever its catalog group.
	v4WebSocketFieldsKey = "websocket"
)

// isWebSocketField reports whether the field is a WebSocket field. A field ID that general and WebSocket logs share
// appears once with each type, so the type, not the ID or the group, tells the selections apart.
func isWebSocketField(field v4.Field) bool {
	return field.Type != nil && strings.EqualFold(*field.Type, v4FieldTypeWebSocket)
}

func (c *v4StreamClient) CreateStream(ctx context.Context, params datastream.CreateStreamRequest) (*datastream.DetailedStreamVersion, error) {
	body, err := c.createStreamBody(ctx, params.LogType, params.StreamConfiguration)
	if err != nil {
		return nil, err
	}
	stream, err := c.v4.CreateStream(ctx, v4.CreateStreamRequest{Activate: params.Activate, Body: body})
	if err != nil {
		return nil, err
	}
	created, err := c.toDetailedStreamVersion(v4.Stream(*stream))
	if err != nil {
		// The stream exists, so the caller needs its ID to record it and not to leave an unmanaged stream.
		return &datastream.DetailedStreamVersion{StreamID: stream.ID}, err
	}
	return created, nil
}

func (c *v4StreamClient) GetStream(ctx context.Context, params datastream.GetStreamRequest) (*datastream.DetailedStreamVersion, error) {
	stream, err := c.v4.GetStream(ctx, v4.GetStreamRequest{StreamID: params.StreamID, Version: params.Version})
	if err != nil {
		return nil, err
	}
	return c.toDetailedStreamVersion(v4.Stream(*stream))
}

// UpdateStream replaces the stream, matching the full-replacement semantics of the V3 update.
func (c *v4StreamClient) UpdateStream(ctx context.Context, params datastream.UpdateStreamRequest) (*datastream.DetailedStreamVersion, error) {
	body, err := c.createStreamBody(ctx, params.LogType, params.StreamConfiguration)
	if err != nil {
		return nil, err
	}
	// The stream is read before it is replaced, so that a saved destination, which the replacement would swap for an
	// inline copy, is detected even when the update skips the refresh.
	current, err := c.v4.GetStream(ctx, v4.GetStreamRequest{StreamID: params.StreamID})
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, fmt.Errorf("reading stream %d before replacement returned no response", params.StreamID)
	}
	if current.Destination != nil && current.Destination.ID != nil && *current.Destination.ID != "" {
		return nil, errSavedDestination(*current.Destination.ID)
	}
	// The compression is carried over only when the destination type stays the same. A different type has its own
	// default, and compress_logs is computed, so the user could not correct a value inherited from another type.
	if _, configured := connectorCompressionToV4(params.StreamConfiguration.Destination); !configured && body.Destination != nil &&
		sameDestinationType(current.Destination, body.Destination.DestinationType()) {
		if current.Delivery != nil && current.Delivery.Compression != nil {
			body.Delivery.Compression = v4.Compression(*current.Delivery.Compression)
		} else if current.Destination != nil {
			if _, hasCompression := current.Destination.Details["compressLogs"]; hasCompression {
				destination, err := v4DestinationToV3(current.Destination)
				if err != nil {
					return nil, err
				}
				body.Delivery.Compression = compressionToV4(destination.CompressLogs)
			}
		}
	}
	notificationEmails := body.NotificationEmails
	if notificationEmails == nil {
		notificationEmails = []string{}
	}
	stream, err := c.v4.ReplaceStream(ctx, v4.ReplaceStreamRequest{
		StreamID: params.StreamID,
		Activate: params.Activate,
		Body: v4.ReplaceStreamBody{
			StreamType:         body.StreamType,
			Name:               body.Name,
			SamplingPercentage: body.SamplingPercentage,
			NotificationEmails: notificationEmails,
			Fields:             body.Fields,
			Destination:        body.Destination,
			Delivery:           body.Delivery,
			CollectMidgress:    body.CollectMidgress,
			Objects:            body.Objects,
		},
	})
	if err != nil {
		return nil, err
	}
	return c.toDetailedStreamVersion(v4.Stream(*stream))
}

func (c *v4StreamClient) DeleteStream(ctx context.Context, params datastream.DeleteStreamRequest) error {
	return c.v4.DeleteStream(ctx, v4.DeleteStreamRequest{StreamID: params.StreamID})
}

// ActivateStream starts activation. The caller polls for completion.
func (c *v4StreamClient) ActivateStream(ctx context.Context, params datastream.ActivateStreamRequest) (*datastream.DetailedStreamVersion, error) {
	return nil, c.v4.ActivateStream(ctx, v4.ActivateStreamRequest{StreamID: params.StreamID})
}

// DeactivateStream starts deactivation. The caller polls for completion.
func (c *v4StreamClient) DeactivateStream(ctx context.Context, params datastream.DeactivateStreamRequest) (*datastream.DetailedStreamVersion, error) {
	return nil, c.v4.DeactivateStream(ctx, v4.DeactivateStreamRequest{StreamID: params.StreamID})
}

// createStreamBody converts a V3 stream configuration to a V4 stream definition.
func (c *v4StreamClient) createStreamBody(ctx context.Context, logType datastream.LogType, cfg datastream.StreamConfiguration) (v4.CreateStreamBody, error) {
	// The V4 API serves only CDN streams, and the resource rejects the other log types while it validates the
	// configuration.
	streamType, supported := v4StreamTypeFor(logType)
	if !supported {
		return v4.CreateStreamBody{}, logTypeNotSupportedByV4(logType)
	}

	destination, err := connectorToV4Destination(cfg.Destination)
	if err != nil {
		return v4.CreateStreamBody{}, err
	}

	body := v4.CreateStreamBody{
		Name:               cfg.StreamName,
		SamplingPercentage: int64(cfg.SamplingPercentage),
		NotificationEmails: cfg.NotificationEmails,
		Destination:        destination,
		Delivery:           deliveryConfigurationToV4(cfg.DeliveryConfiguration, connectorHasFilenameOptions(destination)),
		// The latency profile is set only when the stream is created, and an update that omits it keeps it.
		EnableFasterLatency: cfg.EnableFasterLatency,
		EnableCompleteness:  cfg.EnableCompleteness,
	}
	if compression, configured := connectorCompressionToV4(cfg.Destination); configured {
		body.Delivery.Compression = compression
	}

	// The Terraform attribute stays `log_type`, because renaming it would break existing configurations and the DataStream
	// V3 API identifies the log type in the URL path. The V4 API names the same value `streamType` and requires it
	// as the discriminator of the request body.
	body.StreamType = streamType
	body.CollectMidgress = &cfg.CollectMidgress
	for _, property := range cfg.Properties {
		body.Objects = append(body.Objects, v4.StreamObjectProperty{PropertyID: int64(property.PropertyID)})
	}
	for _, environmentID := range c.environmentIDs {
		body.Objects = append(body.Objects, v4.StreamObjectEnvironment{EnvironmentID: environmentID})
	}
	if len(cfg.DatasetFields) > 0 || len(c.webSocketFieldIDs) > 0 {
		if body.Fields, err = c.groupDatasetFields(ctx, cfg.DatasetFields, c.webSocketFieldIDs); err != nil {
			return v4.CreateStreamBody{}, err
		}
	}
	return body, nil
}

// groupDatasetFields builds the fields of a request. A general field goes under its catalog group, and a WebSocket
// field goes under the `websocket` key whatever its catalog group. The catalog lists a field ID that general and
// WebSocket logs share once for each type, so it's indexed by ID and type, and a shared ID can be selected as a general
// field, as a WebSocket field or as both.
func (c *v4StreamClient) groupDatasetFields(ctx context.Context, generalFields []datastream.DatasetFieldID, webSocketFieldIDs []int64) (map[string][]int64, error) {
	catalog, err := c.v4.ListFields(ctx, v4.ListFieldsRequest{StreamType: v4.StreamTypeCDN})
	if err != nil {
		return nil, err
	}
	generalGroups := make(map[int64]*string, len(catalog.Fields))
	webSocket := make(map[int64]bool)
	for _, field := range catalog.Fields {
		if isWebSocketField(field) {
			webSocket[field.ID] = true
		} else {
			generalGroups[field.ID] = field.Group
		}
	}
	result := make(map[string][]int64)
	for _, field := range generalFields {
		id := int64(field.DatasetFieldID)
		group, ok := generalGroups[id]
		if !ok {
			if webSocket[id] {
				return nil, fmt.Errorf("data set field %d is a WebSocket field, so list it in `websocket_dataset_fields` instead of `dataset_fields`", id)
			}
			return nil, fmt.Errorf("data set field %d isn't available for log_type %q", id, datastream.LogTypeCDN)
		}
		if group == nil {
			return nil, fmt.Errorf("data set field %d has no group in the catalog, which Delivery Manager support requires", id)
		}
		if strings.EqualFold(*group, v4WebSocketFieldsKey) {
			return nil, fmt.Errorf("data set field %d is a general field in the %q catalog group, which the API takes for WebSocket fields", id, *group)
		}
		result[*group] = append(result[*group], id)
	}
	for _, id := range webSocketFieldIDs {
		if !webSocket[id] {
			if _, general := generalGroups[id]; general {
				return nil, fmt.Errorf("data set field %d isn't a WebSocket field, so list it in `dataset_fields` instead of `websocket_dataset_fields`", id)
			}
			return nil, fmt.Errorf("data set field %d isn't available for log_type %q", id, datastream.LogTypeCDN)
		}
		result[v4WebSocketFieldsKey] = append(result[v4WebSocketFieldsKey], id)
	}
	return result, nil
}

// connectorHasFilenameOptions reports whether the destination is a file destination, whose file names can have a
// prefix and a suffix. The HTTP destinations don't have them.
func connectorHasFilenameOptions(destination v4.Destination) bool {
	connector, ok := destination.(v3ConnectorDestination)
	if !ok {
		return false
	}
	// the V3 destination types are not all upper case, while the V4 ones are, so the types are compared ignoring the case.
	for destinationType, resourceName := range connectorTypeToResourceName {
		if strings.EqualFold(string(destinationType), string(connector.destinationType)) {
			return !collections.StringInSlice(ConnectorsWithoutFilenameOptionsConfig, resourceName)
		}
	}
	return false
}

// deliveryConfigurationToV4 converts the delivery configuration. A file destination always sends its prefix and suffix,
// including an empty one, because the V4 API takes an empty value as an explicit choice and a missing one as
// "unchanged". The other destinations never send them.
func deliveryConfigurationToV4(cfg datastream.DeliveryConfiguration, fileDestination bool) *v4.DeliveryConfiguration {
	delivery := &v4.DeliveryConfiguration{
		Format:                v4.DeliveryFormat(strings.ToLower(string(cfg.Format))),
		UploadIntervalSeconds: int64(cfg.Frequency.IntervalInSeconds),
	}
	if cfg.Delimiter != nil {
		delivery.FieldDelimiter = v4.FieldDelimiter(strings.ToLower(string(*cfg.Delimiter)))
	}
	if fileDestination || cfg.UploadFilePrefix != "" {
		delivery.UploadFilePrefix = &cfg.UploadFilePrefix
	}
	if fileDestination || cfg.UploadFileSuffix != "" {
		delivery.UploadFileSuffix = &cfg.UploadFileSuffix
	}
	return delivery
}

func connectorCompressionToV4(connector datastream.AbstractConnector) (v4.Compression, bool) {
	switch c := connector.(type) {
	case *datastream.CustomHTTPSConnector:
		return compressionToV4(c.CompressLogs), true
	case *datastream.SumoLogicConnector:
		return compressionToV4(c.CompressLogs), true
	case *datastream.TrafficPeakConnector:
		return compressionToV4(c.CompressLogs), true
	case *datastream.DatadogConnector:
		return compressionToV4(c.CompressLogs), true
	case *datastream.SplunkConnector:
		return compressionToV4(c.CompressLogs), true
	case *datastream.S3CompatibleConnector:
		return v4.CompressionGzip, true
	default:
		return "", false
	}
}

func compressionToV4(compress bool) v4.Compression {
	if compress {
		return v4.CompressionGzip
	}
	return v4.CompressionNone
}

// v3ConnectorDestination is a DataStream V4 stream destination in the structure of the V3 destination: the
// `destinationType` of the connector and the V3 field names. This lets every connector and connector option, including
// custom headers and content types, be used with `delivery_manager_support = true`.
type v3ConnectorDestination struct {
	connector       datastream.AbstractConnector
	destinationType v4.DestinationType
}

var _ v4.Destination = v3ConnectorDestination{}

// MarshalJSON returns the V3 JSON of the connector, with the upper-case `destinationType` that the DataStream V4 API uses.
func (d v3ConnectorDestination) MarshalJSON() ([]byte, error) {
	data, err := json.Marshal(d.connector)
	if err != nil {
		return nil, err
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	destinationType, err := json.Marshal(d.destinationType)
	if err != nil {
		return nil, err
	}
	fields["destinationType"] = destinationType
	return json.Marshal(fields)
}

// Validate validates the connector.
func (d v3ConnectorDestination) Validate() error {
	return d.connector.Validate()
}

// DestinationType returns the upper-case destination type of the connector.
func (d v3ConnectorDestination) DestinationType() v4.DestinationType {
	return d.destinationType
}

// connectorToV4Destination converts a V3 connector to an inline V4 destination.
func connectorToV4Destination(connector datastream.AbstractConnector) (v4.Destination, error) {
	if connector == nil {
		return nil, errors.New("stream destination is required with delivery_manager_support")
	}
	connector.SetDestinationType()
	data, err := json.Marshal(connector)
	if err != nil {
		return nil, fmt.Errorf("converting stream destination: %w", err)
	}
	var destination struct {
		DestinationType string `json:"destinationType"`
	}
	if err := json.Unmarshal(data, &destination); err != nil {
		return nil, fmt.Errorf("converting stream destination: %w", err)
	}
	return v3ConnectorDestination{connector: connector, destinationType: v4.DestinationType(strings.ToUpper(destination.DestinationType))}, nil
}

// v4StreamToDetailedStreamVersion converts a V4 stream to the V3 representation used by the resource.
func v4StreamToDetailedStreamVersion(stream v4.Stream) (*datastream.DetailedStreamVersion, error) {
	logType, err := v4StreamTypeToLogType(stream.StreamType)
	if err != nil {
		return nil, err
	}
	destination, err := v4DestinationToV3(stream.Destination)
	if err != nil {
		return nil, err
	}
	status, err := v4StatusToStreamStatus(deref(stream.Status))
	if err != nil {
		return nil, fmt.Errorf("stream %d: %w", stream.ID, err)
	}

	result := &datastream.DetailedStreamVersion{
		CreatedBy:          deref(stream.CreatedBy),
		CreatedDate:        formatV4Time(stream.CreatedAt),
		CollectMidgress:    deref(stream.CollectMidgress),
		Destination:        destination,
		LatestVersion:      int(deref(stream.LatestVersion)),
		ModifiedBy:         deref(stream.UpdatedBy),
		ModifiedDate:       formatV4Time(stream.UpdatedAt),
		NotificationEmails: stream.NotificationEmails,
		ProductID:          deref(stream.ProductID),
		StreamID:           stream.ID,
		StreamName:         stream.Name,
		StreamVersion:      deref(stream.LatestVersion),
		StreamStatus:       status,
		IntegrationType:    deref(stream.IntegrationType),
		SamplingPercentage: int(deref(stream.SamplingPercentage)),
		LogType:            logType,
	}
	// The API reports the latency profile only for the accounts in the latency coexistence program.
	result.EnableFasterLatency = stream.EnableFasterLatency
	result.EnableCompleteness = stream.EnableCompleteness
	// The WebSocket fields can't be held by the V3 stream model, so the client records them separately, and a field ID
	// that general and WebSocket logs share is a general field here only when its general entry is selected.
	for _, field := range stream.Fields {
		if isWebSocketField(field) {
			continue
		}
		result.DatasetFields = append(result.DatasetFields, datastream.DataSetField{
			DatasetFieldID:          int(field.ID),
			DatasetFieldDescription: deref(field.Description),
			DatasetFieldJsonKey:     deref(field.JSONKey),
			DatasetFieldName:        deref(field.Name),
			DatasetFieldGroup:       deref(field.Group),
		})
	}
	for _, object := range stream.Objects {
		if object.PropertyID == nil && object.EnvironmentID == nil {
			return nil, errObjectWithoutID(stream.ID)
		}
		if object.PropertyID != nil {
			result.Properties = append(result.Properties, datastream.Property{
				PropertyID:      int(*object.PropertyID),
				PropertyName:    deref(object.Name),
				IntegrationType: deref(object.IntegrationType),
			})
		}
	}
	// the API can return the objects in any order, so the properties are sorted to keep the state stable.
	slices.SortStableFunc(result.Properties, func(a, b datastream.Property) int {
		return cmp.Compare(a.PropertyID, b.PropertyID)
	})
	if stream.Delivery != nil {
		result.DeliveryConfiguration = datastream.DeliveryConfiguration{
			Format:           datastream.FormatType(strings.ToUpper(deref(stream.Delivery.Format))),
			Frequency:        datastream.Frequency{IntervalInSeconds: datastream.IntervalInSeconds(deref(stream.Delivery.UploadIntervalSeconds))},
			UploadFilePrefix: deref(stream.Delivery.UploadFilePrefix),
			UploadFileSuffix: deref(stream.Delivery.UploadFileSuffix),
		}
		if stream.Delivery.Compression != nil {
			result.Destination.CompressLogs = v4.Compression(*stream.Delivery.Compression) == v4.CompressionGzip
		}
		if stream.Delivery.FieldDelimiter != nil {
			delimiter := datastream.DelimiterType(strings.ToUpper(*stream.Delivery.FieldDelimiter))
			result.DeliveryConfiguration.Delimiter = &delimiter
		}
	}
	return result, nil
}

// sameDestinationType tells whether the destination of the stream has the given type.
func sameDestinationType(current *v4.StreamDestinationDetails, destinationType v4.DestinationType) bool {
	if current == nil {
		return false
	}
	currentType, ok := current.Details["destinationType"].(string)
	return ok && strings.EqualFold(currentType, string(destinationType))
}

// errSavedDestination is the error for a stream that uses a saved destination, which the provider can't represent.
func errSavedDestination(id string) error {
	return fmt.Errorf("the stream uses the saved destination %q, which the provider doesn't support; "+
		"manage the stream with an inline destination or outside Terraform", id)
}

// v4DestinationToV3 converts the destination details of a V4 stream, which use the V3 connector field names, to
// the V3 destination.
func v4DestinationToV3(details *v4.StreamDestinationDetails) (datastream.Destination, error) {
	var destination datastream.Destination
	if details == nil {
		return destination, nil
	}
	if details.ID != nil && *details.ID != "" {
		// The resource models inline destinations only. Converting a saved destination would drop its ID, so the next
		// update would replace the saved destination with an inline copy. Refusing to read it keeps such a stream
		// from being managed until the provider can represent it.
		return destination, errSavedDestination(*details.ID)
	}
	data, err := json.Marshal(details.Details)
	if err != nil {
		return destination, fmt.Errorf("reading stream destination: %w", err)
	}
	if err := json.Unmarshal(data, &destination); err != nil {
		return destination, fmt.Errorf("reading stream destination: %w", err)
	}
	for destinationType := range connectorTypeToResourceName {
		if strings.EqualFold(string(destinationType), string(destination.DestinationType)) {
			destination.DestinationType = destinationType
			break
		}
	}
	return destination, nil
}

// v4StreamTypeToLogType converts the `streamType` of a V4 stream to the `log_type` of the resource.
func v4StreamTypeToLogType(streamType string) (datastream.LogType, error) {
	for logType, supportedType := range v4StreamTypes {
		if supportedType == v4.StreamType(streamType) {
			return logType, nil
		}
	}
	return "", fmt.Errorf("stream type %q isn't supported by the akamai_datastream resource", streamType)
}

// v4StatusToStreamStatus converts a V4 stream status to the V3 one it pairs with: "inactive" is a stream that was never
// activated ([datastream.StreamStatusInactive]), and "deactivated" one that was activated, then deactivated
// ([datastream.StreamStatusDeactivated]). Some hosts report a deactivated stream as "inactive" as well, so the resource
// treats [datastream.StreamStatusInactive] like [datastream.StreamStatusDeactivated]. A status that the API omits is
// empty, and any other status is an error, so that the resource doesn't wait for or store a status it can't handle.
func v4StatusToStreamStatus(status string) (datastream.StreamStatus, error) {
	switch status {
	case "":
		return "", nil
	case "active":
		return datastream.StreamStatusActivated, nil
	case "activating":
		return datastream.StreamStatusActivating, nil
	case "deactivating":
		return datastream.StreamStatusDeactivating, nil
	case "deactivated":
		return datastream.StreamStatusDeactivated, nil
	case "inactive":
		return datastream.StreamStatusInactive, nil
	default:
		return "", fmt.Errorf("unsupported stream status %q", status)
	}
}

// v3DateLayout is the layout of the dates that the V3 API returns, such as `14-07-2020 07:07:40 GMT`.
const v3DateLayout = "02-01-2006 15:04:05 GMT"

// formatV4Time formats a V4 time with the layout of the V3 API, so that the date attributes have the same format with
// and without Delivery Manager support.
func formatV4Time(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(v3DateLayout)
}

func deref[T any](v *T) T {
	var zero T
	if v == nil {
		return zero
	}
	return *v
}
