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
  stream_name = "v4_gcs"
  delivery_configuration {
    format = "JSON"
    frequency {
      interval_in_secs = 30
    }
  }
  gcs_connector {
    bucket               = "bucket"
    display_name         = "connector_name"
    path                 = "path"
    private_key          = "private_key"
    project_id           = "project_id"
    service_account_name = "service_account_name"
  }
}
