provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  delivery_manager_support = true
  log_type                 = "cdn"
  active                   = false
  sampling_percentage      = 50
  properties               = [1]
  dataset_fields = [
    1001,
    1002,
  ]
  notification_emails = ["one@example.com", "two@example.com"]
  stream_name         = "lowercase_log_type"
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
