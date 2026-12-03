variable "size" {
  type    = number
  default = 5
}

variable "page" {
  type    = number
  default = null
}

variable "sort" {
  type    = string
  default = null
}

variable "account_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S ACCOUNT_ID"
}

variable "id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S ID"
}

variable "policy_name" {
  type    = string
  default = null
}

variable "policy_type" {
  type    = string
  default = null
}

variable "service_type" {
  type    = string
  default = null
}

variable "creator_name" {
  type    = string
  default = null
}

variable "creator_email" {
  type    = string
  default = null
}

variable "modifier_name" {
  type    = string
  default = null
}

variable "modifier_email" {
  type    = string
  default = null
}

variable "exclude_group_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S EXCLUDE_GROUP_ID"
}

variable "exclude_user_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S EXCLUDE_USER_ID"
}



