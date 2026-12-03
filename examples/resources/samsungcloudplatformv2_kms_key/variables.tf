variable "name" {
  type        = string
  description = "Account-unique KMS key name. Supply a new name for each key you create."
}

variable "purpose" {
  type        = string
  description = "Cryptographic purpose of the KMS key."
  default     = "aes256-gcm96"
}

variable "key_type" {
  type        = string
  description = "KMS key type."
  default     = "advanced"
}

variable "auto_rotate" {
  type        = string
  description = "Whether automatic key rotation is enabled."
  default     = "N"
}

variable "rotate_cycle" {
  type        = number
  description = "Rotation cycle in days."
  default     = 0
}

variable "description" {
  type        = string
  description = "Description of the KMS key."
  default     = "Terraform acceptance test key"
}

variable "state" {
  type        = string
  description = "Requested KMS key state."
  default     = "Active"
}

variable "acl_cidr" {
  type        = string
  description = "Public ACL CIDRs joined by \", \" (comma and space), each a network address with a /24 or longer prefix, for example \"192.168.1.0/24, 10.0.0.0/28\"."
  default     = ""
}

variable "public_acl_enabled" {
  type        = bool
  description = "Whether the public ACL is enabled. Must be true when acl_cidr is set and false when it is empty."
  default     = false
}

variable "private_acl_enabled" {
  type        = bool
  description = "Whether the private endpoint accepts requests for this key, and then only from the listed virtual servers. When false, the private endpoint refuses them."
  default     = false
}

variable "private_acl_resource_ids" {
  type        = set(string)
  description = "Virtual Server IDs allowed by the private ACL. Required when private_acl_enabled is true."
  default     = []
}

variable "tags" {
  type        = map(string)
  description = "Tags assigned to the KMS key."
  default = {
    terraform = "true"
  }
}



