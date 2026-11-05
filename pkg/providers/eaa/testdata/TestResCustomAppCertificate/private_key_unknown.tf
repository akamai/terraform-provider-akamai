provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "terraform_data" "key" {
  input = "-----BEGIN PRIVATE KEY-----\nMIIBAPPKEYONE\n-----END PRIVATE KEY-----\n"
}

resource "akamai_eaa_custom_app_certificate" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-cert-1"
  cert        = "-----BEGIN CERTIFICATE-----\nMIIBAPPCERTONE\n-----END CERTIFICATE-----\n"
  private_key = terraform_data.key.output
}
