output "group_policy_bindings" {
  value = {
    count    = data.samsungcloudplatformv2_iam_group_policy_bindings.group_policy_bindings.total_count
    page     = data.samsungcloudplatformv2_iam_group_policy_bindings.group_policy_bindings.page
    size     = data.samsungcloudplatformv2_iam_group_policy_bindings.group_policy_bindings.size
    sort     = split(",", data.samsungcloudplatformv2_iam_group_policy_bindings.group_policy_bindings.sort)
    policies = data.samsungcloudplatformv2_iam_group_policy_bindings.group_policy_bindings.group_policy_bindings
  }
}
