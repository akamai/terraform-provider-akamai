provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

data "akamai_edgeworkers_environments" "test" {
  edgeworker_id = 123
  active_only   = true
}
