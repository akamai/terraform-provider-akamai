provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_clientlist_list" "test_list" {
  name        = "List Name"
  tags        = ["a", "b"]
  notes       = "List Notes"
  type        = "IP"
  contract_id = "12_ABC"
  group_id    = 12

  items {
    value           = "1.1.1.1"
    expiration_date = "2028-09-06T15:58:39.225001Z"
  }
}
