package eaa

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/eaa"
	"github.com/akamai/terraform-provider-akamai/v11/internal/edgegrid"
	tst "github.com/akamai/terraform-provider-akamai/v11/internal/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/ptr"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// newConnectorResponse returns a connector the way the API returns it right after creation: package aws, state
// created, the default network, and none of the details the connector reports once its VM checks in.
func newConnectorResponse(uuidURL, name string) *eaa.Connector {
	return &eaa.Connector{
		UUIDURL:          uuidURL,
		UUID:             "uuid-" + uuidURL,
		Name:             name,
		Package:          3,
		State:            1,
		Status:           1,
		AgentType:        1,
		DownloadURL:      ptr.To("https://downloads.example.com/" + uuidURL + ".ova"),
		AdvancedSettings: eaa.ConnAdvancedSettings{NetworkInfo: []string{defaultNetworkInfo}},
	}
}

// withConnectorDetails adds the details a connector reports once its VM has checked in.
func withConnectorDetails(c *eaa.Connector, state int64) *eaa.Connector {
	c.State = state
	c.Reach = 1
	c.OSVersion = ptr.To("Ubuntu 22.04")
	c.PublicIP = ptr.To("203.0.113.10")
	c.PrivateIP = ptr.To("10.0.0.10")
	c.Region = ptr.To("us-east-1")
	c.DownloadURL = nil
	return c
}

// newCreateConnectorBody returns the create request body the resource sends for a configuration without optional
// attributes.
func newCreateConnectorBody(name string) eaa.CreateConnectorBody {
	return eaa.CreateConnectorBody{
		Name:             name,
		Status:           1,
		AdvancedSettings: eaa.ConnAdvancedSettings{NetworkInfo: []string{defaultNetworkInfo}},
		AuthService:      true,
		DataService:      true,
		Package:          3,
	}
}

// newUpdateConnectorBody returns the update request body the resource sends for conn-uuid-1 configured without
// optional attributes.
func newUpdateConnectorBody(name string) eaa.UpdateConnectorBody {
	return eaa.UpdateConnectorBody{
		Name:             name,
		AdvancedSettings: eaa.ConnAdvancedSettings{NetworkInfo: []string{defaultNetworkInfo}},
		Package:          3,
		UUIDURL:          "conn-uuid-1",
	}
}

// checkConnector checks every attribute of a connector built by newConnectorResponse and configured without
// optional attributes.
func checkConnector(contractID, uuidURL, name string) test.StateChecker {
	return test.NewStateChecker("akamai_eaa_connector.test").
		CheckEqual("contract_id", contractID).
		CheckEqual("name", name).
		CheckMissing("description").
		CheckEqual("debug_channel_permitted", "false").
		CheckEqual("package", "aws").
		CheckEqual("approve", "false").
		CheckEqual("state", "created").
		CheckEqual("uuid_url", uuidURL).
		CheckEqual("type", "1").
		CheckEqual("reach", "0").
		CheckMissing("os_version").
		CheckMissing("public_ip").
		CheckMissing("private_ip").
		CheckMissing("region").
		CheckEqual("download_url", "https://downloads.example.com/"+uuidURL+".ova").
		CheckEqual("advanced_settings.#", "0")
}

// checkConnectorDetails adapts checkConnector to a connector built with withConnectorDetails.
func checkConnectorDetails(c test.StateChecker, state string) test.StateChecker {
	return c.
		CheckEqual("state", state).
		CheckEqual("reach", "1").
		CheckEqual("os_version", "Ubuntu 22.04").
		CheckEqual("public_ip", "203.0.113.10").
		CheckEqual("private_ip", "10.0.0.10").
		CheckEqual("region", "us-east-1").
		CheckMissing("download_url")
}

// checkConnectorImport checks every attribute of an imported connector built by newConnectorResponse.
func checkConnectorImport(contractID, uuidURL, name string) test.ImportChecker {
	return test.NewImportChecker().
		CheckEqual("contract_id", contractID).
		CheckEqual("name", name).
		CheckMissing("description").
		CheckEqual("debug_channel_permitted", "false").
		CheckEqual("package", "aws").
		CheckEqual("approve", "false").
		CheckEqual("state", "created").
		CheckEqual("uuid_url", uuidURL).
		CheckEqual("type", "1").
		CheckEqual("reach", "0").
		CheckMissing("os_version").
		CheckMissing("public_ip").
		CheckMissing("private_ip").
		CheckMissing("region").
		CheckEqual("download_url", "https://downloads.example.com/"+uuidURL+".ova").
		CheckEqual("advanced_settings.#", "0")
}

func mockCreateConnector(m *eaa.Mock, contractID string, body eaa.CreateConnectorBody, response *eaa.Connector, err error) *mock.Call {
	return m.On("CreateConnector", testutils.MockContext, eaa.CreateConnectorRequest{
		ContractID: contractID,
		Body:       body,
	}).Return(response, err)
}

func mockGetConnector(m *eaa.Mock, uuidURL, contractID string, response *eaa.Connector, err error) *mock.Call {
	return m.On("GetConnector", testutils.MockContext, eaa.GetConnectorRequest{
		ConnectorUUIDURL: uuidURL,
		ContractID:       contractID,
	}).Return(response, err)
}

func mockUpdateConnector(m *eaa.Mock, uuidURL, contractID string, body eaa.UpdateConnectorBody, response *eaa.Connector, err error) *mock.Call {
	return m.On("UpdateConnector", testutils.MockContext, eaa.UpdateConnectorRequest{
		ConnectorUUIDURL: uuidURL,
		ContractID:       contractID,
		Body:             body,
	}).Return(response, err)
}

func mockApproveConnector(m *eaa.Mock, uuidURL, contractID string, err error) *mock.Call {
	var response *eaa.ApproveConnectorResponse
	if err == nil {
		response = &eaa.ApproveConnectorResponse{Message: "Connector approved"}
	}
	return m.On("ApproveConnector", testutils.MockContext, eaa.ApproveConnectorRequest{
		ConnectorUUIDURL: uuidURL,
		ContractID:       contractID,
	}).Return(response, err)
}

func mockDeleteConnector(m *eaa.Mock, uuidURL, contractID string, err error) *mock.Call {
	return m.On("DeleteConnector", testutils.MockContext, eaa.DeleteConnectorRequest{
		ConnectorUUIDURL: uuidURL,
		ContractID:       contractID,
	}).Return(err)
}

