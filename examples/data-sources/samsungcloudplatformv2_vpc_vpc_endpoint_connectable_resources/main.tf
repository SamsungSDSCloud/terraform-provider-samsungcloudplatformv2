provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_vpc_vpc_endpoint_connectable_resources" "vpcendpointconnectableresources" {
  vpc_id        = var.vpc_id
  resource_type = var.resource_type
}
