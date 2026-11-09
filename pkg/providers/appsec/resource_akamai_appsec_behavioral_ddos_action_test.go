package appsec

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/appsec"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/mock"
)

// bdeFixture holds all test data shared across behavioral DDoS test files.
type bdeFixture struct {
	configResp           appsec.GetConfigurationResponse
	actionDetails        appsec.BehavioralDDoSActionDetails
	actionDetailsUpdate  appsec.BehavioralDDoSActionDetails
	profileDetails       appsec.BehavioralDDoSProfileDetails
	profileDetailsUpdate appsec.BehavioralDDoSProfileDetails
	actionsListResp      appsec.ListBehavioralDDoSActionsResponse
	profilesListResp     appsec.ListBehavioralDDoSProfilesResponse
}

func newBDEFixture() bdeFixture {
	used := false
	profileDetails := appsec.BehavioralDDoSProfileDetails{
		ProfileID:   1001,
		Name:        "TestBDEProfile",
		Sensitivity: "MODERATE",
		Hostnames:   []string{"example.com"},
		Used:        &used,
		CreateDate:  "2026-01-01T00:00:00Z",
		CreatedBy:   "testuser",
		UpdateDate:  "2026-01-01T00:00:00Z",
		UpdatedBy:   "testuser",
	}
	profileDetailsUpdate := appsec.BehavioralDDoSProfileDetails{
		ProfileID:   1001,
		Name:        "TestBDEProfile",
		Sensitivity: "STRICT",
		Hostnames:   []string{"example.com"},
		Used:        &used,
		CreateDate:  "2026-01-01T00:00:00Z",
		CreatedBy:   "testuser",
		UpdateDate:  "2026-01-02T00:00:00Z",
		UpdatedBy:   "testuser",
	}
	actionDetails := appsec.BehavioralDDoSActionDetails{
		Action:        "alert",
		HostnameCount: 1,
		Name:          "TestBDEProfile",
		ProfileID:     1001,
		Sensitivity:   "MODERATE",
	}
	actionDetailsUpdate := appsec.BehavioralDDoSActionDetails{
		Action:        "deny",
		HostnameCount: 1,
		Name:          "TestBDEProfile",
		ProfileID:     1001,
		Sensitivity:   "MODERATE",
	}
	return bdeFixture{
		configResp: appsec.GetConfigurationResponse{
			ID:                43253,
			LatestVersion:     7,
			StagingVersion:    1,
			ProductionVersion: 1,
		},
		actionDetails:        actionDetails,
		actionDetailsUpdate:  actionDetailsUpdate,
		profileDetails:       profileDetails,
		profileDetailsUpdate: profileDetailsUpdate,
		actionsListResp: appsec.ListBehavioralDDoSActionsResponse{
			BehavioralDdosActions: []appsec.BehavioralDDoSActionDetails{actionDetails},
		},
		profilesListResp: appsec.ListBehavioralDDoSProfilesResponse{
			BehavioralDdosProfiles: []appsec.BehavioralDDoSProfileDetails{profileDetails},
		},
	}
}

func TestBehavioralDDoSActionResource(t *testing.T) {
	t.Parallel()

	for name, tc := range behavioralDDoSActionResourceTests(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := edgegrid.NewTestClient()
			if tc.init != nil {
				tc.init(client.APPSEC)
			}

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, NewSubprovider()),
				Steps:                    tc.steps,
			})

			client.APPSEC.AssertExpectations(t)
		})
	}
}

