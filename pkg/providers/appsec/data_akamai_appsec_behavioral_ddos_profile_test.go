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

func TestBehavioralDDoSProfileDataSource(t *testing.T) {
	t.Parallel()

	for name, tc := range behavioralDDoSProfileDSTests(t) {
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

func behavioralDDoSProfileDSTests(t *testing.T) map[string]struct {
	init  func(*appsec.Mock)
	steps []resource.TestStep
} {
	t.Helper()

	fixture := newBDEFixture()
	dsName := "data.akamai_appsec_behavioral_ddos_profile.test"

	getProfileReq := appsec.GetBehavioralDDoSProfileRequest{
		ConfigID: 43253, Version: 7, ProfileID: 1001,
	}

	return map[string]struct {
		init  func(*appsec.Mock)
		steps []resource.TestStep
	}{
		"read profile": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil).Times(3)
				m.On("GetBehavioralDDoSProfile", mock.Anything, getProfileReq).
					Return(&fixture.profileDetails, nil).Times(3)
			},
			steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_profile.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dsName, "config_id", "43253"),
					resource.TestCheckResourceAttr(dsName, "behavioral_ddos_profile_id", "1001"),
					resource.TestCheckResourceAttr(dsName, "name", "TestBDEProfile"),
					resource.TestCheckResourceAttr(dsName, "sensitivity", "MODERATE"),
					resource.TestCheckResourceAttr(dsName, "hostnames.#", "1"),
					resource.TestCheckResourceAttr(dsName, "hostnames.0", "example.com"),
					resource.TestCheckResourceAttr(dsName, "used", "false"),
					resource.TestCheckResourceAttr(dsName, "create_date", "2026-01-01T00:00:00Z"),
					resource.TestCheckResourceAttr(dsName, "created_by", "testuser"),
				),
			}},
		},
		"error getting configuration": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(nil, fmt.Errorf("getting config failed"))
			},
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_profile.tf"),
				ExpectError: regexp.MustCompile(`getting latest config version`),
			}},
		},
		"error getting profile": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil)
				m.On("GetBehavioralDDoSProfile", mock.Anything, getProfileReq).
					Return(nil, fmt.Errorf("profile read failed"))
			},
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestDSBehavioralDDoS/behavioral_ddos_profile.tf"),
				ExpectError: regexp.MustCompile(`reading behavioral DDoS profile`),
			}},
		},
	}
}
