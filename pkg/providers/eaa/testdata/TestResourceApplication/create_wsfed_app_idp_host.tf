provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id  = "C-0N7RAC7"
  name         = "app-1"
  host         = "app-2"
  auth_enabled = "true"

  wsfed_settings {
    idp {}
  }

  app_authentication {
    app_idp = "IDP-1"
  }
}
