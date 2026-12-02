package cloudcertificates

import (
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/cloudcertificates"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// Warning items below match the shapes captured from the real API (see the EG fixtures).
var (
	lineageActivationWarning = cloudcertificates.ValidationResultItem{
		Context:  map[string]any{"message": "You need to promote the first generation of your certificate for it to be listed or bound in PM."},
		Detail:   "You need to promote the first generation of your certificate for it to be listed or bound in PM.",
		Instance: "/error-types/lineage-activation-warning?traceId=1234567891015",
		Status:   200,
		Title:    "Activation completed with one or more non-blocking warnings.",
		Type:     "/error-types/lineage-activation-warning",
	}
	skippedStagingWarning = cloudcertificates.ValidationResultItem{
		Detail:   "Production was activated without a prior staging activation. Verify carefully.",
		Instance: "/error-types/skipped-staging?traceId=1234567891017",
		Status:   200,
		Title:    "Generation activated to PRODUCTION without prior STAGING activation.",
		Type:     "/error-types/skipped-staging",
	}
	lineageFieldsUpdatedWarning = cloudcertificates.ValidationResultItem{
		Context:  map[string]any{"message": "The lineage's stored certificate definition for key type RSA was updated to include SAN(s) [www.example.com]."},
		Detail:   "The lineage's stored certificate definition for key type RSA was updated to include SAN(s) [www.example.com].",
		Instance: "/error-types/lineage-fields-updated-from-cert?traceId=1234567891018",
		Title:    "The lineage's stored certificate definition was updated to match an acknowledged upload.",
		Type:     "/error-types/lineage-fields-updated-from-cert",
	}
)

func TestAddValidationWarnings(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		results          *cloudcertificates.ValidationResults
		expectedWarnings []testutils.Diagnostic
	}{
		"nil results": {},
		"empty warnings": {
			results: &cloudcertificates.ValidationResults{},
		},
		"warnings are forwarded in order": {
			results: &cloudcertificates.ValidationResults{
				Warnings: []cloudcertificates.ValidationResultItem{lineageActivationWarning, skippedStagingWarning},
			},
			expectedWarnings: testutils.Diagnostics(
				lineageActivationWarning.Title, lineageActivationWarning.Detail,
				skippedStagingWarning.Title, skippedStagingWarning.Detail,
			),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var diags diag.Diagnostics
			addValidationWarnings(&diags, tc.results)

			testutils.AssertActionDiagnostics(t, diags, nil, tc.expectedWarnings)
		})
	}
}

func TestAddUploadValidationWarnings(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		results          *cloudcertificates.UploadValidationResults
		expectedWarnings []testutils.Diagnostic
	}{
		"nil results": {},
		"empty results": {
			results: &cloudcertificates.UploadValidationResults{},
		},
		"warnings are forwarded as-is": {
			results: &cloudcertificates.UploadValidationResults{
				Warnings: []cloudcertificates.ValidationResultItem{lineageFieldsUpdatedWarning},
			},
			expectedWarnings: testutils.Diagnostics(lineageFieldsUpdatedWarning.Title, lineageFieldsUpdatedWarning.Detail),
		},
		"errors and notices are not forwarded": {
			results: &cloudcertificates.UploadValidationResults{
				Errors: []cloudcertificates.ValidationResultItem{
					{Title: "Bad certificate", Detail: "The certificate is invalid."},
				},
				Notices: []cloudcertificates.ValidationResultItem{
					{Title: "Chain reordered", Detail: "The trust chain was reordered."},
				},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var diags diag.Diagnostics
			addUploadValidationWarnings(&diags, tc.results)

			testutils.AssertActionDiagnostics(t, diags, nil, tc.expectedWarnings)
		})
	}
}
