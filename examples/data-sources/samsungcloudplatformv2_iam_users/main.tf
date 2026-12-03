provider "samsungcloudplatformv2" {
}

data "samsungcloudplatformv2_iam_users" "users" {
  size = var.size
  page = var.page
  sort = var.sort
  login_id = var.login_id
  email = var.email
  nation_id = var.nation_id
  phone_number = var.phone_number
  user_name = var.user_name
  exclude_group_id = var.exclude_group_id
  account_id = var.account_id
  type = var.type
}
