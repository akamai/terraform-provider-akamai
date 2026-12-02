package botman

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/botman"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/hash"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceBotEndpointCoverageReport() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataSourceBotEndpointCoverageReportRead,
		Schema: map[string]*schema.Schema{
			"config_id": {
				Type:     schema.TypeInt,
				Optional: true,
			},
			"operation_id": {
				Type:     schema.TypeString,
				Optional: true,
			},
			"json": {
				Type:     schema.TypeString,
				Computed: true,
			},
		},
	}
}

func dataSourceBotEndpointCoverageReportRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetBotMan()
	logger := meta.Log("botman", "dataSourceBotEndpointCoverageReportRead")
	logger.Debugf("in dataSourceBotEndpointCoverageReportRead")

	configID, err := tf.GetIntValueAsInt64("config_id", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return diag.FromErr(err)
	}

	var version int64
	if configID != 0 {
		version, err = getLatestConfigVersion(ctx, configID, meta.Client().GetAPPSEC(), meta.Cache())
		if err != nil {
			return diag.FromErr(err)
		}
	}

	operationID, err := tf.GetStringValue("operation_id", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return diag.FromErr(err)
	}

	request := botman.GetBotEndpointCoverageReportRequest{
		ConfigID:    configID,
		Version:     version,
		OperationID: operationID,
	}

	response, err := client.GetBotEndpointCoverageReport(ctx, request)
	if err != nil {
		logger.Errorf("calling 'GetBotEndpointCoverageReport': %s", err.Error())
		return diag.FromErr(err)
	}

	jsonBody, err := json.Marshal(response)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("json", string(jsonBody)); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}

	if configID != 0 {
		d.SetId(fmt.Sprintf("%d", configID))
	} else {
		d.SetId(hash.GetSHAString(string(jsonBody)))
	}
	return nil
}
