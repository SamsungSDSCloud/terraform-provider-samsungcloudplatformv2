variable "nodepool_id" {
  type        = string
  default     = "ENTER YOUR RESOURCE'S NODEPOOL_ID"
  description = "ID of the SKE nodepool to manage security groups for"
}

variable "security_group_ids" {
  type        = list(string)
  default     = ["ENTER YOUR RESOURCE'S SECURITY_GROUP_IDS"]
  description = "List of security group IDs to attach to the nodepool"
}



