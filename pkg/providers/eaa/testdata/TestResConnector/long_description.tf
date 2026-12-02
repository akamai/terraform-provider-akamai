provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_eaa_connector" "test" {
  contract_id = "C-0N7RAC7"
  name        = "connector-1"
  package     = "aws"
  description = join("", [for i in range(129) : "a"])
}
