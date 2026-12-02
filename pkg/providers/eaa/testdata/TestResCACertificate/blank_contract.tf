provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_eaa_ca_certificate" "test" {
  contract_id = "   "
  name        = "ca-cert-1"
  cert        = "-----BEGIN CERTIFICATE-----\nMIIBCACERTONE\n-----END CERTIFICATE-----\n"
}
