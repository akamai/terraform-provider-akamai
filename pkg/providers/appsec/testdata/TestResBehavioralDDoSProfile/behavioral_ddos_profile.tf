provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_appsec_behavioral_ddos_profile" "test" {
  config_id   = 43253
  name        = "TestBDEProfile"
  sensitivity = "MODERATE"
  hostnames   = ["example.com"]
}