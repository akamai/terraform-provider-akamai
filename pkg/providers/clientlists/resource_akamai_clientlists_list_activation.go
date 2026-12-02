package clientlists

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/clientlists"
	akalog "github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/log"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/tf"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/meta"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/customdiff"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var errActivationFailed = errors.New("activation failed")
var errOnlyLatestVersionSupported = errors.New("only latest version can be activated")

type clientListActivationConfig struct {
	pollActivationInterval          time.Duration
	activationRetryBaseDelay        time.Duration
	waitActivationCompletionTimeout time.Duration
	activationRetryMaxAttempts      int
	activationRetryTimeout          time.Duration
}

func defaultClientListActivationConfig() clientListActivationConfig {
	return clientListActivationConfig{
		pollActivationInterval:          30 * time.Second,
		activationRetryBaseDelay:        3 * time.Second,
		waitActivationCompletionTimeout: 30 * time.Minute,
		activationRetryTimeout:          45 * time.Second,
		activationRetryMaxAttempts:      3,
	}
}

func resourceClientListActivation(config clientListActivationConfig) *schema.Resource {
	return &schema.Resource{
		ReadContext:   Read,
		CreateContext: Create(config),
		UpdateContext: Update(config),
		DeleteContext: Delete(config),
		CustomizeDiff: customdiff.All(
			planActivationParams,
			markStatusComputed,
		),
		Importer: &schema.ResourceImporter{
			StateContext: ImportState(config),
		},
		Schema: map[string]*schema.Schema{
			"list_id": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The client list unique identifier.",
			},
			"version": {
				Type:        schema.TypeInt,
				Required:    true,
				Description: "The client list version.",
			},
			"network": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The network environment where you activate your client list: either STAGING or PRODUCTION.",
				ValidateDiagFunc: validation.ToDiagFunc(
					validation.StringInSlice([]string{string(clientlists.Staging), string(clientlists.Production)}, false),
				),
			},
			"comments": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "A brief description for the activation.",
			},
			"notification_recipients": {
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				Description: "Users to notify via email.",
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"siebel_ticket_id": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "Identifies the Siebel ticket, if the activation is linked to one.",
			},
			"status": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "The current activation status, either ACTIVE, INACTIVE, MODIFIED, PENDING_ACTIVATION, PENDING_DEACTIVATION, or FAILED.",
			},
		},
	}
}

// Read implements resource's Read method
func Read(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	metaInfo := meta.Must(m)
	client := metaInfo.Client().GetClientLists()
	logger := metaInfo.Log("CLIENTLIST", "Read")
	logger.Debug("Reading client list activation")

	id, err := strconv.ParseInt(d.Id(), 10, 64)
	if err != nil {
		return diag.FromErr(err)
	}

	activationRes, err := client.GetActivation(ctx, clientlists.GetActivationRequest{
		ActivationID: id,
	})
	if err != nil {
		logger.Errorf("calling 'GetActivation' failed: %s", err.Error())
		return diag.FromErr(err)
	}

	// Get client list latest version
	listRes, err := client.GetClientList(ctx, clientlists.GetClientListRequest{
		ListID:       activationRes.ListID,
		IncludeItems: false,
	})
	if err != nil {
		logger.Errorf("calling 'GetClientList' failed: %s", err.Error())
		return diag.FromErr(err)
	}

	fields := map[string]any{
		"list_id":                 activationRes.ListID,
		"comments":                activationRes.Comments,
		"network":                 activationRes.Network,
		"notification_recipients": activationRes.NotificationRecipients,
		"siebel_ticket_id":        activationRes.SiebelTicketID,
		"version":                 listRes.Version,
		"status":                  activationRes.ActivationStatus,
	}

	if err = tf.SetAttrs(d, fields); err != nil {
		return diag.Errorf("%s: %s", tf.ErrValueSet, err.Error())
	}

	return nil
}

// Create implements resource's Create method
func Create(config clientListActivationConfig) schema.CreateContextFunc {
	return func(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
		metaInfo := meta.Must(m)
		client := metaInfo.Client().GetClientLists()
		logger := metaInfo.Log("CLIENTLIST", "Create")
		logger.Debug("Creating client list activation")

		diags := activate(ctx, d, metaInfo, client, logger, config)
		if diags.HasError() {
			return diags
		}

		return Read(ctx, d, m)
	}
}

