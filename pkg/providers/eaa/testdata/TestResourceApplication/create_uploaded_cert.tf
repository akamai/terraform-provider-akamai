provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"
  domain      = "custom"
  host        = "app.example.com"
  cert_type   = "uploaded"
  cert_name   = "my-cert"
}
