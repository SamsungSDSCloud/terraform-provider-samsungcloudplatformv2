variable "size" {
  type        = number
  description = "Keys per request. Leave null for the provider's page size when page is null, or the server default of 20 with page."
  default     = null
}

variable "page" {
  type        = number
  description = "Page to read (from 0). Leave null to read every page."
  default     = null
}

variable "sort" {
  type        = string
  description = "Sort order as field:asc or field:desc."
  default     = "created_at:desc"
}

variable "name" {
  type        = string
  description = "Filter by key name."
  default     = null
}



