provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_eaa_connector" "test" {
  name    = "connector-1"
  package = "aws"
}
