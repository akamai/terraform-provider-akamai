provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"

  service {
    service_type = "access"
    status       = "on"

    access_rule {
      name   = "allow-team"
      status = "on"

      rule {
        operator = "=="
        type     = "user"
        value    = "bob"
      }

      rule {
        operator = "=="
        type     = "group"
        value    = "admins"
      }

      rule {
        operator = "=="
        type     = "user"
        value    = "alice"
      }
    }

    access_rule {
      name   = "block-old"
      status = "on"

      rule {
        operator = "=="
        type     = "url"
        value    = "/old"
      }
    }
  }
}
