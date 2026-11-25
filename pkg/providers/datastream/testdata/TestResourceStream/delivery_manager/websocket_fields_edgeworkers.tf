provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  log_type                 = "EDGEWORKERS"
  websocket_dataset_fields = [2]
  active                   = false
  delivery_manager_support = true
  stream_name              = "test-edgeworkers-stream"
  contract_id              = "test_contract"
  group_id                 = "42"
  notification_emails = [
    "nobody@akamai.com"
  ]

  trafficpeak_connector {
    authentication_type = "BASIC"
    display_name        = "TrafficPeakTest"
    endpoint            = "https://example.com/ingest/event?table=unit_test&token=1234"
    content_type        = "application/json"
    compress_logs       = true
    user_name           = "username"
    password            = "password"
  }

  delivery_configuration {
    format = "JSON"

    frequency {
      interval_in_secs = 30
    }
  }
}
