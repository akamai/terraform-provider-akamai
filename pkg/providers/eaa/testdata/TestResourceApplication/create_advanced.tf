provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"

  advanced_settings = {
    login_url                  = "https://login.example.com"
    x_wapp_pool_size           = "020"
    cookie_domain              = "a.example.com"
    custom_headers             = jsonencode([{ attribute_type = "user", header = "X-User", attribute = "" }])
    remote_spark_map_clipboard = "true"
    remote_spark_mapDisk       = "false"
    health_check_type          = "TCP"
  }
}
