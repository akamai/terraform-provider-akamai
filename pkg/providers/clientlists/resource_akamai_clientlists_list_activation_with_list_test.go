package clientlists

import (
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/clientlists"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// TestResourceClientListActivationWithList tests akamai_clientlist_activation with a version referenced
// from akamai_clientlist_list. When the list marked the version as unknown during planning even though
// it did not change during apply (e.g., because the item's expiration_date differed from the API value
// only in format), changes to activation parameters caused a 'Provider produced inconsistent final plan' error.
func TestResourceClientListActivationWithList(t *testing.T) {
	t.Parallel()

	const (
		activationName = "akamai_clientlist_activation.test_activation"
		listID         = "1_AB"
		activationID   = 33
		deactivationID = 34
	)

	listContent := clientlists.ListContent{
		ListID:     listID,
		Name:       "List Name",
		Type:       clientlists.IP,
		Version:    1,
		ItemsCount: 1,
	}
	// The API returns expiration_date in zero UTC offset format, while the configuration uses UTC designator format
	apiItems := []clientlists.ListItemContent{
		{Value: "1.1.1.1", ExpirationDate: "2028-09-06T15:58:39.225+00:00"},
	}

	activationParams := clientlists.ActivationParams{
		Action:                 clientlists.Activate,
		Network:                clientlists.Staging,
		Comments:               "Activation Comments",
		NotificationRecipients: []string{"user@example.com"},
		SiebelTicketID:         "ABC-12345",
	}

	deactivationParams := activationParams
	deactivationParams.Action = clientlists.Deactivate

	tests := map[string]clientListTestCase{
		"list item expiration_date differs from API value only in format, activation params updated - version known in plan, no inconsistent final plan": {
			init: func(m *clientlists.Mock) {
				// The configured expiration_date is sent to the API in the configured format
				m.On("CreateClientList", testutils.MockContext, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Type:       clientlists.IP,
					ContractID: "12_ABC",
					GroupID:    12,
					Tags:       []string{},
					Items: []clientlists.ListItemPayload{
						{Value: "1.1.1.1", ExpirationDate: "2028-09-06T15:58:39.225Z", Tags: []string{}},
					},
				}).Return(&clientlists.CreateClientListResponse{
					ListContent: listContent,
					ContractID:  "12_ABC",
					GroupID:     12,
					Items:       apiItems,
				}, nil).Once()
				m.On("GetClientList", testutils.MockContext, clientlists.GetClientListRequest{ListID: listID, IncludeItems: true}).Return(&clientlists.GetClientListResponse{
					ListContent: listContent,
					ContractID:  "12_ABC",
					GroupID:     12,
					Items:       apiItems,
				}, nil).Times(4)
				m.On("GetClientList", testutils.MockContext, clientlists.GetClientListRequest{ListID: listID, IncludeItems: false}).Return(&clientlists.GetClientListResponse{
					ListContent: listContent,
				}, nil).Times(5)

				m.On("CreateActivation", testutils.MockContext, clientlists.CreateActivationRequest{ListID: listID, ActivationParams: activationParams}).
					Return(&clientlists.CreateActivationResponse{ActivationID: activationID, ListID: listID, Version: 1, ActivationStatus: clientlists.PendingActivation}, nil).Once()
				m.On("GetActivation", testutils.MockContext, clientlists.GetActivationRequest{ActivationID: activationID}).Return(&clientlists.GetActivationResponse{
					ActivationID:     activationID,
					ListID:           listID,
					Version:          1,
					ActivationParams: activationParams,
					ActivationStatus: clientlists.Active,
				}, nil).Times(5)

				// The activation params update is suppressed, so the deactivation is sent with the params from the state
				m.On("CreateDeactivation", testutils.MockContext, clientlists.CreateDeactivationRequest{
					ListID:           listID,
					ActivationParams: deactivationParams,
				}).
					Return(&clientlists.CreateDeactivationResponse{ActivationID: deactivationID, ListID: listID, Version: 1, ActivationStatus: clientlists.PendingDeactivation}, nil).Once()
				m.On("GetActivation", testutils.MockContext, clientlists.GetActivationRequest{ActivationID: deactivationID}).Return(&clientlists.GetActivationResponse{
					ActivationID:     deactivationID,
					ListID:           listID,
					Version:          1,
					ActivationStatus: clientlists.Deactivated,
				}, nil).Once()
				m.On("DeleteClientList", testutils.MockContext, clientlists.DeleteClientListRequest{ListID: listID}).Return(nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString("testData/TestResActivationWithList/expiration_date_utc_designator.tf"),
				},
				{
					Config: loadFixtureString("testData/TestResActivationWithList/expiration_date_utc_designator_params_updated.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue(activationName, tfjsonpath.New("version"), knownvalue.Int64Exact(1)),
					}},
				},
			},
		},
	}

	runClientListSDKTestCases(t, tests)
}
