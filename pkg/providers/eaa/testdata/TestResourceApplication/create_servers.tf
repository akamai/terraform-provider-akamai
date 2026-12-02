provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id     = "C-0N7RAC7"
  name            = "app-1"
  app_type        = "tunnel"
  client_app_mode = "tunnel"

  servers {
    origin_host     = "origin-1.example.com"
    origin_port     = 443
    origin_protocol = "https"
    orig_tls        = true
  }

  tunnel_internal_hosts {
    host       = "10.0.0.1"
    port_range = "22"
    proto_type = 1
  }

  tunnel_internal_hosts {
    host       = "10.0.0.2"
    port_range = "80-443"
    proto_type = 1
  }
}
