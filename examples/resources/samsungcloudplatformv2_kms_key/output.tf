output "kms_key_id" {
  description = "Identifier of the KMS key."
  value       = samsungcloudplatformv2_kms_key.key.id
}

output "kms_key_state" {
  description = "Current state of the KMS key."
  value       = samsungcloudplatformv2_kms_key.key.state
}

output "kms_key_description" {
  description = "Current description of the KMS key."
  value       = samsungcloudplatformv2_kms_key.key.description
}
