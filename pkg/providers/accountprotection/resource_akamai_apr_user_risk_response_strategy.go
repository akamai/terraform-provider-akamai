package accountprotection

import (
	"context"
	"encoding/json"
	"strconv"

	apr "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/accountprotection"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/customdiff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceUserRiskResponseStrategy() *schema.Resource {
	return &schema.Resource{
		CreateContext: createResourceUserRiskResponseStrategy,
		ReadContext:   readResourceUserRiskResponseStrategy,
		UpdateContext: updateResourceUserRiskResponseStrategy,
		DeleteContext: deleteResourceUserRiskResponseStrategy,
		CustomizeDiff: customdiff.All(
			verifyConfigIDUnchanged,
		),
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"config_id": {
				Type:        schema.TypeInt,
				Required:    true,
				Description: "Identifies a security configuration.",
			},
			"user_risk_response_strategy": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsJSON),
				DiffSuppressFunc: suppressEquivalentJSONDiffsGeneric,
			},
		},
	}
}

func createResourceUserRiskResponseStrategy(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetAccountProtection()
	logger := meta.Log("accountprotection", "createResourceUserRiskResponseStrategy")
	logger.Debugf("in createResourceUserRiskResponseStrategy")

	configID, err := tf.GetIntValueAsInt64("config_id", d)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getModifiableConfigVersion(ctx, configID, "userRiskResponseStrategy", meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	jsonPayloadString, err := tf.GetStringValue("user_risk_response_strategy", d)
	if err != nil {
		return diag.FromErr(err)
	}

	request := apr.UpsertUserRiskResponseStrategyRequest{
		ConfigID:    configID,
		Version:     version,
		JsonPayload: json.RawMessage(jsonPayloadString),
	}

	_, err = client.UpsertUserRiskResponseStrategy(ctx, request)
	if err != nil {
		logger.Errorf("calling 'UpsertUserRiskResponseStrategy': %s", err.Error())
		return diag.FromErr(err)
	}

	d.SetId(strconv.FormatInt(configID, 10))

	return readResourceUserRiskResponseStrategy(ctx, d, m)
}

func readResourceUserRiskResponseStrategy(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetAccountProtection()
	logger := meta.Log("accountprotection", "readResourceUserRiskResponseStrategy")
	logger.Debugf("in readResourceUserRiskResponseStrategy")

	configID, err := strconv.ParseInt(d.Id(), 10, 64)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getLatestConfigVersion(ctx, configID, meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	request := apr.GetUserRiskResponseStrategyRequest{
		ConfigID: configID,
		Version:  version,
	}

	response, err := client.GetUserRiskResponseStrategy(ctx, request)

	if err != nil {
		logger.Errorf("error calling GetUserRiskResponseStrategy: %v", err)
		return diag.FromErr(err)
	}

	delete(response, "metadata")

	jsonBody, err := json.Marshal(response)
	if err != nil {
		return diag.FromErr(err)
	}
	fields := map[string]interface{}{
		"config_id":                   configID,
		"user_risk_response_strategy": string(jsonBody),
	}
	if err = tf.SetAttrs(d, fields); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}

	return nil
}

func updateResourceUserRiskResponseStrategy(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetAccountProtection()
	logger := meta.Log("accountprotection", "updateResourceUserRiskResponseStrategy")
	logger.Debugf("in updateResourceUserRiskResponseStrategy")

	configID, err := strconv.ParseInt(d.Id(), 10, 64)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getModifiableConfigVersion(ctx, configID, "userRiskResponseStrategy", meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	jsonPayloadString, err := tf.GetStringValue("user_risk_response_strategy", d)
	if err != nil {
		return diag.FromErr(err)
	}

	request := apr.UpsertUserRiskResponseStrategyRequest{
		ConfigID:    configID,
		Version:     version,
		JsonPayload: json.RawMessage(jsonPayloadString),
	}

	_, err = client.UpsertUserRiskResponseStrategy(ctx, request)
	if err != nil {
		logger.Errorf("calling 'UpsertUserRiskResponseStrategy': %s", err.Error())
		return diag.FromErr(err)
	}

	return readResourceUserRiskResponseStrategy(ctx, d, m)
}

func deleteResourceUserRiskResponseStrategy(_ context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	logger := meta.Log("accountprotection", "deleteResourceUserRiskResponseStrategy")
	logger.Debugf("in deleteResourceUserRiskResponseStrategy")
	logger.Info("APR API does not support user risk response strategy deletion - resource will only be removed from state")

	d.SetId("")
	return nil
}