// mockSettingUpdate mocks a connector created from create_minimal.tf, updated in place with body in the second step
// and settled in a plan-only third step. The API returns after once the update is sent.
func mockSettingUpdate(m *eaa.Mock, contractID string, body eaa.UpdateConnectorBody, after *eaa.Connector) {
	before := newConnectorResponse("conn-uuid-1", "connector-1")
	// create
	mockCreateConnector(m, contractID, newCreateConnectorBody("connector-1"), before, nil).Once()
	// read: create's final read, the refresh after apply and the second step's first refresh
	mockGetConnector(m, "conn-uuid-1", contractID, before, nil).Times(3)
	// update
	mockUpdateConnector(m, "conn-uuid-1", contractID, body, after, nil).Once()
	// read: update's final read, the refresh after apply and the plan-only step
	mockGetConnector(m, "conn-uuid-1", contractID, after, nil).Times(3)
	// delete
	mockDeleteConnector(m, "conn-uuid-1", contractID, nil).Once()
}

// connectorAPIError returns an error shaped like the ones the eaa SDK returns for a failed API call.
func connectorAPIError(sentinel error, status int, title, detail string) error {
	return fmt.Errorf("%w: %w", sentinel, &eaa.Error{StatusCode: status, Title: title, Detail: detail})
}

