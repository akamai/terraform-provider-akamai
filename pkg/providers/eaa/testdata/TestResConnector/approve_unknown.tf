provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "terraform_data" "approve" {
  input = true
}

resource "akamai_eaa_connector" "test" {
  contract_id = "C-0N7RAC7"
  name        = "connector-1"
  package     = "aws"
  approve     = terraform_data.approve.output
}
