output "roles" {
  value = {
    count = data.samsungcloudplatformv2_iam_roles.roles.total_count
    page  = data.samsungcloudplatformv2_iam_roles.roles.page
    size  = data.samsungcloudplatformv2_iam_roles.roles.size
    sort  = split(",", data.samsungcloudplatformv2_iam_roles.roles.sort)
    roles = data.samsungcloudplatformv2_iam_roles.roles.roles
  }
}
