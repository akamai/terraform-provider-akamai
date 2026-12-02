provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

data "akamai_eaa_applications" "test" {
  contract_id = "   "
}
