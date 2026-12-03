provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_ske_nodepool_check_duplication" "check" {
  cluster_id = var.cluster_id
  name       = var.name
}
