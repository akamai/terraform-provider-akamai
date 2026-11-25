package datastream

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
)

func dataAkamaiDatastreamActivationHistory() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataAkamaiDatastreamActivationHistoryRead,
		Schema: map[string]*schema.Schema{
			"stream_id": {
				Type:        schema.TypeInt,
				Required:    true,
				Description: "Identifies the stream",
			},
			"log_type": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "The type of logs for which to retrieve activation history. Valid values are `CDN`, `APPSEC`, `ANSWERX`, `EDGEWORKERS`, `EDNS`, and `GTM`. If not specified, defaults to `CDN`.",
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{
					string(datastream.LogTypeCDN),
					string(datastream.LogTypeAppSec),
					string(datastream.LogTypeAnswerX),
					string(datastream.LogTypeEdgeWorkers),
					string(datastream.LogTypeEDNS),
					string(datastream.LogTypeGTM),
				}, true)),
			},
			"activations": {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "Provides detailed information about an activation history for a version of a stream",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{

						"stream_id": {
							Type:        schema.TypeInt,
							Required:    true,
							Description: "Identifies the stream",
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
						"stream_version": {
							Type:        schema.TypeInt,
							Computed:    true,
							Description: "Identifies the version of the stream",
						},
						"status": {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Stream Status",
						},
					},
				},
			},
		},
	}
}

func populateSchemaFieldsWithActivationHistory(ac []datastream.ActivationHistoryEntry, d *schema.ResourceData) error {

	var activations []map[string]interface{}
	for _, a := range ac {
		v := map[string]interface{}{
			"stream_id":      a.StreamID,
			"stream_version": a.StreamVersion,
			"modified_by":    a.ModifiedBy,
			"modified_date":  a.ModifiedDate,
			"status":         a.Status,
		}
		activations = append(activations, v)
	}

	fields := map[string]interface{}{
		"activations": activations,
	}

	err := tf.SetAttrs(d, fields)
	if err != nil {
		return fmt.Errorf("could not set schema attributes: %s", err)
	}

	return nil
}

func dataAkamaiDatastreamActivationHistoryRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	log := meta.Log("DataStream", "dataAkamaiDatastreamActivationHistoryRead")
	client := meta.Client().GetDataStream()

	streamID, err := tf.GetIntValue("stream_id", d)
	if err != nil {
		return diag.FromErr(err)
	}

	val, err := tf.GetStringValue("log_type", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return diag.FromErr(err)
	}

	// For backwards compatibility, default to CDN logs if log_type was not set.
	var logType = datastream.LogTypeCDN
	if val != "" {
		logType = datastream.LogType(strings.ToUpper(val))
	}

	log.Debug("Getting activation history")
	activationHistory, err := client.GetActivationHistory(ctx, datastream.GetActivationHistoryRequest{
		StreamID: int64(streamID),
		LogType:  logType,
	})
	if err != nil {
		return diag.FromErr(err)
	}

	err = populateSchemaFieldsWithActivationHistory(activationHistory, d)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(fmt.Sprintf("%d", streamID))

	return nil
}
