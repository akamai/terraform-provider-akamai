package clientlists

import (
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/clientlists"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/mock"
)

func TestResourceClientListActivation(t *testing.T) {
	t.Parallel()

	const testDir = "testData/TestResActivation"

	activationReq := clientlists.CreateActivationRequest{
		ListID: "12_AB",
		ActivationParams: clientlists.ActivationParams{
			Action:                 clientlists.Activate,
			Network:                clientlists.Staging,
			SiebelTicketID:         "ABC-12345",
			NotificationRecipients: []string{"user@example.com"},
			Comments:               "Activation Comments",
		},
	}

	deactivationReq := clientlists.CreateDeactivationRequest{
		ListID: "12_AB",
		ActivationParams: clientlists.ActivationParams{
			Action:                 clientlists.Deactivate,
			Network:                clientlists.Staging,
			SiebelTicketID:         "ABC-12345",
			NotificationRecipients: []string{"user@example.com"},
			Comments:               "Activation Comments",
		},
	}

	apiBadRequestError := clientlists.Error{
		Type:       "https://problems.luna.akamaiapis.net/client-list-api/error-types/INVALID-INPUT-ERROR",
		Title:      "Invalid Input Error",
		Detail:     "Validation failed: Invalid network",
		StatusCode: http.StatusBadRequest,
		Instance:   "https://problems.luna.akamaiapis.net/client-list-api/error-instances/9ff3649993cb002b",
	}

	apiServerError := clientlists.Error{
		Type:       "https://problems.luna.akamaiapis.net/client-list/error-types/INTERNAL-SERVER-ERROR",
		Title:      "Internal Server Error",
		Detail:     "Error occurred activating client list",
		StatusCode: http.StatusInternalServerError,
		Instance:   "https://problems.luna.akamaiapis.net/client-list/error-instances/c3411b55b7bfd724",
	}

	resourceName := "akamai_clientlist_activation.activation_ASN_LIST_1"
	baseChecker := test.NewStateChecker(resourceName).
		CheckEqual("list_id", "12_AB").
		CheckEqual("network", "STAGING")

	createActivationStep := resource.TestStep{
		Config: loadFixtureString("testData/TestResActivation/activation_create.tf"),
		Check: baseChecker.
			CheckEqual("siebel_ticket_id", "ABC-12345").
			CheckEqual("notification_recipients.#", "1").
			CheckEqual("comments", "Activation Comments").
			CheckEqual("version", "2").
			Build(),
	}

	deleteActivationStep := resource.TestStep{
		Config: loadFixtureString("testData/TestResActivation/delete_activation.tf"),
		Check: func(s *terraform.State) error {
			if _, ok := s.RootModule().Resources[resourceName]; ok {
				return fmt.Errorf("resource %s is still present in the Terraform state", resourceName)
			}
			return nil
		},
	}

	var tests = map[string]clientListTestCase{
		"create activation": {
			init: func(m *clientlists.Mock) {
				activationRes := mockCreateActivation(m, activationReq, 33)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.PendingActivation), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Active), 3)
				mockGetClientlist(m, "12_AB", 2, 3)

				mockDestroyResource(m, deactivationReq, 2, 33)
			},
			steps: []resource.TestStep{
				createActivationStep,
			},
		},
		"create activation fails when configured version is not the latest": {
			init: func(m *clientlists.Mock) {
				mockGetClientlist(m, "12_AB", 2, 1)
			},
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/activation_invalid_version.tf", testDir)),
					ExpectError: regexp.MustCompile("only latest version can be activated"),
				},
			},
		},
		"update activation - other fields update if activation is required": {
			init: func(m *clientlists.Mock) {
				activationRes := mockCreateActivation(m, activationReq, 33)
				updatedActivationRes := mockCreateActivation(m, clientlists.CreateActivationRequest{
					ListID: "12_AB",
					ActivationParams: clientlists.ActivationParams{
						Action:                 clientlists.Activate,
						Network:                clientlists.Staging,
						SiebelTicketID:         "UPDATED-12345",
						NotificationRecipients: []string{"update_user@example.com"},
						Comments:               "Activation Comments Updated",
					},
				}, 33)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.PendingActivation), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Active), 3)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Modified), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: updatedActivationRes.ActivationID},
					getActivationAttrs(updatedActivationRes, clientlists.PendingActivation), 2)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: updatedActivationRes.ActivationID},
					getActivationAttrs(updatedActivationRes, clientlists.Active), 3)
				mockGetClientlist(m, "12_AB", 2, 4)
				mockGetClientlist(m, "12_AB", 3, 3)

				mockDestroyResource(m, clientlists.CreateDeactivationRequest{
					ListID: "12_AB",
					ActivationParams: clientlists.ActivationParams{
						Action:                 clientlists.Deactivate,
						Network:                clientlists.Staging,
						SiebelTicketID:         "UPDATED-12345",
						NotificationRecipients: []string{"update_user@example.com"},
						Comments:               "Activation Comments Updated",
					},
				}, 2, 33)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					Config: loadFixtureString("testData/TestResActivation/activation_update.tf"),
					Check: baseChecker.
						CheckEqual("siebel_ticket_id", "UPDATED-12345").
						CheckEqual("notification_recipients.#", "1").
						CheckEqual("comments", "Activation Comments Updated").
						CheckEqual("version", "3").
						Build(),
				},
			},
		},
		"update activation - version unchanged, modified status - changes to activation parameters sent with activation": {
			init: func(m *clientlists.Mock) {
				mockReactivation(m, activationReq, clientlists.CreateActivationRequest{
					ListID: "12_AB",
					ActivationParams: clientlists.ActivationParams{
						Action:                 clientlists.Activate,
						Network:                clientlists.Staging,
						SiebelTicketID:         "ABC-12345-UPDATED",
						NotificationRecipients: []string{"another@example.com", "user-updated@example.com"},
						Comments:               "Activation Comments Updated",
					},
				}, false)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					// activation_update_suppressed.tf keeps version 2 and changes the activation params
					Config: loadFixtureString("testData/TestResActivation/activation_update_suppressed.tf"),
					Check: baseChecker.
						CheckEqual("id", "34").
						CheckEqual("siebel_ticket_id", "ABC-12345-UPDATED").
						CheckEqual("notification_recipients.#", "2").
						CheckSetContains("notification_recipients", "another@example.com").
						CheckSetContains("notification_recipients", "user-updated@example.com").
						CheckEqual("comments", "Activation Comments Updated").
						CheckEqual("version", "2").
						CheckEqual("status", "ACTIVE").
						Build(),
				},
			},
		},
		"update activation - version changed, active status - changes to activation parameters sent with activation": {
			init: func(m *clientlists.Mock) {
				mockReactivation(m, activationReq, clientlists.CreateActivationRequest{
					ListID: "12_AB",
					ActivationParams: clientlists.ActivationParams{
						Action:                 clientlists.Activate,
						Network:                clientlists.Staging,
						SiebelTicketID:         "UPDATED-12345",
						NotificationRecipients: []string{"update_user@example.com"},
						Comments:               "Activation Comments Updated",
					},
				}, true)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/activation_create.tf", testDir)),
					Check: baseChecker.
						CheckEqual("siebel_ticket_id", "ABC-12345").
						CheckEqual("notification_recipients.#", "1").
						CheckEqual("comments", "Activation Comments").
						CheckEqual("version", "2").
						CheckEqual("status", "ACTIVE").
						Build(),
				},
				{
					Config: loadFixtureString(fmt.Sprintf("%s/activation_update.tf", testDir)),
					Check: baseChecker.
						CheckEqual("id", "34").
						CheckEqual("siebel_ticket_id", "UPDATED-12345").
						CheckEqual("notification_recipients.#", "1").
						CheckEqual("notification_recipients.0", "update_user@example.com").
						CheckEqual("comments", "Activation Comments Updated").
						CheckEqual("version", "3").
						CheckEqual("status", "ACTIVE").
						Build(),
				},
			},
		},
		"update activation - version changed, activation params in lifecycle.ignore_changes changed - previous params sent with activation": {
			init: func(m *clientlists.Mock) {
				// The reactivation request contains the previous activation params
				mockReactivation(m, activationReq, activationReq, true)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					// activation_update_params_ignored.tf changes version and the activation params,
					// which are in 'lifecycle.ignore_changes'
					Config: loadFixtureString("testData/TestResActivation/activation_update_params_ignored.tf"),
					Check: baseChecker.
						CheckEqual("id", "34").
						CheckEqual("siebel_ticket_id", "ABC-12345").
						CheckEqual("notification_recipients.#", "1").
						CheckSetContains("notification_recipients", "user@example.com").
						CheckEqual("comments", "Activation Comments").
						CheckEqual("version", "3").
						CheckEqual("status", "ACTIVE").
						Build(),
				},
			},
		},
		"update activation - configuration unchanged, modified status - activation repeated with the same params": {
			init: func(m *clientlists.Mock) {
				mockReactivation(m, activationReq, activationReq, false)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString("testData/TestResActivation/activation_create.tf"),
					Check: baseChecker.
						CheckEqual("id", "33").
						CheckEqual("status", "ACTIVE").
						Build(),
				},
				{
					Config: loadFixtureString("testData/TestResActivation/activation_create.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(resourceName, tfjsonpath.New("status")),
					}},
					Check: baseChecker.
						CheckEqual("id", "34").
						CheckEqual("siebel_ticket_id", "ABC-12345").
						CheckEqual("notification_recipients.#", "1").
						CheckEqual("comments", "Activation Comments").
						CheckEqual("version", "2").
						CheckEqual("status", "ACTIVE").
						Build(),
				},
			},
		},
		"update activation - version changed, activation params removed - empty params sent with activation": {
			init: func(m *clientlists.Mock) {
				mockReactivation(m, activationReq, clientlists.CreateActivationRequest{
					ListID: "12_AB",
					ActivationParams: clientlists.ActivationParams{
						Action:                 clientlists.Activate,
						Network:                clientlists.Staging,
						SiebelTicketID:         "",
						NotificationRecipients: []string{},
						Comments:               "",
					},
				}, true)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					Config: loadFixtureString("testData/TestResActivation/activation_update_version_only_params_removed.tf"),
					Check: baseChecker.
						CheckEqual("id", "34").
						CheckEqual("siebel_ticket_id", "").
						CheckEqual("notification_recipients.#", "0").
						CheckEqual("comments", "").
						CheckEqual("version", "3").
						CheckEqual("status", "ACTIVE").
						Build(),
				},
			},
		},
		"update activation - version changed, activation params changed and removed - changed params and empty removed params sent with activation": {
			init: func(m *clientlists.Mock) {
				mockReactivation(m, activationReq, clientlists.CreateActivationRequest{
					ListID: "12_AB",
					ActivationParams: clientlists.ActivationParams{
						Action:                 clientlists.Activate,
						Network:                clientlists.Staging,
						SiebelTicketID:         "",
						NotificationRecipients: []string{"update_user@example.com"},
						Comments:               "Activation Comments Updated",
					},
				}, true)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					Config: loadFixtureString("testData/TestResActivation/activation_update_version_only_params_changed_and_removed.tf"),
					Check: baseChecker.
						CheckEqual("id", "34").
						CheckEqual("siebel_ticket_id", "").
						CheckEqual("notification_recipients.#", "1").
						CheckEqual("notification_recipients.0", "update_user@example.com").
						CheckEqual("comments", "Activation Comments Updated").
						CheckEqual("version", "3").
						CheckEqual("status", "ACTIVE").
						Build(),
				},
			},
		},
		"update activation - version unknown in plan and resolved unchanged, active status - activation params changes and removals suppressed": {
			init: func(m *clientlists.Mock) {
				activationRes := mockCreateActivation(m, activationReq, 33)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.PendingActivation), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Active), 5)
				mockGetClientlist(m, "12_AB", 2, 5)

				mockDestroyResource(m, deactivationReq, 2, 33)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					Config: loadFixtureString("testData/TestResActivation/activation_update_unknown_version_unchanged.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue(resourceName, tfjsonpath.New("version")),
						plancheck.ExpectUnknownValue(resourceName, tfjsonpath.New("comments")),
						plancheck.ExpectUnknownValue(resourceName, tfjsonpath.New("notification_recipients")),
						plancheck.ExpectUnknownValue(resourceName, tfjsonpath.New("siebel_ticket_id")),
					}},
					Check: baseChecker.
						CheckEqual("id", "33").
						CheckEqual("siebel_ticket_id", "ABC-12345").
						CheckEqual("notification_recipients.#", "1").
						CheckEqual("notification_recipients.0", "user@example.com").
						CheckEqual("comments", "Activation Comments").
						CheckEqual("version", "2").
						CheckEqual("status", "ACTIVE").
						Build(),
				},
			},
		},
		"update activation - activation params unknown in plan, version unchanged, active status - activation params changes suppressed": {
			init: func(m *clientlists.Mock) {
				activationRes := mockCreateActivation(m, activationReq, 33)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.PendingActivation), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Active), 5)
				mockGetClientlist(m, "12_AB", 2, 5)

				mockDestroyResource(m, deactivationReq, 2, 33)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					// activation_update_unknown_params.tf sets the activation params from a resource being created,
					// so they are unknown in plan, while no new activation is required
					Config: loadFixtureString("testData/TestResActivation/activation_update_unknown_params.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionNoop),
					}},
					Check: baseChecker.
						CheckEqual("id", "33").
						CheckEqual("siebel_ticket_id", "ABC-12345").
						CheckEqual("notification_recipients.#", "1").
						CheckSetContains("notification_recipients", "user@example.com").
						CheckEqual("comments", "Activation Comments").
						CheckEqual("version", "2").
						CheckEqual("status", "ACTIVE").
						Build(),
				},
			},
		},
		"update activation - version unknown in plan and resolved changed - changed params and empty removed params sent with activation": {
			init: func(m *clientlists.Mock) {
				mockReactivation(m, activationReq, clientlists.CreateActivationRequest{
					ListID: "12_AB",
					ActivationParams: clientlists.ActivationParams{
						Action:                 clientlists.Activate,
						Network:                clientlists.Staging,
						SiebelTicketID:         "",
						NotificationRecipients: []string{"update_user@example.com"},
						Comments:               "Activation Comments Updated",
					},
				}, true)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					Config: loadFixtureString("testData/TestResActivation/activation_update_unknown_version_changed.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue(resourceName, tfjsonpath.New("version")),
					}},
					Check: baseChecker.
						CheckEqual("id", "34").
						CheckEqual("siebel_ticket_id", "").
						CheckEqual("notification_recipients.#", "1").
						CheckEqual("notification_recipients.0", "update_user@example.com").
						CheckEqual("comments", "Activation Comments Updated").
						CheckEqual("version", "3").
						CheckEqual("status", "ACTIVE").
						Build(),
				},
			},
		},
		"update activation - version unchanged, active status - activation params removal suppressed": {
			init: func(m *clientlists.Mock) {
				activationRes := mockCreateActivation(m, activationReq, 33)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.PendingActivation), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Active), 5)
				mockGetClientlist(m, "12_AB", 2, 5)

				mockDestroyResource(m, deactivationReq, 2, 33)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					Config: loadFixtureString("testData/TestResActivation/activation_update_params_removed.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					}},
					Check: baseChecker.
						CheckEqual("id", "33").
						CheckEqual("siebel_ticket_id", "ABC-12345").
						CheckEqual("notification_recipients.#", "1").
						CheckEqual("comments", "Activation Comments").
						CheckEqual("version", "2").
						Build(),
				},
			},
		},
		"update activation - version unchanged, modified status, activation params removed - empty params sent with activation": {
			init: func(m *clientlists.Mock) {
				mockReactivation(m, activationReq, clientlists.CreateActivationRequest{
					ListID: "12_AB",
					ActivationParams: clientlists.ActivationParams{
						Action:                 clientlists.Activate,
						Network:                clientlists.Staging,
						SiebelTicketID:         "",
						NotificationRecipients: []string{},
						Comments:               "",
					},
				}, false)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					Config: loadFixtureString("testData/TestResActivation/activation_update_params_removed.tf"),
					Check: baseChecker.
						CheckEqual("id", "34").
						CheckEqual("siebel_ticket_id", "").
						CheckEqual("notification_recipients.#", "0").
						CheckEqual("comments", "").
						CheckEqual("version", "2").
						CheckEqual("status", "ACTIVE").
						Build(),
				},
			},
		},
		"update activation - version in lifecycle.ignore_changes, list version advanced, network changed - fails as configured version is not the latest": {
			init: func(m *clientlists.Mock) {
				activationRes := mockCreateActivation(m, activationReq, 33)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.PendingActivation), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Active), 3)
				// The list version advances from 2 to 3 after the activation is created
				mockGetClientlist(m, "12_AB", 2, 3)
				mockGetClientlist(m, "12_AB", 3, 0)

				productionDeactivationReq := deactivationReq
				productionDeactivationReq.Network = clientlists.Production
				mockDestroyResource(m, productionDeactivationReq, 3, 33)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					Config:      loadFixtureString("testData/TestResActivation/activation_update_network_version_ignored.tf"),
					ExpectError: regexp.MustCompile("only latest version can be activated"),
				},
			},
		},
		"update activation - version only update": {
			init: func(m *clientlists.Mock) {
				activationRes := mockCreateActivation(m, activationReq, 33)
				updatedActivationRes := mockCreateActivation(m, activationReq, 33)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.PendingActivation), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Active), 3)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Modified), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: updatedActivationRes.ActivationID},
					getActivationAttrs(updatedActivationRes, clientlists.PendingActivation), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: updatedActivationRes.ActivationID},
					getActivationAttrs(updatedActivationRes, clientlists.Active), 3)
				mockGetClientlist(m, "12_AB", 2, 4)
				mockGetClientlist(m, "12_AB", 3, 3)

				mockDestroyResource(m, deactivationReq, 2, 33)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					Config: loadFixtureString(fmt.Sprintf("%s/activation_update_version_only.tf", testDir)),
					Check: baseChecker.
						CheckEqual("siebel_ticket_id", "ABC-12345").
						CheckEqual("notification_recipients.#", "1").
						CheckEqual("comments", "Activation Comments").
						CheckEqual("version", "3").
						Build(),
				},
			},
		},
		"update activation - notification_recipients, siebel_ticket_id and comments updates suppressed": {
			init: func(m *clientlists.Mock) {
				activationRes := mockCreateActivation(m, activationReq, 33)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.PendingActivation), 2)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Active), 5)
				mockGetClientlist(m, "12_AB", 2, 5)

				mockDestroyResource(m, deactivationReq, 2, 33)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					Config: loadFixtureString(fmt.Sprintf("%s/activation_update_suppressed.tf", testDir)),
					Check: baseChecker.
						CheckEqual("siebel_ticket_id", "ABC-12345").
						CheckEqual("notification_recipients.#", "1").
						CheckEqual("comments", "Activation Comments").
						CheckEqual("version", "2").
						Build(),
				},
			},
		},
		"create activation with missing list id fails": {
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/activation_missing_param.tf", testDir)),
					ExpectError: regexp.MustCompile("The argument \"list_id\" is required, but no definition was found"),
				},
			},
		},
		"create activation - api fails without retry for not 500 error": {
			init: func(m *clientlists.Mock) {
				mockGetClientlist(m, "12_AB", 2, 1)
				mockAPIErrorWithCreateActivation(m, activationReq, apiBadRequestError, 1)
			},
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/activation_create.tf", testDir)),
					ExpectError: regexp.MustCompile("Error: Title: Invalid Input Error; Type: https://problems.luna.akamaiapis.net/client-list-api/error-types/INVALID-INPUT-ERROR; Detail: Validation failed: Invalid network"),
				},
			},
		},
		"create activation - api fails after retry for 500 error": {
			init: func(m *clientlists.Mock) {
				mockGetClientlist(m, "12_AB", 2, 1)
				mockAPIErrorWithCreateActivation(m, activationReq, apiServerError, 3)
			},
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/activation_create.tf", testDir)),
					ExpectError: regexp.MustCompile("Error: Title: Internal Server Error; Type: https://problems.luna.akamaiapis.net/client-list/error-types/INTERNAL-SERVER-ERROR; Detail: Error occurred activating client list"),
				},
			},
		},
		"import activation resource": {
			init: func(m *clientlists.Mock) {
				activationRes := mockCreateActivation(m, activationReq, 33)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.PendingActivation), 3)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Active), 4)
				mockGetClientlist(m, "12_AB", 2, 4)
				mockGetActivationStatus(m, clientlists.GetActivationStatusRequest{
					Network: clientlists.Staging,
					ListID:  activationReq.ListID,
				}, getActivationAttrs(activationRes, clientlists.Active), 1)

				mockDestroyResource(m, deactivationReq, 2, 33)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/activation_create.tf", testDir)),
				},
				{
					ImportState:       true,
					ImportStateVerify: true,
					ImportStateId:     "12_AB:STAGING",
					ResourceName:      resourceName,
				},
			},
		},
		"delete activation": {
			init: func(m *clientlists.Mock) {
				activationRes := mockCreateActivation(m, activationReq, 33)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.PendingActivation), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Active), 3)
				mockGetClientlist(m, "12_AB", 2, 4)

				mockDestroyResource(m, deactivationReq, 2, 33)
			},
			steps: []resource.TestStep{
				createActivationStep,
				deleteActivationStep,
			},
		},
		"delete activation - check retry work for 500 error": {
			init: func(m *clientlists.Mock) {
				activationRes := mockCreateActivation(m, activationReq, 33)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.PendingActivation), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Active), 3)
				mockGetClientlist(m, "12_AB", 2, 4)

				mockAPIErrorWithCreateDeactivation(m, deactivationReq, apiServerError, 1)
				mockDestroyResource(m, deactivationReq, 2, 33)
			},
			steps: []resource.TestStep{
				createActivationStep,
				deleteActivationStep,
			},
		},
		"delete activation - api fails after retry": {
			init: func(m *clientlists.Mock) {
				activationRes := mockCreateActivation(m, activationReq, 33)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.PendingActivation), 1)
				mockReadActivation(m,
					clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
					getActivationAttrs(activationRes, clientlists.Active), 4)
				mockGetClientlist(m, "12_AB", 2, 4)

				mockAPIErrorWithCreateDeactivation(m, deactivationReq, apiServerError, 3)
				mockDestroyResource(m, deactivationReq, 2, 33)
			},
			steps: []resource.TestStep{
				createActivationStep,
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/delete_activation.tf", testDir)),
					ExpectError: regexp.MustCompile("Error: Title: Internal Server Error; Type: https://problems.luna.akamaiapis.net/client-list/error-types/INTERNAL-SERVER-ERROR; Detail: Error occurred activating client list"),
				},
			},
		},
	}

	runClientListSDKTestCases(t, tests)
}

