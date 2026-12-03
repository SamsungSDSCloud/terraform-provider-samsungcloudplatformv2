provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_firewall_firewall_rule" "firewall_rule" {
  id = var.id
}
