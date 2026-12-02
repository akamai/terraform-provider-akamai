package datastream

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	v4 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream/v4"
	"github.com/akamai/terraform-provider-akamai/v12/internal/text"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// deliveryManagerSupport reports whether the stream uses Delivery Manager support, which the provider serves with the
// DataStream V4 API. Without it, the provider uses the DataStream V3 API as before.
func deliveryManagerSupport(d interface{ Get(string) any }) bool {
	enabled, _ := d.Get("delivery_manager_support").(bool)
	return enabled
}

// importDeliveryManagerSupport is the optional suffix of the import ID that imports the stream with Delivery Manager
// support.
const importDeliveryManagerSupport = "with_delivery_manager_support"

// importStream imports a stream by its ID. The ID can have a suffix, `<stream_id>,with_delivery_manager_support`, that
// imports the stream with Delivery Manager support. Without it, the provider detects the mode as it reads the stream:
// only a stream that the V3 API rejects is imported with Delivery Manager support, so a property-only stream that V3
// can read is imported without it, even if the configuration enables it. The suffix imports such a stream with the
// mode of the configuration, so that the first plan is empty.
func importStream(_ context.Context, d *schema.ResourceData, _ any) ([]*schema.ResourceData, error) {
	formatHint := "<stream_id>[," + importDeliveryManagerSupport + "]"
	parts, err := text.ImportIDSplitter(formatHint).AcceptLen(1).AcceptLen(2).Split(d.Id())
	if err != nil {
		return nil, err
	}
	if _, err := strconv.ParseInt(parts[0], 10, 64); err != nil {
		return nil, fmt.Errorf("the import ID must be the stream ID, optionally followed by `,%s`: %q",
			importDeliveryManagerSupport, d.Id())
	}
	if len(parts) == 2 {
		if parts[1] != importDeliveryManagerSupport {
			return nil, fmt.Errorf("unsupported import option %q: only `%s` is supported", parts[1], importDeliveryManagerSupport)
		}
		if err := d.Set("delivery_manager_support", true); err != nil {
			return nil, err
		}
	}
	d.SetId(parts[0])
	return []*schema.ResourceData{d}, nil
}

// streamClient returns the client for the API that serves the stream, selected by `delivery_manager_support`.
func streamClient(m meta.Meta, d *schema.ResourceData) datastream.DS {
	client := m.Client().GetDataStream()
	if !deliveryManagerSupport(d) {
		return client
	}
	return &v4StreamClient{DS: client, v4: m.Client().GetDataStreamV4()}
}

// displayNameFromState returns the display name of the connector in state, if any.
func displayNameFromState(d *schema.ResourceData, connectorKey string) string {
	connectorSet, ok := d.Get(connectorKey).(*schema.Set)
	if !ok || connectorSet.Len() == 0 {
		return ""
	}
	props, ok := connectorSet.List()[0].(map[string]any)
	if !ok {
		return ""
	}
	displayName, _ := props["display_name"].(string)
	return displayName
}

// keepOrderIfSameItems returns the current value of a list attribute when it has the same items as the value read
// from the API, so that an API that doesn't preserve the order of the list doesn't cause a diff.
func keepOrderIfSameItems(d *schema.ResourceData, key string, apiValue []any) []any {
	current, ok := d.Get(key).([]any)
	if !ok || len(current) != len(apiValue) {
		return apiValue
	}
	if maps.Equal(countItems(current), countItems(apiValue)) {
		return current
	}
	return apiValue
}

// datasetFieldsForRead returns the data set fields to store in the state. The V3 API returns the fields in the order
// of the stream, so the state follows it and a reordering is reported as drift. The V4 API takes the fields grouped by
// field group, so it can't keep an order that interleaves the groups. A JSON stream doesn't depend on the order, so
// the configured order is kept. For a STRUCTURED stream, the order determines the log columns, so the configured
// order is kept only when the API returned the fields of every group in the configured order; a reordering within a
// group is reported as drift.
func datasetFieldsForRead(d *schema.ResourceData, stream *datastream.DetailedStreamVersion, deliveryManager bool, apiFields []any) []any {
	if !deliveryManager {
		return apiFields
	}
	if stream.DeliveryConfiguration.Format != datastream.FormatTypeStructured {
		return keepOrderIfSameItems(d, "dataset_fields", apiFields)
	}
	current := keepOrderIfSameItems(d, "dataset_fields", apiFields)
	groups := make(map[any]string, len(stream.DatasetFields))
	for _, field := range stream.DatasetFields {
		groups[field.DatasetFieldID] = field.DatasetFieldGroup
	}
	if slices.Equal(fieldsPerGroup(current, groups), fieldsPerGroup(apiFields, groups)) {
		return current
	}
	return apiFields
}

// fieldsPerGroup lists the fields of every group in their order, with the groups in alphabetical order.
func fieldsPerGroup(fields []any, groups map[any]string) []string {
	perGroup := make(map[string][]string)
	for _, field := range fields {
		group := groups[field]
		perGroup[group] = append(perGroup[group], fmt.Sprint(field))
	}
	result := make([]string, 0, len(perGroup))
	for _, group := range slices.Sorted(maps.Keys(perGroup)) {
		result = append(result, group+":"+strings.Join(perGroup[group], ","))
	}
	return result
}

