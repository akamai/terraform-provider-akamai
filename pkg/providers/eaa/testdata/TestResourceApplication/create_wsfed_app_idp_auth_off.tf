provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id  = "C-0N7RAC7"
  name         = "app-1"
  auth_enabled = "false"

  wsfed_settings {
    idp {}
  }

  app_authentication {
    app_idp = "IDP-1"
  }
}
