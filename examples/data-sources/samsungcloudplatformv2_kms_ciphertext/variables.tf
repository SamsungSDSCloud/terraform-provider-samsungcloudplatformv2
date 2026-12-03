variable "key_id" {
  type        = string
  description = "ID of your existing Active KMS key whose purpose allows encryption, for example aes256-gcm96. Supply a real key ID."
}

variable "plaintext" {
  type        = string
  description = "Data to encrypt. It is stored in the state."
  sensitive   = true
  default     = "my-database-password"
}



