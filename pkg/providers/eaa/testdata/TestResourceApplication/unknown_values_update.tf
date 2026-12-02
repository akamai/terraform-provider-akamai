provider "akamai" {
  edgerc = "../../common/testutils/edgerc"
}

# terraform_data's output is unknown until it's created, so login_url and host are unknown at plan time.
resource "terraform_data" "login" {
  input = "https://login2.example.com"
}

resource "terraform_data" "host" {
  input = "app-2"
}

resource "akamai_eaa_application" "test" {
  contract_id = "C-0N7RAC7"
  name        = "app-1"
  host        = terraform_data.host.output

  advanced_settings = {
    login_url = terraform_data.login.output
  }
}
