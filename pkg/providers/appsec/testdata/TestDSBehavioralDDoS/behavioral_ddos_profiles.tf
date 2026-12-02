provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

data "akamai_appsec_behavioral_ddos_profiles" "test" {
  config_id = 43253
}