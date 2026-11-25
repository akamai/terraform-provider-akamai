provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  delivery_manager_support = true
  log_type                 = "APPSEC"
  websocket_dataset_fields = [2]
  active                   = false
  contract_id              = "test_contract"
  group_id                 = 1337
  app_sec_configs          = [1]
  notification_emails      = ["one@example.com"]
  stream_name              = "v4_appsec"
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
