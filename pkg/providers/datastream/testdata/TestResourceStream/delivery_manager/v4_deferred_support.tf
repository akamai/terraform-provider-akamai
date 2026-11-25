provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "terraform_data" "gate" {
  input = "go"
}

resource "akamai_datastream" "s" {
  delivery_manager_support = terraform_data.gate.output == "go"
  active                   = false
  sampling_percentage      = 50
  environments             = [2]
  dataset_fields = [
    1001,
    1002,
  ]
  notification_emails = ["one@example.com", "two@example.com"]
  stream_name         = "v4_deferred_support"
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
