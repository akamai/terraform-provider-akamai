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

func TestBehavioralDDoSActionDataSource(t *testing.T) {
	t.Parallel()

	for name, tc := range behavioralDDoSActionDSTests(t) {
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

func behavioralDDoSActionDSTests(t *testing.T) map[string]struct {
	init  func(*appsec.Mock)
	steps []resource.TestStep
} {
	t.Helper()

	fixture := newBDEFixture()
	dsName := "data.akamai_appsec_behavioral_ddos_action.test"

	return map[string]struct {
		init  func(*appsec.Mock)
		steps []resource.TestStep
	}{
		"read action": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil).Times(3)
				m.On("GetBehavioralDDoSAction", mock.Anything, appsec.GetBehavioralDDoSActionRequest{
					ConfigID: 43253, Version: 7, PolicyID: "AAAA_81230", ProfileID: 1001,
				}).Return(&fixture.actionDetails, nil).Times(3)
				m.On("GetBehavioralDDoSProfile", mock.Anything, appsec.GetBehavioralDDoSProfileRequest{
					ConfigID: 43253, Version: 7, ProfileID: 1001,
				}).Return(&fixture.profileDetails, nil).Times(3)
			},
			steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_action.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dsName, "config_id", "43253"),
					resource.TestCheckResourceAttr(dsName, "security_policy_id", "AAAA_81230"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_profile_id", "1001"),
					resource.TestCheckResourceAttr(dsName, "action", "alert"),
					resource.TestCheckResourceAttr(dsName, "profile_name", "TestBDEProfile"),
					resource.TestCheckResourceAttr(dsName, "sensitivity", "MODERATE"),
					resource.TestCheckResourceAttr(dsName, "hostname_count", "1"),
				),
			}},
		},
		"error getting configuration": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(nil, fmt.Errorf("getting config failed"))
			},
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_action.tf"),
				ExpectError: regexp.MustCompile(`getting latest config version`),
			}},
		},
		"error getting action": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil)
				m.On("GetBehavioralDDoSAction", mock.Anything, appsec.GetBehavioralDDoSActionRequest{
					ConfigID: 43253, Version: 7, PolicyID: "AAAA_81230", ProfileID: 1001,
				}).Return(nil, fmt.Errorf("action read failed"))
			},
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_action.tf"),
				ExpectError: regexp.MustCompile(`calling 'GetBehavioralDDoSAction'`),
			}},
		},
	}
}
