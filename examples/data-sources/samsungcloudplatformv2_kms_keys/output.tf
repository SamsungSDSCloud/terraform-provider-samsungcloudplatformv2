output "kms_keys" {
  description = "KMS keys returned by the list query."
  value       = data.samsungcloudplatformv2_kms_keys.keys.keys
}
