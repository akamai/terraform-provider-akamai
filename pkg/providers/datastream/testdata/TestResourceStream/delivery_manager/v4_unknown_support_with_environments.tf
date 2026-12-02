provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_datastream" "source" {
  active      = false
  contract_id = "test_contract"
  group_id    = 1337
  properties  = [1]
  dataset_fields = [
    1001
  ]
  stream_name = "v4_unknown_source"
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

resource "akamai_datastream" "target" {
  delivery_manager_support = akamai_datastream.source.created_by == "unknown"
  active                   = false
  contract_id              = "test_contract"
  group_id                 = 1337
  environments             = [2]
  dataset_fields = [
    1001
  ]
  stream_name = "v4_unknown_support_environments"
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
