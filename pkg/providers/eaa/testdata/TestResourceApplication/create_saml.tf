provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"

  advanced_settings = {
    app_auth = "SAML2.0"
  }

  saml_settings {
    sp {
      entity_id = "https://sp.example.com"
      acs_url   = "https://sp.example.com/acs"
    }
    idp {
      sign_algo = "SHA1"
    }
    subject {
      src = "user.userPrincipalName"
    }
    attrmap {
      name = "email"
      src  = "user.email"
    }
  }
}
