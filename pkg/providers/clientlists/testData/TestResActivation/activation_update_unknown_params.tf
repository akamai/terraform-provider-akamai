provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "terraform_data" "activation_params" {
  input = {
    comments                = "Activation Comments Updated"
    notification_recipients = ["update_user@example.com"]
    siebel_ticket_id        = "UPDATED-12345"
  }
}

resource "akamai_clientlist_activation" "activation_ASN_LIST_1" {
  list_id                 = "12_AB"
  version                 = 2
  network                 = "STAGING"
  comments                = terraform_data.activation_params.output.comments
  notification_recipients = terraform_data.activation_params.output.notification_recipients
  siebel_ticket_id        = terraform_data.activation_params.output.siebel_ticket_id
}
