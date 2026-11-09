provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"

  wsfed_settings {
    sp {
      entity_id  = "https://wsfed.example.com"
      token_life = 7200
    }
    idp {
      self_signed = false
      sign_cert   = "CERT"
      sign_key    = "KEY"
    }
  }
}
