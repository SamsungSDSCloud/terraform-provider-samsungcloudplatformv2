provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_iam_access_keys" "access_keys" {
  limit                = var.limit
  marker               = var.marker
  sort                 = var.sort
  account_id           = var.account_id
  with_count           = var.with_count
  access_key_type      = var.access_key_type
  parent_access_key_id  = var.parent_access_key_id
}
