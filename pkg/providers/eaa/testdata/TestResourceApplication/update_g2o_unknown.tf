provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

# terraform_data's output is unknown until it's created, so g2o_enabled is unknown at plan time.
resource "terraform_data" "g2o" {
  input = "true"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"

  advanced_settings = {
    g2o_enabled = terraform_data.g2o.output
  }
}
