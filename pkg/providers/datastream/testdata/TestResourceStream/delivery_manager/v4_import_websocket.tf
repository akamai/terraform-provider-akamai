provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  delivery_manager_support = true
  active                   = false
  environments             = [42]
  dataset_fields           = [1001]
  websocket_dataset_fields = [2001, 1001]
  stream_name              = "imported"
  delivery_configuration {
    format = "JSON"
    frequency {
      interval_in_secs = 30
    }
  }
  https_connector {
    authentication_type = "NONE"
    display_name        = "destination"
    endpoint            = "https://logs.example.test"
    content_type        = "application/json"
  }
}
