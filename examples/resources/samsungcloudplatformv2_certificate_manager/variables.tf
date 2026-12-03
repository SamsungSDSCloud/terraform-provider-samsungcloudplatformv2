variable "cert_body" {
  type        = string
  description = "Base64-encoded certificate PEM. Replace with your certificate."
  default     = "<BASE64_ENCODED_CERTIFICATE>"
}

variable "cert_chain" {
  type        = string
  description = "(Optional) Base64-encoded certificate chain. Set to null when not required."
  default     = "<BASE64_ENCODED_CERTIFICATE_CHAIN>"
}

variable "name" {
  type    = string
  default = "test_gdcv_251027"
}

variable "private_key" {
  type        = string
  description = "Base64-encoded private key PEM. Replace with your private key."
  default     = "<BASE64_ENCODED_PRIVATE_KEY>"
}

variable "region" {
  type    = string
  default = "kr-west1"
}

variable "timezone" {
  type    = string
  default = "Asia/Seoul"
}

variable "recipients" {
  type = list(map(string))
  default = [{
    region    = "Asia/Seoul"
    user_id   = "ENTER YOUR RESOURCE'S USER_ID"
    user_name = "userA@samsung.com"
  }]
}

variable "tags" {
  type = map(string)
  default = {
    test_tag_key  = "test_tag_value"
    test_tag_key2 = "test_tag_value2"
  }
}


