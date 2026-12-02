provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  active              = false
  sampling_percentage = 50
  contract_id         = "test_contract"
  group_id            = 1337
  properties          = [1]
  dataset_fields = [
    1001,
    1002,
  ]
  websocket_dataset_fields = [2001]
  notification_emails      = ["one@example.com", "two@example.com"]
  stream_name              = "websocket_fields_with_v3"
  delivery_configuration {
    format = "JSON"
    frequency {
      interval_in_secs = 30
    }
    upload_file_prefix = "prefix"
    upload_file_suffix = "suffix"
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
