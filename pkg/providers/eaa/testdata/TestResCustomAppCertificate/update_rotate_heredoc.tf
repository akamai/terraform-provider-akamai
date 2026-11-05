provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

resource "akamai_eaa_custom_app_certificate" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-cert-1"
  cert        = <<-EOT
    -----BEGIN CERTIFICATE-----
    MIIBAPPCERTTWO
    -----END CERTIFICATE-----
  EOT
  private_key = <<-EOT
    -----BEGIN PRIVATE KEY-----
    MIIBAPPKEYTWO
    -----END PRIVATE KEY-----
  EOT
}
