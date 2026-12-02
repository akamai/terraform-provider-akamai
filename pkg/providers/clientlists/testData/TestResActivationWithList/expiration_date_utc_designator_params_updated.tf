provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

# The API returns the item expiration_date in zero UTC offset format: 2028-09-06T15:58:39.225+00:00
resource "akamai_clientlist_list" "test_list" {
  name        = "List Name"
  type        = "IP"
  contract_id = "12_ABC"
  group_id    = 12

  items {
    value           = "1.1.1.1"
    expiration_date = "2028-09-06T15:58:39.225Z"
  }
}

resource "akamai_clientlist_activation" "test_activation" {
  list_id                 = akamai_clientlist_list.test_list.list_id
  version                 = akamai_clientlist_list.test_list.version
  network                 = "STAGING"
  comments                = "Activation Comments Updated"
  notification_recipients = ["user-updated@example.com"]
  siebel_ticket_id        = "ABC-12345-UPDATED"
}
