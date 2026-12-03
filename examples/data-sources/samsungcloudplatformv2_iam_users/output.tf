output "users" {
  value = {
    count = data.samsungcloudplatformv2_iam_users.users.total_count
    page  = data.samsungcloudplatformv2_iam_users.users.page
    size  = data.samsungcloudplatformv2_iam_users.users.size
    sort  = split(",", data.samsungcloudplatformv2_iam_users.users.sort)
    users = data.samsungcloudplatformv2_iam_users.users.users
  }
}
