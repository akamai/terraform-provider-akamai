provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  delivery_manager_support = true
  active                   = false
  properties               = [1]
  dataset_fields           = [1001]
  stream_name              = "imported"
  delivery_configuration {
    format = "JSON"
    frequency {
      interval_in_secs = 30
    }
  }
  new_relic_connector {
    display_name = "destination"
    endpoint     = "https://log-api.newrelic.test/log/v1"
    auth_token   = "token"
  }
}
