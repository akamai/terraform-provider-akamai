provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_dns_record" "ds_record" {
  zone        = "exampleterraform.io"
  name        = "child.exampleterraform.io"
  recordtype  = "DS"
  ttl         = 300
  keytag      = 65535
  algorithm   = 255
  digest_type = 255
  digest      = "0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF"
}
