provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_eaa_connector" "test" {
  contract_id             = "C-0N7RAC7"
  name                    = "connector-2"
  description             = "Updated connector"
  debug_channel_permitted = true
  package                 = "aws"
  approve                 = true

  advanced_settings {
    network_info = ["10.1.0.0/16"]
  }
}
