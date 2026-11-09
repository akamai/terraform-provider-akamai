provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

# terraform_data's output is unknown until it's created, so the protocol, the second connector and the server port are
# unknown at plan time and can't be checked.
resource "terraform_data" "protocol" {
  input = "WSFed"
}

resource "terraform_data" "agent" {
  input = "Conn-A"
}

resource "terraform_data" "port" {
  input = 443
}

resource "akamai_eaa_application" "saml" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"
  app_type    = "saas"
  protocol    = "SAML"
  agents      = ["conn-a", "conn-b"]

  servers {
    origin_host     = "origin-1.example.com"
    origin_port     = 443
    origin_protocol = "https"
  }

  saml_settings {}
}

resource "akamai_eaa_application" "unknown" {
  contract_id = "C-0N7RAC7"
  name        = "app-2"
  app_type    = "saas"
  protocol    = terraform_data.protocol.output
  agents      = ["conn-a", terraform_data.agent.output]

  servers {
    origin_host     = "origin-1.example.com"
    origin_port     = terraform_data.port.output
    origin_protocol = "https"
  }

  wsfed_settings {}
}
