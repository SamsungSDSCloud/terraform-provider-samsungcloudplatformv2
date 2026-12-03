provider "samsungcloudplatformv2" {
}

resource "samsungcloudplatformv2_kms_key" "key" {
  name                     = var.name
  purpose                  = var.purpose
  key_type                 = var.key_type
  auto_rotate              = var.auto_rotate
  rotate_cycle             = var.rotate_cycle
  description              = var.description
  state                    = var.state
  acl_cidr                 = var.acl_cidr
  public_acl_enabled       = var.public_acl_enabled
  private_acl_enabled      = var.private_acl_enabled
  private_acl_resource_ids = var.private_acl_resource_ids
  tags                     = var.tags
}
