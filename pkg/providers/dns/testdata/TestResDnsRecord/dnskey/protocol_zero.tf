provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

variable "dnskey_protocol" {
  type    = number
  default = 0
}

resource "akamai_dns_record" "dnskey_record" {
  zone       = "exampleterraform.io"
  name       = "exampleterraform.io"
  recordtype = "DNSKEY"
  ttl        = 300
  flags      = 257
  protocol   = var.dnskey_protocol
  algorithm  = 255
  key        = "AQAB"
}
