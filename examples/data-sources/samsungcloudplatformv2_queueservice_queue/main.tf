provider "samsungcloudplatformv2" {
}

resource "samsungcloudplatformv2_queueservice_queue" "queue" {
  name                          = var.queue_name
  message_size                  = 256
  message_retention_period      = 4
  message_retention_period_unit = "day"
  tags                          = var.tags
}

# The queue is looked up by id. With tags, the queue must have every given tag (exact,
# case-sensitive); when it does not, or the id does not exist, queue is null without an error.
data "samsungcloudplatformv2_queueservice_queue" "queue" {
  id   = samsungcloudplatformv2_queueservice_queue.queue.id
  tags = var.tags
}
