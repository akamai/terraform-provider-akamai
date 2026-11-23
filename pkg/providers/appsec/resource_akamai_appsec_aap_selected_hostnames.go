package appsec

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/appsec"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/id"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/customdiff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// appsec v1
//
// https://techdocs.akamai.com/application-security/reference/api
func resourceAAPSelectedHostnames() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceAAPSelectedHostnamesCreate,
		ReadContext:   resourceAAPSelectedHostnamesRead,
		UpdateContext: resourceAAPSelectedHostnamesUpdate,
		DeleteContext: resourceAAPSelectedHostnamesDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		CustomizeDiff: customdiff.All(
			VerifyIDUnchanged,
			verifyHostNotInBothLists,
		),
		Schema: map[string]*schema.Schema{
			"config_id": {
				Type:        schema.TypeInt,
				Required:    true,
				Description: "Unique identifier of the security configuration",
			},
			"security_policy_id": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "Unique identifier of the security policy",
			},
			"protected_hosts": {
				Type:        schema.TypeSet,
				Optional:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "List of hostnames to be protected ",
			},
			"evaluated_hosts": {
				Type:        schema.TypeSet,
				Optional:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "List of hostnames to be evaluated ",
			},
		},
	}
}

func resourceAAPSelectedHostnamesCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetAPPSEC()
	logger := meta.Log("APPSEC", "resourceAAPSelectedHostnamesCreate")
	logger.Debugf("in resourceAAPSelectedHostnamesCreate")

	configID, err := tf.GetIntValueAsInt64("config_id", d)
	if err != nil {
		return diag.FromErr(err)
	}
	securityPolicyID, err := tf.GetStringValue("security_policy_id", d)
	if err != nil {
		return diag.FromErr(err)
	}
	protectedHosts, err := tf.GetSetValue("protected_hosts", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return diag.FromErr(err)
	}
	evaluatedHosts, err := tf.GetSetValue("evaluated_hosts", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return diag.FromErr(err)
	}

	// convert to lists of strings
	var protectedHostnames, evalHostnames []string
	if (*protectedHosts).Len() > 0 {
		protectedHostnames = tf.SetToStringSlice(protectedHosts)
	} else {
		protectedHostnames = make([]string, 0)
	}
	if (*evaluatedHosts).Len() > 0 {
		evalHostnames = tf.SetToStringSlice(evaluatedHosts)
	} else {
		evalHostnames = make([]string, 0)
	}

	version, err := getModifiableConfigVersion(ctx, configID, "wapSelectedHostnames", client, meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}
	updateWAPSelectedHostnames := appsec.UpdateWAPSelectedHostnamesRequest{
		ConfigID:         configID,
		Version:          version,
		SecurityPolicyID: securityPolicyID,
		ProtectedHosts:   protectedHostnames,
		EvaluatedHosts:   evalHostnames,
	}

	_, err = client.UpdateWAPSelectedHostnames(ctx, updateWAPSelectedHostnames)
	if err != nil {
		logger.Errorf("calling 'UpdateWAPSelectedHostnames': %s", err.Error())
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}

	if err := d.Set("config_id", configID); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}
	if err := d.Set("security_policy_id", securityPolicyID); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}
	if err := d.Set("protected_hosts", protectedHosts); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}
	if err := d.Set("evaluated_hosts", evaluatedHosts); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}

	d.SetId(fmt.Sprintf("%d:%s", configID, securityPolicyID))

	return resourceAAPSelectedHostnamesRead(ctx, d, m)
}

func resourceAAPSelectedHostnamesRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetAPPSEC()
	logger := meta.Log("APPSEC", "resourceAAPSelectedHostnamesRead")
	logger.Debugf("in resourceAAPSelectedHostnamesRead")

	iDParts, err := id.Split(d.Id(), 2, "configID:policyID")
	if err != nil {
		return diag.FromErr(err)
	}
	configID, err := strconv.ParseInt(iDParts[0], 10, 64)
	if err != nil {
		return diag.FromErr(err)
	}
	version, err := getLatestConfigVersion(ctx, configID, client, meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}
	securityPolicyID := iDParts[1]

	getWAPSelectedHostnamesRequest := appsec.GetWAPSelectedHostnamesRequest{
		ConfigID:         configID,
		Version:          version,
		SecurityPolicyID: securityPolicyID,
	}

	wapSelectedHostnames, err := client.GetWAPSelectedHostnames(ctx, getWAPSelectedHostnamesRequest)
	if err != nil {
		logger.Errorf("calling 'getWAPSelectedHostnames': %s", err.Error())
		return diag.FromErr(err)
	}

	if err := d.Set("config_id", configID); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}
	if err := d.Set("security_policy_id", securityPolicyID); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}
	if err := d.Set("protected_hosts", wapSelectedHostnames.ProtectedHosts); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}
	if err := d.Set("evaluated_hosts", wapSelectedHostnames.EvaluatedHosts); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}

	return nil
}

func resourceAAPSelectedHostnamesUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	meta := meta.Must(m)
	client := meta.Client().GetAPPSEC()
	logger := meta.Log("APPSEC", "resourceAAPSelectedHostnamesUpdate")
	logger.Debugf("in resourceAAPSelectedHostnamesUpdate")

	configID, err := tf.GetIntValueAsInt64("config_id", d)
	if err != nil {
		return diag.FromErr(err)
	}
	securityPolicyID, err := tf.GetStringValue("security_policy_id", d)
	if err != nil {
		return diag.FromErr(err)
	}
	protectedHosts, err := tf.GetSetValue("protected_hosts", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return diag.FromErr(err)
	}
	evaluatedHosts, err := tf.GetSetValue("evaluated_hosts", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return diag.FromErr(err)
	}

	// convert to lists of strings
	var protectedHostnames, evalHostnames []string
	if (*protectedHosts).Len() > 0 {
		protectedHostnames = tf.SetToStringSlice(protectedHosts)
	} else {
		protectedHostnames = make([]string, 0)
	}
	if (*evaluatedHosts).Len() > 0 {
		evalHostnames = tf.SetToStringSlice(evaluatedHosts)
	} else {
		evalHostnames = make([]string, 0)
	}

	version, err := getModifiableConfigVersion(ctx, configID, "wapSelectedHostnames", client, meta.Cache())
	if err != nil {
		return diag.FromErr(err)
	}
	updateWAPSelectedHostnames := appsec.UpdateWAPSelectedHostnamesRequest{
		ConfigID:         configID,
		Version:          version,
		SecurityPolicyID: securityPolicyID,
		ProtectedHosts:   protectedHostnames,
		EvaluatedHosts:   evalHostnames,
	}

	_, err = client.UpdateWAPSelectedHostnames(ctx, updateWAPSelectedHostnames)
	if err != nil {
		logger.Errorf("calling 'UpdateWAPSelectedHostnames': %s", err.Error())
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}

	if err := d.Set("config_id", configID); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}
	if err := d.Set("security_policy_id", securityPolicyID); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}
	if err := d.Set("protected_hosts", protectedHosts); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}
	if err := d.Set("evaluated_hosts", evaluatedHosts); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}

	return resourceAAPSelectedHostnamesRead(ctx, d, m)
}

func resourceAAPSelectedHostnamesDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	return schema.NoopContext(ctx, d, m)
}

func verifyHostNotInBothLists(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
	protectedHostsSet, err := tf.GetSetValue("protected_hosts", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return err
	}
	evaluatedHostsSet, err := tf.GetSetValue("evaluated_hosts", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return err
	}

	if protectedHostsSet.Len() == 0 && evaluatedHostsSet.Len() == 0 {
		return fmt.Errorf("protected_hostnames and evaluated_hostnames cannot both be empty")
	}

	if protectedHostsSet.Len() > 0 && evaluatedHostsSet.Len() > 0 {
		for _, h := range protectedHostsSet.List() {
			if evaluatedHostsSet.Contains(h) {
				return fmt.Errorf("host %s cannot be in both protected_hosts and evaluated_hosts lists", h)
			}
		}
		for _, h := range evaluatedHostsSet.List() {
			if protectedHostsSet.Contains(h) {
				return fmt.Errorf("host %s cannot be in both protected_hosts and evaluated_hosts lists", h)
			}
		}
	}

	return nil
}