// countItems returns how many times each item occurs in the list. An int of the state and an int64 ID of the API are
// counted as the same item.
func countItems(items []any) map[any]int {
	counts := make(map[any]int, len(items))
	for _, item := range items {
		if i, ok := item.(int); ok {
			item = int64(i)
		}
		counts[item]++
	}
	return counts
}

// environmentIDsFromSet returns the environment IDs of the set in ascending order.
func environmentIDsFromSet(set *schema.Set) []int64 {
	ids := make([]int64, 0, set.Len())
	for _, item := range set.List() {
		if id, ok := item.(int); ok {
			ids = append(ids, int64(id))
		}
	}
	slices.Sort(ids)
	return ids
}

// setClientEnvironments passes the environments of the stream to the client that sends the next create or replace
// request. The DataStream V3 stream configuration has no environments, so only the V4 client accepts them.
func setClientEnvironments(client datastream.DS, environmentIDs []int64) error {
	if len(environmentIDs) == 0 {
		return nil
	}
	v4Client, ok := client.(*v4StreamClient)
	if !ok {
		return errors.New("`environments` requires `delivery_manager_support = true`")
	}
	v4Client.withEnvironments(environmentIDs)
	return nil
}

// setClientWebSocketFields passes the WebSocket data set fields of the stream to the client that sends the next create
// or replace request. The DataStream V3 stream configuration can't tell them from the general fields, so only the V4
// client accepts them. The V4 client always takes the list, so a replacement without WebSocket fields removes them.
func setClientWebSocketFields(client datastream.DS, fieldIDs []int64) error {
	v4Client, ok := client.(*v4StreamClient)
	if !ok {
		if len(fieldIDs) > 0 {
			return errors.New("`websocket_dataset_fields` requires `delivery_manager_support = true`")
		}
		return nil
	}
	v4Client.withWebSocketFields(fieldIDs)
	return nil
}

// clientWebSocketFields returns the WebSocket data set fields in the last response of the API. The DataStream V3 API
// has no WebSocket fields, so the result is empty for the V3 client.
func clientWebSocketFields(client datastream.DS) []any {
	fields := []any{}
	if v4Client, ok := client.(*v4StreamClient); ok {
		for _, id := range v4Client.webSocketFields() {
			fields = append(fields, id)
		}
	}
	return fields
}

// webSocketFieldsForRead returns the WebSocket data set fields to store in the state. The API takes them under a
// single key, so their order is kept as the API returned it for a STRUCTURED stream, where it determines the log
// columns, and the configured order is kept for a JSON stream when the items are the same.
func webSocketFieldsForRead(d *schema.ResourceData, stream *datastream.DetailedStreamVersion, apiFields []any) []any {
	if stream.DeliveryConfiguration.Format == datastream.FormatTypeStructured {
		return apiFields
	}
	return keepOrderIfSameItems(d, "websocket_dataset_fields", apiFields)
}

// clientEnvironments returns the environments in the last response of the API for the state. The DataStream V3 API
// has no environments, so the result is empty for the V3 client.
func clientEnvironments(client datastream.DS) []any {
	environments := []any{}
	if v4Client, ok := client.(*v4StreamClient); ok {
		for _, id := range v4Client.environments() {
			environments = append(environments, id)
		}
	}
	return environments
}

// clientUploadFilePartsSet tells whether the DataStream V4 API returned the upload file prefix and suffix of the stream.
// The V3 API never tells an empty value from a missing one.
func clientUploadFilePartsSet(client datastream.DS) (prefix, suffix bool) {
	if v4Client, ok := client.(*v4StreamClient); ok {
		return v4Client.uploadFilePartsSet()
	}
	return false, false
}

// v4StreamTypes maps the log types that the DataStream V4 API serves to its stream types. It is the single place that
// decides which log types can use `delivery_manager_support = true`: the plan-time validation, the request building, the response
// mapping and the data sources all read it. The V4 API serves only CDN streams today. Another log type is enabled by
// adding it here together with its request fields and live-verified tests.
var v4StreamTypes = map[datastream.LogType]v4.StreamType{
	datastream.LogTypeCDN: v4.StreamTypeCDN,
}

// v4StreamTypeFor returns the V4 stream type of the log type, and false when the V4 API doesn't serve the log type.
func v4StreamTypeFor(logType datastream.LogType) (v4.StreamType, bool) {
	streamType, ok := v4StreamTypes[logType]
	return streamType, ok
}

// logTypeNotSupportedByV4 returns the error for a log type that the V4 API doesn't serve.
func logTypeNotSupportedByV4(logType datastream.LogType) error {
	supported := make([]string, 0, len(v4StreamTypes))
	for supportedType := range v4StreamTypes {
		supported = append(supported, fmt.Sprintf("%q", supportedType))
	}
	slices.Sort(supported)
	noun := "log type"
	if len(supported) > 1 {
		noun = "log types"
	}
	return fmt.Errorf("log_type %q isn't supported with `delivery_manager_support = true`, which supports only the %s %s",
		logType, strings.Join(supported, ", "), noun)
}
