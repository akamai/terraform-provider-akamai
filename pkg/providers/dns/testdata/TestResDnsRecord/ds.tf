provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_dns_record" "ds_record" {
  zone        = "exampleterraform.io"
  name        = "child.exampleterraform.io"
  recordtype  = "DS"
  ttl         = 300
  keytag      = 60485
  algorithm   = 13
  digest_type = 2
  digest      = "digest_to_replace" # This will be replaced with the configured digest in tests
}
