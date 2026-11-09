provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"
  app_type    = "saas"
  protocol    = "OpenID Connect 1.0"

  oidc_settings {
    authorization_endpoint = "https://login.example.com/authorize"
  }
}
