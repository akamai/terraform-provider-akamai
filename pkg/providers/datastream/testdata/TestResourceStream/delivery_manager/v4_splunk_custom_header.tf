provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  delivery_manager_support = true
  active                   = false
  properties               = [1]
  dataset_fields = [
    1001
  ]
  stream_name = "v4_splunk_custom_header"
  delivery_configuration {
    format = "JSON"
    frequency {
      interval_in_secs = 30
    }
  }
  splunk_connector {
    display_name          = "destination"
    endpoint              = "https://example.test/services/collector/raw"
    event_collector_token = "token"
    custom_header_name    = "X-Test"
    custom_header_value   = "value"
  }
}
