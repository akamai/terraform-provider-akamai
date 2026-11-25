provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

data "akamai_datastreams" "test" {
  log_type = "EDNS"
}

data "akamai_datastream_dataset_fields" "test" {
  log_type = "EDNS"
}

data "akamai_datastream_activation_history" "test" {
  log_type  = "EDNS"
  stream_id = 123
}
