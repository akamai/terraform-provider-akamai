provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "terraform_data" "scope" {
  input = "ctr_test"
}

resource "akamai_datastream" "s" {
  delivery_manager_support = true
  active                   = false
  contract_id              = terraform_data.scope.output
  properties               = [1]
  dataset_fields           = [1001]
  stream_name              = "deferred_scope"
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
