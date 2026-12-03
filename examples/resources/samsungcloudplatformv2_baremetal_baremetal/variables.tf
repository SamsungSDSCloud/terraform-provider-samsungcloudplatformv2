variable "image_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S IMAGE_ID"
}

variable "init_script" {
  type    = string
  default = "init script"
}

variable "lock_enabled" {
  type    = bool
  default = false
}

variable "os_user_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S OS_USER_ID"
}

variable "os_user_password" {
  type    = string
  default = "ENTER YOUR RESOURCE'S OS_USER_PASSWORD"
}

variable "placement_group_name" {
  type    = string
  default = "pg-group"
}

variable "region_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S REGION_ID"
}

variable "server_role" {
  type    = string
  default = "bm_standard"
}

variable "subnets" {
  type = map(string)
  default = {
    srv-v = "8383d53ecf8e48389be0fb4f4baf3e07"
  }
}

variable "use_placement_group" {
  type    = bool
  default = true
}

variable "vpc_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S VPC_ID"
}

variable "server_details" {
  type = map(object({
    server_type_id = string
    zone           = string
    state          = optional(string)
    subnet_ips = map(object({
      ip_address           = optional(string)
      nat_enabled          = optional(bool)
      public_ip_address_id = optional(string)
    }))
    local_disk_type = optional(string)
    local_disk_partitions = optional(list(object({
      mount_point    = string
      partition_name = optional(string)
      partition_size = number
      partition_type = string
    })))
  }))
  default = {
    terraform-test01 = {
      server_type_id = "ENTER YOUR RESOURCE'S SERVER_TYPE_ID"
      state          = "RUNNING"
      subnet_ips = {
        srv-v = {
          ip_address           = "192.168.1.3"
          nat_enabled          = false
          public_ip_address_id = "ENTER YOUR RESOURCE'S PUBLIC_IP_ADDRESS_ID"
        }
      }
      zone = "kr-west1-a"
    }
  }
}

variable "tags" {
  type = map(string)
  default = {
    test_tag_key  = "test_tag_value"
    test_tag_key2 = "test_tag_value2"
  }
}

variable "create_timeouts" {
  type    = string
  default = "60m"
}

variable "delete_timeouts" {
  type    = string
  default = "60m"
}


