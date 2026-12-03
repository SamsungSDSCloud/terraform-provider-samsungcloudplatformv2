provider "samsungcloudplatformv2" {
}

resource "samsungcloudplatformv2_queueservice_queue" "queue" {
  name                          = var.queue_name
  message_size                  = var.message_size
  message_retention_period      = var.message_retention_period
  message_retention_period_unit = var.message_retention_period_unit
  tags                          = var.tags
}

# Import : terraform import samsungcloudplatformv2_queueservice_queue.queue {queue_id}
