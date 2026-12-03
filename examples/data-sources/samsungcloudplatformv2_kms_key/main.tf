provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_kms_key" "key" {
  id = var.id
}
