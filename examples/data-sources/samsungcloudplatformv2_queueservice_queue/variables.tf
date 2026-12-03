variable "queue_name" {
  type    = string
  default = "example-queue"
}

variable "tags" {
  type = map(string)
  default = {
    key = "value"
  }
}



