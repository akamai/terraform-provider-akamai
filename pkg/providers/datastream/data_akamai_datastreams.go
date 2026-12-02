package datastream

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/session"
	"github.com/akamai/terraform-provider-akamai/v12/internal/pagination"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/ptr"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	v4 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream/v4"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func dataAkamaiDatastreamStreams() *schema.Resource {
	return &schema.Resource{
		Description: "Retrieves a list of all streams optionally by the specified GroupID.",
		ReadContext: dataDatastreamStreamsRead,
		Schema: map[string]*schema.Schema{
			"log_type": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "The log type of the stream. Valid values are `CDN`, `APPSEC`, `ANSWERX`, `EDGEWORKERS`, `EDNS`, and `GTM`. If not specified, defaults to `CDN`.",
				Default:     string(datastream.LogTypeCDN),
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
					string(datastream.LogTypeCDN),
					string(datastream.LogTypeAppSec),
					string(datastream.LogTypeAnswerX),
					string(datastream.LogTypeEdgeWorkers),
					string(datastream.LogTypeEDNS),
					string(datastream.LogTypeGTM),
				}, true)),
			},
			"delivery_manager_support": {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  false,
				Description: "Lists the streams with Delivery Manager support (Beta). " +
					"By default, the list shows the properties of a stream and hides the streams that have only environments. " +
					"With Delivery Manager support, it shows both the properties and the environments of every stream. " +
					"Only the `CDN` log type supports it, and `group_id` can't be used with it.",
			},
			"group_id": {
				Type:        schema.TypeInt,
				Optional:    true,
				Description: "Identifies the group where the stream is created. Required when `log_type` is `EDGEWORKERS`. Not supported with `delivery_manager_support = true`.",
			},
			"streams_details": {
				Type:        schema.TypeSet,
				Computed:    true,
				Description: "List of streams",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"log_type": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The log type of the stream.",
						},
						"stream_name": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The name of the stream.",
						},
						"stream_id": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Identifies the stream.",
						},
						"stream_version": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Identifies the current version of the stream.",
						},
						"group_id": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Identifies the group where the stream is created.",
						},
						"contract_id": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Identifies the contract that the stream is associated with.",
						},
						"properties": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "List of properties associated with the stream.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"property_id": {
										Type:        schema.TypeInt,
										Computed:    true,
										Description: "The identifier of the property.",
									},
									"property_name": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "The descriptive label for the property.",
									},
									"integration_type": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "The integration mode for the property in datastream (e.g., PM_DEPENDENT, HYBRID, DS_MANAGED).",
									},
								},
							},
						},
						"zones": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "Edge DNS zones associated with an EDNS stream.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"zone_id": {
										Type:        schema.TypeInt,
										Computed:    true,
										Description: "The identifier of the zone.",
									},
									"zone_name": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "The name of the zone.",
									},
								},
							},
						},
						"environments": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "List of environments associated with the stream. Populated only when `delivery_manager_support = true`.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"environment_id": {
										Type:        schema.TypeInt,
										Computed:    true,
										Description: "The identifier of the environment.",
									},
									"environment_name": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "The descriptive label for the environment.",
									},
									"workspace_id": {
										Type:        schema.TypeInt,
										Computed:    true,
										Description: "The identifier of the workspace of the environment.",
									},
									"workspace_name": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "The name of the workspace of the environment.",
									},
									"hostname_list": {
										Type:        schema.TypeList,
										Computed:    true,
										Elem:        &schema.Schema{Type: schema.TypeString},
										Description: "The hostnames associated with the environment.",
									},
									"integration_type": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "The integration mode for the environment in datastream (e.g., DS_MANAGED).",
									},
								},
							},
						},
						"app_sec_configs": {
							Type:        schema.TypeList,
							Computed:    true,
							Description: "List of AppSec configs associated with the stream.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"app_sec_id": {
										Type:        schema.TypeInt,
										Computed:    true,
										Description: "The identifier of the AppSec config.",
									},
									"app_sec_name": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "The descriptive label for the AppSec config.",
									},
								},
							},
						},
						"service_ids": {
							Type:        schema.TypeSet,
							Computed:    true,
							Description: "Set of service IDs associated with the stream.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									"id": {
										Type:        schema.TypeInt,
										Computed:    true,
										Description: "Service ID monitored in the stream.",
									},
									"name": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "Name of the service ID.",
									},
									"product": {
										Type:        schema.TypeString,
										Computed:    true,
										Description: "The product associated with the service ID.",
									},
								},
							},
						},
						"latest_version": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Identifies the latestVersion version of the stream.",
						},
						"product_id": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The productId.",
						},
						"stream_status": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The activation status of the stream.",
						},

						"created_by": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The username who created the stream.",
						},
						"created_date": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The date and time when the stream was created.",
						},
						"modified_by": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The username who activated or deactivated the stream",
						},
						"modified_date": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The date and time when activation status was modified",
						},
						"integration_type": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "The integration mode for the stream in datastream (e.g., PM_DEPENDENT, HYBRID, DS_MANAGED)",
						},
					},
				},
			},
		},
	}
}

func dataDatastreamStreamsRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	logger := meta.Log("datastream", "dataDatastreamStreamsRead")

	ctx = session.ContextWithOptions(
		ctx,
		session.WithContextLog(logger),
	)

	client := meta.Client().GetDataStream()

	groupIDInt, err := tf.GetIntValue("group_id", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return diag.FromErr(err)
	}

	logType, err := tf.GetStringValue("log_type", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return diag.FromErr(err)
	}

	if deliveryManagerSupport(d) {
		return dataDatastreamStreamsReadV4(ctx, d, meta, logType, groupIDInt)
	}

	req := datastream.ListStreamsRequest{}
	req.LogType = datastream.LogType(strings.ToUpper(logType))
	// The API lists EdgeWorkers streams only for a group and answers with an empty list otherwise, which would look
	// like an account without streams.
	if req.LogType == datastream.LogTypeEdgeWorkers && groupIDInt == 0 {
		return diag.Errorf("`group_id` is required when log_type is %q, "+
			"because the API lists the streams of this log type only for a group", datastream.LogTypeEdgeWorkers)
	}
	resID := "akamai_datastreams"
	if groupIDInt != 0 {

		req.GroupID = ptr.To(groupIDInt)
		resID = fmt.Sprintf("%s_%d", resID, groupIDInt)
	}

	streams, err := client.ListStreams(ctx, req)
	if err != nil {
		return diag.FromErr(err)
	}

	logger.Debugf("Fetched %d streams", len(streams))

	attrs := createStreamsAttrs(streams)

	if err := d.Set("streams_details", attrs); err != nil {
		return diag.Errorf("%v: %s", tf.ErrValueSet, err.Error())
	}

	d.SetId(resID)
	return nil
}

// dataDatastreamStreamsReadV4 lists the streams with the DataStream V4 API, which returns both the properties and
// the environments of a stream.
func dataDatastreamStreamsReadV4(ctx context.Context, d *schema.ResourceData, m meta.Meta, logType string, groupID int) diag.Diagnostics {
	normalizedLogType := datastream.LogType(strings.ToUpper(logType))
	streamType, supported := v4StreamTypeFor(normalizedLogType)
	if !supported {
		return diag.FromErr(logTypeNotSupportedByV4(normalizedLogType))
	}
	if groupID != 0 {
		return diag.Errorf("`group_id` isn't supported with `delivery_manager_support = true`, because the API lists the streams of the account")
	}

	client := m.Client().GetDataStreamV4()
	streams, err := pagination.Collect(ctx, pagination.Options[v4.Stream, v4.ListStreamsResponse]{
		PageSize: v4StreamsPageSize,
		Fetch: func(ctx context.Context, cursor string, pageSize int) (*v4.ListStreamsResponse, error) {
			return client.ListStreams(ctx, v4.ListStreamsRequest{StreamType: streamType, Limit: int64(pageSize), Cursor: cursor})
		},
		Items: func(page *v4.ListStreamsResponse) []v4.Stream { return page.Streams },
		NextCursor: func(page *v4.ListStreamsResponse) *string {
			if page.Pagination == nil || page.Pagination.NextCursor == nil || *page.Pagination.NextCursor == "" {
				return nil
			}
			return page.Pagination.NextCursor
		},
	})
	if err != nil {
		return diag.FromErr(err)
	}

	m.Log("datastream", "dataDatastreamStreamsReadV4").Debugf("Fetched %d streams", len(streams))

	attrs, err := createV4StreamsAttrs(streams)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("streams_details", attrs); err != nil {
		return diag.Errorf("%v: %s", tf.ErrValueSet, err.Error())
	}

	d.SetId("akamai_datastreams_v4")
	return nil
}

