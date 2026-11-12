provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_dns_record" "dnskey_record" {
  zone       = "exampleterraform.io"
  name       = "exampleterraform.io"
  recordtype = "DNSKEY"
  ttl        = 300
  flags      = 257
  protocol   = 2
  algorithm  = 255
  key        = "AQAB"
}