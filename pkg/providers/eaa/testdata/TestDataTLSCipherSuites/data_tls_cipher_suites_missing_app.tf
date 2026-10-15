provider "akamai" {
  edgerc        = "../../common/testutils/edgerc"
  cache_enabled = false
}

data "akamai_eaa_tls_cipher_suites" "test" {
  contract_id = "C-0N7RAC7"
}