// Update implements resource's Update method
func Update(config clientListActivationConfig) schema.UpdateContextFunc {
	return func(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
		metaInfo := meta.Must(m)
		client := metaInfo.Client().GetClientLists()
		logger := metaInfo.Log("CLIENTLIST", "Update")
		logger.Debug("Updating client list activation")

		isActiveStatus := d.Get("status").(string) == string(clientlists.Active)
		hasChanges := d.HasChanges("list_id", "version", "network")

		if !isActiveStatus || hasChanges {
			diags := activate(ctx, d, metaInfo, client, logger, config)
			if diags.HasError() {
				return diags
			}
		}

		return Read(ctx, d, m)
	}
}

// Delete implements resource's Delete method
func Delete(config clientListActivationConfig) schema.DeleteContextFunc {
	return func(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
		metaInfo := meta.Must(m)
		client := metaInfo.Client().GetClientLists()
		logger := metaInfo.Log("CLIENTLIST", "Delete")
		logger.Debug("Deleting client list activation")

		attrs, err := getResourceAttrs(d)
		if err != nil {
			return diag.FromErr(err)
		}

		req := clientlists.CreateDeactivationRequest{
			ListID: attrs.ListID,
			ActivationParams: clientlists.ActivationParams{
				Action:                 clientlists.Deactivate,
				Comments:               attrs.Comments,
				SiebelTicketID:         attrs.SiebelTicketID,
				Network:                clientlists.ActivationNetwork(attrs.Network),
				NotificationRecipients: attrs.Emails,
			},
		}

		res, err := createDeactivationWithRetry(ctx, metaInfo, client, req, config)
		if err != nil {
			logger.Errorf("calling 'CreateDeactivation' failed: %s", err.Error())
			return diag.FromErr(err)
		}

		_, err = waitForActivationCompletion(ctx, client, res.ActivationID, clientlists.Deactivated, config)
		if err != nil {
			return diag.FromErr(err)
		}

		d.SetId("")
		return nil
	}
}

func activate(ctx context.Context, d *schema.ResourceData, meta meta.Meta, client clientlists.ClientLists, logger akalog.Interface, config clientListActivationConfig) diag.Diagnostics {
	attrs, err := getResourceAttrs(d)
	if err != nil {
		return diag.FromErr(err)
	}
	// The version is taken from the configuration, as the planned value is the latest version set by Read
	// when 'version' is in 'lifecycle.ignore_changes', which would bypass the latest version check.
	version, err := tf.GetInt64Value("version", tf.NewRawConfig(d))
	if err != nil {
		return diag.FromErr(err)
	}

	listRes, err := client.GetClientList(ctx, clientlists.GetClientListRequest{
		ListID:       attrs.ListID,
		IncludeItems: false,
	})

	if err != nil {
		return diag.FromErr(err)
	}

	if version != listRes.Version {
		return diag.FromErr(errOnlyLatestVersionSupported)
	}

	comments, siebelTicketID, emails := activationParamsForRequest(d)
	req := clientlists.CreateActivationRequest{
		ListID: attrs.ListID,
		ActivationParams: clientlists.ActivationParams{
			Action:                 clientlists.Activate,
			Comments:               comments,
			SiebelTicketID:         siebelTicketID,
			Network:                clientlists.ActivationNetwork(attrs.Network),
			NotificationRecipients: emails,
		},
	}

	res, err := createActivationWithRetry(ctx, meta, client, req, config)
	if err != nil {
		logger.Errorf("calling 'CreateActivation' failed: %s", err.Error())
		return diag.FromErr(err)
	}

	d.SetId(fmt.Sprintf("%d", res.ActivationID))

	_, err = waitForActivationCompletion(ctx, client, res.ActivationID, clientlists.Active, config)
	if err != nil {
		return diag.FromErr(err)
	}
	return nil
}

type resourceAttrs struct {
	ListID         string
	Network        string
	Comments       string
	SiebelTicketID string
	Emails         []string
}

func getResourceAttrs(d *schema.ResourceData) (*resourceAttrs, error) {
	listID, err := tf.GetStringValue("list_id", d)
	if err != nil {
		return nil, err
	}
	network, err := tf.GetStringValue("network", d)
	if err != nil {
		return nil, err
	}
	comments, err := tf.GetStringValue("comments", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return nil, err
	}
	siebelTicketID, err := tf.GetStringValue("siebel_ticket_id", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return nil, err
	}
	emailsSet, err := tf.GetSetValue("notification_recipients", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return nil, err
	}
	emails := tf.SetToStringSlice(emailsSet)

	return &resourceAttrs{
		ListID:         listID,
		Network:        network,
		Comments:       comments,
		SiebelTicketID: siebelTicketID,
		Emails:         emails,
	}, nil
}

