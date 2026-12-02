provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

data "akamai_datastreams" "test" {
  delivery_manager_support = true
  log_type                 = "EDGEWORKERS"
}
