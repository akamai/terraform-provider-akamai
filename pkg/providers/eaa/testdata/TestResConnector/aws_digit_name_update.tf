provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_eaa_connector" "test" {
  contract_id = "C-0N7RAC7"
  name        = "2-connector"
  package     = "aws"
}
