package clientlists

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"testing"

	"github.com/akamai/AkamaiOPEN-edgegrid-golang/v15/pkg/clientlists"
	"github.com/akamai/terraform-provider-akamai/v12/pkg/common/testutils"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/assert"
)

func TestResourceClientList(t *testing.T) {
	t.Parallel()
	type listAttributes struct {
		ListID, Name, Notes, Type, ContractID string
		Tags                                  []string
		GroupID                               int
		Version                               int
		ItemsCount                            int
		Items                                 []clientlists.ListItemPayload
	}

	const testDir = "testData/TestResClientList"

	var (
		updateAPIError         = "{\n      \"type\": \"https://problems.luna.akamaiapis.net/client-list-api/error-types/INVALID-INPUT-ERROR\",\n       \"status\": 400,\n       \"title\": \"Invalid Input Error\",\n       \"detail\": \"Validation failed: tags: tags exceeds max size of 5 entries\",\n       \"instance\": \"https://problems.luna.akamaiapis.net/client-list-api/error-instances/9ff3649993cb002b\",\n       \"\n }\n"
		getAPIError            = "{\n      \"status\": \"403\",\n       \n }\n"
		cannotUseUserTypeError = "{\n    \"type\": \"https://problems.luna.akamaiapis.net/client-list/error-types/FORBIDDEN-OPERATION\",\n    \"status\": 403,\n    \"title\": \"This operation is invalid\",\n    \"detail\": \"You can't use user type.\",\n    \"instance\": \"https://problems.luna.akamaiapis.net/client-list/error-instances/b05836b02f8d74f2\"\n}"

		mapItemsPayloadToContent = func(items []clientlists.ListItemPayload) []clientlists.ListItemContent {
			result := make([]clientlists.ListItemContent, 0, len(items))
			for _, v := range items {
				result = append(result, clientlists.ListItemContent{
					Value:          v.Value,
					Description:    v.Description,
					Tags:           v.Tags,
					ExpirationDate: v.ExpirationDate,
				})
			}
			return result
		}

		mapKeyValuesItemsPayloadToContent = func(items []clientlists.ListItemPayload) []clientlists.ListItemContent {
			result := make([]clientlists.ListItemContent, 0, len(items))
			for _, v := range items {
				result = append(result, clientlists.ListItemContent{
					Key:            v.Key,
					Values:         v.Values,
					Description:    v.Description,
					Tags:           v.Tags,
					ExpirationDate: v.ExpirationDate,
				})
			}
			return result
		}

		expectCreateList = func(client *clientlists.Mock, req clientlists.CreateClientListRequest) *clientlists.CreateClientListResponse {

			createResponse := clientlists.CreateClientListResponse{
				ListContent: clientlists.ListContent{
					ListID:     "1_AB",
					Name:       req.Name,
					Notes:      req.Notes,
					Tags:       req.Tags,
					Type:       req.Type,
					Version:    1,
					ItemsCount: int64(len(req.Items)),
				},
				ContractID: req.ContractID,
				GroupID:    req.GroupID,
				GroupName:  "Group-Name",
				Items:      mapItemsPayloadToContent(req.Items),
			}

			client.On("CreateClientList", testutils.MockContext, req).Return(&createResponse, nil).Once()
			return &createResponse
		}
		expectAPIErrorWithCreateList = func(client *clientlists.Mock, req clientlists.CreateClientListRequest) {
			err := errors.New(cannotUseUserTypeError)
			client.On("CreateClientList", testutils.MockContext, req).Return(nil, err).Once()
		}

		expectUpdateList = func(client *clientlists.Mock, listType clientlists.ClientListType, itemsCount int64, req clientlists.UpdateClientListRequest) *clientlists.UpdateClientListResponse {

			updateResponse := clientlists.UpdateClientListResponse{
				ListContent: clientlists.ListContent{
					ListID:     "1_AB",
					Name:       req.Name,
					Notes:      req.Notes,
					Tags:       req.Tags,
					Type:       listType,
					Version:    1,
					ItemsCount: itemsCount,
				},
			}

			client.On("UpdateClientList", testutils.MockContext, req).Return(&updateResponse, nil).Once()
			return &updateResponse
		}

		expectUpdateListItems = func(client *clientlists.Mock, req clientlists.UpdateClientListItemsRequest) *clientlists.UpdateClientListItemsResponse {
			appended := make([]clientlists.ListItemContent, 0, len(req.Append))
			for _, v := range req.Append {
				appended = append(appended, clientlists.ListItemContent{
					Value:          v.Value,
					Description:    v.Description,
					Tags:           v.Tags,
					ExpirationDate: v.ExpirationDate,
				})
			}
			updated := make([]clientlists.ListItemContent, 0, len(req.Update))
			for _, v := range req.Update {
				updated = append(updated, clientlists.ListItemContent{
					Value:          v.Value,
					Description:    v.Description,
					Tags:           v.Tags,
					ExpirationDate: v.ExpirationDate,
				})
			}
			deleted := make([]clientlists.ListItemContent, 0, len(req.Delete))
			for _, v := range req.Delete {
				deleted = append(deleted, clientlists.ListItemContent{
					Value:          v.Value,
					Description:    v.Description,
					Tags:           v.Tags,
					ExpirationDate: v.ExpirationDate,
				})
			}

			updateResponse := clientlists.UpdateClientListItemsResponse{
				Appended: appended,
				Updated:  updated,
				Deleted:  deleted,
			}

			client.On("UpdateClientListItems", testutils.MockContext, req).Return(&updateResponse, nil).Once()
			return &updateResponse
		}

		expectReadList = func(client *clientlists.Mock, list clientlists.ListContent, items []clientlists.ListItemContent, callTimes int) {
			clientListGetReq := clientlists.GetClientListRequest{
				ListID:       list.ListID,
				IncludeItems: true,
			}

			clientList := clientlists.GetClientListResponse{
				ListContent: list,
				Items:       items,
				ContractID:  "12_ABC",
				GroupID:     12,
			}
			client.On("GetClientList", testutils.MockContext, clientListGetReq).Return(&clientList, nil).Times(callTimes)
		}

		expectReadItems = func(client *clientlists.Mock, list clientlists.ListContent, items []clientlists.ListItemContent, callTimes int) {
			clientListItemsGetReq := clientlists.GetClientListItemsRequest{
				ListID: list.ListID,
			}

			clientList := clientlists.GetClientListItemsResponse{
				Items: items,
			}
			client.On("GetClientListItems", testutils.MockContext, clientListItemsGetReq).Return(&clientList, nil).Times(callTimes)
		}

		expectTranslateUsernames = func(client *clientlists.Mock, usernames []string, usernamesToID map[string]string, callTimes int) {
			request := clientlists.TranslateUsernamesRequest(usernames)
			response := clientlists.TranslateUsernamesResponse(usernamesToID)
			client.On("TranslateUsernames", testutils.MockContext, request).Return(&response, nil).Times(callTimes)
		}

		expectDeleteList = func(client *clientlists.Mock, list clientlists.ListContent) {
			clientListDeleteReq := clientlists.DeleteClientListRequest{
				ListID: list.ListID,
			}
			client.On("DeleteClientList", testutils.MockContext, clientListDeleteReq).Return(nil).Once()
		}

		expectAPIErrorWithUpdateList = func(client *clientlists.Mock, req clientlists.UpdateClientListRequest) {
			err := errors.New(updateAPIError)
			client.On("UpdateClientList", testutils.MockContext, req).Return(nil, err).Once()
		}

		expectAPIErrorWithGetList = func(client *clientlists.Mock, req clientlists.GetClientListRequest) {
			err := errors.New(getAPIError)
			client.On("GetClientList", testutils.MockContext, req).Return(nil, err).Once()
		}

		checkAttributes = func(attrs listAttributes) resource.TestCheckFunc {
			resourceName := "akamai_clientlist_list.test_list"
			checks := []resource.TestCheckFunc{
				resource.TestCheckResourceAttr(resourceName, "list_id", attrs.ListID),
				resource.TestCheckResourceAttr(resourceName, "name", attrs.Name),
				resource.TestCheckResourceAttr(resourceName, "notes", attrs.Notes),
				resource.TestCheckResourceAttr(resourceName, "type", attrs.Type),
				resource.TestCheckResourceAttr(resourceName, "tags.#", strconv.Itoa(len(attrs.Tags))),
				resource.TestCheckResourceAttr(resourceName, "contract_id", attrs.ContractID),
				resource.TestCheckResourceAttr(resourceName, "group_id", strconv.Itoa(attrs.GroupID)),
				resource.TestCheckResourceAttr(resourceName, "version", strconv.Itoa(attrs.Version)),
				resource.TestCheckResourceAttr(resourceName, "items_count", strconv.Itoa(attrs.ItemsCount)),
				resource.TestCheckResourceAttr(resourceName, "items.#", strconv.Itoa(len(attrs.Items))),
			}

			return resource.ComposeAggregateTestCheckFunc(checks...)
		}

		item3WithUserID = clientlists.ListItemPayload{
			Value:       "e164394a-5ae1-4208-8487-1ac0f368ecf3",
			Description: "Item 3 Desc",
			Tags:        []string{"item3Tag2", "item3Tag1"},
		}

		item2WithUserID = clientlists.ListItemPayload{
			Value:          "07e29045-7739-4bd9-8cfb-9f118e000337",
			ExpirationDate: "2026-12-26T01:00:00+00:00",
			Tags:           []string{},
		}

		item1WithUserID = clientlists.ListItemPayload{
			Value:       "3a453537-faa8-4525-b5db-022447bbbf2a",
			Description: "Item 1 Desc",
			Tags:        []string{"item1Tag2", "item1Tag1"},
		}

		asnItems = []clientlists.ListItemPayload{
			{Value: "1", Description: "Item 1 Desc", Tags: []string{"item1Tag2", "item1Tag1"}},
			{Value: "123", ExpirationDate: "2026-12-26T01:00:00+00:00", Tags: []string{}},
			{Value: "12", Description: "Item 12 Desc", Tags: []string{"item12Tag1", "item12Tag2"}},
		}

		asnUpdatedItems = []clientlists.ListItemPayload{
			{Value: "1", Description: "Item 1 Desc", Tags: []string{"item1Tag2", "item1Tag1"}},
			{Value: "12", Description: "Item 12 Desc Updated", Tags: []string{"item12Tag1", "item12Tag2"}},
			{Value: "1234", Description: "Item 1234 Desc", Tags: []string{"1234Tag"}},
		}

		userUsernameItems = []clientlists.ListItemPayload{
			{Value: "user2", ExpirationDate: "2026-12-26T01:00:00+00:00", Tags: []string{}},
			{Value: "user3", Description: "Item 3 Desc", Tags: []string{"item3Tag2", "item3Tag1"}},
			{Value: "user1", Description: "Item 1 Desc", Tags: []string{"item1Tag2", "item1Tag1"}},
		}

		userUserIDItems = []clientlists.ListItemPayload{item3WithUserID, item2WithUserID, item1WithUserID}

		userMixItems = []clientlists.ListItemPayload{
			{Value: "user3", Description: "Item 3 Desc", Tags: []string{"item3Tag2", "item3Tag1"}},
			item2WithUserID,
			item1WithUserID,
		}

		userMixUpdatedItems = []clientlists.ListItemPayload{
			{Value: "user3", Description: "Item 3 Desc Updated", Tags: []string{"item3Tag2", "item3Tag1"}},
			item2WithUserID,
			{Value: "sales@ubs.com", Description: "Item 1 Desc", Tags: []string{"item1Tag2", "item1Tag1"}},
		}

		domainItems = []clientlists.ListItemPayload{
			{Value: "b.com", Description: "Domain b", Tags: []string{}},
			{Value: "a.com", Description: "Domain a", Tags: []string{}},
			{Value: "c.com", Description: "Domain c", Tags: []string{}},
		}

		rhnvItems = []clientlists.ListItemPayload{
			{Key: "header1", Values: []string{"val1"}, Description: "Header 1 Desc", Tags: []string{}},
			{Key: "header3", Values: []string{"val3"}, ExpirationDate: "2026-12-26T01:00:00+00:00", Tags: []string{}},
			{Key: "header2", Values: []string{"val2"}, Description: "Header 2 Desc", Tags: []string{}},
		}

		rhnvUpdatedItems = []clientlists.ListItemPayload{
			{Key: "header1", Values: []string{"val1"}, Description: "Header 1 Desc Updated", Tags: []string{}},
			{Key: "header2", Values: []string{"val2"}, Description: "Header 2 Desc", Tags: []string{}},
			{Key: "header4", Values: []string{"val4"}, Description: "Header 4 Desc", Tags: []string{}},
		}

		listUpdateTestCase = func(listType clientlists.ClientListType, typeString, createFixtureFile, updateFixtureFile string) clientListTestCase {
			return clientListTestCase{
				init: func(client *clientlists.Mock) {
					clientList := expectCreateList(client, clientlists.CreateClientListRequest{
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       listType,
						ContractID: "12_ABC",
						GroupID:    12,
						Items:      []clientlists.ListItemPayload{},
					})
					expectReadList(client, clientList.ListContent, []clientlists.ListItemContent{}, 3)
					updateResponse := expectUpdateList(client, listType, 0, clientlists.UpdateClientListRequest{
						UpdateClientList: clientlists.UpdateClientList{
							Name:  "List Name Updated",
							Notes: "List Notes Updated",
							Tags:  []string{"a", "c", "d"},
						},
						ListID: clientList.ListID,
					})
					expectReadList(client, updateResponse.ListContent, []clientlists.ListItemContent{}, 2)
					expectDeleteList(client, clientList.ListContent)
				},
				steps: []resource.TestStep{
					{
						Config: loadFixtureString(fmt.Sprintf("%s/%s", testDir, createFixtureFile)),
						Check: checkAttributes(listAttributes{
							ListID:     "1_AB",
							Name:       "List Name",
							Notes:      "List Notes",
							Tags:       []string{"a", "b"},
							Type:       typeString,
							ContractID: "12_ABC",
							GroupID:    12,
							Version:    1,
							ItemsCount: 0,
						}),
					},
					{
						Config: loadFixtureString(fmt.Sprintf("%s/%s", testDir, updateFixtureFile)),
						Check: checkAttributes(listAttributes{
							ListID:     "1_AB",
							Name:       "List Name Updated",
							Notes:      "List Notes Updated",
							Tags:       []string{"a", "c", "d"},
							Type:       typeString,
							ContractID: "12_ABC",
							GroupID:    12,
							Version:    1,
							ItemsCount: 0,
						}),
					},
				},
			}
		}
	)

	tests := map[string]clientListTestCase{
		"Create a new client list": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.ASN,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      []clientlists.ListItemPayload{},
				})
				expectReadList(client, clientList.ListContent, []clientlists.ListItemContent{}, 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "ASN",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: 0,
						Items:      []clientlists.ListItemPayload{},
					}),
				},
			},
		},

		"Update client list": listUpdateTestCase(clientlists.ASN, "ASN", "list_create.tf", "list_update.tf"),
		"Update client list not expected when empty tags list removed": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{},
					Type:       clientlists.IP,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      []clientlists.ListItemPayload{},
				})
				expectReadList(client, clientList.ListContent, []clientlists.ListItemContent{}, 4)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_create_empty_tags.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Type:       "IP",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: 0,
					}),
				},
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_update_remove_tags.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{},
						Type:       "IP",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: 0,
					}),
				},
			},
		},
		"Get client list returns an API error": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.ASN,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      []clientlists.ListItemPayload{},
				})

				expectAPIErrorWithGetList(client, clientlists.GetClientListRequest{
					ListID:       clientList.ListID,
					IncludeItems: true,
				})
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/list_create.tf", testDir)),
					ExpectError: regexp.MustCompile(getAPIError),
				},
			},
		},
		"Update client list returns an API error": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.ASN,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      []clientlists.ListItemPayload{},
				})
				expectReadList(client, clientList.ListContent, []clientlists.ListItemContent{}, 3)

				expectAPIErrorWithUpdateList(client, clientlists.UpdateClientListRequest{
					UpdateClientList: clientlists.UpdateClientList{
						Name:  "List Name Updated",
						Notes: "List Notes Updated",
						Tags:  []string{"a", "c", "d"},
					},
					ListID: clientList.ListID,
				})
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "ASN",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: 0,
					}),
				},
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/list_update.tf", testDir)),
					ExpectError: regexp.MustCompile(updateAPIError),
				},
			},
		},

		"Create a new client list with items": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.ASN,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      asnItems,
				})
				expectReadList(client, clientList.ListContent, mapItemsPayloadToContent(asnItems), 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_and_items_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "ASN",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: len(asnItems),
						Items:      asnItems,
					}),
				},
			},
		},
		"Create a client list with item expiration_date in UTC designator format, API returns zero UTC offset format - no diff": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.IP,
					ContractID: "12_ABC",
					GroupID:    12,
					Items: []clientlists.ListItemPayload{
						{Value: "2.2.2.2", Description: "Item 2 Desc", Tags: []string{"blue", "red"}, ExpirationDate: "2028-09-06T15:58:39.225Z"},
					},
				})
				expectReadList(client, clientList.ListContent, []clientlists.ListItemContent{
					{Value: "2.2.2.2", Description: "Item 2 Desc", Tags: []string{"blue", "red"}, ExpirationDate: "2028-09-06T15:58:39.225+00:00"},
				}, 3)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString("testData/TestResClientList/list_items_expiration_date_utc_designator.tf"),
					Check: resource.TestCheckTypeSetElemNestedAttrs("akamai_clientlist_list.test_list", "items.*", map[string]string{
						"value":           "2.2.2.2",
						"expiration_date": "2028-09-06T15:58:39.225+00:00",
					}),
				},
				{
					Config:   loadFixtureString("testData/TestResClientList/list_items_expiration_date_utc_designator.tf"),
					PlanOnly: true,
				},
			},
		},
		"Create a client list with item expiration_date in zero UTC offset format - no diff": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.IP,
					ContractID: "12_ABC",
					GroupID:    12,
					Items: []clientlists.ListItemPayload{
						{Value: "2.2.2.2", Description: "Item 2 Desc", Tags: []string{"blue", "red"}, ExpirationDate: "2028-09-06T15:58:39.225+00:00"},
					},
				})
				expectReadList(client, clientList.ListContent, []clientlists.ListItemContent{
					{Value: "2.2.2.2", Description: "Item 2 Desc", Tags: []string{"blue", "red"}, ExpirationDate: "2028-09-06T15:58:39.225+00:00"},
				}, 3)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString("testData/TestResClientList/list_items_expiration_date_utc_offset.tf"),
					Check: resource.TestCheckTypeSetElemNestedAttrs("akamai_clientlist_list.test_list", "items.*", map[string]string{
						"value":           "2.2.2.2",
						"expiration_date": "2028-09-06T15:58:39.225+00:00",
					}),
				},
				{
					Config:   loadFixtureString("testData/TestResClientList/list_items_expiration_date_utc_offset.tf"),
					PlanOnly: true,
				},
			},
		},
		"Update client list items and list": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.ASN,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      asnItems,
				})
				expectReadList(client, clientList.ListContent, mapItemsPayloadToContent(asnItems), 4)
				updateResponse := expectUpdateList(client, clientlists.ASN, 3, clientlists.UpdateClientListRequest{
					UpdateClientList: clientlists.UpdateClientList{
						Name:  "List Name Updated",
						Notes: "List Notes Updated",
						Tags:  []string{"a", "c", "d"},
					},
					ListID: clientList.ListID,
				})
				expectUpdateListItems(client, clientlists.UpdateClientListItemsRequest{
					ListID: clientList.ListID,
					UpdateClientListItems: clientlists.UpdateClientListItems{
						Append: []clientlists.ListItemPayload{
							{
								Value:       "1234",
								Description: "Item 1234 Desc",
								Tags:        []string{"1234Tag"},
							},
						},
						Update: []clientlists.ListItemPayload{
							{
								Value:       "12",
								Description: "Item 12 Desc Updated",
								Tags:        []string{"item12Tag1", "item12Tag2"},
							},
						},
						Delete: []clientlists.ListItemPayload{
							{
								Value: "123",
							},
						},
					},
				})
				expectReadList(client, updateResponse.ListContent, mapItemsPayloadToContent(asnUpdatedItems), 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_and_items_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "ASN",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: 3,
						Items:      asnItems,
					}),
				},
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_and_items_update.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name Updated",
						Notes:      "List Notes Updated",
						Tags:       []string{"a", "c", "d"},
						Type:       "ASN",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: 3,
						Items:      asnUpdatedItems,
					}),
				},
			},
		},

		"Update client list items only": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.ASN,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      asnItems,
				})
				expectReadList(client, clientList.ListContent, mapItemsPayloadToContent(asnItems), 4)
				expectUpdateListItems(client, clientlists.UpdateClientListItemsRequest{
					ListID: clientList.ListID,
					UpdateClientListItems: clientlists.UpdateClientListItems{
						Append: []clientlists.ListItemPayload{
							{
								Value:       "1234",
								Description: "Item 1234 Desc",
								Tags:        []string{"1234Tag"},
							},
						},
						Update: []clientlists.ListItemPayload{
							{
								Value:       "12",
								Description: "Item 12 Desc Updated",
								Tags:        []string{"item12Tag1", "item12Tag2"},
							},
						},
						Delete: []clientlists.ListItemPayload{
							{
								Value: "123",
							},
						},
					},
				})
				expectReadList(client, clientList.ListContent, mapItemsPayloadToContent(asnUpdatedItems), 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_and_items_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "ASN",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: 3,
						Items:      asnItems,
					}),
				},
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_items_only_update.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "ASN",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: 3,
						Items:      asnUpdatedItems,
					}),
				},
			},
		},
		"Update items set new computed version": {
			init: func(client *clientlists.Mock) {
				items := append([]clientlists.ListItemPayload{},
					clientlists.ListItemPayload{
						Value:       "1",
						Description: "Item 1 Desc",
						Tags:        []string{"item1Tag2", "item1Tag1"},
					})
				var updatedItems []clientlists.ListItemPayload

				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.ASN,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      items,
				})
				expectReadList(client, clientList.ListContent, mapItemsPayloadToContent(items), 4)
				expectUpdateListItems(client, clientlists.UpdateClientListItemsRequest{
					ListID: clientList.ListID,
					UpdateClientListItems: clientlists.UpdateClientListItems{
						Append: []clientlists.ListItemPayload{},
						Update: []clientlists.ListItemPayload{},
						Delete: []clientlists.ListItemPayload{{Value: "1"}},
					},
				})
				// Update version
				updatedClientList := clientList.ListContent
				updatedClientList.Version = 2

				expectReadList(client, updatedClientList, mapItemsPayloadToContent(updatedItems), 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_and_items_create_one_item.tf", testDir)),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckOutput("version", "1"),
					),
				},
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_items_update_compute_version.tf", testDir)),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckOutput("version", "2"),
					),
				},
			},
		},
		"Update items NOT set new computed version": {
			init: func(client *clientlists.Mock) {
				items := append([]clientlists.ListItemPayload{},
					clientlists.ListItemPayload{
						Value:       "1",
						Description: "Item 1 Desc",
						Tags:        []string{"item1Tag2", "item1Tag1"},
					})
				updatedItems := append([]clientlists.ListItemPayload{},
					clientlists.ListItemPayload{
						Value: "1",
					})

				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.ASN,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      items,
				})
				expectReadList(client, clientList.ListContent, mapItemsPayloadToContent(items), 4)
				expectUpdateListItems(client, clientlists.UpdateClientListItemsRequest{
					ListID: clientList.ListID,
					UpdateClientListItems: clientlists.UpdateClientListItems{
						Append: []clientlists.ListItemPayload{},
						Update: []clientlists.ListItemPayload{
							{
								Value: "1",
								Tags:  []string{},
							},
						},
						Delete: []clientlists.ListItemPayload{},
					},
				})
				expectReadList(client, clientList.ListContent, mapItemsPayloadToContent(updatedItems), 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_and_items_create_one_item.tf", testDir)),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckOutput("version", "1"),
					),
				},
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_items_update_not_compute_version.tf", testDir)),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckOutput("version", "1"),
					),
				},
			},
		},

		"Create list with duplicate items fails": {
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/list_and_duplicate_items_create.tf", testDir)),
					ExpectError: regexp.MustCompile("Error: 'Items' collection contains duplicate values for 'value' field. Duplicate value: 12"),
				},
			},
		},
		"Import clientlist resource": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.ASN,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      []clientlists.ListItemPayload{},
				})
				expectReadList(client, clientList.ListContent, []clientlists.ListItemContent{}, 3)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/list_create.tf", testDir)),
				},
				{
					ImportState:       true,
					ImportStateVerify: true,
					ImportStateId:     "1_AB",
					ResourceName:      "akamai_clientlist_list.test_list",
				},
			},
		},
		"Create a new USER type client list without items - no username translation": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.USER,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      []clientlists.ListItemPayload{},
				})
				expectReadList(client, clientList.ListContent, []clientlists.ListItemContent{}, 2)
				expectReadItems(client, clientList.ListContent, []clientlists.ListItemContent{}, 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/user_type_list_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "USER_ID",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: 0,
						Items:      []clientlists.ListItemPayload{},
					}),
				},
			},
		},

		"Create a new USER type client list with items - Username as value, require username translation": {
			init: func(client *clientlists.Mock) {
				itemsWithUserIDValues := append([]clientlists.ListItemPayload{},
					item3WithUserID,
					item1WithUserID,
					item2WithUserID)

				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.USER,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      userUsernameItems,
				})
				expectReadList(client, clientList.ListContent, mapItemsPayloadToContent(itemsWithUserIDValues), 2)
				expectReadItems(client, clientList.ListContent, []clientlists.ListItemContent{}, 2)
				expectTranslateUsernames(client, []string{"user2", "user3", "user1"},
					map[string]string{
						"user1": "3a453537-faa8-4525-b5db-022447bbbf2a",
						"user2": "07e29045-7739-4bd9-8cfb-9f118e000337",
						"user3": "e164394a-5ae1-4208-8487-1ac0f368ecf3",
					}, 3)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/user_type_list_and_items_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "USER_ID",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: len(userUsernameItems),
						Items:      userUsernameItems,
					}),
				},
			},
		},
		"Create a new USER type client list with items - UserID as value, no username translation": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.USER,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      userUserIDItems,
				})
				expectReadList(client, clientList.ListContent, mapItemsPayloadToContent(userUserIDItems), 2)
				expectReadItems(client, clientList.ListContent, []clientlists.ListItemContent{}, 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/user_type_list_and_items_user_id_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "USER_ID",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: len(userUserIDItems),
						Items:      userUserIDItems,
					}),
				},
			},
		},
		"Create a new USER type client list with items - mix UserID, Username as value, require username translation": {
			init: func(client *clientlists.Mock) {
				itemsWithUserIDValues := append([]clientlists.ListItemPayload{},
					item3WithUserID,
					item2WithUserID,
					item1WithUserID)

				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.USER,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      userMixItems,
				})
				expectReadList(client, clientList.ListContent, mapItemsPayloadToContent(itemsWithUserIDValues), 2)
				expectReadItems(client, clientList.ListContent, []clientlists.ListItemContent{}, 2)
				expectTranslateUsernames(client, []string{"user3"},
					map[string]string{
						"user3": "e164394a-5ae1-4208-8487-1ac0f368ecf3",
					}, 3)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/user_type_list_and_items_mix_username_user_id_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "USER_ID",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: len(userMixItems),
						Items:      userMixItems,
					}),
				},
			},
		},

		"Update USER type client list items and list - mix UserID, Username as value, require username translation": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.USER,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      userMixItems,
				})
				expectReadList(client, clientList.ListContent, mapItemsPayloadToContent(userMixItems), 4)
				expectReadItems(client, clientList.ListContent, []clientlists.ListItemContent{}, 5)
				expectTranslateUsernames(client, []string{"user3"},
					map[string]string{
						"user3": "e164394a-5ae1-4208-8487-1ac0f368ecf3",
					}, 4)

				updateResponse := expectUpdateList(client, clientlists.USER, 3, clientlists.UpdateClientListRequest{
					UpdateClientList: clientlists.UpdateClientList{
						Name:  "List Name Updated",
						Notes: "List Notes Updated",
						Tags:  []string{"a", "c", "d"},
					},
					ListID: clientList.ListID,
				})
				expectUpdateListItems(client, clientlists.UpdateClientListItemsRequest{
					ListID: clientList.ListID,
					UpdateClientListItems: clientlists.UpdateClientListItems{
						Append: []clientlists.ListItemPayload{
							{
								Value:       "sales@ubs.com",
								Description: "Item 1 Desc",
								Tags:        []string{"item1Tag2", "item1Tag1"},
							},
						},
						Update: []clientlists.ListItemPayload{
							{
								Value:       "user3",
								Description: "Item 3 Desc Updated",
								Tags:        []string{"item3Tag2", "item3Tag1"},
							},
						},
						Delete: []clientlists.ListItemPayload{
							{
								Value: "3a453537-faa8-4525-b5db-022447bbbf2a",
							},
						},
					},
				})
				expectReadList(client, updateResponse.ListContent, mapItemsPayloadToContent(userMixUpdatedItems), 2)
				expectTranslateUsernames(client, []string{"sales@ubs.com", "user3"},
					map[string]string{
						"sales@ubs.com": "c99dddc8-ef8f-46d5-93ee-e85f7aeb0b9a",
						"user3":         "e164394a-5ae1-4208-8487-1ac0f368ecf3",
					}, 3)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/user_type_list_and_items_mix_username_user_id_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "USER_ID",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: len(userMixItems),
						Items:      userMixItems,
					}),
				},
				{
					Config: loadFixtureString(fmt.Sprintf("%s/user_type_list_and_items_mix_username_user_id_update.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name Updated",
						Notes:      "List Notes Updated",
						Tags:       []string{"a", "c", "d"},
						Type:       "USER_ID",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: 3,
						Items:      userMixUpdatedItems,
					}),
				},
			},
		},
		"Create a new USER type client list without permission - returns an 403 API error": {
			init: func(client *clientlists.Mock) {
				expectAPIErrorWithCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.USER,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      []clientlists.ListItemPayload{},
				})
			},
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/user_type_list_create.tf", testDir)),
					ExpectError: regexp.MustCompile(cannotUseUserTypeError),
				},
			},
		},
		"Create a new domain type client list": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.DOMAIN,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      []clientlists.ListItemPayload{},
				})
				expectReadList(client, clientList.ListContent, []clientlists.ListItemContent{}, 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/domain_type_list_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "DOMAIN",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: 0,
						Items:      []clientlists.ListItemPayload{},
					}),
				},
			},
		},
		"Update domain type client list": listUpdateTestCase(clientlists.DOMAIN, "DOMAIN", "domain_type_list_create.tf", "domain_type_list_update.tf"),
		"Create a new domain type client list with items": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.DOMAIN,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      domainItems,
				})
				expectReadList(client, clientList.ListContent, mapItemsPayloadToContent(domainItems), 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/domain_type_list_and_items_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "DOMAIN",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: len(domainItems),
						Items:      domainItems,
					}),
				},
			},
		},

		"Create a new REQUEST_HEADER_NAME_VALUE type client list": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.RequestHeaderNameValue,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      []clientlists.ListItemPayload{},
				})
				expectReadList(client, clientList.ListContent, []clientlists.ListItemContent{}, 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/rhnv_type_list_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "REQUEST_HEADER_NAME_VALUE",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: 0,
						Items:      []clientlists.ListItemPayload{},
					}),
				},
			},
		},
		"Create a new REQUEST_HEADER_NAME_VALUE type client list with items": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.RequestHeaderNameValue,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      rhnvItems,
				})
				expectReadList(client, clientList.ListContent, mapKeyValuesItemsPayloadToContent(rhnvItems), 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/rhnv_type_list_and_items_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "REQUEST_HEADER_NAME_VALUE",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: len(rhnvItems),
						Items:      rhnvItems,
					}),
				},
			},
		},
		"Update REQUEST_HEADER_NAME_VALUE client list": listUpdateTestCase(clientlists.RequestHeaderNameValue, "REQUEST_HEADER_NAME_VALUE", "rhnv_type_list_create.tf", "rhnv_type_list_update.tf"),
		"Create REQUEST_HEADER_NAME_VALUE list with duplicate key items fails": {
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/rhnv_type_list_and_duplicate_items_create.tf", testDir)),
					ExpectError: regexp.MustCompile("Error: 'Items' collection contains duplicate values for 'key' field. Duplicate value: header1"),
				},
			},
		},
		"Update REQUEST_HEADER_NAME_VALUE client list items": {
			init: func(client *clientlists.Mock) {
				clientList := expectCreateList(client, clientlists.CreateClientListRequest{
					Name:       "List Name",
					Notes:      "List Notes",
					Tags:       []string{"a", "b"},
					Type:       clientlists.RequestHeaderNameValue,
					ContractID: "12_ABC",
					GroupID:    12,
					Items:      rhnvItems,
				})
				updatedListContent := clientlists.ListContent{
					ListID:     clientList.ListID,
					Name:       clientList.Name,
					Notes:      clientList.Notes,
					Tags:       clientList.Tags,
					Type:       clientList.Type,
					Version:    2,
					ItemsCount: int64(len(rhnvUpdatedItems)),
				}
				expectReadList(client, clientList.ListContent, mapKeyValuesItemsPayloadToContent(rhnvItems), 4)
				expectUpdateListItems(client, clientlists.UpdateClientListItemsRequest{
					ListID: clientList.ListID,
					UpdateClientListItems: clientlists.UpdateClientListItems{
						Append: []clientlists.ListItemPayload{
							{Key: "header4", Values: []string{"val4"}, Description: "Header 4 Desc", Tags: []string{}},
						},
						Update: []clientlists.ListItemPayload{
							{Key: "header1", Values: []string{"val1"}, Description: "Header 1 Desc Updated", Tags: []string{}},
						},
						Delete: []clientlists.ListItemPayload{
							{Key: "header3"},
						},
					},
				})
				expectReadList(client, updatedListContent, mapKeyValuesItemsPayloadToContent(rhnvUpdatedItems), 2)
				expectDeleteList(client, clientList.ListContent)
			},
			steps: []resource.TestStep{
				{
					Config: loadFixtureString(fmt.Sprintf("%s/rhnv_type_list_and_items_create.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "REQUEST_HEADER_NAME_VALUE",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    1,
						ItemsCount: len(rhnvItems),
						Items:      rhnvItems,
					}),
				},
				{
					Config: loadFixtureString(fmt.Sprintf("%s/rhnv_type_list_and_items_update.tf", testDir)),
					Check: checkAttributes(listAttributes{
						ListID:     "1_AB",
						Name:       "List Name",
						Notes:      "List Notes",
						Tags:       []string{"a", "b"},
						Type:       "REQUEST_HEADER_NAME_VALUE",
						ContractID: "12_ABC",
						GroupID:    12,
						Version:    2,
						ItemsCount: len(rhnvUpdatedItems),
						Items:      rhnvUpdatedItems,
					}),
				},
			},
		},

		"Create REQUEST_HEADER_NAME_VALUE list item with 'value' field fails": {
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/rhnv_type_item_with_value.tf", testDir)),
					ExpectError: regexp.MustCompile(`invalid item: unsupported field 'value'`),
				},
			},
		},
		"Create REQUEST_HEADER_NAME_VALUE list item with missing 'key' fails": {
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/rhnv_type_item_missing_key.tf", testDir)),
					ExpectError: regexp.MustCompile(`invalid item: missing required field 'key'`),
				},
			},
		},
		"Create REQUEST_HEADER_NAME_VALUE list item with missing 'values' fails": {
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/rhnv_type_item_missing_values.tf", testDir)),
					ExpectError: regexp.MustCompile(`invalid item: missing required field 'values'`),
				},
			},
		},
		"Create ASN list item with 'key' field fails": {
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/asn_type_item_with_key.tf", testDir)),
					ExpectError: regexp.MustCompile(`invalid item: unsupported field 'key'`),
				},
			},
		},
		"Create ASN list item with 'values' field fails": {
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/asn_type_item_with_values.tf", testDir)),
					ExpectError: regexp.MustCompile(`invalid item: unsupported field 'values'`),
				},
			},
		},
		"Create ASN list item with missing 'value' fails": {
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString(fmt.Sprintf("%s/asn_type_item_missing_value.tf", testDir)),
					ExpectError: regexp.MustCompile(`invalid item: missing required field 'value'`),
				},
			},
		},
		"Create list item with invalid 'expiration_date' format fails": {
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString("testData/TestResClientList/list_items_invalid_expiration_date.tf"),
					ExpectError: regexp.MustCompile(regexp.QuoteMeta(`invalid item: field 'expiration_date' must be in ISO 8601 date-time format (e.g., '2028-09-06T15:58:39.225Z' or '2028-09-06T15:58:39.225+00:00'); got '2028-09-06'`)),
				},
			},
		},
		"Create list item with sub-millisecond 'expiration_date' precision fails": {
			steps: []resource.TestStep{
				{
					Config:      loadFixtureString("testData/TestResClientList/list_items_sub_millisecond_expiration_date.tf"),
					ExpectError: regexp.MustCompile(regexp.QuoteMeta(`invalid item: field 'expiration_date' must not be more precise than milliseconds (e.g., '2028-09-06T15:58:39.225Z'); got '2028-09-06T15:58:39.225001Z'`)),
				},
			},
		},
	}

	runClientListSDKTestCases(t, tests)
}

