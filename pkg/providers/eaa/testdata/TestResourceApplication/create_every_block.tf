provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id  = "C-0N7RAC7"
  name         = "app-1"
  description  = "every block"
  domain       = "custom"
  host         = "app.example.com"
  bookmark_url = "https://bookmark.example.com"
  auth_enabled = "true"
  agents       = ["Connector-A"]
  app_category = "Finance"
  app_bundle   = "Bundle-1"
  popregion    = "EU"

  advanced_settings = {
    login_url = "https://login.example.com"
  }

  saml_settings {
    sp {
      entity_id = "https://sp.example.com"
      acs_url   = "https://sp.example.com/acs"
    }
    idp {}
    subject {}
    attrmap {
      name = "email"
      src  = "user.email"
    }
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

  servers {
    origin_host     = "origin-1.example.com"
    origin_port     = 443
    origin_protocol = "https"
    orig_tls        = true
  }
}