func mockDestroyResource(m *clientlists.Mock, deactivationReq clientlists.CreateDeactivationRequest, version int64, activationID int64) {
	deactivationRes := mockCreateDeactivation(m, deactivationReq, version, activationID)
	mockReadActivation(m,
		clientlists.GetActivationRequest{ActivationID: deactivationRes.ActivationID},
		getDeactivationAttrs(deactivationRes, clientlists.PendingDeactivation), 1)
	mockReadActivation(m,
		clientlists.GetActivationRequest{ActivationID: deactivationRes.ActivationID},
		getDeactivationAttrs(deactivationRes, clientlists.Deactivated), 1)
}

// mockReactivation mocks an initial activation (ID 33) created with initialReq, its reactivation (ID 34) created with
// updatedReq, and destroy of the reactivated resource.
// If versionChanged is true, the list version changes from 2 to 3. Otherwise, the initial activation is read in
// MODIFIED status, which requires reactivation of the same version 2.
func mockReactivation(m *clientlists.Mock, initialReq, updatedReq clientlists.CreateActivationRequest, versionChanged bool) {
	activationRes := mockCreateActivation(m, initialReq, 33)
	updatedActivationRes := mockCreateActivation(m, updatedReq, 34)

	activeReads, version := 3, int64(2)
	if versionChanged {
		activeReads, version = 4, 3
	}
	mockReadActivation(m,
		clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
		getActivationAttrs(activationRes, clientlists.PendingActivation), 1)
	mockReadActivation(m,
		clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
		getActivationAttrs(activationRes, clientlists.Active), activeReads)
	if !versionChanged {
		mockReadActivation(m,
			clientlists.GetActivationRequest{ActivationID: activationRes.ActivationID},
			getActivationAttrs(activationRes, clientlists.Modified), 1)
	}
	mockReadActivation(m,
		clientlists.GetActivationRequest{ActivationID: updatedActivationRes.ActivationID},
		getActivationAttrs(updatedActivationRes, clientlists.PendingActivation), 1)
	mockReadActivation(m,
		clientlists.GetActivationRequest{ActivationID: updatedActivationRes.ActivationID},
		getActivationAttrs(updatedActivationRes, clientlists.Active), 3)

	if versionChanged {
		mockGetClientlist(m, updatedReq.ListID, 2, 4)
		mockGetClientlist(m, updatedReq.ListID, 3, 3)
	} else {
		mockGetClientlist(m, updatedReq.ListID, 2, 7)
	}

	deactivationReq := clientlists.CreateDeactivationRequest(updatedReq)
	deactivationReq.Action = clientlists.Deactivate
	mockDestroyResource(m, deactivationReq, version, 34)
}