func waitForActivationCompletion(ctx context.Context, client clientlists.ClientLists, activationID int64, status clientlists.ActivationStatus, config clientListActivationConfig) (*clientlists.GetActivationResponse, error) {
	ctxWithTimeout, cancel := context.WithTimeout(ctx, config.waitActivationCompletionTimeout)
	defer cancel()
	for {
		select {
		case <-time.After(config.pollActivationInterval):
			activation, err := client.GetActivation(ctxWithTimeout, clientlists.GetActivationRequest{ActivationID: activationID})
			if err != nil {
				return nil, fmt.Errorf("polling activation failed: %s", err)
			}

			switch activation.ActivationStatus {
			case status:
				return activation, nil
			case clientlists.Failed:
				return nil, errActivationFailed
			}
		case <-ctxWithTimeout.Done():
			if errors.Is(ctxWithTimeout.Err(), context.DeadlineExceeded) {
				return nil, fmt.Errorf("activation polling timed out for activation ID: %d", activationID)
			}
			return nil, fmt.Errorf("activation context terminated: %w", ctx.Err())
		}
	}
}

func retry[T any](ctx context.Context, meta meta.Meta, operationName string, config clientListActivationConfig, operation func(ctx context.Context) (*T, error),
) (*T, error) {
	ctxWithTimeout, cancel := context.WithTimeout(ctx, config.activationRetryTimeout)
	logger := meta.Log("CLIENTLIST", operationName)
	defer cancel()

	var lastErr error
	var result *T

	for attempt := 0; attempt < config.activationRetryMaxAttempts; attempt++ {
		if ctxWithTimeout.Err() != nil {
			logger.Warnf("%s context cancelled before attempt %d: %v", operationName, attempt+1, ctxWithTimeout.Err())
			return nil, ctxWithTimeout.Err()
		}

		result, lastErr = operation(ctxWithTimeout)
		if lastErr == nil {
			return result, nil
		}

		var e *clientlists.Error
		if errors.As(lastErr, &e) && e.StatusCode != http.StatusInternalServerError {
			return nil, lastErr
		}

		if attempt < config.activationRetryMaxAttempts-1 {
			delay := config.activationRetryBaseDelay * time.Duration(int64(math.Pow(3, float64(attempt))))
			logger.Warnf("%s attempt %d failed: %s. Retrying in %s...", operationName, attempt+1, lastErr.Error(), delay)

			select {
			case <-time.After(delay):
			case <-ctxWithTimeout.Done():
				logger.Warnf("%s context timeout during retry delay on attempt %d: %v", operationName, attempt+1, ctxWithTimeout.Err())
				return nil, ctxWithTimeout.Err()
			}
		}
	}

	logger.Errorf("%s failed after %d attempts: %v", operationName, config.activationRetryMaxAttempts, lastErr)
	return nil, lastErr
}

func createActivationWithRetry(ctx context.Context, meta meta.Meta, client clientlists.ClientLists, req clientlists.CreateActivationRequest, config clientListActivationConfig,
) (*clientlists.CreateActivationResponse, error) {
	return retry[clientlists.CreateActivationResponse](ctx, meta, "CreateActivation", config, func(ctx context.Context) (*clientlists.CreateActivationResponse, error) {
		return client.CreateActivation(ctx, req)
	})
}

func createDeactivationWithRetry(ctx context.Context, meta meta.Meta, client clientlists.ClientLists, req clientlists.CreateDeactivationRequest, config clientListActivationConfig,
) (*clientlists.CreateDeactivationResponse, error) {
	return retry[clientlists.CreateDeactivationResponse](ctx, meta, "CreateDeactivation", config, func(ctx context.Context) (*clientlists.CreateDeactivationResponse, error) {
		return client.CreateDeactivation(ctx, req)
	})
}

