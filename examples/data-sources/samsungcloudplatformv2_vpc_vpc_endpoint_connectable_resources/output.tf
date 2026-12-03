output "vpcendpointconnectableresources" {
  value = {
    count : data.samsungcloudplatformv2_vpc_vpc_endpoint_connectable_resources.vpcendpointconnectableresources.total_count,
    vpc_endpoint_connectable_resources : data.samsungcloudplatformv2_vpc_vpc_endpoint_connectable_resources.vpcendpointconnectableresources.vpc_endpoint_connectable_resources
  }
}
