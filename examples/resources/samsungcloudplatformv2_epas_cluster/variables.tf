variable "allowable_ip_addresses" {
  type    = set(string)
  default = ["192.168.1.1/32"]
}

variable "dbaas_engine_version_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S DBAAS_ENGINE_VERSION_ID"
}

variable "ha_enabled" {
  type    = bool
  default = true
}

variable "nat_enabled" {
  type    = bool
  default = false
}

variable "init_config_option" {
  type = object({
    audit_enabled          = bool
    database_encoding      = string
    database_locale        = string
    database_name          = string
    database_port          = number
    database_user_name     = string
    database_user_password = string
    backup_option = object({
      retention_period_day     = string
      starting_time_hour       = string
      archive_frequency_minute = string
    })
  })
  default = {
    audit_enabled = false
    backup_option = {
      archive_frequency_minute = "60"
      retention_period_day     = "7"
      starting_time_hour       = "12"
    }
    database_encoding      = "UTF-8"
    database_locale        = "C"
    database_name          = "phuonghnc"
    database_port          = 2866
    database_user_name     = "phuonghnc"
    database_user_password = "ENTER YOUR RESOURCE'S DATABASE_USER_PASSWORD"
  }
}

variable "instance_groups" {
  type = list(object({
    role_type        = string
    server_type_name = string
    block_storage_groups = list(object({
      role_type      = string
      volume_type    = string
      size_gb        = number
      max_iops       = optional(number)
      max_throughput = optional(number)
    }))
    instances = list(object({
      role_type          = string
      zone_name          = optional(string)
      local_ip_address   = optional(string)
      service_ip_address = optional(string)
      public_ip_id       = optional(string)
    }))
  }))
  default = [{
    block_storage_groups = [{
      role_type   = "OS"
      size_gb     = 104
      volume_type = "SSD"
      }, {
      max_iops       = 5000
      max_throughput = 500
      role_type      = "DATA"
      size_gb        = 16
      volume_type    = "SSD_Provisioned"
    }]
    instances = [{
      role_type = "ACTIVE"
      zone_name = "kr-west1-y"
      }, {
      role_type = "STANDBY"
      zone_name = "kr-west1-y"
    }]
    role_type        = "ACTIVE_STANDBY"
    server_type_name = "db1v2m4"
  }]
}

variable "local_subnet_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S LOCAL_SUBNET_ID"
}

variable "instance_name_prefix" {
  type    = string
  default = "phuonghnc"
}

variable "name" {
  type    = string
  default = "phuonghnc"
}

variable "subnet_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S SUBNET_ID"
}

variable "timezone" {
  type    = string
  default = "Asia/Seoul"
}

// OPTION
variable "maintenance_option" {
  type = object({
    period_hour            = string
    starting_day_of_week   = string
    starting_time          = string
    use_maintenance_option = bool
  })
  default = {
    period_hour            = "0.5"
    starting_day_of_week   = "MON"
    starting_time          = "0000"
    use_maintenance_option = true
  }
}

variable "vip_public_ip_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S VIP_PUBLIC_IP_ID"
}

variable "virtual_ip_address" {
  type    = string
  default = null
}

variable "service_state" {
  type    = string
  default = "RUNNING"
}

variable "tags" {
  type    = map(string)
  default = {}
}

variable "service_watch_log_collection" {
  type    = bool
  default = false
}


