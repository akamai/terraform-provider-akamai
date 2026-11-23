package accountprotection

import (
	"context"
	"encoding/json"
	"strconv"

	apr "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/accountprotection"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceUserAllowList() *schema.Resource {
	return &schema.Resource{
		ReadContext: readDataSourceUserAllowList,
		Schema: map[string]*schema.Schema{
			"config_id": {
				Type:        schema.TypeInt,
				Required:    true,
				Description: "Identifies a security configuration.",
			},
			"json": {
				Type:     schema.TypeString,
				Computed: true,
			},
		},
	}
}

func readDataSourceUserAllowList(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetAccountProtection()
	logger := meta.Log("accountprotection", "readDataSourceUserAllowList")
	logger.Debugf("in readDataSourceUserAllowList")

	configID, err := tf.GetIntValueAsInt64("config_id", d)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getLatestConfigVersion(ctx, configID, meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	request := apr.GetUserAllowListIDRequest{
		ConfigID: configID,
		Version:  version,
	}

	response, err := client.GetUserAllowListID(ctx, request)
	if err != nil {
		logger.Errorf("calling 'GetAprUserAllowList': %s", err.Error())
		return diag.FromErr(err)
	}

	if response != nil {
		jsonBody, err := json.Marshal(response)
		if err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("json", string(jsonBody)); err != nil {
			return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
		}
	}

	d.SetId(strconv.FormatInt(configID, 10))
	return nil
}
