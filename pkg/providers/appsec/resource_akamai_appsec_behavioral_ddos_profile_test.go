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

func TestBehavioralDDoSProfileResource(t *testing.T) {
	t.Parallel()

	for name, tc := range behavioralDDoSProfileResourceTests(t) {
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

func behavioralDDoSProfileResourceTests(t *testing.T) map[string]struct {
	init  func(*appsec.Mock)
	steps []resource.TestStep
} {
	t.Helper()

	fixture := newBDEFixture()
	resourceName := "akamai_appsec_behavioral_ddos_profile.test"

	expectedAttrs := test.AttributeBatch{
		"config_id":                  "43253",
		"behavioral_ddos_profile_id": "1001",
		"name":                       "TestBDEProfile",
		"sensitivity":                "MODERATE",
		"hostnames.#":                "1",
		"hostnames.0":                "example.com",
		"used":                       "false",
		"create_date":                "2026-01-01T00:00:00Z",
		"created_by":                 "testuser",
		"update_date":                "2026-01-01T00:00:00Z",
		"updated_by":                 "testuser",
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
				m.On("CreateBehavioralDDoSProfile", mock.Anything, mock.MatchedBy(func(req appsec.CreateBehavioralDDoSProfileRequest) bool {
					return req.ConfigID == 43253 && req.Version == 7 && req.Body.Name == "TestBDEProfile"
				})).Return(&fixture.profileDetails, nil).Once()
				// Read in Create + post-step refresh
				m.On("GetBehavioralDDoSProfile", mock.Anything, appsec.GetBehavioralDDoSProfileRequest{
					ConfigID: 43253, Version: 7, ProfileID: 1001,
				}).Return(&fixture.profileDetails, nil).Times(2)
				// Delete
				m.On("DeleteBehavioralDDoSProfile", mock.Anything, appsec.DeleteBehavioralDDoSProfileRequest{
					ConfigID: 43253, Version: 7, ProfileID: 1001,
				}).Return(nil).Once()
			},
			steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestResBehavioralDDoSProfile/behavioral_ddos_profile.tf"),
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
				m.On("CreateBehavioralDDoSProfile", mock.Anything, mock.MatchedBy(func(req appsec.CreateBehavioralDDoSProfileRequest) bool {
					return req.ConfigID == 43253 && req.Body.Sensitivity == "MODERATE"
				})).Return(&fixture.profileDetails, nil).Once()
				// Read in Create + post-step1 refresh + pre-step2 refresh
				m.On("GetBehavioralDDoSProfile", mock.Anything, appsec.GetBehavioralDDoSProfileRequest{
					ConfigID: 43253, Version: 7, ProfileID: 1001,
				}).Return(&fixture.profileDetails, nil).Times(3)
				// Step 2 — Update
				m.On("UpdateBehavioralDDoSProfile", mock.Anything, mock.MatchedBy(func(req appsec.UpdateBehavioralDDoSProfileRequest) bool {
					return req.ConfigID == 43253 && req.ProfileID == 1001 && req.Body.Sensitivity == "STRICT"
				})).Return(&fixture.profileDetailsUpdate, nil).Once()
				// Read in Update + post-step2 refresh
				m.On("GetBehavioralDDoSProfile", mock.Anything, appsec.GetBehavioralDDoSProfileRequest{
					ConfigID: 43253, Version: 7, ProfileID: 1001,
				}).Return(&fixture.profileDetailsUpdate, nil).Times(2)
				// Destroy
				m.On("DeleteBehavioralDDoSProfile", mock.Anything, appsec.DeleteBehavioralDDoSProfileRequest{
					ConfigID: 43253, Version: 7, ProfileID: 1001,
				}).Return(nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResBehavioralDDoSProfile/behavioral_ddos_profile.tf"),
					Check:  test.NewStateChecker(resourceName).CheckEqual("sensitivity", "MODERATE").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResBehavioralDDoSProfile/behavioral_ddos_profile_update.tf"),
					Check:  test.NewStateChecker(resourceName).CheckEqual("sensitivity", "STRICT").Build(),
				},
			},
		},
		"import state": {
			init: func(m *appsec.Mock) {
				m.On("GetConfiguration", mock.Anything, appsec.GetConfigurationRequest{ConfigID: 43253}).
					Return(&fixture.configResp, nil).Times(2)
				// Import triggers Read (getLatestConfigVersion — no GetConfigurationVersion)
				m.On("GetBehavioralDDoSProfile", mock.Anything, appsec.GetBehavioralDDoSProfileRequest{
					ConfigID: 43253, Version: 7, ProfileID: 1001,
				}).Return(&fixture.profileDetails, nil).Once()
				// Destroy (getModifiableConfigVersion — needs GetConfigurationVersion)
				m.On("GetConfigurationVersion", mock.Anything, appsec.GetConfigurationVersionRequest{ConfigID: 43253, Version: 7}).
					Return(nil, appsecError(400)).Once()
				m.On("DeleteBehavioralDDoSProfile", mock.Anything, appsec.DeleteBehavioralDDoSProfileRequest{
					ConfigID: 43253, Version: 7, ProfileID: 1001,
				}).Return(nil).Once()
			},
			steps: []resource.TestStep{{
				Config:             testutils.LoadFixtureString(t, "testdata/TestResBehavioralDDoSProfile/behavioral_ddos_profile.tf"),
				ResourceName:       resourceName,
				ImportState:        true,
				ImportStateId:      "43253:1001",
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
				m.On("CreateBehavioralDDoSProfile", mock.Anything, mock.MatchedBy(func(req appsec.CreateBehavioralDDoSProfileRequest) bool {
					return req.ConfigID == 43253
				})).Return(nil, fmt.Errorf("API error: internal server error")).Once()
			},
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResBehavioralDDoSProfile/behavioral_ddos_profile.tf"),
				ExpectError: regexp.MustCompile(`creating behavioral DDoS profile`),
			}},
		},
	}
}
