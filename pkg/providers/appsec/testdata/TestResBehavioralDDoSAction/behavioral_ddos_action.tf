provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_appsec_behavioral_ddos_action" "test" {
  config_id                  = 43253
  security_policy_id         = "AAAA_81230"
  behavioral_ddos_profile_id = 1001
  action                     = "alert"
}