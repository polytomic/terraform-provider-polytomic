resource "polytomic_appsflyer_data_locker_connection" "appsflyer_data_locker" {
  name = "example"
  configuration = {
    account_name          = "account"
    auth_mode             = "access_key_and_secret"
    aws_access_key_id     = "AKIAIOSFODNN7EXAMPLE"
    aws_secret_access_key = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
    bucket                = "my-bucket"
    cloud_bucket_type     = "s3"
    container_name        = "container"
    oauth_refresh_token   = "dasfdasz62px8lqeoakuea2ccl4rxm13i6tbyorxhu1i20kc8ruvksmzxq"
    s3_bucket_name        = "s3://polytomic/dataset"
    s3_bucket_region      = "us-east-1"
  }
}

