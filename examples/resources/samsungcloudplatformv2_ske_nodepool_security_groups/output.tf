output "nodepool_id" {
  value       = samsungcloudplatformv2_ske_nodepool_security_groups.security_groups.nodepool_id
  description = "The nodepool ID"
}

output "security_group_ids" {
  value       = samsungcloudplatformv2_ske_nodepool_security_groups.security_groups.security_group_ids
  description = "The security group IDs attached to the nodepool"
}