func behavioralDDoSActionResourceTests(t *testing.T) map[string]struct {
	init  func(*appsec.Mock)
	steps []resource.TestStep
} {
	t.Helper()

	fixture := newBDEFixture()
	resourceName := "akamai_appsec_behavioral_ddos_action.test"

	expectedAttrs := test.AttributeBatch{
		"config_id":                  "43253",
		"security_policy_id":         "AAAA_81230",
		"behavioral_ddos_profile_id": "1001",
		"action":                     "alert",
		"profile_name":               "TestBDEProfile",
		"sensitivity":                "MODERATE",
		"hostname_count":             "1",
	}

	return map[string]struct {
		init  func(*appsec.Mock)
		steps []resource.TestStep
	}{
		"create and destroy": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil).Times(3)
				m.On("GetConfigurationVersion", mock.Anything, appsec.GetConfigurationVersionRequest{ConfigID: 43253, Version: 7}).
					Return(nil, appsecError(400)).Times(2)
				// Create
				m.On("UpdateBehavioralDDoSAction", mock.Anything, mock.MatchedBy(func(req appsec.UpdateBehavioralDDoSActionRequest) bool {
					return req.ConfigID == 43253 && req.PolicyID == "AAAA_81230" && req.ProfileID == 1001 && req.Body.Action == "alert"
				})).Return(&fixture.actionDetails, nil).Once()
				// Read
				m.On("GetBehavioralDDoSAction", mock.Anything, appsec.GetBehavioralDDoSActionRequest{
					ConfigID: 43253, Version: 7, PolicyID: "AAAA_81230", ProfileID: 1001,
				}).Return(&fixture.actionDetails, nil).Once()
				m.On("GetBehavioralDDoSProfile", mock.Anything, appsec.GetBehavioralDDoSProfileRequest{
					ConfigID: 43253, Version: 7, ProfileID: 1001,
				}).Return(&fixture.profileDetails, nil).Once()
				// Delete
				m.On("UpdateBehavioralDDoSAction", mock.Anything, mock.MatchedBy(func(req appsec.UpdateBehavioralDDoSActionRequest) bool {
					return req.ConfigID == 43253 && req.PolicyID == "AAAA_81230" && req.ProfileID == 1001 && req.Body.Action == "none"
				})).Return(&appsec.BehavioralDDoSActionDetails{Action: "none"}, nil).Once()
			},
			steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestResBehavioralDDoSAction/behavioral_ddos_action.tf"),
				Check:  test.NewStateChecker(resourceName).CheckEqualBatch("", expectedAttrs).Build(),
			}},
		},
		"update": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil).Times(6)
				m.On("GetConfigurationVersion", mock.Anything, appsec.GetConfigurationVersionRequest{ConfigID: 43253, Version: 7}).
					Return(nil, appsecError(400)).Times(3)
				// Step 1 — Create
				m.On("UpdateBehavioralDDoSAction", mock.Anything, mock.MatchedBy(func(req appsec.UpdateBehavioralDDoSActionRequest) bool {
					return req.ConfigID == 43253 && req.Body.Action == "alert"
				})).Return(&fixture.actionDetails, nil).Once()
				// Step 1 — Read + Step 2 pre-plan refresh
				m.On("GetBehavioralDDoSAction", mock.Anything, appsec.GetBehavioralDDoSActionRequest{
					ConfigID: 43253, Version: 7, PolicyID: "AAAA_81230", ProfileID: 1001,
				}).Return(&fixture.actionDetails, nil).Times(2)
				m.On("GetBehavioralDDoSProfile", mock.Anything, appsec.GetBehavioralDDoSProfileRequest{
					ConfigID: 43253, Version: 7, ProfileID: 1001,
				}).Return(&fixture.profileDetails, nil).Times(3)
				// Step 2 — Update
				m.On("UpdateBehavioralDDoSAction", mock.Anything, mock.MatchedBy(func(req appsec.UpdateBehavioralDDoSActionRequest) bool {
					return req.ConfigID == 43253 && req.Body.Action == "deny"
				})).Return(&fixture.actionDetailsUpdate, nil).Once()
				// Step 2 — post-update Read
				m.On("GetBehavioralDDoSAction", mock.Anything, appsec.GetBehavioralDDoSActionRequest{
					ConfigID: 43253, Version: 7, PolicyID: "AAAA_81230", ProfileID: 1001,
				}).Return(&fixture.actionDetailsUpdate, nil).Once()
				// Destroy
				m.On("UpdateBehavioralDDoSAction", mock.Anything, mock.MatchedBy(func(req appsec.UpdateBehavioralDDoSActionRequest) bool {
					return req.ConfigID == 43253 && req.Body.Action == "none"
				})).Return(&appsec.BehavioralDDoSActionDetails{Action: "none"}, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResBehavioralDDoSAction/behavioral_ddos_action.tf"),
					Check:  test.NewStateChecker(resourceName).CheckEqual("action", "alert").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResBehavioralDDoSAction/behavioral_ddos_action_update.tf"),
					Check:  test.NewStateChecker(resourceName).CheckEqual("action", "deny").Build(),
				},
			},
		},
		"import state": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil).Times(2)
				// Import triggers Read (getLatestConfigVersion — no GetConfigurationVersion)
				m.On("GetBehavioralDDoSAction", mock.Anything, appsec.GetBehavioralDDoSActionRequest{
					ConfigID: 43253, Version: 7, PolicyID: "AAAA_81230", ProfileID: 1001,
				}).Return(&fixture.actionDetails, nil).Once()
				m.On("GetBehavioralDDoSProfile", mock.Anything, appsec.GetBehavioralDDoSProfileRequest{
					ConfigID: 43253, Version: 7, ProfileID: 1001,
				}).Return(&fixture.profileDetails, nil).Once()
				// Destroy (getModifiableConfigVersion — needs GetConfigurationVersion)
				m.On("GetConfigurationVersion", mock.Anything, appsec.GetConfigurationVersionRequest{ConfigID: 43253, Version: 7}).
					Return(nil, appsecError(400)).Once()
				m.On("UpdateBehavioralDDoSAction", mock.Anything, mock.MatchedBy(func(req appsec.UpdateBehavioralDDoSActionRequest) bool {
					return req.ConfigID == 43253 && req.Body.Action == "none"
				})).Return(&appsec.BehavioralDDoSActionDetails{Action: "none"}, nil).Once()
			},
			steps: []resource.TestStep{{
				Config:             testutils.LoadFixtureString(t, "testdata/TestResBehavioralDDoSAction/behavioral_ddos_action.tf"),
				ResourceName:       resourceName,
				ImportState:        true,
				ImportStateId:      "43253:AAAA_81230:1001",
				ImportStateCheck:   newImportCheckerWithBatch(expectedAttrs).Build(),
				ImportStatePersist: true,
			}},
		},
		"error on create": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil).Once()
				m.On("GetConfigurationVersion", mock.Anything, appsec.GetConfigurationVersionRequest{ConfigID: 43253, Version: 7}).
					Return(nil, appsecError(400)).Once()
				m.On("UpdateBehavioralDDoSAction", mock.Anything, mock.MatchedBy(func(req appsec.UpdateBehavioralDDoSActionRequest) bool {
					return req.ConfigID == 43253 && req.Body.Action == "alert"
				})).Return(nil, fmt.Errorf("API error: internal server error")).Once()
			},
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResBehavioralDDoSAction/behavioral_ddos_action.tf"),
				ExpectError: regexp.MustCompile(`creating behavioral DDoS action`),
			}},
		},
	}
}
