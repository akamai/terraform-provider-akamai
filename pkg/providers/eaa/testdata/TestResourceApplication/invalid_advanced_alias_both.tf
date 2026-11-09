provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"

  advanced_settings = {
    remote_spark_map_disk = "true"
    remote_spark_mapDisk  = "true"
  }
}
