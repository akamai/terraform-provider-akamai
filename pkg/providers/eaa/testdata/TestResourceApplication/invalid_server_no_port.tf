provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"

  servers {
    origin_host     = "origin-1.example.com"
    origin_protocol = "https"
  }
}