func TestIsVersionUpdateRequired(t *testing.T) {
	t.Parallel()
	t.Run("nil values", func(t *testing.T) {
		t.Parallel()
		required, err := isVersionUpdateRequired(nil, nil, false)
		assert.NoError(t, err)
		assert.False(t, required)

		oldSet := schema.NewSet(valueItemHashFn, []any{})
		required, err = isVersionUpdateRequired(oldSet, nil, false)
		assert.NoError(t, err)
		assert.True(t, required)

		required, err = isVersionUpdateRequired(nil, oldSet, false)
		assert.NoError(t, err)
		assert.True(t, required)
	})

	t.Run("value items - no changes", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2026-12-31",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{"tag1"}),
			},
		})
		newSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2026-12-31",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{"tag1"}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, false)
		assert.NoError(t, err)
		assert.False(t, required)
	})

	t.Run("value items - expiration_date changed", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2026-12-31",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{"tag1"}),
			},
		})
		newSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2027-01-01",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{"tag1"}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, false)
		assert.NoError(t, err)
		assert.True(t, required)
	})

	t.Run("value items - expiration_date in different format but same time (should not trigger update)", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2028-09-06T15:58:39.225+00:00",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})
		newSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2028-09-06T15:58:39.225Z",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{"blue", "red"}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, false)
		assert.NoError(t, err)
		assert.False(t, required)
	})

	t.Run("value items - expiration_date in different format and different time", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2028-09-06T15:58:39.225+00:00",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})
		newSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2028-09-06T15:58:39.225+02:00",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, false)
		assert.NoError(t, err)
		assert.True(t, required)
	})

	t.Run("value items - expiration_date differs by one millisecond", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2028-09-06T15:58:39.225+00:00",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})
		newSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2028-09-06T15:58:39.226Z",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, false)
		assert.NoError(t, err)
		assert.True(t, required)
	})

	t.Run("value items - expiration_date with higher precision and trailing zeros but same time (should not trigger update)", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2028-09-06T15:58:39.225+00:00",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})
		newSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2028-09-06T15:58:39.225000000Z",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, false)
		assert.NoError(t, err)
		assert.False(t, required)
	})

	t.Run("key-value items - expiration_date in different format but same time (should not trigger update)", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(keyValuesItemHashFn, []any{
			map[string]any{
				"key":             "User-Agent",
				"values":          schema.NewSet(schema.HashString, []any{"Mozilla"}),
				"expiration_date": "2028-09-06T15:58:39.225+00:00",
				"description":     "Test header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})
		newSet := schema.NewSet(keyValuesItemHashFn, []any{
			map[string]any{
				"key":             "User-Agent",
				"values":          schema.NewSet(schema.HashString, []any{"Mozilla"}),
				"expiration_date": "2028-09-06T15:58:39.225Z",
				"description":     "Test header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, true)
		assert.NoError(t, err)
		assert.False(t, required)
	})

	t.Run("value items - new item added", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2026-12-31",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})
		newSet := schema.NewSet(valueItemHashFn, []any{
			map[string]any{
				"value":           "1.2.3.4",
				"expiration_date": "2026-12-31",
				"description":     "Test IP",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
			map[string]any{
				"value":           "5.6.7.8",
				"expiration_date": "2026-12-31",
				"description":     "Another IP",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, false)
		assert.NoError(t, err)
		assert.True(t, required)
	})

	t.Run("key-value items - no changes", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(keyValuesItemHashFn, []any{
			map[string]any{
				"key":             "User-Agent",
				"values":          schema.NewSet(schema.HashString, []any{"Mozilla", "Chrome"}),
				"expiration_date": "2026-12-31",
				"description":     "Test header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})
		newSet := schema.NewSet(keyValuesItemHashFn, []any{
			map[string]any{
				"key":             "User-Agent",
				"values":          schema.NewSet(schema.HashString, []any{"Mozilla", "Chrome"}),
				"expiration_date": "2026-12-31",
				"description":     "Test header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, true)
		assert.NoError(t, err)
		assert.False(t, required)
	})

	t.Run("key-value items - values changed", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(keyValuesItemHashFn, []any{
			map[string]any{
				"key":             "User-Agent",
				"values":          schema.NewSet(schema.HashString, []any{"Mozilla", "Chrome"}),
				"expiration_date": "2026-12-31",
				"description":     "Test header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})
		newSet := schema.NewSet(keyValuesItemHashFn, []any{
			map[string]any{
				"key":             "User-Agent",
				"values":          schema.NewSet(schema.HashString, []any{"Firefox", "Safari"}),
				"expiration_date": "2026-12-31",
				"description":     "Test header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, true)
		assert.NoError(t, err)
		assert.True(t, required, "changing values for REQUEST_HEADER_NAME_VALUE should require version update")
	})

	t.Run("key-value items - values order changed (should not trigger update)", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(keyValuesItemHashFn, []any{
			map[string]any{
				"key":             "User-Agent",
				"values":          schema.NewSet(schema.HashString, []any{"Chrome", "Mozilla"}),
				"expiration_date": "2026-12-31",
				"description":     "Test header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})
		newSet := schema.NewSet(keyValuesItemHashFn, []any{
			map[string]any{
				"key":             "User-Agent",
				"values":          schema.NewSet(schema.HashString, []any{"Mozilla", "Chrome"}),
				"expiration_date": "2026-12-31",
				"description":     "Test header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, true)
		assert.NoError(t, err)
		assert.False(t, required, "reordering values should not trigger version update")
	})

	t.Run("key-value items - expiration_date changed", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(keyValuesItemHashFn, []any{
			map[string]any{
				"key":             "User-Agent",
				"values":          schema.NewSet(schema.HashString, []any{"Mozilla", "Chrome"}),
				"expiration_date": "2026-12-31",
				"description":     "Test header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})
		newSet := schema.NewSet(keyValuesItemHashFn, []any{
			map[string]any{
				"key":             "User-Agent",
				"values":          schema.NewSet(schema.HashString, []any{"Mozilla", "Chrome"}),
				"expiration_date": "2027-01-01",
				"description":     "Test header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, true)
		assert.NoError(t, err)
		assert.True(t, required)
	})

	t.Run("key-value items - new key added", func(t *testing.T) {
		t.Parallel()
		oldSet := schema.NewSet(keyValuesItemHashFn, []any{
			map[string]any{
				"key":             "User-Agent",
				"values":          schema.NewSet(schema.HashString, []any{"Mozilla"}),
				"expiration_date": "2026-12-31",
				"description":     "Test header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})
		newSet := schema.NewSet(keyValuesItemHashFn, []any{
			map[string]any{
				"key":             "User-Agent",
				"values":          schema.NewSet(schema.HashString, []any{"Mozilla"}),
				"expiration_date": "2026-12-31",
				"description":     "Test header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
			map[string]any{
				"key":             "Accept",
				"values":          schema.NewSet(schema.HashString, []any{"application/json"}),
				"expiration_date": "2026-12-31",
				"description":     "Accept header",
				"tags":            schema.NewSet(schema.HashString, []any{}),
			},
		})

		required, err := isVersionUpdateRequired(oldSet, newSet, true)
		assert.NoError(t, err)
		assert.True(t, required)
	})
}

func TestShouldUpdateItem(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		payload         clientlists.ListItemPayload
		content         clientlists.ListItemContent
		isKeyValuesItem bool
		expected        bool
	}{
		"value item - no changes": {
			payload:  clientlists.ListItemPayload{Value: "1.1.1.1", Description: "d", ExpirationDate: "2028-09-06T15:58:39.225Z", Tags: []string{"a"}},
			content:  clientlists.ListItemContent{Value: "1.1.1.1", Description: "d", ExpirationDate: "2028-09-06T15:58:39.225Z", Tags: []string{"a"}},
			expected: false,
		},
		"value item - same expiration date with different time zone offset": {
			payload:  clientlists.ListItemPayload{Value: "1.1.1.1", ExpirationDate: "2028-09-06T15:58:39.225Z"},
			content:  clientlists.ListItemContent{Value: "1.1.1.1", ExpirationDate: "2028-09-06T15:58:39.225+00:00"},
			expected: false,
		},
		"value item - different expiration date": {
			payload:  clientlists.ListItemPayload{Value: "1.1.1.1", ExpirationDate: "2028-09-06T15:58:39.225Z"},
			content:  clientlists.ListItemContent{Value: "1.1.1.1", ExpirationDate: "2028-09-06T15:58:39.225+02:00"},
			expected: true,
		},
		"value item - expiration date removed": {
			payload:  clientlists.ListItemPayload{Value: "1.1.1.1"},
			content:  clientlists.ListItemContent{Value: "1.1.1.1", ExpirationDate: "2028-09-06T15:58:39.225+00:00"},
			expected: true,
		},
		"value item - description changed": {
			payload:  clientlists.ListItemPayload{Value: "1.1.1.1", Description: "new", ExpirationDate: "2028-09-06T15:58:39.225Z"},
			content:  clientlists.ListItemContent{Value: "1.1.1.1", Description: "old", ExpirationDate: "2028-09-06T15:58:39.225+00:00"},
			expected: true,
		},
		"key-values item - same expiration date with different time zone offset": {
			payload:         clientlists.ListItemPayload{Key: "User-Agent", Values: []string{"Mozilla"}, ExpirationDate: "2028-09-06T15:58:39.225Z"},
			content:         clientlists.ListItemContent{Key: "User-Agent", Values: []string{"Mozilla"}, ExpirationDate: "2028-09-06T15:58:39.225+00:00"},
			isKeyValuesItem: true,
			expected:        false,
		},
		"key-values item - different expiration date": {
			payload:         clientlists.ListItemPayload{Key: "User-Agent", Values: []string{"Mozilla"}, ExpirationDate: "2028-09-06T15:58:39.225Z"},
			content:         clientlists.ListItemContent{Key: "User-Agent", Values: []string{"Mozilla"}, ExpirationDate: "2029-09-06T15:58:39.225+00:00"},
			isKeyValuesItem: true,
			expected:        true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, shouldUpdateItem(tc.payload, tc.content, tc.isKeyValuesItem))
		})
	}
}

func TestNormalizeExpirationDate(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		value    string
		expected string
	}{
		"API format is not changed": {
			value:    "2028-09-06T15:58:39.225+00:00",
			expected: "2028-09-06T15:58:39.225+00:00",
		},
		"UTC designator": {
			value:    "2028-09-06T15:58:39.225Z",
			expected: "2028-09-06T15:58:39.225+00:00",
		},
		"non-zero offset is converted to UTC": {
			value:    "2028-09-06T17:58:39.225+02:00",
			expected: "2028-09-06T15:58:39.225+00:00",
		},
		"no fractional seconds": {
			value:    "2028-09-06T15:58:39Z",
			expected: "2028-09-06T15:58:39.000+00:00",
		},
		"fractional seconds with less than 3 digits": {
			value:    "2028-09-06T15:58:39.2Z",
			expected: "2028-09-06T15:58:39.200+00:00",
		},
		"empty value is not changed": {
			value:    "",
			expected: "",
		},
		"value in unsupported format is not changed": {
			value:    "2028-09-06",
			expected: "2028-09-06",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, normalizeExpirationDate(tc.value))
		})
	}
}

func TestValidateExpirationDate(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		value       string
		expectedErr string
	}{
		"empty value": {
			value: "",
		},
		"millisecond precision": {
			value: "2028-09-06T15:58:39.225Z",
		},
		"no fractional seconds": {
			value: "2028-09-06T15:58:39+02:00",
		},
		"higher precision with trailing zeros": {
			value: "2028-09-06T15:58:39.225000Z",
		},
		"microsecond precision": {
			value:       "2028-09-06T15:58:39.225001Z",
			expectedErr: "must not be more precise than milliseconds",
		},
		"nanosecond precision": {
			value:       "2028-09-06T15:58:39.225999999+00:00",
			expectedErr: "must not be more precise than milliseconds",
		},
		"date only": {
			value:       "2028-09-06",
			expectedErr: "must be in ISO 8601 date-time format",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := validateExpirationDate(map[string]any{"expiration_date": tc.value})
			if tc.expectedErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.expectedErr)
		})
	}
}
