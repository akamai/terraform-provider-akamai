provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  delivery_manager_support = true
  active                   = false
  sampling_percentage      = 50
  properties               = [1]
  dataset_fields = [
    1001,
    1002,
  ]
  websocket_dataset_fields = [2001, 2001]
  notification_emails      = ["one@example.com", "two@example.com"]
  stream_name              = "v4_websocket_fields_duplicate"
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
