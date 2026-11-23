package botman

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/botman"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/customdiff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceTransactionalEndpointProtection() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceTransactionalEndpointProtectionCreate,
		ReadContext:   resourceTransactionalEndpointProtectionRead,
		UpdateContext: resourceTransactionalEndpointProtectionUpdate,
		DeleteContext: resourceTransactionEndpointProtectionDelete,
		CustomizeDiff: customdiff.All(
			verifyConfigIDUnchanged,
		),
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"config_id": {
				Type:     schema.TypeInt,
				Required: true,
			},
			"transactional_endpoint_protection": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsJSON),
				DiffSuppressFunc: suppressEquivalentJSONDiffsGeneric,
			},
		},
	}
}

func resourceTransactionalEndpointProtectionCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetBotMan()
	logger := meta.Log("botman", "resourceTransactionalEndpointProtectionCreate")
	logger.Debugf("in resourceTransactionalEndpointProtectionCreate")

	configID, err := tf.GetIntValueAsInt64("config_id", d)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getModifiableConfigVersion(ctx, configID, "transactionalEndpointProtection", meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	jsonPayloadString, err := tf.GetStringValue("transactional_endpoint_protection", d)
	if err != nil {
		return diag.FromErr(err)
	}

	request := botman.UpdateTransactionalEndpointProtectionRequest{
		ConfigID:    configID,
		Version:     version,
		JsonPayload: json.RawMessage(jsonPayloadString),
	}

	_, err = client.UpdateTransactionalEndpointProtection(ctx, request)
	if err != nil {
		logger.Errorf("calling 'UpdateTransactionalEndpointProtection': %s", err.Error())
		return diag.FromErr(err)
	}

	d.SetId(strconv.FormatInt(configID, 10))

	return resourceTransactionalEndpointProtectionRead(ctx, d, m)
}

func resourceTransactionalEndpointProtectionRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetBotMan()
	logger := meta.Log("botman", "resourceTransactionalEndpointProtectionRead")
	logger.Debugf("in resourceTransactionalEndpointProtectionRead")

	configID, err := strconv.ParseInt(d.Id(), 10, 64)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getLatestConfigVersion(ctx, configID, meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	request := botman.GetTransactionalEndpointProtectionRequest{
		ConfigID: configID,
		Version:  version,
	}

	response, err := client.GetTransactionalEndpointProtection(ctx, request)

	if err != nil {
		logger.Errorf("calling 'GetTransactionalEndpointProtection': %s", err.Error())
		return diag.FromErr(err)
	}

	if err := d.Set("config_id", request.ConfigID); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}
	jsonBody, err := json.Marshal(response)
	if err != nil {
		return diag.FromErr(err)
	}
	fields := map[string]interface{}{
		"config_id":                         configID,
		"transactional_endpoint_protection": string(jsonBody),
	}
	if err := tf.SetAttrs(d, fields); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}
	return nil
}

func resourceTransactionalEndpointProtectionUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetBotMan()
	logger := meta.Log("botman", "resourceTransactionalEndpointProtectionUpdate")
	logger.Debugf("in resourceTransactionalEndpointProtectionUpdate")

	configID, err := strconv.ParseInt(d.Id(), 10, 64)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getModifiableConfigVersion(ctx, configID, "transactionalEndpointProtection", meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	jsonPayloadString, err := tf.GetStringValue("transactional_endpoint_protection", d)
	if err != nil {
		return diag.FromErr(err)
	}

	request := botman.UpdateTransactionalEndpointProtectionRequest{
		ConfigID:    configID,
		Version:     version,
		JsonPayload: json.RawMessage(jsonPayloadString),
	}

	_, err = client.UpdateTransactionalEndpointProtection(ctx, request)
	if err != nil {
		logger.Errorf("calling 'UpdateTransactionalEndpointProtection': %s", err.Error())
		return diag.FromErr(err)
	}

	return resourceTransactionalEndpointProtectionRead(ctx, d, m)
}

func resourceTransactionEndpointProtectionDelete(_ context.Context, _ *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	logger := meta.Log("botman", "resourceTransactionEndpointProtectionDelete")
	logger.Debugf("in resourceTransactionEndpointProtectionDelete")
	logger.Info("Botman API does not support transactional endpoint protection deletion - resource will only be removed from state")

	return nil
}
