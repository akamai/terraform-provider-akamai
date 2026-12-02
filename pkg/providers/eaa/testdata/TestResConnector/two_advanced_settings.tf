provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_eaa_connector" "test" {
  contract_id = "C-0N7RAC7"
  name        = "connector-1"
  package     = "aws"

  advanced_settings {
    network_info = ["10.0.0.0/16"]
  }

  advanced_settings {
    network_info = ["10.1.0.0/16"]
  }
}
