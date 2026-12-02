provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "terraform_data" "ds_numbers" {
  input = {
    keytag      = 65535
    algorithm   = 255
    digest_type = 255
  }
}

resource "akamai_dns_record" "ds_record" {
  zone        = "exampleterraform.io"
  name        = "child.exampleterraform.io"
  recordtype  = "DS"
  ttl         = 300
  keytag      = terraform_data.ds_numbers.output.keytag
  algorithm   = terraform_data.ds_numbers.output.algorithm
  digest_type = terraform_data.ds_numbers.output.digest_type
  digest      = "0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF"
}
