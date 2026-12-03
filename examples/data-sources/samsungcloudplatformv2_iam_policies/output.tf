output "policies" {
  value = {
    count    = data.samsungcloudplatformv2_iam_policies.policies.total_count
    page     = data.samsungcloudplatformv2_iam_policies.policies.page
    size     = data.samsungcloudplatformv2_iam_policies.policies.size
    sort     = split(",", data.samsungcloudplatformv2_iam_policies.policies.sort)
    policies = data.samsungcloudplatformv2_iam_policies.policies.policies
  }
}
