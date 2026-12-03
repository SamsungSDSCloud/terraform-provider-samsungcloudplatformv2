output "kms_key" {
  description = "Details of the KMS key."
  value       = data.samsungcloudplatformv2_kms_key.key.key
}
