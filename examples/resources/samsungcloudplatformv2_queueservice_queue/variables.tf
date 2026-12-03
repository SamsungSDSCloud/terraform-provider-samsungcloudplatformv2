variable "queue_name" {
  type    = string
  default = "example-queue"
}

variable "message_size" {
  type    = number
  default = 256
}

variable "message_retention_period" {
  type    = number
  default = 4
}

variable "message_retention_period_unit" {
  type    = string
  default = "day"
}

variable "tags" {
  type = map(string)
  default = {
    key = "value"
  }
}



