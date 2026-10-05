provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

data "akamai_eaa_pops" "test" {}
