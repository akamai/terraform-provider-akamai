provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

data "akamai_datastream_dataset_fields" "test" {
  delivery_manager_support = true
  log_type                 = "ANSWERX"
}
