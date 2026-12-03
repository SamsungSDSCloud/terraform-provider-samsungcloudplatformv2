output "password" {
  description = "Decrypted password."
  value       = data.samsungcloudplatformv2_kms_secrets.db.plaintext["password"]
  sensitive   = true
}
