provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"

  service {
    service_type = "access"
    status       = "off"

    access_rule {
      name   = "allow-admins"
      status = "off"

      rule {
        operator = "=="
        type     = "group"
        value    = "admins"
      }
    }

    access_rule {
      name   = "allow-us"
      status = "on"

      rule {
        operator = "=="
        type     = "country"
        value    = "US"
      }
    }
  }
}
