provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

data "akamai_eaa_app_categories" "test" {
  contract_id = "C-0N7RAC7"
}
