variable "key_id" {
  type        = string
  description = "ID of the existing KMS key that encrypted the ciphertext. Supply the matching real key ID."
}

variable "ciphertext" {
  type        = string
  description = "Ciphertext produced by KMS encryption with key_id, for example the ciphertext of samsungcloudplatformv2_kms_ciphertext using the same key. Supply your own ciphertext."
}



