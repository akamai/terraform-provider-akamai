provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_eaa_custom_app_certificate" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-cert-1"
  cert        = "-----BEGIN CERTIFICATE-----\nMIIBAPPCERTTWO\n-----END CERTIFICATE-----\n"
  private_key = "-----BEGIN PRIVATE KEY-----\nMIIBAPPKEYTWO\n-----END PRIVATE KEY-----\n"
  password    = "n3w-s3cr3t"
}
