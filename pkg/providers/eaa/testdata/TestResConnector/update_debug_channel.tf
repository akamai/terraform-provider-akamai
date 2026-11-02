provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_eaa_connector" "test" {
  contract_id             = "C-0N7RAC7"
  name                    = "connector-1"
  debug_channel_permitted = true
  package                 = "aws"
}
