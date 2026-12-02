provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

data "akamai_cloudaccess_key_version_associations" "test" {
  access_key_uid = 123
  version        = 1
}
