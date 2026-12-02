package appsec

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/appsec"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/mock"
)

func TestBehavioralDDoSActionsDataSource(t *testing.T) {
	t.Parallel()

	for name, tc := range behavioralDDoSActionsDSTests(t) {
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

func behavioralDDoSActionsDSTests(t *testing.T) map[string]struct {
	init  func(*appsec.Mock)
	steps []resource.TestStep
} {
	t.Helper()

	fixture := newBDEFixture()
	dsName := "data.akamai_appsec_behavioral_ddos_actions.test"

	listActionsReq := appsec.ListBehavioralDDoSActionsRequest{
		ConfigID: 43253, Version: 7, PolicyID: "AAAA_81230",
	}
	listProfilesReq := appsec.ListBehavioralDDoSProfilesRequest{
		ConfigID: 43253, Version: 7,
	}

	used := false
	twoActionsResp := appsec.ListBehavioralDDoSActionsResponse{
		BehavioralDdosActions: []appsec.BehavioralDDoSActionDetails{
			fixture.actionDetails,
			{
				Action:        "deny",
				HostnameCount: 2,
				Name:          "TestBDEProfile2",
				ProfileID:     1002,
				Sensitivity:   "STRICT",
			},
		},
	}
	twoProfilesResp := appsec.ListBehavioralDDoSProfilesResponse{
		BehavioralDdosProfiles: []appsec.BehavioralDDoSProfileDetails{
			fixture.profileDetails,
			{
				ProfileID:   1002,
				Name:        "TestBDEProfile2",
				Sensitivity: "STRICT",
				Used:        &used,
				CreateDate:  "2026-02-01T00:00:00Z",
				CreatedBy:   "testuser",
				UpdateDate:  "2026-02-01T00:00:00Z",
				UpdatedBy:   "testuser",
			},
		},
	}
	emptyActionsResp := appsec.ListBehavioralDDoSActionsResponse{
		BehavioralDdosActions: []appsec.BehavioralDDoSActionDetails{},
	}

	return map[string]struct {
		init  func(*appsec.Mock)
		steps []resource.TestStep
	}{
		"list actions": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil).Times(3)
				m.On("ListBehavioralDDoSActions", mock.Anything, listActionsReq).
					Return(&twoActionsResp, nil).Times(3)
				m.On("ListBehavioralDDoSProfiles", mock.Anything, listProfilesReq).
					Return(&twoProfilesResp, nil).Times(3)
			},
			steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_actions.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dsName, "config_id", "43253"),
					resource.TestCheckResourceAttr(dsName, "security_policy_id", "AAAA_81230"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_actions.#", "2"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_actions.0.behavioral_ddos_profile_id", "1001"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_actions.0.action", "alert"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_actions.0.profile_name", "TestBDEProfile"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_actions.0.sensitivity", "MODERATE"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_actions.1.behavioral_ddos_profile_id", "1002"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_actions.1.action", "deny"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_actions.1.profile_name", "TestBDEProfile2"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_actions.1.sensitivity", "STRICT"),
				),
			}},
		},
		"list actions - empty": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil).Times(3)
				m.On("ListBehavioralDDoSActions", mock.Anything, listActionsReq).
					Return(&emptyActionsResp, nil).Times(3)
				m.On("ListBehavioralDDoSProfiles", mock.Anything, listProfilesReq).
					Return(&fixture.profilesListResp, nil).Times(3)
			},
			steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_actions.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dsName, "config_id", "43253"),
					resource.TestCheckResourceAttr(dsName, "security_policy_id", "AAAA_81230"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_actions.#", "0"),
				),
			}},
		},
		"error getting configuration": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(nil, fmt.Errorf("getting config failed"))
			},
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_actions.tf"),
				ExpectError: regexp.MustCompile(`getting latest config version`),
			}},
		},
		"error listing actions": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil)
				m.On("ListBehavioralDDoSActions", mock.Anything, listActionsReq).
					Return(nil, fmt.Errorf("listing actions failed"))
			},
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_actions.tf"),
				ExpectError: regexp.MustCompile(`listing behavioral DDoS actions`),
			}},
		},
	}
}
