package database

// Schema value sets shared by the DBaaS cluster resources.
var (
	// VolumeTypes is the allowed block storage volume_type values.
	VolumeTypes = []string{"SSD", "SSD_KMS", "HDD", "HDD_KMS", "SSD_Provisioned"}

	// ServiceStates is the allowed cluster service_state values a user can set.
	ServiceStates = []string{"RUNNING", "STOPPED"}
)

// QoS ranges for SSD_Provisioned block storage.
const (
	MaxIopsMin       int32 = 5000
	MaxIopsMax       int32 = 20000
	MaxThroughputMin int32 = 250
	MaxThroughputMax int32 = 1000
)
