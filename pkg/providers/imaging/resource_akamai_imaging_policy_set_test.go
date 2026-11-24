package imaging

import (
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/imaging"
	"github.com/akamai/terraform-provider-akamai/v12/internal/edgegrid"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/assert"
)

func TestResourceImagingPolicySet(t *testing.T) {
	t.Parallel()
	var (
		anError = errors.New("oops")

		expectPolicySetCreation = func(client *imaging.Mock, contractID, name, region, mediaType string, policySet *imaging.PolicySet, createError error) {
			client.On("CreatePolicySet", testutils.MockContext, imaging.CreatePolicySetRequest{
				ContractID: contractID,
				CreatePolicySet: imaging.CreatePolicySet{
					Name:   name,
					Region: imaging.Region(region),
					Type:   imaging.MediaType(mediaType),
				},
			}).Return(policySet, createError).Once()
		}

		expectPolicySetRead = func(client *imaging.Mock, contractID, policySetID string, policySet *imaging.PolicySet, getPolicyError error, times int) {
			client.On("GetPolicySet", testutils.MockContext, imaging.GetPolicySetRequest{
				PolicySetID: policySetID, ContractID: contractID,
			}).Return(policySet, getPolicyError).Times(times)
		}

		expectPolicySetUpdate = func(client *imaging.Mock, contractID, policySetID, name, region string, updatePolicySetError error) {
			client.On("UpdatePolicySet", testutils.MockContext, imaging.UpdatePolicySetRequest{
				PolicySetID: policySetID,
				ContractID:  contractID,
				UpdatePolicySet: imaging.UpdatePolicySet{
					Name:   name,
					Region: imaging.Region(region),
				},
			}).Return(nil, updatePolicySetError).Once()
		}
		expectPolicySetDelete = func(client *imaging.Mock, contractID, policySetID string, listPolicyResponse *imaging.ListPoliciesResponse, listPolicyError, deletePolicySetError error) {
			client.On("ListPolicies", testutils.MockContext, imaging.ListPoliciesRequest{
				Network:     imaging.PolicyNetworkProduction,
				ContractID:  contractID,
				PolicySetID: policySetID,
			}).Return(listPolicyResponse, listPolicyError).Once()

			if listPolicyError != nil {
				return
			}

			client.On("ListPolicies", testutils.MockContext, imaging.ListPoliciesRequest{
				Network:     imaging.PolicyNetworkStaging,
				ContractID:  contractID,
				PolicySetID: policySetID,
			}).Return(listPolicyResponse, listPolicyError).Once()

			client.On("DeletePolicySet", testutils.MockContext, imaging.DeletePolicySetRequest{
				PolicySetID: policySetID,
				ContractID:  contractID,
			}).Return(deletePolicySetError).Once()
		}
	)

	testDir := "testdata/TestResPolicySet"
	contractID, policySetID, policySetName, mediaType := "1-TEST", "testID", "test_policy_set", string(imaging.TypeImage)
	US, EMEA := "US", "EMEA"
	importStateID := fmt.Sprintf("%s:%s", policySetID, contractID)

	policySetWithEnvironments := &imaging.PolicySet{
		Name:   policySetName,
		ID:     policySetID,
		Region: imaging.Region(EMEA),
		Type:   mediaType,
		Environments: []imaging.PolicySetEnvironment{
			{
				WorkspaceName:   "workspace-1",
				EnvironmentName: "production",
				EnvironmentLink: "/delivery-manager/v1/workspaces/workspace-1/environments/production",
				Activations: []imaging.PolicySetEnvironmentActivation{
					{
						Network:        "AKAMAI_STAGING",
						ActivationID:   654321,
						ActivationLink: "/delivery-manager/v1/workspaces/workspace-1/activations/654321",
						WorkspaceName:  "workspace-1",
					},
					{
						Network:        "AKAMAI_PRODUCTION",
						ActivationID:   123456,
						ActivationLink: "/delivery-manager/v1/workspaces/workspace-1/activations/123456",
						WorkspaceName:  "workspace-1",
					},
				},
			},
			{WorkspaceName: "workspace-1", EnvironmentName: "staging", Activations: []imaging.PolicySetEnvironmentActivation{}},
			{
				WorkspaceName:   "workspace-2",
				EnvironmentName: "production",
				Activations:     []imaging.PolicySetEnvironmentActivation{{}},
			},
		},
	}
	environmentAttributes := test.AttributeBatch{
		"#":                              "3",
		"0.workspace_name":               "workspace-1",
		"0.environment_name":             "production",
		"0.activations.#":                "2",
		"0.activations.0.network":        "AKAMAI_STAGING",
		"0.activations.0.activation_id":  "654321",
		"0.activations.0.workspace_name": "workspace-1",
		"0.activations.1.network":        "AKAMAI_PRODUCTION",
		"0.activations.1.activation_id":  "123456",
		"0.activations.1.workspace_name": "workspace-1",
		"1.workspace_name":               "workspace-1",
		"1.environment_name":             "staging",
		"1.activations.#":                "0",
		"2.workspace_name":               "workspace-2",
		"2.environment_name":             "production",
		"2.activations.#":                "1",
		"2.activations.0.network":        "",
		"2.activations.0.activation_id":  "0",
		"2.activations.0.workspace_name": "",
	}
	environmentsChecker := test.NewStateChecker("akamai_imaging_policy_set.test_image_set").
		CheckEqualBatch("environments.", environmentAttributes)
	emptyEnvironmentsChecker := test.NewStateChecker("akamai_imaging_policy_set.test_image_set").
		CheckEqual("environments.#", "0").
		CheckMissing("environments.0.workspace_name").
		CheckMissing("environments.0.environment_name").
		CheckMissing("environments.0.activations.0.network").
		CheckMissing("environments.0.activations.0.activation_id").
		CheckMissing("environments.0.activations.0.workspace_name")

	tests := map[string]struct {
		init  func(*imaging.Mock)
		steps []resource.TestStep
	}{
		"ok create": {
			init: func(m *imaging.Mock) {
				createdPolicySet := &imaging.PolicySet{Name: policySetName, ID: policySetID, Region: imaging.Region(EMEA), Type: mediaType}

				// create
				expectPolicySetCreation(m, contractID, policySetName, EMEA, mediaType, createdPolicySet, nil)

				expectPolicySetRead(m, contractID, policySetID, createdPolicySet, nil, 2)

				// delete
				expectPolicySetDelete(m, contractID, policySetID, &imaging.ListPoliciesResponse{
					ItemKind: "POLICY",
					Items: []imaging.PolicyOutput{
						&imaging.PolicyOutputImage{ID: ".auto"},
					},
					TotalItems: 1,
				}, nil, nil)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureStringf(t, "%s/lifecycle/create.tf", testDir),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "id", "testID"),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "name", "test_policy_set"),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "region", string(imaging.RegionEMEA)),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "type", string(imaging.TypeImage)),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "contract_id", contractID),
						emptyEnvironmentsChecker.Build(),
					),
				},
			},
		},
		"ok create with ctr_ prefix in configuration": {
			init: func(m *imaging.Mock) {
				createdPolicySet := &imaging.PolicySet{Name: policySetName, ID: policySetID, Region: imaging.Region(EMEA), Type: mediaType}

				// create
				expectPolicySetCreation(m, contractID, policySetName, EMEA, mediaType, createdPolicySet, nil)

				// read
				expectPolicySetRead(m, contractID, policySetID, createdPolicySet, nil, 2)

				// delete
				expectPolicySetDelete(m, contractID, policySetID, &imaging.ListPoliciesResponse{
					ItemKind: "POLICY",
					Items: []imaging.PolicyOutput{
						&imaging.PolicyOutputImage{ID: ".auto"},
					},
					TotalItems: 1,
				}, nil, nil)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureStringf(t, "%s/suppress_contract_prefix/create.tf", testDir),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "id", "testID"),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "name", "test_policy_set"),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "region", string(imaging.RegionEMEA)),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "type", string(imaging.TypeImage)),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "contract_id", "ctr_"+contractID),
						emptyEnvironmentsChecker.Build(),
					),
				},
			},
		},
		"nok create": {
			init: func(m *imaging.Mock) {
				createdPolicySet := &imaging.PolicySet{Name: policySetName, ID: policySetID, Region: imaging.Region(EMEA), Type: mediaType}

				// create
				expectPolicySetCreation(m, contractID, policySetName, EMEA, mediaType, createdPolicySet, anError)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureStringf(t, "%s/lifecycle/create.tf", testDir),
					ExpectError: regexp.MustCompile(anError.Error()),
				},
			},
		},
		"nok get policy set post create": {
			init: func(m *imaging.Mock) {
				createdPolicySet := &imaging.PolicySet{Name: policySetName, ID: policySetID, Region: imaging.Region(EMEA), Type: mediaType}

				// create
				expectPolicySetCreation(m, contractID, policySetName, EMEA, mediaType, createdPolicySet, nil)

				// create -> read
				expectPolicySetRead(m, contractID, policySetID, nil, anError, 1)

				// delete
				expectPolicySetDelete(m, contractID, policySetID, &imaging.ListPoliciesResponse{
					ItemKind: "POLICY",
					Items: []imaging.PolicyOutput{
						&imaging.PolicyOutputImage{ID: ".auto"},
					},
					TotalItems: 1,
				}, nil, nil)
			},
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureStringf(t, "%s/lifecycle/create.tf", testDir),
					ExpectError: regexp.MustCompile(anError.Error()),
				},
			},
		},
		"ok create update": {
			init: func(m *imaging.Mock) {
				createdPolicySet := &imaging.PolicySet{Name: policySetName, ID: policySetID, Region: imaging.Region(EMEA), Type: mediaType}
				updatedPolicySet := &imaging.PolicySet{Name: policySetName, ID: policySetID, Region: imaging.Region(US), Type: mediaType}

				// create
				expectPolicySetCreation(m, contractID, policySetName, EMEA, mediaType, createdPolicySet, nil)

				// create -> read, test -> read, refresh
				expectPolicySetRead(m, contractID, policySetID, createdPolicySet, nil, 3)

				// update
				expectPolicySetUpdate(m, contractID, policySetID, policySetName, US, nil)

				// update -> read
				expectPolicySetRead(m, contractID, policySetID, updatedPolicySet, nil, 2)

				// delete
				expectPolicySetDelete(m, contractID, policySetID, &imaging.ListPoliciesResponse{
					ItemKind: "POLICY",
					Items: []imaging.PolicyOutput{
						&imaging.PolicyOutputImage{ID: ".auto"},
					},
					TotalItems: 1,
				}, nil, nil)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureStringf(t, "%s/lifecycle/create.tf", testDir),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "id", "testID"),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "name", "test_policy_set"),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "region", string(imaging.RegionEMEA)),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "type", string(imaging.TypeImage)),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "contract_id", contractID),
						emptyEnvironmentsChecker.Build(),
					),
				},
				{
					Config: testutils.LoadFixtureStringf(t, "%s/lifecycle/update_region_us.tf", testDir),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "id", "testID"),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "name", "test_policy_set"),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "region", string(imaging.RegionUS)),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "type", string(imaging.TypeImage)),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "contract_id", contractID),
						emptyEnvironmentsChecker.Build(),
					),
				},
			},
		},
		"ok create, update with removed prefix": {
			init: func(m *imaging.Mock) {
				createdPolicySet := &imaging.PolicySet{Name: policySetName, ID: policySetID, Region: imaging.Region(EMEA), Type: mediaType}
				//updatedPolicySet := &imaging.PolicySet{Name: policySetName, ID: policySetID, Region: imaging.Region(US), Type: mediaType}

				// create
				expectPolicySetCreation(m, contractID, policySetName, EMEA, mediaType, createdPolicySet, nil)

				// create -> read, test -> read, refresh
				expectPolicySetRead(m, contractID, policySetID, createdPolicySet, nil, 3)

				// read after diff suppress
				expectPolicySetRead(m, contractID, policySetID, createdPolicySet, nil, 1)

				// delete
				expectPolicySetDelete(m, contractID, policySetID, &imaging.ListPoliciesResponse{
					ItemKind: "POLICY",
					Items: []imaging.PolicyOutput{
						&imaging.PolicyOutputImage{ID: ".auto"},
					},
					TotalItems: 1,
				}, nil, nil)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureStringf(t, "%s/suppress_contract_prefix/create.tf", testDir),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "id", "testID"),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "name", "test_policy_set"),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "region", string(imaging.RegionEMEA)),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "type", string(imaging.TypeImage)),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "contract_id", "ctr_"+contractID),
						emptyEnvironmentsChecker.Build(),
					),
				},
				{
					Config: testutils.LoadFixtureStringf(t, "%s/suppress_contract_prefix/update.tf", testDir),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "id", "testID"),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "name", "test_policy_set"),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "region", string(imaging.RegionEMEA)),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "type", string(imaging.TypeImage)),
						resource.TestCheckResourceAttr("akamai_imaging_policy_set.test_image_set", "contract_id", "ctr_"+contractID),
						emptyEnvironmentsChecker.Build(),
					),
				},
			},
		},
		"test import": {
			init: func(m *imaging.Mock) {
				createdPolicySet := &imaging.PolicySet{Name: policySetName, ID: policySetID, Region: imaging.Region(EMEA), Type: mediaType}

				// create
				expectPolicySetCreation(m, contractID, policySetName, EMEA, mediaType, createdPolicySet, nil)

				expectPolicySetRead(m, contractID, policySetID, createdPolicySet, nil, 3)

				// delete
				expectPolicySetDelete(m, contractID, policySetID, &imaging.ListPoliciesResponse{
					ItemKind: "POLICY",
					Items: []imaging.PolicyOutput{
						&imaging.PolicyOutputImage{ID: ".auto"},
					},
					TotalItems: 1,
				}, nil, nil)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureStringf(t, "%s/lifecycle/create.tf", testDir),
					Check:  emptyEnvironmentsChecker.Build(),
				},
				{
					ImportState:       true,
					ImportStateId:     importStateID,
					ResourceName:      "akamai_imaging_policy_set.test_image_set",
					ImportStateVerify: true,
					ImportStateCheck: test.NewImportChecker().
						CheckEqual("environments.#", "0").
						CheckMissing("environments.0.workspace_name").
						CheckMissing("environments.0.environment_name").
						CheckMissing("environments.0.activations.0.network").
						CheckMissing("environments.0.activations.0.activation_id").
						CheckMissing("environments.0.activations.0.workspace_name").
						Build(),
				},
			},
		},
		"ok environments": {
			init: func(m *imaging.Mock) {
				// create
				expectPolicySetCreation(m, contractID, policySetName, EMEA, mediaType, policySetWithEnvironments, nil)

				// read
				expectPolicySetRead(m, contractID, policySetID, policySetWithEnvironments, nil, 2)

				// delete
				expectPolicySetDelete(m, contractID, policySetID, &imaging.ListPoliciesResponse{
					ItemKind: "POLICY",
					Items: []imaging.PolicyOutput{
						&imaging.PolicyOutputImage{ID: ".auto"},
					},
					TotalItems: 1,
				}, nil, nil)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResPolicySet/lifecycle/create.tf"),
					Check:  environmentsChecker.Build(),
				},
			},
		},
		"ok refresh environments": {
			init: func(m *imaging.Mock) {
				emptyPolicySet := &imaging.PolicySet{
					Name:         policySetName,
					ID:           policySetID,
					Region:       imaging.Region(EMEA),
					Type:         mediaType,
					Environments: []imaging.PolicySetEnvironment{},
				}

				// create
				expectPolicySetCreation(m, contractID, policySetName, EMEA, mediaType, policySetWithEnvironments, nil)

				// read
				expectPolicySetRead(m, contractID, policySetID, policySetWithEnvironments, nil, 2)

				// refresh and post-refresh plan
				expectPolicySetRead(m, contractID, policySetID, emptyPolicySet, nil, 2)

				// delete
				expectPolicySetDelete(m, contractID, policySetID, &imaging.ListPoliciesResponse{
					ItemKind: "POLICY",
					Items: []imaging.PolicyOutput{
						&imaging.PolicyOutputImage{ID: ".auto"},
					},
					TotalItems: 1,
				}, nil, nil)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResPolicySet/lifecycle/create.tf"),
					Check:  environmentsChecker.Build(),
				},
				{
					RefreshState: true,
					Check:        emptyEnvironmentsChecker.Build(),
				},
			},
		},
		"test import with environments": {
			init: func(m *imaging.Mock) {
				// import and plan refresh
				expectPolicySetRead(m, contractID, policySetID, policySetWithEnvironments, nil, 2)

				// delete
				expectPolicySetDelete(m, contractID, policySetID, &imaging.ListPoliciesResponse{
					ItemKind: "POLICY",
					Items: []imaging.PolicyOutput{
						&imaging.PolicyOutputImage{ID: ".auto"},
					},
					TotalItems: 1,
				}, nil, nil)
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResPolicySet/lifecycle/create.tf"),
					ImportState:        true,
					ImportStateId:      importStateID,
					ResourceName:       "akamai_imaging_policy_set.test_image_set",
					ImportStatePersist: true,
					ImportStateCheck: test.NewImportChecker().
						CheckEqual("id", policySetID).
						CheckEqual("contract_id", contractID).
						CheckEqual("name", policySetName).
						CheckEqual("region", EMEA).
						CheckEqual("type", mediaType).
						CheckEqualBatch("environments.", environmentAttributes).
						Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResPolicySet/lifecycle/create.tf"),
					PlanOnly: true,
				},
			},
		},
		"test import - invalid ID": {
			init: func(m *imaging.Mock) {
				createdPolicySet := &imaging.PolicySet{Name: policySetName, ID: policySetID, Region: imaging.Region(EMEA), Type: mediaType}

				// create
				expectPolicySetCreation(m, contractID, policySetName, EMEA, mediaType, createdPolicySet, nil)

				expectPolicySetRead(m, contractID, policySetID, createdPolicySet, nil, 2)

				// delete
				expectPolicySetDelete(m, contractID, policySetID, &imaging.ListPoliciesResponse{
					ItemKind: "POLICY",
					Items: []imaging.PolicyOutput{
						&imaging.PolicyOutputImage{ID: ".auto"},
					},
					TotalItems: 1,
				}, nil, nil)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureStringf(t, "%s/lifecycle/create.tf", testDir),
					Check:  emptyEnvironmentsChecker.Build(),
				},
				{
					ImportState:       true,
					ImportStateId:     "DevExpTest",
					ResourceName:      "akamai_imaging_policy_set.test_image_set",
					ImportStateVerify: true,
					ExpectError:       regexp.MustCompile("colon-separated list of policy set ID and contract ID has to be supplied in import: DevExpTest"),
				},
			},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := edgegrid.NewTestClient()
			test.init(client.Imaging)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testutils.NewTestProtoV6SDKProviderFactory(client, NewSubprovider()),
				Steps:                    test.steps,
			})
			client.Imaging.AssertExpectations(t)
		})
	}
}

func Test_filterRemainingPolicies(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		input          *imaging.ListPoliciesResponse
		expectedOutput int
	}{
		"just 1 image policy .auto remaining policy": {
			input: &imaging.ListPoliciesResponse{
				ItemKind: "POLICY",
				Items: []imaging.PolicyOutput{
					&imaging.PolicyOutputImage{ID: ".auto"},
				},
				TotalItems: 0,
			},
			expectedOutput: 0,
		},
		"just 1 video policy .auto remaining policy": {
			input: &imaging.ListPoliciesResponse{
				ItemKind: "POLICY",
				Items: []imaging.PolicyOutput{
					&imaging.PolicyOutputVideo{ID: ".auto"},
				},
				TotalItems: 0,
			},
			expectedOutput: 0,
		},
		"2 video policies, one of them .auto": {
			input: &imaging.ListPoliciesResponse{
				ItemKind: "POLICY",
				Items: []imaging.PolicyOutput{
					&imaging.PolicyOutputVideo{ID: ".auto"},
					&imaging.PolicyOutputVideo{ID: "not-auto"},
				},
				TotalItems: 0,
			},
			expectedOutput: 1,
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.expectedOutput, filterRemainingPolicies(test.input))
		})
	}

}
