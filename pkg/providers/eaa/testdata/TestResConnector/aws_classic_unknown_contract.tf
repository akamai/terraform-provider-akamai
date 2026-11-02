provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "terraform_data" "contract" {
  input = "C-0N7RAC8"
}

resource "akamai_eaa_connector" "test" {
  contract_id = terraform_data.contract.output
  name        = "connector-1"
  package     = "aws_classic"
}
