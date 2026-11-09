provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id  = "C-0N7RAC7"
  name         = "app-1"
  auth_enabled = "true"
  agents       = ["Connector-A"]

  advanced_settings = {
    app_auth          = "none"
    health_check_type = "Default"
    login_url         = "https://login.example.com"
  }

  saml_settings {
    sp {
      entity_id = "https://sp.example.com"
      acs_url   = "https://sp.example.com/acs"
    }
    idp {}
    subject {}
  }

  app_authentication {
    app_idp = "IDP-1"

    app_directories {
      name = "Dir-1"
    }
  }

  service {
    service_type = "access"
    status       = "on"

    access_rule {
      name   = "allow-admins"
      status = "on"

      rule {
        operator = "=="
        type     = "group"
        value    = "admins"
      }
    }
  }
}
