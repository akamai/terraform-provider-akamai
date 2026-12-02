provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

data "akamai_edgeworkers_environment_edgeworker_locations" "test" {
  edgeworker_id       = 123
  workspace_name      = "my-site-ws-5678"
  environment_name    = "my-prod-env-1223434"
  environment_version = 10
}
