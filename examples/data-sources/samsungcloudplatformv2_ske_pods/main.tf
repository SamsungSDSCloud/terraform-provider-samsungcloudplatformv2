provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_ske_pods" "this" {
  cluster_id     = var.cluster_id
  namespace_name = var.namespace_name
}
