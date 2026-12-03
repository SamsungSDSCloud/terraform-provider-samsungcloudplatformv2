provider "samsungcloudplatformv2" {
}

resource "samsungcloudplatformv2_ske_nodepool_security_groups" "security_groups" {
  nodepool_id        = var.nodepool_id
  security_group_ids = var.security_group_ids
}