// ImportState implements resource's ImportState method
func ImportState(config clientListActivationConfig) func(ctx context.Context, d *schema.ResourceData, m any) ([]*schema.ResourceData, error) {
	return func(ctx context.Context, d *schema.ResourceData, m any) ([]*schema.ResourceData, error) {
		metaInfo := meta.Must(m)
		client := metaInfo.Client().GetClientLists()
		logger := metaInfo.Log("CLIENTLIST", "importActivationState")
		logger.Debug("Importing client list activation")

		listID, network, err := parseActivationImportArg(d.Id())
		if err != nil {
			return nil, err
		}

		res, err := client.GetActivationStatus(ctx, clientlists.GetActivationStatusRequest{
			ListID:  listID,
			Network: clientlists.ActivationNetwork(network),
		})
		if err != nil {
			return nil, err
		}

		if res.ActivationStatus == clientlists.PendingActivation || res.ActivationStatus == clientlists.PendingDeactivation {
			var status clientlists.ActivationStatus

			if res.ActivationStatus == clientlists.PendingActivation {
				status = clientlists.Active
			} else {
				status = clientlists.Deactivated
			}

			activation, err := waitForActivationCompletion(ctx, client, res.ActivationID, status, config)
			if err != nil && !errors.Is(err, errActivationFailed) {
				return nil, err
			}
			res.ActivationStatus = activation.ActivationStatus
		}

		fields := map[string]any{
			"list_id":                 res.ListID,
			"comments":                res.Comments,
			"network":                 res.Network,
			"notification_recipients": res.NotificationRecipients,
			"siebel_ticket_id":        res.SiebelTicketID,
			"version":                 res.Version,
			"status":                  res.ActivationStatus,
		}

		d.SetId(fmt.Sprintf("%d", res.ActivationID))

		if err = tf.SetAttrs(d, fields); err != nil {
			return nil, err
		}

		return []*schema.ResourceData{d}, nil
	}
}

func parseActivationImportArg(arg string) (string, string, error) {
	id := strings.Split(arg, ":")
	if len(id) != 2 {
		return "", "", fmt.Errorf("invalid client list activation identifier: %s. "+
			"Correct format is: list_id:network. For example: 123_ABC:PRODUCTION", arg)
	}

	listID, network := id[0], id[1]

	if network != string(clientlists.Staging) && network != string(clientlists.Production) {
		return "", "", fmt.Errorf("invalid network attribute: %s ", network)
	}

	return listID, network, nil
}

// markStatusComputed is a schema.CustomizeDiffFunc for akamai_clientlist_activation resource,
// which sets status field as computed
// if status client list activation is required
func markStatusComputed(_ context.Context, d *schema.ResourceDiff, m any) error {
	metaInfo := meta.Must(m)
	logger := metaInfo.Log("CLIENTLIST", "markStatusComputed")

	status, err := tf.GetStringValue("status", d)
	if err != nil && !errors.Is(err, tf.ErrNotFound) {
		return err
	}

	if status != string(clientlists.Active) {
		logger.Debug("setting status as new computed")
		if err := d.SetNewComputed("status"); err != nil {
			return fmt.Errorf("%w: %s", tf.ErrValueSet, err.Error())
		}
	}

	return nil
}

// activationParamFields are the activation parameters that are sent to the API only with a new activation.
var activationParamFields = []string{"comments", "notification_recipients", "siebel_ticket_id"}

// activationIdentityFields are the fields whose change requires a new activation.
var activationIdentityFields = []string{"list_id", "version", "network"}

// planActivationParams is a schema.CustomizeDiffFunc for akamai_clientlist_activation resource, which plans
// the activation parameters (comments, notification_recipients and siebel_ticket_id):
//   - if a new activation is required, the configured values are planned; omitted parameters are planned as unknown,
//     as the SDK cannot plan an empty value of a computed attribute, and are sent to the API as empty values,
//   - if it is unknown during plan whether a new activation is required (e.g. version is unknown), changed parameters
//     are planned as unknown, so that the final plan is consistent regardless of whether the activation happens,
//   - otherwise, changes of the parameters, including unknown values, are suppressed, as they are sent to the API only
//     with a new activation.
func planActivationParams(_ context.Context, d *schema.ResourceDiff, m any) error {
	logger := meta.Must(m).Log("CLIENTLIST", "planActivationParams")

	activationRequired, identityUnknown := activationRequirement(d)
	rawConfig := d.GetRawConfig()
	for _, field := range activationParamFields {
		if err := planActivationParam(d, logger, field, rawConfig.GetAttr(field), activationRequired, identityUnknown); err != nil {
			return fmt.Errorf("%w: %s", tf.ErrValueSet, err.Error())
		}
	}

	return nil
}