// v4StreamsPageSize is the number of streams requested per page of the DataStream V4 API.
const v4StreamsPageSize = 100

// createV4StreamsAttrs converts the streams of the DataStream V4 API. The API doesn't return the group and the
// contract of a stream, so the two attributes stay empty. It returns an error for an object that is neither a property
// nor an environment, so that the data source doesn't report an incomplete list of associations.
func createV4StreamsAttrs(streams []v4.Stream) ([]any, error) {
	streamsAttrs := make([]any, 0, len(streams))
	for _, stream := range streams {
		properties := make([]any, 0, len(stream.Objects))
		environments := make([]any, 0, len(stream.Objects))
		for _, object := range stream.Objects {
			switch {
			case object.PropertyID != nil:
				property := map[string]any{
					"property_id":   int(*object.PropertyID),
					"property_name": deref(object.Name),
				}
				if object.IntegrationType != nil {
					property["integration_type"] = *object.IntegrationType
				}
				properties = append(properties, property)
			case object.EnvironmentID != nil:
				environment := map[string]any{
					"environment_id":   int(*object.EnvironmentID),
					"environment_name": deref(object.Name),
					"workspace_id":     int(deref(object.WorkspaceID)),
					"workspace_name":   deref(object.WorkspaceName),
					"hostname_list":    sortedStrings(object.HostnameList),
				}
				if object.IntegrationType != nil {
					environment["integration_type"] = *object.IntegrationType
				}
				environments = append(environments, environment)
			default:
				return nil, errObjectWithoutID(stream.ID)
			}
		}
		// the API can return the objects in any order, so the associations are sorted to keep the state stable.
		sortByKey(properties, "property_id")
		sortByKey(environments, "environment_id")
		status, err := v4StatusToStreamStatus(deref(stream.Status))
		if err != nil {
			return nil, fmt.Errorf("stream %d: %w", stream.ID, err)
		}
		streamAttr := map[string]any{
			"stream_status":   string(status),
			"created_by":      deref(stream.CreatedBy),
			"created_date":    formatV4Time(stream.CreatedAt),
			"modified_by":     deref(stream.UpdatedBy),
			"modified_date":   formatV4Time(stream.UpdatedAt),
			"latest_version":  int(deref(stream.LatestVersion)),
			"stream_version":  int(deref(stream.LatestVersion)),
			"product_id":      deref(stream.ProductID),
			"properties":      properties,
			"environments":    environments,
			"stream_id":       int(stream.ID),
			"stream_name":     stream.Name,
			"log_type":        string(datastream.LogTypeCDN),
			"app_sec_configs": []any{},
			"service_ids":     []any{},
		}
		if stream.IntegrationType != nil {
			streamAttr["integration_type"] = *stream.IntegrationType
		}
		streamsAttrs = append(streamsAttrs, streamAttr)
	}

	return streamsAttrs, nil
}

