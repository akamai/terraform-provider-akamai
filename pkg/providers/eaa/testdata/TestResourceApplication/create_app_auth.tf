provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id  = "C-0N7RAC7"
  name         = "app-1"
  auth_enabled = "true"

  app_authentication {
    app_idp = "IDP-1"

    app_directories {
      name       = "Dir-1"
      enable_mfa = "enable"

      app_groups {
        name = "Group-1"
      }
    }

    app_directories {
      name = "Dir-2"
    }
  }
}
