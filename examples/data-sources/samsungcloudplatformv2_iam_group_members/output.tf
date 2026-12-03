output "group_members" {
  value = {
    count    = data.samsungcloudplatformv2_iam_group_members.group_members.total_count
    page     = data.samsungcloudplatformv2_iam_group_members.group_members.page
    size     = data.samsungcloudplatformv2_iam_group_members.group_members.size
    sort     = split(",", data.samsungcloudplatformv2_iam_group_members.group_members.sort)
    group_members = data.samsungcloudplatformv2_iam_group_members.group_members.group_members
  }
}