type ActivationAttrs struct {
	ListID, Comments, SiebelTicketID, Network string
	NotificationRecipients                    []string
	Version, ActivationID                     int
	Status                                    clientlists.ActivationStatus
}

func mockCreateActivation(m *clientlists.Mock, req clientlists.CreateActivationRequest, activationID int64) *clientlists.CreateActivationResponse {
	res := clientlists.CreateActivationResponse{
		ActivationID:           activationID,
		ListID:                 req.ListID,
		Comments:               req.Comments,
		SiebelTicketID:         req.SiebelTicketID,
		Network:                req.Network,
		NotificationRecipients: req.NotificationRecipients,
		ActivationStatus:       clientlists.PendingActivation,
	}

	m.On("CreateActivation", mock.Anything, req).Return(&res, nil).Once()

	return &res
}

func mockCreateDeactivation(m *clientlists.Mock, req clientlists.CreateDeactivationRequest, version int64, activationID int64) *clientlists.CreateDeactivationResponse {
	res := clientlists.CreateDeactivationResponse{
		ActivationID:           activationID,
		ListID:                 req.ListID,
		Comments:               req.Comments,
		SiebelTicketID:         req.SiebelTicketID,
		Network:                req.Network,
		NotificationRecipients: req.NotificationRecipients,
		ActivationStatus:       clientlists.PendingActivation,
		Version:                version,
	}

	m.On("CreateDeactivation", mock.Anything, req).Return(&res, nil).Once()

	return &res
}

