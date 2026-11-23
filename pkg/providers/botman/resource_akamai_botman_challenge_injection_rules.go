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

func resourceChallengeInjectionRules() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceChallengeInjectionRulesCreate,
		ReadContext:   resourceChallengeInjectionRulesRead,
		UpdateContext: resourceChallengeInjectionRulesUpdate,
		DeleteContext: resourceChallengeInjectionRulesDelete,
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
			"challenge_injection_rules": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsJSON),
				DiffSuppressFunc: suppressEquivalentJSONDiffsGeneric,
			},
		},
	}
}

func resourceChallengeInjectionRulesCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetBotMan()
	logger := meta.Log("botman", "resourceChallengeInjectionRulesCreate")
	logger.Debugf("in resourceChallengeInjectionRulesCreate")

	configID, err := tf.GetIntValueAsInt64("config_id", d)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getModifiableConfigVersion(ctx, configID, "challengeInjectionRules", meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	jsonPayloadString, err := tf.GetStringValue("challenge_injection_rules", d)
	if err != nil {
		return diag.FromErr(err)
	}

	request := botman.UpdateChallengeInjectionRulesRequest{
		ConfigID:    configID,
		Version:     version,
		JsonPayload: json.RawMessage(jsonPayloadString),
	}

	_, err = client.UpdateChallengeInjectionRules(ctx, request)
	if err != nil {
		logger.Errorf("calling 'request': %s", err.Error())
		return diag.FromErr(err)
	}

	d.SetId(strconv.FormatInt(configID, 10))

	return resourceChallengeInjectionRulesRead(ctx, d, m)
}

func resourceChallengeInjectionRulesRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetBotMan()
	logger := meta.Log("botman", "resourceChallengeInjectionRulesRead")
	logger.Debugf("in resourceChallengeInjectionRulesRead")

	configID, err := strconv.ParseInt(d.Id(), 10, 64)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getLatestConfigVersion(ctx, configID, meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	request := botman.GetChallengeInjectionRulesRequest{
		ConfigID: configID,
		Version:  version,
	}

	response, err := client.GetChallengeInjectionRules(ctx, request)
	if err != nil {
		logger.Errorf("calling 'request': %s", err.Error())
		return diag.FromErr(err)
	}

	jsonBody, err := json.Marshal(response)
	if err != nil {
		return diag.FromErr(err)
	}
	fields := map[string]interface{}{
		"config_id":                 configID,
		"challenge_injection_rules": string(jsonBody),
	}
	if err := tf.SetAttrs(d, fields); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}

	d.SetId(strconv.FormatInt(configID, 10))
	return nil
}

func resourceChallengeInjectionRulesUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetBotMan()
	logger := meta.Log("botman", "resourceChallengeInjectionRulesUpdate")
	logger.Debugf("in resourceChallengeInjectionRulesUpdate")

	configID, err := strconv.ParseInt(d.Id(), 10, 64)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getModifiableConfigVersion(ctx, configID, "challengeInjectionRules", meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	jsonPayloadString, err := tf.GetStringValue("challenge_injection_rules", d)
	if err != nil {
		return diag.FromErr(err)
	}

	request := botman.UpdateChallengeInjectionRulesRequest{
		ConfigID:    configID,
		Version:     version,
		JsonPayload: json.RawMessage(jsonPayloadString),
	}

	_, err = client.UpdateChallengeInjectionRules(ctx, request)
	if err != nil {
		logger.Errorf("calling 'UpdateChallengeInjectionRules': %s", err.Error())
		return diag.FromErr(err)
	}

	return resourceChallengeInjectionRulesRead(ctx, d, m)
}

func resourceChallengeInjectionRulesDelete(_ context.Context, _ *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	logger := meta.Log("botman", "resourceChallengeInjectionRulesDelete")
	logger.Debugf("in resourceChallengeInjectionRulesDelete")
	logger.Info("Botman API does not support challenge injection rules deletion - resource will only be removed from state")

	return nil
}