func TestResConnector(t *testing.T) {
	t.Parallel()

	const (
		testContractID  = "C-0N7RAC7"
		resourceAddress = "akamai_eaa_connector.test"
	)

	tests := map[string]struct {
		init  func(*eaa.Mock)
		steps []resource.TestStep
	}{
		"create - minimal config sends the defaults": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
			},
		},
		"create - full config with connector details": {
			init: func(m *eaa.Mock) {
				body := newCreateConnectorBody("connector-1")
				body.Description = ptr.To("Primary connector")
				body.DebugChannelPermitted = true
				body.AdvancedSettings.NetworkInfo = []string{"10.0.0.0/16", "192.168.0.0/24"}
				c := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-1"), 6)
				c.Description = ptr.To("Primary connector")
				c.DebugChannelPermitted = true
				c.AdvancedSettings.NetworkInfo = []string{"10.0.0.0/16", "192.168.0.0/24"}
				// create
				mockCreateConnector(m, testContractID, body, c, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_full.tf"),
					Check: checkConnectorDetails(checkConnector(testContractID, "conn-uuid-1", "connector-1"), "enrolled").
						CheckEqual("description", "Primary connector").
						CheckEqual("debug_channel_permitted", "true").
						CheckEqual("advanced_settings.#", "1").
						CheckEqual("advanced_settings.0.network_info.#", "2").
						CheckEqual("advanced_settings.0.network_info.0", "10.0.0.0/16").
						CheckEqual("advanced_settings.0.network_info.1", "192.168.0.0/24").
						Build(),
				},
			},
		},
		"create - approve in created state approves the connector": {
			init: func(m *eaa.Mock) {
				created := newConnectorResponse("conn-uuid-1", "connector-1")
				approved := newConnectorResponse("conn-uuid-1", "connector-1")
				approved.State = 4
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), created, nil).Once()
				// read: create's first read
				mockGetConnector(m, "conn-uuid-1", testContractID, created, nil).Once()
				// approve
				mockApproveConnector(m, "conn-uuid-1", testContractID, nil).Once()
				// read: the read after approval and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, approved, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").
						CheckEqual("approve", "true").
						CheckEqual("state", "verified").
						Build(),
				},
			},
		},
		"create - approve while the image is still building does nothing yet": {
			init: func(m *eaa.Mock) {
				building := newConnectorResponse("conn-uuid-1", "connector-1")
				building.State = 0
				building.DownloadURL = nil
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), building, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, building, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").
						CheckEqual("approve", "true").
						CheckEqual("state", "not_created").
						CheckMissing("download_url").
						Build(),
				},
			},
		},
		"create - package unknown at plan is resolved at apply": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/unknown_package.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectUnknownValue(resourceAddress, tfjsonpath.New("package")),
						},
					},
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
			},
		},
		"update - settings are updated in place and package is sent": {
			init: func(m *eaa.Mock) {
				before := newConnectorResponse("conn-uuid-1", "connector-1")
				after := newConnectorResponse("conn-uuid-1", "connector-2")
				after.Description = ptr.To("Updated connector")
				after.DebugChannelPermitted = true
				after.AdvancedSettings.NetworkInfo = []string{"10.1.0.0/16"}
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, before, nil).Times(3)
				// update
				mockUpdateConnector(m, "conn-uuid-1", testContractID, eaa.UpdateConnectorBody{
					Name:                  "connector-2",
					Description:           ptr.To("Updated connector"),
					AdvancedSettings:      eaa.ConnAdvancedSettings{NetworkInfo: []string{"10.1.0.0/16"}},
					DebugChannelPermitted: true,
					Package:               3,
					UUIDURL:               "conn-uuid-1",
				}, after, nil).Once()
				// read: update's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, after, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/update.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
							// Attributes that never change keep their values in the plan.
							plancheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("uuid_url"), knownvalue.StringExact("conn-uuid-1")),
							plancheck.ExpectKnownValue(resourceAddress, tfjsonpath.New("type"), knownvalue.Int64Exact(1)),
						},
					},
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-2").
						CheckEqual("description", "Updated connector").
						CheckEqual("debug_channel_permitted", "true").
						CheckEqual("advanced_settings.#", "1").
						CheckEqual("advanced_settings.0.network_info.#", "1").
						CheckEqual("advanced_settings.0.network_info.0", "10.1.0.0/16").
						Build(),
				},
			},
		},
		"update - removing optional settings sends the defaults": {
			init: func(m *eaa.Mock) {
				body := newCreateConnectorBody("connector-1")
				body.Description = ptr.To("Primary connector")
				body.DebugChannelPermitted = true
				body.AdvancedSettings.NetworkInfo = []string{"10.0.0.0/16", "192.168.0.0/24"}
				before := newConnectorResponse("conn-uuid-1", "connector-1")
				before.Description = ptr.To("Primary connector")
				before.DebugChannelPermitted = true
				before.AdvancedSettings.NetworkInfo = []string{"10.0.0.0/16", "192.168.0.0/24"}
				after := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, body, before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, before, nil).Times(3)
				// update: no description, debug channel off, default network
				mockUpdateConnector(m, "conn-uuid-1", testContractID, eaa.UpdateConnectorBody{
					Name:             "connector-1",
					AdvancedSettings: eaa.ConnAdvancedSettings{NetworkInfo: []string{defaultNetworkInfo}},
					Package:          3,
					UUIDURL:          "conn-uuid-1",
				}, after, nil).Once()
				// read: update's final read, the refresh after apply and the plan-only step
				mockGetConnector(m, "conn-uuid-1", testContractID, after, nil).Times(3)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_full.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					PlanOnly: true,
				},
			},
		},
		"update - approval due after the connector checks in": {
			init: func(m *eaa.Mock) {
				building := newConnectorResponse("conn-uuid-1", "connector-1")
				building.State = 0
				checkedIn := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-1"), 3)
				approved := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-1"), 4)
				// create: the image is still building, so there is nothing to approve yet
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), building, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, building, nil).Times(2)
				// read: the second step's first refresh and update's read find the connector waiting for approval
				mockGetConnector(m, "conn-uuid-1", testContractID, checkedIn, nil).Times(2)
				// update: only the approval, no settings change
				mockApproveConnector(m, "conn-uuid-1", testContractID, nil).Once()
				// read: the read after approval, the refresh after apply and the plan-only step
				mockGetConnector(m, "conn-uuid-1", testContractID, approved, nil).Times(3)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").
						CheckEqual("approve", "true").
						CheckEqual("state", "not_created").
						Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
							plancheck.ExpectUnknownValue(resourceAddress, tfjsonpath.New("state")),
						},
					},
					Check: checkConnectorDetails(checkConnector(testContractID, "conn-uuid-1", "connector-1"), "verified").
						CheckEqual("approve", "true").
						Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					PlanOnly: true,
				},
			},
		},
		"update - approval due when reach changes during apply": {
			init: func(m *eaa.Mock) {
				building := newConnectorResponse("conn-uuid-1", "connector-1")
				building.State = 0
				waiting := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-1"), 3)
				waiting.Reach = 0
				// Reach and the public IP change between the plan and the read after approval. The plan has no
				// configuration change, so without ModifyPlan these would be planned at their prior values and the
				// apply would fail with "Provider produced inconsistent result".
				approved := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-1"), 4)
				approved.PublicIP = ptr.To("203.0.113.20")
				// create: the image is still building, so there is nothing to approve yet
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), building, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, building, nil).Times(2)
				// read: the second step's first refresh and update's read
				mockGetConnector(m, "conn-uuid-1", testContractID, waiting, nil).Times(2)
				// update: only the approval
				mockApproveConnector(m, "conn-uuid-1", testContractID, nil).Once()
				// read: the read after approval and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, approved, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
							plancheck.ExpectUnknownValue(resourceAddress, tfjsonpath.New("reach")),
							plancheck.ExpectUnknownValue(resourceAddress, tfjsonpath.New("public_ip")),
						},
					},
					Check: checkConnectorDetails(checkConnector(testContractID, "conn-uuid-1", "connector-1"), "verified").
						CheckEqual("approve", "true").
						CheckEqual("public_ip", "203.0.113.20").
						Build(),
				},
			},
		},
		"update - approval toggled on for a connector in created state": {
			init: func(m *eaa.Mock) {
				created := newConnectorResponse("conn-uuid-1", "connector-1")
				approved := newConnectorResponse("conn-uuid-1", "connector-1")
				approved.State = 4
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), created, nil).Once()
				// read: create's final read, the refresh after apply, the second step's first refresh and update's read
				mockGetConnector(m, "conn-uuid-1", testContractID, created, nil).Times(4)
				// update: approve changed from false to true; no settings change
				mockApproveConnector(m, "conn-uuid-1", testContractID, nil).Once()
				// read: the read after approval and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, approved, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").
						CheckEqual("approve", "true").
						CheckEqual("state", "verified").
						Build(),
				},
			},
		},
		"update - approve on an enrolled connector is a no-op": {
			init: func(m *eaa.Mock) {
				enrolled := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-1"), 6)
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), enrolled, nil).Once()
				// read: create's final read, the refresh after apply and the plan-only step
				mockGetConnector(m, "conn-uuid-1", testContractID, enrolled, nil).Times(3)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					Check: checkConnectorDetails(checkConnector(testContractID, "conn-uuid-1", "connector-1"), "enrolled").
						CheckEqual("approve", "true").
						Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					PlanOnly: true,
				},
			},
		},
		"update - approve unknown at plan is resolved at apply": {
			init: func(m *eaa.Mock) {
				checkedIn := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-1"), 3)
				approved := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-1"), 4)
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), checkedIn, nil).Once()
				// read: create's final read, the refresh after apply, the second step's first refresh and update's read
				mockGetConnector(m, "conn-uuid-1", testContractID, checkedIn, nil).Times(4)
				// update: approve becomes true during apply
				mockApproveConnector(m, "conn-uuid-1", testContractID, nil).Once()
				// read: the read after approval and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, approved, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnectorDetails(checkConnector(testContractID, "conn-uuid-1", "connector-1"), "not_verified").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/approve_unknown.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectUnknownValue(resourceAddress, tfjsonpath.New("approve")),
						},
					},
					Check: checkConnectorDetails(checkConnector(testContractID, "conn-uuid-1", "connector-1"), "verified").
						CheckEqual("approve", "true").
						Build(),
				},
			},
		},
		"update - only name changed": {
			init: func(m *eaa.Mock) {
				mockSettingUpdate(m, testContractID, newUpdateConnectorBody("connector-2"), newConnectorResponse("conn-uuid-1", "connector-2"))
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/update_name.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-2").Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResConnector/update_name.tf"),
					PlanOnly: true,
				},
			},
		},
		"update - only description changed": {
			init: func(m *eaa.Mock) {
				body := newUpdateConnectorBody("connector-1")
				body.Description = ptr.To("Updated connector")
				after := newConnectorResponse("conn-uuid-1", "connector-1")
				after.Description = ptr.To("Updated connector")
				mockSettingUpdate(m, testContractID, body, after)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/update_description.tf"),
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").
						CheckEqual("description", "Updated connector").
						Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResConnector/update_description.tf"),
					PlanOnly: true,
				},
			},
		},
		"update - only debug_channel_permitted changed": {
			init: func(m *eaa.Mock) {
				body := newUpdateConnectorBody("connector-1")
				body.DebugChannelPermitted = true
				after := newConnectorResponse("conn-uuid-1", "connector-1")
				after.DebugChannelPermitted = true
				mockSettingUpdate(m, testContractID, body, after)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/update_debug_channel.tf"),
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").
						CheckEqual("debug_channel_permitted", "true").
						Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResConnector/update_debug_channel.tf"),
					PlanOnly: true,
				},
			},
		},
		"update - only network_info changed": {
			init: func(m *eaa.Mock) {
				body := newUpdateConnectorBody("connector-1")
				body.AdvancedSettings.NetworkInfo = []string{"10.1.0.0/16"}
				after := newConnectorResponse("conn-uuid-1", "connector-1")
				after.AdvancedSettings.NetworkInfo = []string{"10.1.0.0/16"}
				mockSettingUpdate(m, testContractID, body, after)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/update_network_info.tf"),
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").
						CheckEqual("advanced_settings.#", "1").
						CheckEqual("advanced_settings.0.network_info.#", "1").
						CheckEqual("advanced_settings.0.network_info.0", "10.1.0.0/16").
						Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResConnector/update_network_info.tf"),
					PlanOnly: true,
				},
			},
		},
		"update - settings change and pending approval in one apply": {
			init: func(m *eaa.Mock) {
				body := newUpdateConnectorBody("connector-2")
				body.Description = ptr.To("Updated connector")
				body.DebugChannelPermitted = true
				body.AdvancedSettings.NetworkInfo = []string{"10.1.0.0/16"}
				waiting := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-1"), 3)
				updated := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-2"), 3)
				updated.Description = ptr.To("Updated connector")
				updated.DebugChannelPermitted = true
				updated.AdvancedSettings.NetworkInfo = []string{"10.1.0.0/16"}
				approved := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-2"), 4)
				approved.Description = ptr.To("Updated connector")
				approved.DebugChannelPermitted = true
				approved.AdvancedSettings.NetworkInfo = []string{"10.1.0.0/16"}
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), waiting, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, waiting, nil).Times(3)
				// update
				mockUpdateConnector(m, "conn-uuid-1", testContractID, body, updated, nil).Once()
				// read: update's read finds the connector still waiting for approval
				mockGetConnector(m, "conn-uuid-1", testContractID, updated, nil).Once()
				// approve
				mockApproveConnector(m, "conn-uuid-1", testContractID, nil).Once()
				// read: the read after approval, the refresh after apply and the plan-only step
				mockGetConnector(m, "conn-uuid-1", testContractID, approved, nil).Times(3)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnectorDetails(checkConnector(testContractID, "conn-uuid-1", "connector-1"), "not_verified").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/update_approve.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
							plancheck.ExpectUnknownValue(resourceAddress, tfjsonpath.New("state")),
						},
					},
					Check: checkConnectorDetails(checkConnector(testContractID, "conn-uuid-1", "connector-2"), "verified").
						CheckEqual("approve", "true").
						CheckEqual("description", "Updated connector").
						CheckEqual("debug_channel_permitted", "true").
						CheckEqual("advanced_settings.#", "1").
						CheckEqual("advanced_settings.0.network_info.#", "1").
						CheckEqual("advanced_settings.0.network_info.0", "10.1.0.0/16").
						Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResConnector/update_approve.tf"),
					PlanOnly: true,
				},
			},
		},
		"update - approve set back to false doesn't revoke the approval": {
			init: func(m *eaa.Mock) {
				verified := newConnectorResponse("conn-uuid-1", "connector-1")
				verified.State = 4
				// create: the connector is already verified, so there is nothing to approve
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), verified, nil).Once()
				// read: create's final read, the refresh after apply, the second step's first refresh, update's read
				// and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, verified, nil).Times(5)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").
						CheckEqual("approve", "true").
						CheckEqual("state", "verified").
						Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
						},
					},
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").
						CheckEqual("state", "verified").
						Build(),
				},
			},
		},
		"update - package unknown at plan that resolves to the same value": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read: create's final read, the refresh after apply, the second step's first refresh and the refresh
				// after apply. Terraform re-plans at apply time, finds the package unchanged and skips Update.
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(4)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/unknown_package.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
							plancheck.ExpectUnknownValue(resourceAddress, tfjsonpath.New("package")),
						},
					},
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
			},
		},
		"refresh - server-side changes are reflected in state": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				checkedIn := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-1"), 3)
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(2)
				// read: both refreshes of the second step
				mockGetConnector(m, "conn-uuid-1", testContractID, checkedIn, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnectorDetails(checkConnector(testContractID, "conn-uuid-1", "connector-1"), "not_verified").Build(),
				},
			},
		},
		"refresh - name and network changed outside Terraform are detected": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				changed := newConnectorResponse("conn-uuid-1", "renamed-outside")
				changed.AdvancedSettings.NetworkInfo = []string{"172.16.0.0/12"}
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(2)
				// read: the refresh step and its follow-up plan
				mockGetConnector(m, "conn-uuid-1", testContractID, changed, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					RefreshState:       true,
					ExpectNonEmptyPlan: true,
					RefreshPlanChecks: resource.RefreshPlanChecks{
						PostRefresh: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
						},
					},
					Check: checkConnector(testContractID, "conn-uuid-1", "renamed-outside").
						CheckEqual("advanced_settings.#", "1").
						CheckEqual("advanced_settings.0.network_info.#", "1").
						CheckEqual("advanced_settings.0.network_info.0", "172.16.0.0/12").
						Build(),
				},
			},
		},
		"refresh - connector deleted outside Terraform is removed from state": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(2)
				// read: the refresh step finds the connector gone
				mockGetConnector(m, "conn-uuid-1", testContractID, nil,
					connectorAPIError(eaa.ErrGetConnector, http.StatusNotFound, "Not Found", "")).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					RefreshState:       true,
					ExpectNonEmptyPlan: true,
					RefreshPlanChecks: resource.RefreshPlanChecks{
						PostRefresh: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionCreate),
						},
					},
				},
			},
		},
		"refresh - unsupported state value leaves state empty": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				unsupported := newConnectorResponse("conn-uuid-1", "connector-1")
				unsupported.State = 42
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(2)
				// read: both refreshes of the second step
				mockGetConnector(m, "conn-uuid-1", testContractID, unsupported, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").
						CheckMissing("state").
						Build(),
				},
			},
		},
		"force new - contract_id change replaces the connector": {
			init: func(m *eaa.Mock) {
				const otherContractID = "C-0N7RAC8"
				first := newConnectorResponse("conn-uuid-1", "connector-1")
				second := newConnectorResponse("conn-uuid-2", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), first, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, first, nil).Times(3)
				// delete: the replacement destroys the old connector first
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
				// create
				mockCreateConnector(m, otherContractID, newCreateConnectorBody("connector-1"), second, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-2", otherContractID, second, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-2", otherContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/update_contract.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionDestroyBeforeCreate),
						},
					},
					Check: checkConnector("C-0N7RAC8", "conn-uuid-2", "connector-1").Build(),
				},
			},
		},
		"force new - contract_id unknown at plan replaces the connector": {
			init: func(m *eaa.Mock) {
				const otherContractID = "C-0N7RAC8"
				first := newConnectorResponse("conn-uuid-1", "connector-1")
				second := newConnectorResponse("conn-uuid-2", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), first, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, first, nil).Times(3)
				// delete: the replacement destroys the old connector first
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
				// create
				mockCreateConnector(m, otherContractID, newCreateConnectorBody("connector-1"), second, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-2", otherContractID, second, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-2", otherContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/unknown_contract.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionDestroyBeforeCreate),
						},
					},
					Check: checkConnector("C-0N7RAC8", "conn-uuid-2", "connector-1").Build(),
				},
			},
		},
		"delete - connector already gone is treated as deleted": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(2)
				// delete: the connector is already gone
				mockDeleteConnector(m, "conn-uuid-1", testContractID,
					connectorAPIError(eaa.ErrDeleteConnector, http.StatusNotFound, "Not Found", "")).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
				},
			},
		},
		"import - default network_info gives an empty plan": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// read: the import and the plan-only step
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(2)
				// delete: ImportStatePersist leaves the connector in state
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					// Import must be the first step: importing into a working dir that already manages the
					// address fails with "Resource already managed by Terraform".
					Config:       testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					ResourceName: resourceAddress,
					ImportState:  true,
					// Spaces around the separator are trimmed.
					ImportStateId:      "conn-uuid-1, C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck:   checkConnectorImport(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					PlanOnly: true,
				},
			},
		},
		"import - custom network_info gives an empty plan": {
			init: func(m *eaa.Mock) {
				c := withConnectorDetails(newConnectorResponse("conn-uuid-1", "connector-1"), 6)
				c.Description = ptr.To("Primary connector")
				c.DebugChannelPermitted = true
				c.AdvancedSettings.NetworkInfo = []string{"10.0.0.0/16", "192.168.0.0/24"}
				// read: the import and the plan-only step
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(2)
				// delete: ImportStatePersist leaves the connector in state
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResConnector/create_full.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "conn-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
					ImportStateCheck: checkConnectorImport(testContractID, "conn-uuid-1", "connector-1").
						CheckEqual("description", "Primary connector").
						CheckEqual("debug_channel_permitted", "true").
						CheckEqual("state", "enrolled").
						CheckEqual("reach", "1").
						CheckEqual("os_version", "Ubuntu 22.04").
						CheckEqual("public_ip", "203.0.113.10").
						CheckEqual("private_ip", "10.0.0.10").
						CheckEqual("region", "us-east-1").
						CheckMissing("download_url").
						CheckEqual("advanced_settings.#", "1").
						CheckEqual("advanced_settings.0.network_info.#", "2").
						CheckEqual("advanced_settings.0.network_info.0", "10.0.0.0/16").
						CheckEqual("advanced_settings.0.network_info.1", "192.168.0.0/24").
						Build(),
				},
				{
					Config:   testutils.LoadFixtureString(t, "testdata/TestResConnector/create_full.tf"),
					PlanOnly: true,
				},
			},
		},
		"error - import with an invalid ID": {
			steps: []resource.TestStep{
				{
					Config:        testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					ResourceName:  resourceAddress,
					ImportState:   true,
					ImportStateId: "conn-uuid-1",
					ExpectError: tst.ErrPattern(`(?s)Incorrect Import ID.*` + regexp.QuoteMeta(
						`invalid number of importID parts: 1; you need to provide an importID in the format 'uuid_url,contract_id'`)),
				},
			},
		},
		"error - create fails": {
			init: func(m *eaa.Mock) {
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), nil,
					connectorAPIError(eaa.ErrCreateConnector, http.StatusBadRequest, "Bad Request", "Connector with this name already exists")).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to create connector.*` + regexp.QuoteMeta(
						`Failed to create connector "connector-1" for contract "C-0N7RAC7": create connector failed: Title: Bad Request; Type: ; Detail: Connector with this name already exists`)),
				},
			},
		},
		"error - aws_classic is rejected for new connectors": {
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/aws_classic.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unsupported package.*` + regexp.QuoteMeta(
						`"aws_classic" is no longer supported for new connectors, please use "aws" instead`)),
				},
			},
		},
		"error - aws_classic unknown at plan is rejected at create": {
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/aws_classic_unknown_package.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectUnknownValue(resourceAddress, tfjsonpath.New("package")),
						},
					},
					ExpectError: tst.ErrPattern(`(?s)Unsupported package.*` + regexp.QuoteMeta(
						`"aws_classic" is no longer supported for new connectors, please use "aws" instead`)),
				},
			},
		},
		"error - aws connector name starting with a digit is rejected at create": {
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/aws_digit_name.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value.*` + regexp.QuoteMeta(
						`names of "aws" connectors can't start with a digit, got: "1-connector"`)),
				},
			},
		},
		"error - aws connector renamed to a name starting with a digit": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "1-connector")
				// read: the import, the plan-only step and the third step's refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(3)
				// delete: ImportStatePersist leaves the connector in state
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResConnector/aws_digit_name.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "conn-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
				},
				{
					// An existing name is not checked, so the imported connector plans cleanly.
					Config:   testutils.LoadFixtureString(t, "testdata/TestResConnector/aws_digit_name.tf"),
					PlanOnly: true,
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/aws_digit_name_update.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value.*` + regexp.QuoteMeta(
						`names of "aws" connectors can't start with a digit, got: "2-connector"`)),
				},
			},
		},
		"error - aws connector name starting with a digit is rejected at replacement": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "1-connector")
				// read: the import and the second step's refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(2)
				// delete: ImportStatePersist leaves the connector in state
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResConnector/aws_digit_name.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "conn-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/aws_digit_name_update_contract.tf"),
					ExpectError: tst.ErrPattern(`(?s)Invalid Attribute Value.*` + regexp.QuoteMeta(
						`names of "aws" connectors can't start with a digit, got: "1-connector"`)),
				},
			},
		},
		"error - package can't be changed": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read: create's final read, the refresh after apply and the second step's refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(3)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/update_package.tf"),
					ExpectError: tst.ErrPattern(`(?s)Update not Supported.*updating field ` + "`package`" + ` is not possible`),
				},
			},
		},
		"error - package unknown at plan that resolves to a different value": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(3)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
				},
				{
					// The package is unknown at plan; ModifyPlan rejects it when Terraform plans again at apply.
					// No update is mocked, so a call to Update would fail the test.
					Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/unknown_package_changed.tf"),
					ExpectError: tst.ErrPattern(`(?s)Update not Supported.*updating field ` + "`package`" + ` is not possible`),
				},
			},
		},
		"error - aws_classic replacement through contract_id change": {
			init: func(m *eaa.Mock) {
				classic := newConnectorResponse("conn-uuid-1", "connector-1")
				classic.Package = 7
				// read: the import and the second step's refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, classic, nil).Times(2)
				// delete: ImportStatePersist leaves the connector in state
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResConnector/aws_classic.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "conn-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/aws_classic_update_contract.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unsupported package.*` + regexp.QuoteMeta(
						`"aws_classic" is no longer supported for new connectors, please use "aws" instead`)),
				},
			},
		},
		"error - aws_classic replacement through unknown contract_id": {
			init: func(m *eaa.Mock) {
				classic := newConnectorResponse("conn-uuid-1", "connector-1")
				classic.Package = 7
				// read: the import and the second step's refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, classic, nil).Times(2)
				// delete: ImportStatePersist leaves the connector in state
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config:             testutils.LoadFixtureString(t, "testdata/TestResConnector/aws_classic.tf"),
					ResourceName:       resourceAddress,
					ImportState:        true,
					ImportStateId:      "conn-uuid-1,C-0N7RAC7",
					ImportStatePersist: true,
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/aws_classic_unknown_contract.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unsupported package.*` + regexp.QuoteMeta(
						`"aws_classic" is no longer supported for new connectors, please use "aws" instead`)),
				},
			},
		},
		"error - update fails": {
			init: func(m *eaa.Mock) {
				before := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, before, nil).Times(3)
				// update
				mockUpdateConnector(m, "conn-uuid-1", testContractID, eaa.UpdateConnectorBody{
					Name:                  "connector-2",
					Description:           ptr.To("Updated connector"),
					AdvancedSettings:      eaa.ConnAdvancedSettings{NetworkInfo: []string{"10.1.0.0/16"}},
					DebugChannelPermitted: true,
					Package:               3,
					UUIDURL:               "conn-uuid-1",
				}, nil, connectorAPIError(eaa.ErrUpdateConnector, http.StatusBadRequest, "Bad Request", "Connector with this name already exists")).Once()
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/update.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to update connector.*` + regexp.QuoteMeta(
						`Failed to update connector "conn-uuid-1" for contract "C-0N7RAC7": update connector failed: Title: Bad Request; Type: ; Detail: Connector with this name already exists`)),
				},
			},
		},
		"error - read after update fails and the next refresh reads the updated connector": {
			init: func(m *eaa.Mock) {
				before := newConnectorResponse("conn-uuid-1", "connector-1")
				after := newConnectorResponse("conn-uuid-1", "connector-2")
				after.Description = ptr.To("Updated connector")
				after.DebugChannelPermitted = true
				after.AdvancedSettings.NetworkInfo = []string{"10.1.0.0/16"}
				body := newUpdateConnectorBody("connector-2")
				body.Description = ptr.To("Updated connector")
				body.DebugChannelPermitted = true
				body.AdvancedSettings.NetworkInfo = []string{"10.1.0.0/16"}
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), before, nil).Once()
				// read: create's final read, the refresh after apply and the second step's first refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, before, nil).Times(3)
				// update
				mockUpdateConnector(m, "conn-uuid-1", testContractID, body, after, nil).Once()
				// read: update's read fails
				mockGetConnector(m, "conn-uuid-1", testContractID, nil,
					connectorAPIError(eaa.ErrGetConnector, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// read: the refresh step and its follow-up plan
				mockGetConnector(m, "conn-uuid-1", testContractID, after, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/update.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to read connector.*` + regexp.QuoteMeta(
						`Connector "conn-uuid-1" for contract "C-0N7RAC7" was updated, but reading it back failed: get connector failed: Title: Internal Server Error; Type: ; Detail: boom. The next refresh reads the updated connector.`)),
				},
				{
					// The update went through, so refreshing picks it up and leaves nothing to plan.
					RefreshState: true,
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-2").
						CheckEqual("description", "Updated connector").
						CheckEqual("debug_channel_permitted", "true").
						CheckEqual("advanced_settings.#", "1").
						CheckEqual("advanced_settings.0.network_info.#", "1").
						CheckEqual("advanced_settings.0.network_info.0", "10.1.0.0/16").
						Build(),
				},
			},
		},
		"error - approve on update fails and is retried on the next apply": {
			init: func(m *eaa.Mock) {
				created := newConnectorResponse("conn-uuid-1", "connector-1")
				approved := newConnectorResponse("conn-uuid-1", "connector-1")
				approved.State = 4
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), created, nil).Once()
				// read: create's final read and the refresh after apply, then the first refresh and update's read in
				// each of the next two steps
				mockGetConnector(m, "conn-uuid-1", testContractID, created, nil).Times(6)
				// update: the first approval fails and the retry on the next apply succeeds
				mockApproveConnector(m, "conn-uuid-1", testContractID,
					connectorAPIError(eaa.ErrApproveConnector, http.StatusBadRequest, "Bad Request", "Connector approval failed")).Once()
				mockApproveConnector(m, "conn-uuid-1", testContractID, nil).Once()
				// read: the read after approval and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, approved, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to approve connector.*` + regexp.QuoteMeta(
						`Failed to approve connector "conn-uuid-1" for contract "C-0N7RAC7": approve connector failed: Title: Bad Request; Type: ; Detail: Connector approval failed. The next apply retries the approval.`)),
				},
				{
					// The failed approval left approve = true with the connector still waiting, so the next apply
					// plans the approval again as an in-place update.
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(resourceAddress, plancheck.ResourceActionUpdate),
							plancheck.ExpectUnknownValue(resourceAddress, tfjsonpath.New("state")),
						},
					},
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").
						CheckEqual("approve", "true").
						CheckEqual("state", "verified").
						Build(),
				},
			},
		},
		"error - read after approval on update fails and the next refresh reads the approved connector": {
			init: func(m *eaa.Mock) {
				created := newConnectorResponse("conn-uuid-1", "connector-1")
				approved := newConnectorResponse("conn-uuid-1", "connector-1")
				approved.State = 4
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), created, nil).Once()
				// read: create's final read, the refresh after apply, the second step's first refresh and update's read
				mockGetConnector(m, "conn-uuid-1", testContractID, created, nil).Times(4)
				// approve
				mockApproveConnector(m, "conn-uuid-1", testContractID, nil).Once()
				// read: the read after approval fails
				mockGetConnector(m, "conn-uuid-1", testContractID, nil,
					connectorAPIError(eaa.ErrGetConnector, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// read: the refresh step and its follow-up plan
				mockGetConnector(m, "conn-uuid-1", testContractID, approved, nil).Times(2)
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to read connector.*` + regexp.QuoteMeta(
						`Connector "conn-uuid-1" for contract "C-0N7RAC7" was approved, but reading it back failed: get connector failed: Title: Internal Server Error; Type: ; Detail: boom. The next refresh reads the approved connector.`)),
				},
				{
					// The approval went through, so refreshing picks it up and nothing is left to approve.
					RefreshState: true,
					Check: checkConnector(testContractID, "conn-uuid-1", "connector-1").
						CheckEqual("approve", "true").
						CheckEqual("state", "verified").
						Build(),
				},
			},
		},
		"error - read after create fails and taints the connector": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read
				mockGetConnector(m, "conn-uuid-1", testContractID, nil,
					connectorAPIError(eaa.ErrGetConnector, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// delete: the tainted connector is destroyed at the end of the test
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to read connector.*` + regexp.QuoteMeta(
						`Connector "conn-uuid-1" was created for contract "C-0N7RAC7", but reading it back failed: get connector failed: Title: Internal Server Error; Type: ; Detail: boom. It is marked as tainted and will be replaced on the next apply.`)),
				},
			},
		},
		"error - approve after create fails and taints the connector": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Once()
				// approve
				mockApproveConnector(m, "conn-uuid-1", testContractID,
					connectorAPIError(eaa.ErrApproveConnector, http.StatusBadRequest, "Bad Request", "Connector approval failed")).Once()
				// delete: the tainted connector is destroyed at the end of the test
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to approve connector.*` + regexp.QuoteMeta(
						`Failed to approve connector "conn-uuid-1" for contract "C-0N7RAC7": approve connector failed: Title: Bad Request; Type: ; Detail: Connector approval failed. It is marked as tainted and will be replaced on the next apply.`)),
				},
			},
		},
		"error - read after approval on create fails and taints the connector": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Once()
				// approve
				mockApproveConnector(m, "conn-uuid-1", testContractID, nil).Once()
				// read: the read after approval fails
				mockGetConnector(m, "conn-uuid-1", testContractID, nil,
					connectorAPIError(eaa.ErrGetConnector, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// delete: the tainted connector is destroyed at the end of the test
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_approve.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to read connector.*` + regexp.QuoteMeta(
						`Connector "conn-uuid-1" for contract "C-0N7RAC7" was approved, but reading it back failed: get connector failed: Title: Internal Server Error; Type: ; Detail: boom. It is marked as tainted and will be replaced on the next apply.`)),
				},
			},
		},
		"error - unsupported package value on read": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				unsupported := newConnectorResponse("conn-uuid-1", "connector-1")
				unsupported.Package = 99
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read
				mockGetConnector(m, "conn-uuid-1", testContractID, unsupported, nil).Once()
				// delete: the tainted connector is destroyed at the end of the test
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unsupported connector value.*` + regexp.QuoteMeta(
						`Connector "conn-uuid-1" has an unsupported package value 99. Upgrade the provider to manage this connector.`)),
				},
			},
		},
		"error - refresh fails": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read: create's final read and the refresh after apply
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(2)
				// read: the second step's refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, nil,
					connectorAPIError(eaa.ErrGetConnector, http.StatusInternalServerError, "Internal Server Error", "boom")).Once()
				// delete
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to read connector.*` + regexp.QuoteMeta(
						`Failed to read connector "conn-uuid-1" for contract "C-0N7RAC7": get connector failed: Title: Internal Server Error; Type: ; Detail: boom`)),
				},
			},
		},
		"error - delete of a connector still in use": {
			init: func(m *eaa.Mock) {
				c := newConnectorResponse("conn-uuid-1", "connector-1")
				// create
				mockCreateConnector(m, testContractID, newCreateConnectorBody("connector-1"), c, nil).Once()
				// read: create's final read, the refresh after apply and the destroy step's refresh
				mockGetConnector(m, "conn-uuid-1", testContractID, c, nil).Times(3)
				// delete: refused while the connector is assigned, then allowed at the end of the test
				mockDeleteConnector(m, "conn-uuid-1", testContractID,
					connectorAPIError(eaa.ErrDeleteConnector, http.StatusBadRequest, "Bad Request",
						"Delete action not allowed - This connector is presently associated with an application, directory or DNS resource.")).Once()
				mockDeleteConnector(m, "conn-uuid-1", testContractID, nil).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Check:  checkConnector(testContractID, "conn-uuid-1", "connector-1").Build(),
				},
				{
					Config:  testutils.LoadFixtureString(t, "testdata/TestResConnector/create_minimal.tf"),
					Destroy: true,
					ExpectError: tst.ErrPattern(`(?s)Unable to delete connector.*` + regexp.QuoteMeta(
						`Failed to delete connector "conn-uuid-1" for contract "C-0N7RAC7": delete connector failed: Title: Bad Request; Type: ; Detail: Delete action not allowed - This connector is presently associated with an application, directory or DNS resource.`)),
				},
			},
		},
		"error - missing contract_id": {
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/missing_contract.tf"),
				ExpectError: tst.ErrPattern(`The argument "contract_id" is required, but no definition was found.`),
			}},
		},
		"error - empty contract_id": {
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/empty_contract.tf"),
				ExpectError: tst.ErrPattern(`Attribute contract_id string length must be at least 1, got: 0`),
			}},
		},
		"error - blank contract_id": {
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/blank_contract.tf"),
				ExpectError: tst.ErrPattern(`Attribute contract_id must not be blank, got:    $`),
			}},
		},
		"error - missing name": {
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/missing_name.tf"),
				ExpectError: tst.ErrPattern(`The argument "name" is required, but no definition was found.`),
			}},
		},
		"error - empty name": {
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/empty_name.tf"),
				ExpectError: tst.ErrPattern(`Attribute name string length must be at least 1, got: 0`),
			}},
		},
		"error - blank name": {
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/blank_name.tf"),
				ExpectError: tst.ErrPattern(`Attribute name must not be blank, got:    $`),
			}},
		},
		"error - name with unsupported characters": {
			steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/invalid_name.tf"),
				ExpectError: tst.ErrPattern(
					`Attribute name must contain only letters, digits, spaces, hyphens, and underscores, got: connector#1`),
			}},
		},
		"error - empty description": {
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/empty_description.tf"),
				ExpectError: tst.ErrPattern(`Attribute description string length must be between 1 and 128, got: 0`),
			}},
		},
		"error - description longer than 128 characters": {
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/long_description.tf"),
				ExpectError: tst.ErrPattern(`Attribute description string length must be between 1 and 128, got: 129`),
			}},
		},
		"error - unsupported package": {
			steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/invalid_package.tf"),
				ExpectError: tst.ErrPattern(regexp.QuoteMeta(
					`Attribute package value must be one of: ["vmware" "vbox" "aws" "kvm" "hyperv" "docker" "aws_classic" "azure" "google" "softlayer" "fujitsu_k5"], got: "vsphere"`)),
			}},
		},
		"error - two advanced_settings blocks": {
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/two_advanced_settings.tf"),
				ExpectError: tst.ErrPattern(`Attribute advanced_settings list must contain at most 1 elements, got: 2`),
			}},
		},
		"error - empty network_info": {
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/empty_network_info.tf"),
				ExpectError: tst.ErrPattern(regexp.QuoteMeta(`Attribute advanced_settings[0].network_info list must contain at least 1 elements, got: 0`)),
			}},
		},
		"error - network_info that isn't a CIDR block": {
			steps: []resource.TestStep{{
				Config:      testutils.LoadFixtureString(t, "testdata/TestResConnector/invalid_network_info.tf"),
				ExpectError: tst.ErrPattern(`(?s)Invalid CIDR Block.*` + regexp.QuoteMeta(`"10.0.0.0/33" must be a valid CIDR block, e.g. 10.0.0.0/16`)),
			}},
		},
		"error - read-only attribute set in configuration": {
			steps: []resource.TestStep{{
				Config: testutils.LoadFixtureString(t, "testdata/TestResConnector/set_state.tf"),
				ExpectError: tst.ErrPattern(`(?s)Invalid Configuration for Read-Only Attribute.*` + regexp.QuoteMeta(
					`Cannot set value for this attribute as the provider has marked it as read-only. Remove the configuration line setting the value.`)),
			}},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := edgegrid.NewTestClient()
			if tc.init != nil {
				tc.init(client.EAA)
			}

			resource.UnitTest(t, resource.TestCase{
				IsUnitTest:               true,
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, NewSubprovider()),
				Steps:                    tc.steps,
			})

			client.EAA.AssertExpectations(t)
		})
	}
}