func mockReadActivation(m *clientlists.Mock, req clientlists.GetActivationRequest, attrs ActivationAttrs, times int) *clientlists.GetActivationResponse {
	res := clientlists.GetActivationResponse{
		ActivationID: int64(attrs.ActivationID),
		ListID:       attrs.ListID,
		Version:      int64(attrs.Version),
		ActivationParams: clientlists.ActivationParams{
			Action:                 clientlists.Activate,
			Comments:               attrs.Comments,
			Network:                clientlists.ActivationNetwork(attrs.Network),
			SiebelTicketID:         attrs.SiebelTicketID,
			NotificationRecipients: attrs.NotificationRecipients,
		},
		InitialActivation: true,
		Fast:              true,
		ActivationStatus:  attrs.Status,
	}

	m.On("GetActivation", mock.Anything, req).Return(&res, nil).Times(times)

	return &res
}

func mockGetActivationStatus(m *clientlists.Mock, req clientlists.GetActivationStatusRequest, attrs ActivationAttrs, times int) *clientlists.GetActivationStatusResponse {
	res := clientlists.GetActivationStatusResponse{
		Action:                 clientlists.Activate,
		ActivationID:           int64(attrs.ActivationID),
		ActivationStatus:       attrs.Status,
		Comments:               attrs.Comments,
		ListID:                 attrs.ListID,
		Network:                clientlists.ActivationNetwork(attrs.Network),
		NotificationRecipients: attrs.NotificationRecipients,
		SiebelTicketID:         attrs.SiebelTicketID,
		Version:                int64(attrs.Version),
	}

	m.On("GetActivationStatus", mock.Anything, req).Return(&res, nil).Times(times)

	return &res
}

