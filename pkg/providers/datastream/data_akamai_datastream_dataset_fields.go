package datastream

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	v4 "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream/v4"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/session"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/hash"

	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func dataSourceDatasetFields() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataSourceDatasetFieldsRead,
		Schema: map[string]*schema.Schema{
			"delivery_manager_support": {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  false,
				Description: "Lists the data set fields of the streams that have Delivery Manager support (Beta), " +
					"which include the newest fields. Only the `CDN` log type supports it.",
			},
			"log_type": {
				Type:        schema.TypeString,
				Optional:    true,
				Default:     string(datastream.LogTypeCDN),
				Description: "The type of logs for which to retrieve dataset fields. Valid values are `CDN`, `ANSWERX`, `EDNS`, and `GTM`. If not specified, defaults to `CDN`.",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
					string(datastream.LogTypeCDN),
					string(datastream.LogTypeAnswerX),
					string(datastream.LogTypeEDNS),
					string(datastream.LogTypeGTM),
				}, true)),
			},
			"product_id": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Identifies the stream",
			},
			"dataset_fields": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "Provides information about groups of dataset fields available in a given template",

				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{

						"dataset_field_id": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Identifies the field",
						},
						"dataset_field_description": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Describes the data set field",
						},
						"dataset_field_json_key": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Specifies the JSON key for the field in a log line",
						},
						"dataset_field_name": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "A name of the data set field",
						},
						"dataset_field_group": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "A name of the group for data set field",
						},
						// The type is returned only by the DataStream V4 API, which is in Beta and reaches GA together with
						// Delivery Manager support, whose GA date isn't announced yet.
						"dataset_field_type": {
							Type:     schema.TypeString,
							Computed: true,
							Description: "The type of the data set field: `General`, `WebSocket`, or empty if the API omits it. Populated only when `delivery_manager_support = true`. " +
								"A field is a WebSocket field when its type matches `WebSocket` case-insensitively, and a general field otherwise. " +
								"List a `WebSocket` field in `websocket_dataset_fields` of the `akamai_datastream` resource. " +
								"A field ID that general and WebSocket logs share is listed once for each type.",
						},
					},
				},
			},
		},
	}
}

func dataSourceDatasetFieldsRead(ctx context.Context, rd *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	logger := meta.Log("datastream", "dataSourceDatasetFieldsRead")

	ctx = session.ContextWithOptions(
		ctx,
		session.WithContextLog(logger),
	)

	logger.Debug("Listing dataset fields")

	logTypeVal, err := tf.GetStringValue("log_type", rd)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return diag.FromErr(err)
	}
	logType := datastream.LogType(strings.ToUpper(logTypeVal))

	productID, err := tf.GetStringValue("product_id", rd)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return diag.FromErr(err)
	}

	if productID != "" && logType != datastream.LogTypeCDN {
		return diag.Errorf("product_id field is not supported for log_type %q", logType)
	}

	if deliveryManagerSupport(rd) {
		return dataSourceDatasetFieldsReadV4(ctx, rd, meta, logType, productID)
	}

	client := meta.Client().GetDataStream()

	getDatasetFieldsRequest := datastream.GetDatasetFieldsRequest{
		LogType:   logType,
		ProductID: productID,
	}

	dataSets, err := client.GetDatasetFields(ctx, getDatasetFieldsRequest)
	if err != nil {
		return diag.FromErr(err)
	}

	fields := parseFields(dataSets)

	if err := rd.Set("dataset_fields", fields); err != nil {
		return diag.Errorf("%v: %s", tf.ErrValueSet, err.Error())
	}

	// ignoring the GetMd5Sum error, because `fields` is already initialized
	md5Sum, _ := hash.GetMD5Sum(fmt.Sprintf("%v", fields))
	rd.SetId(md5Sum)

	return nil
}

// dataSourceDatasetFieldsReadV4 lists the dataset fields from the field catalog of the DataStream V4 API.
func dataSourceDatasetFieldsReadV4(ctx context.Context, rd *schema.ResourceData, m meta.Meta, logType datastream.LogType, productID string) diag.Diagnostics {
	streamType, supported := v4StreamTypeFor(logType)
	if !supported {
		return diag.FromErr(logTypeNotSupportedByV4(logType))
	}

	catalog, err := m.Client().GetDataStreamV4().ListFields(ctx, v4.ListFieldsRequest{StreamType: streamType, ProductID: productID})
	if err != nil {
		return diag.FromErr(err)
	}

	fields := make([]map[string]any, 0, len(catalog.Fields))
	for _, field := range catalog.Fields {
		fields = append(fields, map[string]any{
			"dataset_field_id":          int(field.ID),
			"dataset_field_description": deref(field.Description),
			"dataset_field_json_key":    deref(field.JSONKey),
			"dataset_field_name":        deref(field.Name),
			"dataset_field_group":       deref(field.Group),
			"dataset_field_type":        deref(field.Type),
		})
	}

	if err := rd.Set("dataset_fields", fields); err != nil {
		return diag.Errorf("%v: %s", tf.ErrValueSet, err.Error())
	}

	// Ignoring the GetMd5Sum error is fine, because `fields` is already initialized.
	md5Sum, _ := hash.GetMD5Sum(fmt.Sprintf("delivery-manager-%v", fields))
	rd.SetId(md5Sum)

	return nil
}

func parseFields(dataSets *datastream.DataSets) []map[string]interface{} {

	var datasetFields = dataSets.DataSetFields
	return parseDatasetFields(datasetFields)
}

func parseDatasetFields(datasetFields []datastream.DataSetField) []map[string]interface{} {
	dSFields := make([]map[string]interface{}, 0, len(datasetFields))
	for _, dataSetFields := range datasetFields {
		dataSetFieldsData := map[string]interface{}{}
		dataSetFieldsData["dataset_field_description"] = dataSetFields.DatasetFieldDescription
		dataSetFieldsData["dataset_field_id"] = dataSetFields.DatasetFieldID
		dataSetFieldsData["dataset_field_json_key"] = dataSetFields.DatasetFieldJsonKey
		dataSetFieldsData["dataset_field_name"] = dataSetFields.DatasetFieldName
		dataSetFieldsData["dataset_field_group"] = dataSetFields.DatasetFieldGroup
		dSFields = append(dSFields, dataSetFieldsData)
	}
	return dSFields
}
