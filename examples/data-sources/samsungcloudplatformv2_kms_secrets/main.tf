provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_kms_secrets" "db" {
  secret {
    name       = "password"
    key_id     = var.key_id
    ciphertext = var.ciphertext
  }
}
