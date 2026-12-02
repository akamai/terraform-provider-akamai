provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "s" {
  log_type       = "GTM"
  active         = false
  stream_name    = "dns-stream"
  contract_id    = "test_contract"
  group_id       = "42"
  dataset_fields = [5002]
  gtm_properties = ["www.one.example.test"]

  s3_connector {
    display_name      = "dns-destination"
    bucket            = "dns-bucket"
    path              = "logs"
    region            = "us-east-1"
    access_key        = "test-access"
    secret_access_key = "test-secret"
  }

  delivery_configuration {
    format = "JSON"
    frequency {
      interval_in_secs = 30
    }
  }
}