func TestConnectorEnums(t *testing.T) {
	t.Parallel()

	t.Run("package names round-trip through their API values", func(t *testing.T) {
		t.Parallel()
		for i, name := range connectorPackages {
			id := connectorPackageID(name)
			assert.Equal(t, int64(i+1), id)
			got, err := connectorPackageName(id)
			require.NoError(t, err)
			assert.Equal(t, name, got)
		}
		assert.Equal(t, int64(3), connectorPackageID("aws"))
		assert.Equal(t, int64(7), connectorPackageID(connectorPackageAWSClassic))
	})

	t.Run("unknown package values are rejected", func(t *testing.T) {
		t.Parallel()
		for _, id := range []int64{0, 12, -1} {
			_, err := connectorPackageName(id)
			assert.EqualError(t, err, "unsupported package value "+strconv.FormatInt(id, 10))
		}
	})

	t.Run("state names match their API values", func(t *testing.T) {
		t.Parallel()
		expected := map[int64]string{0: "not_created", 1: "created", 2: "not_installed", 3: "not_verified", 4: "verified",
			5: "unenrolled", 6: "enrolled", 7: "not_configured", 8: "configured"}
		for id, name := range expected {
			got, err := connectorStateName(id)
			require.NoError(t, err)
			assert.Equal(t, name, got)
		}
		_, err := connectorStateName(9)
		assert.EqualError(t, err, "unsupported state value 9")
	})

	t.Run("only created and not_verified connectors can be approved", func(t *testing.T) {
		t.Parallel()
		for _, state := range connectorStates {
			assert.Equal(t, state == "created" || state == "not_verified", isConnectorApprovable(state), state)
		}
		assert.False(t, isConnectorApprovable(""))
	})

	t.Run("name pattern matches the API's character set", func(t *testing.T) {
		t.Parallel()
		for _, name := range []string{"connector-1", "dc 1_connector", "ABC"} {
			assert.True(t, connectorNamePattern.MatchString(name), name)
		}
		for _, name := range []string{"connector#1", "connector.1", "ünïcode"} {
			assert.False(t, connectorNamePattern.MatchString(name), name)
		}
	})
}
