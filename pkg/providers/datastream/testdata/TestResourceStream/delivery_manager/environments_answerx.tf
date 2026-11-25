provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  delivery_manager_support = true
  log_type                 = "ANSWERX"
  environments             = [2]
  active                   = false
  contract_id              = "test_contract"
  group_id                 = 1337
  dataset_fields           = [2000]
  service_ids              = [101]
  notification_emails      = ["one@example.com"]
  stream_name              = "v4_answerx"
  delivery_configuration {
    format = "JSON"
    frequency {
      interval_in_secs = 30
    }
  }
  s3_connector {
    access_key        = "access_key"
    bucket            = "bucket"
    display_name      = "destination"
    path              = "path"
    region            = "region"
    secret_access_key = "secret_access_key"
  }
}
