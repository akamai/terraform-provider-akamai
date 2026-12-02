package botman

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/botman"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/id"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/str"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/customdiff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceChallengeAction() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceChallengeActionCreate,
		ReadContext:   resourceChallengeActionRead,
		UpdateContext: resourceChallengeActionUpdate,
		DeleteContext: resourceChallengeActionDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		CustomizeDiff: customdiff.All(
			verifyConfigIDUnchanged,
		),
		Schema: map[string]*schema.Schema{
			"config_id": {
				Type:     schema.TypeInt,
				Required: true,
			},
			"action_id": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"challenge_action": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringIsJSON),
				DiffSuppressFunc: suppressEquivalentJSONDiffsGeneric,
			},
		},
	}
}

func resourceChallengeActionCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetBotMan()
	logger := meta.Log("botman", "resourceChallengeActionCreateAction")
	logger.Debugf("in resourceChallengeActionCreateAction")

	configID, err := tf.GetIntValueAsInt64("config_id", d)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getModifiableConfigVersion(ctx, configID, "ChallengeAction", meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	jsonPayloadString, err := tf.GetStringValue("challenge_action", d)
	if err != nil {
		return diag.FromErr(err)
	}

	request := botman.CreateChallengeActionRequest{
		ConfigID:    configID,
		Version:     version,
		JsonPayload: json.RawMessage(jsonPayloadString),
	}

	response, err := client.CreateChallengeAction(ctx, request)
	if err != nil {
		logger.Errorf("calling 'request': %s", err.Error())
		return diag.FromErr(err)
	}

	d.SetId(fmt.Sprintf("%d:%s", configID, str.From((response)["actionId"])))

	return resourceChallengeActionRead(ctx, d, m)
}

func resourceChallengeActionRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetBotMan()
	logger := meta.Log("botman", "resourceChallengeActionRead")
	logger.Debugf("in resourceChallengeActionRead")

	iDParts, err := id.Split(d.Id(), 2, "configID:actionID")
	if err != nil {
		return diag.FromErr(err)
	}

	configID, err := strconv.ParseInt(iDParts[0], 10, 64)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getLatestConfigVersion(ctx, configID, meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	actionID := iDParts[1]

	request := botman.GetChallengeActionRequest{
		ConfigID: configID,
		Version:  version,
		ActionID: actionID,
	}

	response, err := client.GetChallengeAction(ctx, request)

	if err != nil {
		logger.Errorf("calling 'request': %s", err.Error())
		return diag.FromErr(err)
	}

	// Removing actionId from response to suppress diff
	delete(response, "actionId")

	jsonBody, err := json.Marshal(response)
	if err != nil {
		return diag.FromErr(err)
	}
	fields := map[string]interface{}{
		"config_id":        configID,
		"action_id":        actionID,
		"challenge_action": string(jsonBody),
	}
	if err := tf.SetAttrs(d, fields); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}

	return nil
}

func resourceChallengeActionUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetBotMan()
	logger := meta.Log("botman", "resourceChallengeActionUpdate")
	logger.Debugf("in resourceChallengeActionUpdate")

	iDParts, err := id.Split(d.Id(), 2, "configID:actionID")
	if err != nil {
		return diag.FromErr(err)
	}

	configID, err := strconv.ParseInt(iDParts[0], 10, 64)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getModifiableConfigVersion(ctx, configID, "ChallengeAction", meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	actionID := iDParts[1]

	jsonPayload, err := getJSONPayload(d, "challenge_action", "actionId", actionID)
	if err != nil {
		return diag.FromErr(err)
	}

	request := botman.UpdateChallengeActionRequest{
		ConfigID:    configID,
		Version:     version,
		ActionID:    actionID,
		JsonPayload: jsonPayload,
	}

	_, err = client.UpdateChallengeAction(ctx, request)
	if err != nil {
		logger.Errorf("calling 'request': %s", err.Error())
		return diag.FromErr(err)
	}

	return resourceChallengeActionRead(ctx, d, m)
}

func resourceChallengeActionDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetBotMan()
	logger := meta.Log("botman", "resourceChallengeActionDelete")
	logger.Debugf("in resourceChallengeActionDelete")

	iDParts, err := id.Split(d.Id(), 2, "configID:actionID")
	if err != nil {
		return diag.FromErr(err)
	}

	configID, err := strconv.ParseInt(iDParts[0], 10, 64)
	if err != nil {
		return diag.FromErr(err)
	}

	version, err := getModifiableConfigVersion(ctx, configID, "ChallengeAction", meta.Client().GetAPPSEC(), meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}

	actionID := iDParts[1]

	removeChallengeAction := botman.RemoveChallengeActionRequest{
		ConfigID: configID,
		Version:  version,
		ActionID: actionID,
	}

	err = client.RemoveChallengeAction(ctx, removeChallengeAction)
	if err != nil {
		logger.Errorf("calling 'removeChallengeAction': %s", err.Error())
		return diag.FromErr(err)
	}
	return nil
}
