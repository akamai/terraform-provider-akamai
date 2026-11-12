provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

variable "flags" {
  type    = number
  default = null
}

variable "protocol" {
  type    = number
  default = null
}

variable "algorithm" {
  type = number
}

resource "akamai_dns_record" "dnskey_record" {
  zone       = "exampleterraform.io"
  name       = "exampleterraform.io"
  recordtype = "DNSKEY"
  ttl        = 300
  flags      = var.flags
  protocol   = var.protocol
  algorithm  = var.algorithm
  key        = "AQAB"
}
