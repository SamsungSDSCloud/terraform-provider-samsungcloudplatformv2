provider "samsungcloudplatformv2" {
}

resource "samsungcloudplatformv2_parallel_filestorage_volume" "volume" {
  name        = var.name
  capacity_tb = var.capacity_tb
  type_name   = var.type_name
  zone        = var.zone
  tags        = var.tags
}

resource "samsungcloudplatformv2_parallel_filestorage_access_rule" "node1" {
  volume_id   = samsungcloudplatformv2_parallel_filestorage_volume.volume.id
  object_type = var.object_type
  object_id   = var.object_id
}
