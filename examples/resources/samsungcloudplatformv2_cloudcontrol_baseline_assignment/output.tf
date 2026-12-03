output "job_id" {
  description = "Job ID"
  value       = {
    ou      = samsungcloudplatformv2_cloudcontrol_baseline_assignment.ou.job_id
    account = samsungcloudplatformv2_cloudcontrol_baseline_assignment.account.job_id
  }
}

output "resource_id" {
  description = "Resource ID"
  value       = {
    ou      = samsungcloudplatformv2_cloudcontrol_baseline_assignment.ou.assignment_id
    account = samsungcloudplatformv2_cloudcontrol_baseline_assignment.account.assignment_id
  }
}

output "resource_type" {
  description = "Resource Type"
  value       = {
    ou      = samsungcloudplatformv2_cloudcontrol_baseline_assignment.ou.resource_type
    account = samsungcloudplatformv2_cloudcontrol_baseline_assignment.account.resource_type
  }
}