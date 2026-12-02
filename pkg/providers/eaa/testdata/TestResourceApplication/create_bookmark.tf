provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

resource "akamai_eaa_application" "test" {
  contract_id  = "C-0N7RAC7"
  name         = "app-1"
  bookmark_url = "https://bookmark.example.com"
}
