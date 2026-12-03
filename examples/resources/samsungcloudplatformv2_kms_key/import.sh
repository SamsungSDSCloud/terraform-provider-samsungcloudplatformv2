# Only user-managed keys can be imported; SCP service-managed keys are unsupported.
# Use the same account, endpoint, and region as the existing key.
# Match name, purpose, and key_type to avoid replacement and permanent deletion.
# Set auto_rotate, rotate_cycle, and description to their existing values.
terraform import samsungcloudplatformv2_kms_key.key KEY_ID

# Import records only the ID. Confirm a no-op terraform plan before applying.
