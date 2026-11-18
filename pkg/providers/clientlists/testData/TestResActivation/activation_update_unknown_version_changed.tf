provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "terraform_data" "list_version" {
  input = 3
}

resource "akamai_clientlist_activation" "activation_ASN_LIST_1" {
  list_id                 = "12_AB"
  version                 = terraform_data.list_version.output
  network                 = "STAGING"
  comments                = "Activation Comments Updated"
  notification_recipients = ["update_user@example.com"]
}
