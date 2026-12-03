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

variable "name" {
  type    = string
  default = null
}

variable "role_type" {
  type    = string
  default = null
}

variable "account_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S ACCOUNT_ID"
}

variable "exclude_policy_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S EXCLUDE_POLICY_ID"
}

variable "principal" {
  type    = string
  default = null
}



