provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

data "akamai_datastreams" "test" {
  log_type = "EDGEWORKERS"
  group_id = 1234
}
