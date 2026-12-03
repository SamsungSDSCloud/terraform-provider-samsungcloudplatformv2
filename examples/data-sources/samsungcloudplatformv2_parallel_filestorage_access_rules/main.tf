provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_parallel_filestorage_access_rules" "all" {
  volume_id = var.volume_id
}
