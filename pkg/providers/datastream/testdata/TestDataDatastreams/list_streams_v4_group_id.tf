provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

data "akamai_datastreams" "test" {
  delivery_manager_support = true
  group_id                 = 1234
}
