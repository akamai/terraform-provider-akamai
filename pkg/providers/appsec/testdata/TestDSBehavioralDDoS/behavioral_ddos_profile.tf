provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

data "akamai_appsec_behavioral_ddos_profile" "test" {
  config_id                  = 43253
  behavioral_ddos_profile_id = 1001
}