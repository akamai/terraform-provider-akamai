provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"
  host        = "app-2"

  advanced_settings = {
    edge_authentication_enabled = "true"
    g2o_enabled                 = "true"
  }
}
