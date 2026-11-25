package datastream

import (
	"context"
	"fmt"
	"strings"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/datastream"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const (
	// latencyProfileFasterLatency is the `latency_profile` of a stream that delivers its logs faster, which the API
	// selects with enableFasterLatency.
	latencyProfileFasterLatency = "FASTER_LATENCY"

	// latencyProfileCompleteness is the `latency_profile` of a stream that waits for more complete logs, which the API
	// selects with enableCompleteness.
	latencyProfileCompleteness = "COMPLETENESS"
)

// latencyProfileFlags returns the latency profile flags of the API for a `latency_profile` value. An empty value
// returns no flag, so that the API selects the default profile of the account.
func latencyProfileFlags(profile string) (fasterLatency, completeness *bool) {
	enabled := true
	switch strings.ToUpper(profile) {
	case latencyProfileFasterLatency:
		return &enabled, nil
	case latencyProfileCompleteness:
		return nil, &enabled
	default:
		return nil, nil
	}
}

// latencyProfileOf returns the `latency_profile` of a stream that the API reports, or an empty string when the API
// doesn't report it. The API reports it only for the CDN streams of the accounts in the latency coexistence program.
func latencyProfileOf(stream *datastream.DetailedStreamVersion) string {
	switch {
	case deref(stream.EnableFasterLatency):
		return latencyProfileFasterLatency
	case deref(stream.EnableCompleteness):
		return latencyProfileCompleteness
	default:
		return ""
	}
}

// latencyProfileForRead returns the `latency_profile` to store after a read, and whether to store it. The API doesn't
// always return a profile, so when no profile is known, the attribute isn't set and stays null. A profile that the API
// doesn't report keeps the value of the state, so that the configured profile isn't lost and doesn't plan a
// replacement. Only CDN streams have a profile, so the other log types clear a value that the state may hold.
func latencyProfileForRead(d *schema.ResourceData, logType datastream.LogType, stream *datastream.DetailedStreamVersion) (string, bool) {
	state, _ := d.Get("latency_profile").(string)
	if logType != datastream.LogTypeCDN {
		return "", state != ""
	}
	if profile := latencyProfileOf(stream); profile != "" {
		return profile, true
	}
	return state, state != ""
}

// latencyProfileForCreate returns the latency profile flags to create a stream with. The plan rejects a profile for a
// log type other than CDN, but it can't when the log type comes from another resource, so the create checks it again.
func latencyProfileForCreate(d *schema.ResourceData, logType datastream.LogType) (fasterLatency, completeness *bool, err error) {
	profile, _ := d.Get("latency_profile").(string)
	if profile == "" {
		return nil, nil, nil
	}
	if logType != datastream.LogTypeCDN {
		return nil, nil, latencyProfileLogTypeError(logType)
	}
	fasterLatency, completeness = latencyProfileFlags(profile)
	return fasterLatency, completeness, nil
}

func latencyProfileLogTypeError(logType datastream.LogType) error {
	return fmt.Errorf("`latency_profile` is supported only for log_type %q, not %q", datastream.LogTypeCDN, logType)
}

// suppressLatencyProfileDiff ignores the case of `latency_profile`, because the validation does, and ignores a profile
// that is configured for an existing stream whose profile the API doesn't report. The profile can't be changed after
// the stream is created, so a replacement could only recreate the stream with a profile that it may already have.
// When the stream is replaced for another reason, Terraform plans its creation without the prior state, so the new
// stream gets the configured profile.
func suppressLatencyProfileDiff(_, oldValue, newValue string, d *schema.ResourceData) bool {
	if strings.EqualFold(oldValue, newValue) {
		return true
	}
	return oldValue == "" && d.Id() != ""
}

// validateLatencyProfileLogType rejects `latency_profile` for a stream whose log type isn't CDN, because only CDN
// streams have a latency profile. Values that aren't known yet are checked after they are resolved.
func validateLatencyProfileLogType(_ context.Context, d *schema.ResourceDiff, _ any) error {
	if isDatastreamDestroyDiff(d) || !d.NewValueKnown("log_type") || rawValueUnknownInDiff(d, "log_type") {
		return nil
	}
	if d.GetRawConfig().IsNull() {
		return nil
	}
	profile, diags := d.GetRawConfigAt(cty.GetAttrPath("latency_profile"))
	if diags.HasError() || profile.IsNull() || !profile.IsKnown() {
		return nil
	}
	if logType := logTypeFromDiff(d); logType != datastream.LogTypeCDN {
		return latencyProfileLogTypeError(logType)
	}
	return nil
}
