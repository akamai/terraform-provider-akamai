provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_eaa_connector" "test" {
  contract_id             = "C-0N7RAC7"
  name                    = "connector-1"
  description             = "Primary connector"
  debug_channel_permitted = true
  package                 = "aws"

  advanced_settings {
    network_info = ["10.0.0.0/16", "192.168.0.0/24"]
  }
}
