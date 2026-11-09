provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id  = "C-0N7RAC7"
  name         = "app-1"
  auth_enabled = "true"

  saml_settings {
    idp {}
  }

  app_authentication {
    app_idp = "IDP-1"

    app_directories {
      name = "Dir-1"

      app_groups {
        name = "Group-1"
      }
    }
  }
}
