variable "name" {
  type    = string
  default = ""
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



