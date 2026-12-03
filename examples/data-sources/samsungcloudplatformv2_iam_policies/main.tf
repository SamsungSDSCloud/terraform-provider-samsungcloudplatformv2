provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_iam_policies" "policies" {
  size = var.size
  page = var.page
  sort = var.sort
  account_id = var.account_id
  id = var.id
  policy_name = var.policy_name
  policy_type = var.policy_type
  service_type = var.service_type
  creator_name = var.creator_name
  creator_email = var.creator_email
  modifier_name = var.modifier_name
  modifier_email = var.modifier_email
  exclude_group_id = var.exclude_group_id
  exclude_user_id = var.exclude_user_id
}
