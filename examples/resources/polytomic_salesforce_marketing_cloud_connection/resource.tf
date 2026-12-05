resource "polytomic_salesforce_marketing_cloud_connection" "salesforce_marketing_cloud" {
  name = "example"
  configuration = {
    auth_base_uri = "https://mc-example.auth.marketingcloudapis.com/"
  }
}

