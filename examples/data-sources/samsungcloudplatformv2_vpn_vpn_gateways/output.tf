output "vpn_gateways" {
  value = {
    count : data.samsungcloudplatformv2_vpn_vpn_gateways.my_vpn_gateways.total_count
    page : data.samsungcloudplatformv2_vpn_vpn_gateways.my_vpn_gateways.page
    size : data.samsungcloudplatformv2_vpn_vpn_gateways.my_vpn_gateways.size
    sort : data.samsungcloudplatformv2_vpn_vpn_gateways.my_vpn_gateways.sort
    vpn_gateways : data.samsungcloudplatformv2_vpn_vpn_gateways.my_vpn_gateways.vpn_gateways
  }
}
