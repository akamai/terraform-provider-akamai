provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "terraform_data" "package" {
  input = "aws_classic"
}

resource "akamai_eaa_connector" "test" {
  contract_id = "C-0N7RAC7"
  name        = "connector-1"
  package     = terraform_data.package.output
}
