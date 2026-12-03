provider "samsungcloudplatformv2" {
}

resource "samsungcloudplatformv2_parallel_filestorage_volume" "volume" {
  name = var.name
  capacity_tb = var.capacity_tb
  type_name = var.type_name
  tags = var.tags
  zone = var.zone
}