// activationRequirement checks if a new activation is required, which is the case for a new resource, a non-active
// status or a change of the activation identity fields. It also returns whether any of the identity fields is
// unknown during plan, in which case it is unknown whether a new activation is required.
func activationRequirement(d *schema.ResourceDiff) (activationRequired, identityUnknown bool) {
	oldStatus, _ := d.GetChange("status")
	status, _ := oldStatus.(string)
	activationRequired = d.Id() == "" || status != string(clientlists.Active)
	for _, field := range activationIdentityFields {
		if !d.NewValueKnown(field) {
			identityUnknown = true
		} else if d.HasChange(field) {
			activationRequired = true
		}
	}
	return activationRequired, identityUnknown
}

// planActivationParam plans a single activation parameter, as described in planActivationParams.
func planActivationParam(d *schema.ResourceDiff, logger akalog.Interface, field string, configValue cty.Value, activationRequired, identityUnknown bool) error {
	if !configValue.IsWhollyKnown() {
		// Computed attribute with unknown configuration value is already planned as unknown, which is kept
		// unless it is known that no activation is required, in which case the change is suppressed.
		if activationRequired || identityUnknown {
			return nil
		}
		logger.Debugf("activation not required, suppressing change of unknown '%s'", field)
		return d.Clear(field)
	}

	newValue := activationParamValue(configValue)
	oldValue, _ := d.GetChange(field)
	if activationParamsEqual(oldValue, newValue) {
		return nil
	}

	switch {
	case activationRequired && activationParamEmpty(newValue):
		// The SDK cannot plan an empty value for a computed attribute, so it is planned as unknown.
		// An omitted param is sent as empty value with the activation and is set from the API response.
		logger.Debugf("activation required, planning omitted '%s' as unknown", field)
		return d.SetNewComputed(field)
	case activationRequired:
		logger.Debugf("activation required, planning configured value of '%s'", field)
		return d.SetNew(field, newValue)
	case identityUnknown:
		logger.Debugf("activation requirement unknown, planning '%s' as unknown", field)
		return d.SetNewComputed(field)
	default:
		logger.Debugf("activation not required, suppressing change of '%s'", field)
		return d.Clear(field)
	}
}

// activationParamValue converts the configured value of an activation parameter to its planned value.
// Omitted parameters are converted to empty values.
func activationParamValue(value cty.Value) any {
	if value.Type().IsSetType() {
		if value.IsNull() {
			return []any(nil)
		}
		var elems []any
		for _, elem := range value.AsValueSlice() {
			// Null elements are rejected by the SDK validation, the check only prevents AsString from panicking
			if !elem.IsNull() {
				elems = append(elems, elem.AsString())
			}
		}
		return elems
	}
	if value.IsNull() {
		return ""
	}
	return value.AsString()
}

// activationParamEmpty checks if a planned activation parameter value is empty.
func activationParamEmpty(value any) bool {
	switch val := value.(type) {
	case []any:
		return len(val) == 0
	default:
		return val == ""
	}
}

// activationParamsForRequest returns the activation params to be sent with a new activation.
// Planned values are used, as they respect 'lifecycle.ignore_changes', which the configuration during apply does not.
// A planned value is unknown if the param is omitted (the SDK cannot plan an empty value of a computed attribute) or
// if it was unknown during plan whether a new activation is required. In that case the configured value is used, and
// omitted params are returned as empty values.
func activationParamsForRequest(d *schema.ResourceData) (comments, siebelTicketID string, emails []string) {
	rawPlan, rawConfig := d.GetRawPlan(), d.GetRawConfig()
	param := func(field string) any {
		value := rawPlan.GetAttr(field)
		if !value.IsWhollyKnown() {
			value = rawConfig.GetAttr(field)
		}
		return activationParamValue(value)
	}

	comments = param("comments").(string)
	siebelTicketID = param("siebel_ticket_id").(string)
	emails = []string{}
	for _, email := range param("notification_recipients").([]any) {
		emails = append(emails, email.(string))
	}
	return comments, siebelTicketID, emails
}

// activationParamsEqual compares an activation parameter value from state with a planned value.
func activationParamsEqual(oldValue, newValue any) bool {
	switch newVal := newValue.(type) {
	case []any:
		oldSet, ok := oldValue.(*schema.Set)
		if !ok {
			return len(newVal) == 0
		}
		return oldSet.Equal(schema.NewSet(oldSet.F, newVal))
	default:
		return oldValue == newValue
	}
}
