provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id = "   "
  name        = "app-1"
}
