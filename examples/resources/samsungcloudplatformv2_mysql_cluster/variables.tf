variable "dbaas_engine_version_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S DBAAS_ENGINE_VERSION_ID"
}

variable "allowable_ip_addresses" {
  type    = set(string)
  default = ["192.168.10.1/32"]
}

variable "ha_enabled" {
  type    = bool
  default = true
}

variable "nat_enabled" {
  type    = bool
  default = false
}

variable "local_subnet_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S LOCAL_SUBNET_ID"
}

variable "init_config_option" {
  type = object({
    database_name           = string
    database_user_name      = string
    database_user_password  = string
    database_port           = number
    database_character_set  = string
    database_case_sensitive = bool
    backup_option = object({
      retention_period_day     = string
      starting_time_hour       = string
      archive_frequency_minute = string
    })
  })
  default = {
    backup_option = {
      archive_frequency_minute = "30"
      retention_period_day     = "7"
      starting_time_hour       = "11"
    }
    database_case_sensitive = true
    database_character_set  = "utf8"
    database_name           = "terra"
    database_port           = 2866
    database_user_name      = "terra"
    database_user_password  = "ENTER YOUR RESOURCE'S DATABASE_USER_PASSWORD"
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
      role_type        = string
      zone_name        = string
      local_ip_address = string
    }))
  }))
  default = [{
    block_storage_groups = [{
      role_type   = "OS"
      size_gb     = 104
      volume_type = "SSD"
      }, {
      max_iops       = 5000
      max_throughput = 250
      role_type      = "DATA"
      size_gb        = 16
      volume_type    = "SSD_Provisioned"
      }, {
      max_iops       = 6000
      max_throughput = 300
      role_type      = "DATA"
      size_gb        = 16
      volume_type    = "SSD_Provisioned"
    }]
    instances = [{
      local_ip_address = "192.170.2.13"
      role_type        = "ACTIVE"
      zone_name        = "kr-west1-a"
      }, {
      local_ip_address = "192.170.2.15"
      role_type        = "STANDBY"
      zone_name        = "kr-west1-a"
    }]
    role_type        = "ACTIVE_STANDBY"
    server_type_name = "db1v2m4"
  }]
}

variable "instance_name_prefix" {
  type    = string
  default = "terrab"
}

variable "name" {
  type    = string
  default = "terrab"
}

variable "subnet_id" {
  type    = string
  default = "ENTER YOUR RESOURCE'S SUBNET_ID"
}

variable "timezone" {
  type    = string
  default = "Asia/Seoul"
}

variable "maintenance_option" {
  type = object({
    period_hour            = string
    starting_day_of_week   = string
    starting_time          = string
    use_maintenance_option = bool
  })
  default = {
    period_hour            = null
    starting_day_of_week   = null
    starting_time          = null
    use_maintenance_option = false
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
  type = map(string)
  default = {
    key = "value"
  }
}

variable "service_watch_log_collection" {
  type    = bool
  default = false
}


