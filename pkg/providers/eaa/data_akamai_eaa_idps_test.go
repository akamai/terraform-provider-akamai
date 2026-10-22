package eaa

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/eaa"
	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v14/pkg/ptr"
	"github.com/akamai/terraform-provider-akamai/v11/internal/edgegrid"
	tst "github.com/akamai/terraform-provider-akamai/v11/internal/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/test"
	"github.com/akamai/terraform-provider-akamai/v11/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/mock"
)

// mockListIDPs mocks the page of identity providers starting at offset.
func mockListIDPs(m *eaa.Mock, contractID string, offset int64, response *eaa.ListIDPsResponse, err error) *mock.Call {
	return m.On("ListIDPs", testutils.MockContext, eaa.ListIDPsRequest{
		ContractID: contractID,
		Limit:      maxPageSize,
		Offset:     offset,
	}).Return(response, err)
}

// mockListIDPDirectories mocks the page of directories starting at offset.
func mockListIDPDirectories(m *eaa.Mock, idpUUID, contractID string, offset int64, response *eaa.ListIDPDirectoriesResponse, err error) *mock.Call {
	return m.On("ListIDPDirectories", testutils.MockContext, eaa.ListIDPDirectoriesRequest{
		IDPUUID:    idpUUID,
		ContractID: contractID,
		Limit:      maxPageSize,
		Offset:     offset,
	}).Return(response, err)
}