func mockGetClientlist(m *clientlists.Mock, listID string, version int64, callTimes int) {
	clientListGetReq := clientlists.GetClientListRequest{
		ListID:       listID,
		IncludeItems: false,
	}

	clientList := clientlists.GetClientListResponse{ListContent: clientlists.ListContent{Version: version}}
	m.On("GetClientList", mock.Anything, clientListGetReq).Return(&clientList, nil).Times(callTimes)
}

func mockAPIErrorWithCreateActivation(m *clientlists.Mock, req clientlists.CreateActivationRequest, apiError clientlists.Error, times int) {
	m.On("CreateActivation", mock.Anything, req).Return(nil, &apiError).Times(times)
}

func mockAPIErrorWithCreateDeactivation(m *clientlists.Mock, req clientlists.CreateDeactivationRequest, apiError clientlists.Error, times int) {
	m.On("CreateDeactivation", mock.Anything, req).Return(nil, &apiError).Times(times)
}

func getActivationAttrs(actRes *clientlists.CreateActivationResponse, status clientlists.ActivationStatus) ActivationAttrs {
	return ActivationAttrs{
		ActivationID:           int(actRes.ActivationID),
		SiebelTicketID:         actRes.SiebelTicketID,
		Network:                string(actRes.Network),
		Comments:               actRes.Comments,
		NotificationRecipients: actRes.NotificationRecipients,
		ListID:                 actRes.ListID,
		Version:                int(actRes.Version),
		Status:                 status,
	}
}

func getDeactivationAttrs(actRes *clientlists.CreateDeactivationResponse, status clientlists.ActivationStatus) ActivationAttrs {
	return ActivationAttrs{
		ActivationID:           int(actRes.ActivationID),
		SiebelTicketID:         actRes.SiebelTicketID,
		Network:                string(actRes.Network),
		Comments:               actRes.Comments,
		NotificationRecipients: actRes.NotificationRecipients,
		ListID:                 actRes.ListID,
		Version:                int(actRes.Version),
		Status:                 status,
	}
}
