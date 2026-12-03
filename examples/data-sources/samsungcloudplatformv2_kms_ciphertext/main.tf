provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_kms_ciphertext" "password" {
  key_id    = var.key_id
  plaintext = var.plaintext
}
