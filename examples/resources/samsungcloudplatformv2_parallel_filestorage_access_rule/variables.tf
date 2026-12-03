variable "name" {
  type    = string
  default = "test_pfs_access_rule"
}

variable "capacity_tb" {
  type    = number
  default = 100
}

variable "type_name" {
  type    = string
  default = "SSD_IB"
}

variable "zone" {
  type    = string
  default = "kr-west1-a"
}

variable "tags" {
  type = map(string)
  default = {
    test_terraform = "test_terraform_value"
  }
}

variable "object_type" {
  type    = string
  default = "GPU_NODE"
}

variable "object_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S OBJECT_ID"
}



