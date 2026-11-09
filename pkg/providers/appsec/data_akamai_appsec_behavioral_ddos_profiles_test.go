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

func TestBehavioralDDoSProfilesDataSource(t *testing.T) {
	t.Parallel()

	for name, tc := range behavioralDDoSProfilesDSTests(t) {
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

func behavioralDDoSProfilesDSTests(t *testing.T) map[string]struct {
	init  func(*appsec.Mock)
	steps []resource.TestStep
} {
	t.Helper()

	fixture := newBDEFixture()
	dsName := "data.akamai_appsec_behavioral_ddos_profiles.test"

	listProfilesReq := appsec.ListBehavioralDDoSProfilesRequest{
		ConfigID: 43253, Version: 7,
	}

	used := false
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
	emptyProfilesResp := appsec.ListBehavioralDDoSProfilesResponse{
		BehavioralDdosProfiles: []appsec.BehavioralDDoSProfileDetails{},
	}

	return map[string]struct {
		init  func(*appsec.Mock)
		steps []resource.TestStep
	}{
		"list profiles": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil).Times(3)
				m.On("ListBehavioralDDoSProfiles", mock.Anything, listProfilesReq).
					Return(&twoProfilesResp, nil).Times(3)
			},
			steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_profiles.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dsName, "config_id", "43253"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_profiles.#", "2"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_profiles.0.behavioral_ddos_profile_id", "1001"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_profiles.0.name", "TestBDEProfile"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_profiles.0.sensitivity", "MODERATE"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_profiles.0.used", "false"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_profiles.1.behavioral_ddos_profile_id", "1002"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_profiles.1.name", "TestBDEProfile2"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_profiles.1.sensitivity", "STRICT"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_profiles.1.used", "false"),
				),
			}},
		},
		"list profiles - empty": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil).Times(3)
				m.On("ListBehavioralDDoSProfiles", mock.Anything, listProfilesReq).
					Return(&emptyProfilesResp, nil).Times(3)
			},
			steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_profiles.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dsName, "config_id", "43253"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_profiles.#", "0"),
				),
			}},
		},
		"error getting configuration": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(nil, fmt.Errorf("getting config failed"))
			},
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_profiles.tf"),
				ExpectError: regexp.MustCompile(`getting latest config version`),
			}},
		},
		"error listing profiles": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil)
				m.On("ListBehavioralDDoSProfiles", mock.Anything, listProfilesReq).
					Return(nil, fmt.Errorf("listing profiles failed"))
			},
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_profiles.tf"),
				ExpectError: regexp.MustCompile(`listing behavioral DDoS profiles`),
			}},
		},
	}
}
