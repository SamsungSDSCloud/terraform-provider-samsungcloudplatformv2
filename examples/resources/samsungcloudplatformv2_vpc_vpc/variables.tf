variable "vpc_cidr" {
  type    = string
  default = "192.167.0.0/18"
}

variable "vpc_description" {
  type    = string
  default = "test_description"
}

variable "vpc_name" {
  type    = string
  default = "testvp"
}

variable "zone_type" {
  type    = string
  default = "PUBLIC"
}

variable "zones" {
  type    = list(string)
  default = null
}



