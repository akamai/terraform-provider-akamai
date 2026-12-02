provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_eaa_ca_certificate" "test" {
  contract_id = "C-0N7RAC7"
  name        = "ca-cert-1"
  cert        = "-----BEGIN CERTIFICATE-----\nMIIBCACERTONE\n-----END CERTIFICATE-----\n"
  password    = "s3cr3t"
}
