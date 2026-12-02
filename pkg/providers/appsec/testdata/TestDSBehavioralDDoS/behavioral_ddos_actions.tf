provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

data "akamai_appsec_behavioral_ddos_actions" "test" {
  config_id          = 43253
  security_policy_id = "AAAA_81230"
}