func createStreamsAttrs(streams []datastream.StreamDetails) []interface{} {
	streamsAttrs := make([]interface{}, 0, len(streams))
	for _, stream := range streams {
		streamAttr := map[string]interface{}{
			"stream_status":   stream.StreamStatus,
			"contract_id":     stream.ContractID,
			"created_by":      stream.CreatedBy,
			"created_date":    stream.CreatedDate,
			"modified_by":     stream.ModifiedBy,
			"modified_date":   stream.ModifiedDate,
			"group_id":        stream.GroupID,
			"latest_version":  stream.LatestVersion,
			"product_id":      stream.ProductID,
			"properties":      createPropertiesAttrs(stream.Properties),
			"stream_id":       stream.StreamID,
			"stream_name":     stream.StreamName,
			"stream_version":  stream.StreamVersion,
			"log_type":        string(stream.LogType),
			"app_sec_configs": createAppSecConfigsAttrs(stream.AppSecConfigs),
			"service_ids":     createAnswerXServiceIDsAttrs(stream.AnswerXServiceIDs),
			"environments":    []any{},
			"zones":           createZonesAttrs(stream.Zones),
		}
		// Only set integration_type if it's non-empty (API may not return the field)
		if stream.IntegrationType != "" {
			streamAttr["integration_type"] = stream.IntegrationType
		}
		streamsAttrs = append(streamsAttrs, streamAttr)
	}

	return streamsAttrs
}

// createZonesAttrs converts the zones of an EDNS stream. The API can return them in any order, so they are sorted by
// name and ID to keep the state stable.
func createZonesAttrs(zones []datastream.Zone) []any {
	sorted := slices.Clone(zones)
	slices.SortStableFunc(sorted, func(a, b datastream.Zone) int {
		return cmp.Or(cmp.Compare(a.ZoneName, b.ZoneName), cmp.Compare(a.ZoneID, b.ZoneID))
	})
	result := make([]any, 0, len(sorted))
	for _, zone := range sorted {
		result = append(result, map[string]any{"zone_id": zone.ZoneID, "zone_name": zone.ZoneName})
	}
	return result
}

func createAppSecConfigsAttrs(configs []datastream.AppSecConfig) []interface{} {
	configsAttrs := make([]interface{}, 0, len(configs))
	for _, config := range configs {
		configAttr := map[string]interface{}{
			"app_sec_id":   config.AppSecID,
			"app_sec_name": config.AppSecName,
		}
		configsAttrs = append(configsAttrs, configAttr)
	}

	return configsAttrs
}

func createPropertiesAttrs(properties []datastream.Property) []interface{} {
	propertyAttrs := make([]interface{}, 0, len(properties))

	for _, property := range properties {
		propertyAttr := map[string]interface{}{
			"property_id":   property.PropertyID,
			"property_name": property.PropertyName,
		}
		// Only set integration_type if it's non-empty (API may not return the field)
		if property.IntegrationType != "" {
			propertyAttr["integration_type"] = property.IntegrationType
		}
		propertyAttrs = append(propertyAttrs, propertyAttr)
	}

	return propertyAttrs
}

func createAnswerXServiceIDsAttrs(answerXServiceIDs []datastream.AnswerXServiceDetail) []any {
	result := make([]any, 0, len(answerXServiceIDs))
	for _, serviceID := range answerXServiceIDs {
		result = append(result, map[string]any{
			"id":      serviceID.SSID,
			"name":    serviceID.Name,
			"product": serviceID.Product,
		})
	}
	return result
}

// sortedStrings returns a sorted copy of the list, so that an API that returns the members of an unordered association
// in another order doesn't change the state.
func sortedStrings(items []string) []string {
	return slices.Sorted(slices.Values(items))
}

// sortByKey sorts the maps of a list by the integer under the key.
func sortByKey(items []any, key string) {
	slices.SortStableFunc(items, func(a, b any) int {
		return cmp.Compare(a.(map[string]any)[key].(int), b.(map[string]any)[key].(int))
	})
}