func TestDataIdps(t *testing.T) {
	t.Parallel()

	// testContractID is the contract every fixture other than the validation cases uses.
	const testContractID = "C-0N7RAC7"

	tests := map[string]struct {
		init  func(*eaa.Mock)
		steps []resource.TestStep
	}{
		"happy path - list IDPs with directories and groups": {
			init: func(m *eaa.Mock) {
				// DirectoryUUIDs is all the listing returns for directories. The
				// data source must ignore it and use ListIDPDirectories, which is
				// the only source of directory names and groups. The UUIDs here
				// deliberately differ from the ones ListIDPDirectories returns, so
				// sourcing directories from the listing would fail the assertions.
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					IDPs: []eaa.IDPData{
						{Name: "Okta IDP", UUIDURL: "okta-idp-uuid", DirectoryUUIDs: []string{"stale-dir-uuid"}},
						{Name: "Azure AD", UUIDURL: "azure-ad-uuid", DirectoryUUIDs: []string{"another-stale-dir-uuid"}},
					},
				}, nil).Times(readPhases)

				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 0, &eaa.ListIDPDirectoriesResponse{
					Directories: []eaa.DirectoryData{
						{
							Name: "Cloud Directory",
							UUID: "cloud-dir-uuid",
							Groups: []eaa.GroupData{
								{Name: "Admins", UUIDURL: "admins-group-uuid"},
								{Name: "Users", UUIDURL: "users-group-uuid"},
							},
						},
					},
				}, nil).Times(readPhases)

				mockListIDPDirectories(m, "azure-ad-uuid", testContractID, 0, &eaa.ListIDPDirectoriesResponse{
					Directories: []eaa.DirectoryData{
						{Name: "AD Directory", UUID: "ad-dir-uuid", Groups: []eaa.GroupData{}},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_idps.test").
						CheckEqual("contract_id", testContractID).
						CheckEqual("idps.#", "2").
						CheckEqual("idps.0.name", "Okta IDP").
						CheckEqual("idps.0.uuid_url", "okta-idp-uuid").
						CheckEqual("idps.0.directories.#", "1").
						CheckEqual("idps.0.directories.0.name", "Cloud Directory").
						CheckEqual("idps.0.directories.0.uuid", "cloud-dir-uuid").
						CheckEqual("idps.0.directories.0.groups.#", "2").
						CheckEqual("idps.0.directories.0.groups.0.name", "Admins").
						CheckEqual("idps.0.directories.0.groups.0.uuid_url", "admins-group-uuid").
						CheckEqual("idps.0.directories.0.groups.1.name", "Users").
						CheckEqual("idps.0.directories.0.groups.1.uuid_url", "users-group-uuid").
						CheckEqual("idps.1.name", "Azure AD").
						CheckEqual("idps.1.uuid_url", "azure-ad-uuid").
						CheckEqual("idps.1.directories.#", "1").
						CheckEqual("idps.1.directories.0.name", "AD Directory").
						CheckEqual("idps.1.directories.0.uuid", "ad-dir-uuid").
						Build(),
					// `groups.# = 0` cannot tell an empty list from a null one,
					// and a null list breaks length()/for_each in consumer configurations.
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("data.akamai_eaa_idps.test",
							tfjsonpath.New("idps").AtSliceIndex(1).AtMapKey("directories").AtSliceIndex(0).AtMapKey("groups"),
							knownvalue.ListSizeExact(0)),
					},
				},
			},
		},
		"happy path - IDP with no directories": {
			init: func(m *eaa.Mock) {
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					IDPs: []eaa.IDPData{
						{Name: "Okta IDP", UUIDURL: "okta-idp-uuid"},
					},
				}, nil).Times(readPhases)

				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 0, &eaa.ListIDPDirectoriesResponse{
					Directories: []eaa.DirectoryData{},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_idps.test").
						CheckEqual("contract_id", testContractID).
						CheckEqual("idps.#", "1").
						CheckEqual("idps.0.name", "Okta IDP").
						CheckEqual("idps.0.uuid_url", "okta-idp-uuid").
						Build(),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("data.akamai_eaa_idps.test",
							tfjsonpath.New("idps").AtSliceIndex(0).AtMapKey("directories"),
							knownvalue.ListSizeExact(0)),
					},
				},
			},
		},
		"happy path - IDP with multiple directories": {
			init: func(m *eaa.Mock) {
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					IDPs: []eaa.IDPData{
						{Name: "Okta IDP", UUIDURL: "okta-idp-uuid"},
					},
				}, nil).Times(readPhases)

				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 0, &eaa.ListIDPDirectoriesResponse{
					Directories: []eaa.DirectoryData{
						{
							Name:   "Cloud Directory",
							UUID:   "cloud-dir-uuid",
							Groups: []eaa.GroupData{{Name: "Admins", UUIDURL: "admins-group-uuid"}},
						},
						{
							Name: "LDAP Directory",
							UUID: "ldap-dir-uuid",
							Groups: []eaa.GroupData{
								{Name: "Engineers", UUIDURL: "engineers-group-uuid"},
								{Name: "Managers", UUIDURL: "managers-group-uuid"},
							},
						},
						{Name: "Empty Groups Dir", UUID: "empty-groups-dir-uuid", Groups: []eaa.GroupData{}},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_idps.test").
						CheckEqual("idps.#", "1").
						CheckEqual("idps.0.name", "Okta IDP").
						CheckEqual("idps.0.directories.#", "3").
						CheckEqual("idps.0.directories.0.name", "Cloud Directory").
						CheckEqual("idps.0.directories.0.uuid", "cloud-dir-uuid").
						CheckEqual("idps.0.directories.0.groups.#", "1").
						CheckEqual("idps.0.directories.0.groups.0.name", "Admins").
						CheckEqual("idps.0.directories.1.name", "LDAP Directory").
						CheckEqual("idps.0.directories.1.uuid", "ldap-dir-uuid").
						CheckEqual("idps.0.directories.1.groups.#", "2").
						CheckEqual("idps.0.directories.1.groups.0.name", "Engineers").
						CheckEqual("idps.0.directories.1.groups.1.name", "Managers").
						CheckEqual("idps.0.directories.2.name", "Empty Groups Dir").
						CheckEqual("idps.0.directories.2.uuid", "empty-groups-dir-uuid").
						Build(),
				},
			},
		},
		"happy path - IDPs span multiple pages": {
			init: func(m *eaa.Mock) {
				// `meta.next` signals that another page follows; the data source
				// must keep reading until it is absent, otherwise IDPs past the
				// first page are silently dropped. The server's next offset is
				// the previous offset plus `meta.limit`, not the number of
				// objects the page happened to contain.
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					Meta: eaa.PaginationMeta{Limit: maxPageSize, Next: ptr.To("/crux/v1/mgmt-pop/idp?offset=1000"), TotalCount: 3},
					IDPs: []eaa.IDPData{
						{Name: "IDP 1", UUIDURL: "idp-1-uuid"},
						{Name: "IDP 2", UUIDURL: "idp-2-uuid"},
					},
				}, nil).Times(readPhases)

				mockListIDPs(m, testContractID, maxPageSize, &eaa.ListIDPsResponse{
					Meta: eaa.PaginationMeta{Limit: maxPageSize, Offset: maxPageSize, TotalCount: 3},
					IDPs: []eaa.IDPData{
						{Name: "IDP 3", UUIDURL: "idp-3-uuid"},
					},
				}, nil).Times(readPhases)

				for _, uuid := range []string{"idp-1-uuid", "idp-2-uuid", "idp-3-uuid"} {
					mockListIDPDirectories(m, uuid, testContractID, 0, &eaa.ListIDPDirectoriesResponse{
						Directories: []eaa.DirectoryData{},
					}, nil).Times(readPhases)
				}
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_idps.test").
						CheckEqual("contract_id", testContractID).
						CheckEqual("idps.#", "3").
						CheckEqual("idps.0.name", "IDP 1").
						CheckEqual("idps.1.name", "IDP 2").
						CheckEqual("idps.2.name", "IDP 3").
						CheckEqual("idps.2.uuid_url", "idp-3-uuid").
						Build(),
				},
			},
		},
		"happy path - directories of one IDP span multiple pages": {
			init: func(m *eaa.Mock) {
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					Meta: eaa.PaginationMeta{Limit: maxPageSize, TotalCount: 1},
					IDPs: []eaa.IDPData{
						{Name: "Okta IDP", UUIDURL: "okta-idp-uuid"},
					},
				}, nil).Times(readPhases)

				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 0, &eaa.ListIDPDirectoriesResponse{
					Meta: eaa.PaginationMeta{Limit: maxPageSize, Next: ptr.To("/crux/v1/mgmt-pop/idp/okta-idp-uuid/directories?offset=1000"), TotalCount: 2},
					Directories: []eaa.DirectoryData{
						{Name: "Cloud Directory", UUID: "cloud-dir-uuid", Groups: []eaa.GroupData{{Name: "Admins", UUIDURL: "admins-group-uuid"}}},
					},
				}, nil).Times(readPhases)

				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, maxPageSize, &eaa.ListIDPDirectoriesResponse{
					Meta: eaa.PaginationMeta{Limit: maxPageSize, Offset: maxPageSize, TotalCount: 2},
					Directories: []eaa.DirectoryData{
						{Name: "LDAP Directory", UUID: "ldap-dir-uuid", Groups: []eaa.GroupData{}},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_idps.test").
						CheckEqual("idps.#", "1").
						CheckEqual("idps.0.directories.#", "2").
						CheckEqual("idps.0.directories.0.name", "Cloud Directory").
						CheckEqual("idps.0.directories.0.groups.#", "1").
						CheckEqual("idps.0.directories.0.groups.0.name", "Admins").
						CheckEqual("idps.0.directories.1.name", "LDAP Directory").
						CheckEqual("idps.0.directories.1.uuid", "ldap-dir-uuid").
						CheckEqual("idps.0.directories.1.groups.#", "0").
						Build(),
				},
			},
		},
		"happy path - absent string fields are null, not empty strings": {
			init: func(m *eaa.Mock) {
				// Every string goes through tf.StringValueOrNullIfEmpty, so a
				// field the API omits must land in state as null. `""` would
				// break `coalesce`/`try` and for_each filtering downstream.
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					IDPs: []eaa.IDPData{
						{Name: "", UUIDURL: "okta-idp-uuid"},
					},
				}, nil).Times(readPhases)

				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 0, &eaa.ListIDPDirectoriesResponse{
					Directories: []eaa.DirectoryData{
						{
							Name: "",
							UUID: "cloud-dir-uuid",
							Groups: []eaa.GroupData{
								{Name: "", UUIDURL: ""},
							},
						},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					// The populated siblings prove the null-vs-empty distinction
					// rather than "everything happens to be null".
					Check: test.NewStateChecker("data.akamai_eaa_idps.test").
						CheckEqual("idps.#", "1").
						CheckMissing("idps.0.name").
						CheckEqual("idps.0.uuid_url", "okta-idp-uuid").
						CheckMissing("idps.0.directories.0.name").
						CheckEqual("idps.0.directories.0.uuid", "cloud-dir-uuid").
						CheckEqual("idps.0.directories.0.groups.#", "1").
						CheckMissing("idps.0.directories.0.groups.0.name").
						CheckMissing("idps.0.directories.0.groups.0.uuid_url").
						Build(),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("data.akamai_eaa_idps.test",
							tfjsonpath.New("idps").AtSliceIndex(0).AtMapKey("name"),
							knownvalue.Null()),
						statecheck.ExpectKnownValue("data.akamai_eaa_idps.test",
							tfjsonpath.New("idps").AtSliceIndex(0).AtMapKey("directories").AtSliceIndex(0).
								AtMapKey("groups").AtSliceIndex(0).AtMapKey("uuid_url"),
							knownvalue.Null()),
					},
				},
			},
		},
		"happy path - directories paginate independently for each IDP": {
			init: func(m *eaa.Mock) {
				// Each IDP's directory offset must restart at 0. Hoisting the
				// offset out of listAllIDPDirectories would request the second
				// IDP's first page at a non-zero offset and truncate it.
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					IDPs: []eaa.IDPData{
						{Name: "IDP 1", UUIDURL: "idp-1-uuid"},
						{Name: "IDP 2", UUIDURL: "idp-2-uuid"},
					},
				}, nil).Times(readPhases)

				for _, uuid := range []string{"idp-1-uuid", "idp-2-uuid"} {
					mockListIDPDirectories(m, uuid, testContractID, 0, &eaa.ListIDPDirectoriesResponse{
						Meta: eaa.PaginationMeta{Limit: maxPageSize, Next: ptr.To("/crux/v1/mgmt-pop/idp/" + uuid + "/directories?offset=1000"), TotalCount: 2},
						Directories: []eaa.DirectoryData{
							{Name: uuid + " dir A", UUID: uuid + "-dir-a", Groups: []eaa.GroupData{}},
						},
					}, nil).Times(readPhases)

					mockListIDPDirectories(m, uuid, testContractID, maxPageSize, &eaa.ListIDPDirectoriesResponse{
						Meta: eaa.PaginationMeta{Limit: maxPageSize, Offset: maxPageSize, TotalCount: 2},
						Directories: []eaa.DirectoryData{
							{Name: uuid + " dir B", UUID: uuid + "-dir-b", Groups: []eaa.GroupData{}},
						},
					}, nil).Times(readPhases)
				}
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_idps.test").
						CheckEqual("idps.#", "2").
						CheckEqual("idps.0.directories.#", "2").
						CheckEqual("idps.0.directories.0.name", "idp-1-uuid dir A").
						CheckEqual("idps.0.directories.1.name", "idp-1-uuid dir B").
						CheckEqual("idps.1.directories.#", "2").
						CheckEqual("idps.1.directories.0.name", "idp-2-uuid dir A").
						CheckEqual("idps.1.directories.1.name", "idp-2-uuid dir B").
						Build(),
				},
			},
		},
		"happy path - api caps the page size below the requested limit": {
			init: func(m *eaa.Mock) {
				// The stride is whatever the server reports in meta.limit, not
				// the maxPageSize we asked for, so a capped page must still
				// land the next request on the right offset.
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					Meta: eaa.PaginationMeta{Limit: 1, Next: ptr.To("/crux/v1/mgmt-pop/idp?offset=1"), TotalCount: 2},
					IDPs: []eaa.IDPData{
						{Name: "IDP 1", UUIDURL: "idp-1-uuid"},
					},
				}, nil).Times(readPhases)

				mockListIDPs(m, testContractID, 1, &eaa.ListIDPsResponse{
					Meta: eaa.PaginationMeta{Limit: 1, Offset: 1, TotalCount: 2},
					IDPs: []eaa.IDPData{
						{Name: "IDP 2", UUIDURL: "idp-2-uuid"},
					},
				}, nil).Times(readPhases)

				for _, uuid := range []string{"idp-1-uuid", "idp-2-uuid"} {
					mockListIDPDirectories(m, uuid, testContractID, 0, &eaa.ListIDPDirectoriesResponse{
						Directories: []eaa.DirectoryData{},
					}, nil).Times(readPhases)
				}
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_idps.test").
						CheckEqual("idps.#", "2").
						CheckEqual("idps.0.name", "IDP 1").
						CheckEqual("idps.1.name", "IDP 2").
						Build(),
				},
			},
		},
		"happy path - nil collections become empty lists, not null": {
			init: func(m *eaa.Mock) {
				// The API omits empty arrays, so these unmarshal to nil rather
				// than []. State must still show empty lists: a null list
				// breaks length()/for_each in consumer configurations.
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					IDPs: []eaa.IDPData{
						{Name: "Okta IDP", UUIDURL: "okta-idp-uuid"},
					},
				}, nil).Times(readPhases)

				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 0, &eaa.ListIDPDirectoriesResponse{
					Directories: []eaa.DirectoryData{
						{Name: "Cloud Directory", UUID: "cloud-dir-uuid", Groups: nil},
					},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("data.akamai_eaa_idps.test",
							tfjsonpath.New("idps").AtSliceIndex(0).AtMapKey("directories").AtSliceIndex(0).AtMapKey("groups"),
							knownvalue.ListSizeExact(0)),
					},
				},
			},
		},
		"defensive - an empty page stops pagination even when next is set": {
			init: func(m *eaa.Mock) {
				// A trailing empty page with next still set must terminate both
				// loops rather than spin. Guards the len(...) == 0 break.
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					Meta: eaa.PaginationMeta{Limit: 1, Next: ptr.To("/crux/v1/mgmt-pop/idp?offset=1"), TotalCount: 2},
					IDPs: []eaa.IDPData{
						{Name: "Okta IDP", UUIDURL: "okta-idp-uuid"},
					},
				}, nil).Times(readPhases)

				mockListIDPs(m, testContractID, 1, &eaa.ListIDPsResponse{
					Meta: eaa.PaginationMeta{Limit: 1, Offset: 1, Next: ptr.To("/crux/v1/mgmt-pop/idp?offset=2"), TotalCount: 2},
					IDPs: []eaa.IDPData{},
				}, nil).Times(readPhases)

				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 0, &eaa.ListIDPDirectoriesResponse{
					Meta: eaa.PaginationMeta{Limit: 1, Next: ptr.To("/crux/v1/mgmt-pop/idp/okta-idp-uuid/directories?offset=1"), TotalCount: 2},
					Directories: []eaa.DirectoryData{
						{Name: "Cloud Directory", UUID: "cloud-dir-uuid", Groups: []eaa.GroupData{}},
					},
				}, nil).Times(readPhases)

				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 1, &eaa.ListIDPDirectoriesResponse{
					Meta:        eaa.PaginationMeta{Limit: 1, Offset: 1, Next: ptr.To("/crux/v1/mgmt-pop/idp/okta-idp-uuid/directories?offset=2"), TotalCount: 2},
					Directories: []eaa.DirectoryData{},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					Check: test.NewStateChecker("data.akamai_eaa_idps.test").
						CheckEqual("idps.#", "1").
						CheckEqual("idps.0.name", "Okta IDP").
						CheckEqual("idps.0.directories.#", "1").
						CheckEqual("idps.0.directories.0.name", "Cloud Directory").
						Build(),
				},
			},
		},
		"happy path - no IDPs exist": {
			init: func(m *eaa.Mock) {
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					IDPs: []eaa.IDPData{},
				}, nil).Times(readPhases)
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("data.akamai_eaa_idps.test",
							tfjsonpath.New("idps"), knownvalue.ListSizeExact(0)),
					},
				},
			},
		},
		"error - ListIDPs API failure reports contract_id": {
			init: func(m *eaa.Mock) {
				mockListIDPs(m, testContractID, 0, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrListIDPs, errors.New("internal server error"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to list IDPs.*` +
						regexp.QuoteMeta(`Failed to list identity providers for contract "C-0N7RAC7": list idps failed: request failed: internal server error`)),
				},
			},
		},
		"error - ListIDPs fails on the second page": {
			init: func(m *eaa.Mock) {
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					Meta: eaa.PaginationMeta{Limit: maxPageSize, Next: ptr.To("/crux/v1/mgmt-pop/idp?offset=1000"), TotalCount: 2},
					IDPs: []eaa.IDPData{
						{Name: "IDP 1", UUIDURL: "idp-1-uuid"},
					},
				}, nil).Once()

				// A page failure must surface as an error rather than returning
				// the partial list collected so far.
				mockListIDPs(m, testContractID, maxPageSize, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrListIDPs, errors.New("internal server error"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to list IDPs.*` +
						regexp.QuoteMeta(`Failed to list identity providers for contract "C-0N7RAC7": list idps failed: request failed: internal server error`)),
				},
			},
		},
		"error - ListIDPDirectories API failure names the IDP": {
			init: func(m *eaa.Mock) {
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					IDPs: []eaa.IDPData{
						{Name: "Okta IDP", UUIDURL: "okta-idp-uuid"},
					},
				}, nil).Once()

				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 0, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrListIDPDirectories, errors.New("directory fetch failed"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to list IDP directories.*` +
						regexp.QuoteMeta(`Failed to retrieve directories for IDP "Okta IDP" (uuid: "okta-idp-uuid"): list idp directories failed: request failed: directory fetch failed`)),
				},
			},
		},
		"error - ListIDPDirectories fails on second IDP": {
			init: func(m *eaa.Mock) {
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					IDPs: []eaa.IDPData{
						{Name: "IDP 1", UUIDURL: "idp-1-uuid"},
						{Name: "IDP 2", UUIDURL: "idp-2-uuid"},
					},
				}, nil).Once()

				mockListIDPDirectories(m, "idp-1-uuid", testContractID, 0, &eaa.ListIDPDirectoriesResponse{
					Directories: []eaa.DirectoryData{},
				}, nil).Once()

				mockListIDPDirectories(m, "idp-2-uuid", testContractID, 0, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrListIDPDirectories, errors.New("api error on second idp"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					// Names the failing IDP, not the one that succeeded before it.
					ExpectError: tst.ErrPattern(`(?s)Unable to list IDP directories.*` +
						regexp.QuoteMeta(`Failed to retrieve directories for IDP "IDP 2" (uuid: "idp-2-uuid"): list idp directories failed: request failed: api error on second idp`)),
				},
			},
		},
		"error - IDP deleted between the listing and its directories call": {
			init: func(m *eaa.Mock) {
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					IDPs: []eaa.IDPData{
						{Name: "Okta IDP", UUIDURL: "okta-idp-uuid"},
					},
				}, nil).Once()

				// A 404 here means the IDP vanished mid-read, which is inherent
				// to the per-IDP fan-out and is fixed by re-running.
				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 0, nil,
					fmt.Errorf("%w: %w", eaa.ErrListIDPDirectories, &eaa.Error{
						StatusCode: http.StatusNotFound,
						Title:      "Not Found",
						Detail:     "idp not found",
					})).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					ExpectError: tst.ErrPattern(`(?s)IDP No Longer Exists.*` +
						regexp.QuoteMeta(`IDP "Okta IDP" (uuid: "okta-idp-uuid") was deleted while its directories were being read. Re-run the operation to refresh the list.`)),
				},
			},
		},
		"error - ListIDPDirectories fails on the second page": {
			init: func(m *eaa.Mock) {
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					IDPs: []eaa.IDPData{
						{Name: "Okta IDP", UUIDURL: "okta-idp-uuid"},
					},
				}, nil).Once()

				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 0, &eaa.ListIDPDirectoriesResponse{
					Meta: eaa.PaginationMeta{Limit: 1, Next: ptr.To("/crux/v1/mgmt-pop/idp/okta-idp-uuid/directories?offset=1"), TotalCount: 2},
					Directories: []eaa.DirectoryData{
						{Name: "Cloud Directory", UUID: "cloud-dir-uuid", Groups: []eaa.GroupData{}},
					},
				}, nil).Once()

				// The directories collected from page 1 must not be kept.
				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 1, nil,
					fmt.Errorf("%w: request failed: %w", eaa.ErrListIDPDirectories, errors.New("internal server error"))).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					ExpectError: tst.ErrPattern(`(?s)Unable to list IDP directories.*` +
						regexp.QuoteMeta(`Failed to retrieve directories for IDP "Okta IDP" (uuid: "okta-idp-uuid"): list idp directories failed: request failed: internal server error`)),
				},
			},
		},
		"error - IDP deleted while its second page of directories is read": {
			init: func(m *eaa.Mock) {
				mockListIDPs(m, testContractID, 0, &eaa.ListIDPsResponse{
					IDPs: []eaa.IDPData{
						{Name: "Okta IDP", UUIDURL: "okta-idp-uuid"},
					},
				}, nil).Once()

				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 0, &eaa.ListIDPDirectoriesResponse{
					Meta: eaa.PaginationMeta{Limit: 1, Next: ptr.To("/crux/v1/mgmt-pop/idp/okta-idp-uuid/directories?offset=1"), TotalCount: 2},
					Directories: []eaa.DirectoryData{
						{Name: "Cloud Directory", UUID: "cloud-dir-uuid", Groups: []eaa.GroupData{}},
					},
				}, nil).Once()

				// The 404 branch must apply to every page, not just the first.
				mockListIDPDirectories(m, "okta-idp-uuid", testContractID, 1, nil,
					fmt.Errorf("%w: %w", eaa.ErrListIDPDirectories, &eaa.Error{
						StatusCode: http.StatusNotFound,
						Title:      "Not Found",
						Detail:     "idp not found",
					})).Once()
			},
			steps: []resource.TestStep{
				{
					Config: testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps.tf"),
					ExpectError: tst.ErrPattern(`(?s)IDP No Longer Exists.*` +
						regexp.QuoteMeta(`IDP "Okta IDP" (uuid: "okta-idp-uuid") was deleted while its directories were being read. Re-run the operation to refresh the list.`)),
				},
			},
		},
		"error - contract_id is required": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps_missing_contract.tf"),
					ExpectError: regexp.MustCompile(`The argument "contract_id" is required, but no definition was found`),
				},
			},
		},
		"error - empty contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps_empty_contract.tf"),
					ExpectError: regexp.MustCompile(`Attribute contract_id string length must be at least 1`),
				},
			},
		},
		"error - whitespace-only contract_id is rejected": {
			steps: []resource.TestStep{
				{
					Config:      testutils.LoadFixtureString(t, "testdata/TestDataIdps/data_idps_blank_contract.tf"),
					ExpectError: regexp.MustCompile(`Attribute contract_id must not be blank`),
				},
			},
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
				ProtoV6ProviderFactories: testutils.NewTestProtoV6ProviderFactory(client, NewSubprovider()),
				Steps:                    tc.steps,
			})

			client.EAA.AssertExpectations(t)
		})
	}
}
