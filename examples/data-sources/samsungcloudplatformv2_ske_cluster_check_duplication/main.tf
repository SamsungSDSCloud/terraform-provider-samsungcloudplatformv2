provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_ske_cluster_check_duplication" "this" {
  name = var.cluster_name
}
