output "ciphertext" {
  description = "Ciphertext of this read. It changes on every read."
  value       = data.samsungcloudplatformv2_kms_ciphertext.password.ciphertext
}
