provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"

  advanced_settings = {
    custom_headers = jsonencode([
      { header = "X-A", attribute_type = "custom", attribute = "a" },
      { header = "X-B", attribute_type = "custom", attribute = "b" },
    ])
  }
}
