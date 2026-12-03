provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_kms_keys" "keys" {
  size = var.size
  page = var.page
  sort = var.sort
  name = var.name
}
