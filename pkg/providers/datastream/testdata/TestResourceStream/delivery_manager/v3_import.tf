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
  notification_emails = ["one@example.com", "two@example.com"]
  stream_name         = "v4_imported"
  delivery_configuration {
    format = "JSON"
    frequency {
      interval_in_secs = 30
    }
  }
  https_connector {
    authentication_type = "NONE"
    compress_logs       = true
    content_type        = "application/json"
    display_name        = "destination"
    endpoint            = "https://logs.example.com/ingest"
  }
}
