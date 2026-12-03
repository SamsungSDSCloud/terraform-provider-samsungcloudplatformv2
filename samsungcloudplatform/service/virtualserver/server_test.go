package virtualserver_test

// samsungcloudplatformv2_virtualserver_server 수용 테스트.
//
// 표준과 달리 서버 생성에 필요한 자원은 계정에 이미 있는 자원을 data source 로 조회해 쓴다.
// 테스트 계정에 아래 자원이 미리 있어야 하며, 테스트는 이 자원을 만들거나 지우지 않는다.
//   - kr-west1-a 의 ACTIVE, PRIMARY, PUBLIC(또는 PRIVATE) subnet
//   - keypair 1개 이상
//   - security group 1개 이상
//   - policy 가 affinity 또는 anti-affinity 인 server group 1개 이상
//
// NIC 추가 Step 은 subnet_id 대신 테스트가 만든 port 를 port_id 로 붙인다.
// subnet_id 로 붙이면 fixed_ip 가 필수인데, subnet 의 미사용 IP 는 환경마다 다르기 때문이다.
// port 는 samsungcloudplatformv2_vpc_port 가 아니라 SDK 로 직접 만들고 지운다(nicPort).
// vpc_port 는 fixed_ip_address 를 지정하지 않으면 "fixed_ip_address": null 을 보내 API 가 400 을 반환한다.

import (
	"context"
	"errors"
	"fmt"
	sysuser "os/user"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	vsclient "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/virtualserver"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common/tag"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/config"
	vsservice "github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/service/virtualserver"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	scpvirtualserver "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/virtualserver/1.6"
	scpvpc "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/library/vpc/1.2"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	serverResourceType = "samsungcloudplatformv2_virtualserver_server"
	serverResourceName = serverResourceType + ".test"

	securityGroupsDataSourceName = "data.samsungcloudplatformv2_security_group_security_groups.test"

	testAccServerZone      = "kr-west1-a"
	testAccServerZoneOther = "kr-west1-b"

	testAccServerType        = "s1v1m2"
	testAccServerTypeUpdated = "s1v2m4"

	testAccServerBootSize        = 104
	testAccServerBootSizeUpdated = 112

	// The volume is deleted asynchronously after the server is deleted or the volume is detached.
	testAccVolumeDeleteTimeout = 10 * time.Minute
)

// Import cannot know the keys of the config, so it names the extra volumes volume_1, volume_2, ... in order
// (nextGeneratedKey). The volume that remains until the import step must therefore be volume_1;
// with other keys the import step fails on the keys only.
const (
	extraVolumesNone = `{}`

	extraVolumesAdded = `{
    volume_1 = {
      type                  = "SSD_Provisioned"
      size                  = 8
      max_iops              = 5000
      max_throughput        = 250
      delete_on_termination = true
    }
    volume_2 = {
      type                  = "SSD"
      size                  = 8
      delete_on_termination = true
    }
  }`

	extraVolumesQosUpdated = `{
    volume_1 = {
      type                  = "SSD_Provisioned"
      size                  = 8
      max_iops              = 10000
      max_throughput        = 500
      delete_on_termination = true
    }
    volume_2 = {
      type                  = "SSD"
      size                  = 8
      delete_on_termination = true
    }
  }`

	extraVolumesOneRemoved = `{
    volume_1 = {
      type                  = "SSD_Provisioned"
      size                  = 8
      max_iops              = 10000
      max_throughput        = 500
      delete_on_termination = true
    }
  }`
)

var testAccServerProviders = map[string]func() (tfprotov6.ProviderServer, error){
	"samsungcloudplatformv2": providerserver.NewProtocol6WithError(samsungcloudplatform.NewProvider("test")),
}

// serverParams 는 각 Step 에서 바꾸는 서버 인자이다.
type serverParams struct {
	name           string
	serverType     string
	zone           string
	tagValue       string
	bootSize       int
	extraVolumes   string // HCL map
	securityGroups string // HCL list
	nicPortName    string // Name of the port (nicPort) attached as interface_2. Empty means no interface_2.
	state          string // Empty means ACTIVE.
	lock           string // "true" or "false". Empty means not in the config.

	// Below are set by the GPU Server test (server_gpu_test.go).
	imageId         string // HCL expression. Empty means the standard image of testAccServerLookups.
	productOffering string // Empty means not in the config.
	noServerGroup   bool   // true means no server_group_id.
	extraConfig     string // HCL added to the config, such as more data sources.
}

// testAccServerLookups 는 서버 생성에 필요한 자원을 계정에서 조회한다.
//
// The subnet is looked up in testAccServerZone, not in the zone of the step, so that the step that changes
// the zone still finds a subnet and fails with the immutable error of ModifyPlan.
func testAccServerLookups() string {
	return fmt.Sprintf(`
# Standard image, selected by name so that every run uses the same image.
data "samsungcloudplatformv2_virtualserver_images" "test" {
  scp_image_type = "standard"
  status         = "active"
  name           = "Alma 9.6"
}

data "samsungcloudplatformv2_virtualserver_keypairs" "test" {}

data "samsungcloudplatformv2_security_group_security_groups" "test" {}

# Server group of a fixed policy. A partition group needs partition_number, so it is not used.
data "samsungcloudplatformv2_virtualserver_server_groups" "test" {
  filter {
    name      = "policy"
    values    = ["affinity", "anti-affinity"]
    use_regex = false
  }
}

data "samsungcloudplatformv2_vpc_subnets" "test" {
  state = "ACTIVE"
  sort  = "created_at:asc"
}

# The data source has no type filter, so the subnets for a server are picked here.
#   type     : vpc v1.3 split GENERAL into PUBLIC and PRIVATE. LOCAL and VPC_ENDPOINT are not for a server NIC.
#   category : PRIMARY only. A SECONDARY subnet is added to a primary one.
#   zones    : the subnet must be in the zone of the server.
locals {
  server_subnet_ids = [
    for s in data.samsungcloudplatformv2_vpc_subnets.test.subnets : s.id
    if contains(["PUBLIC", "PRIVATE"], s.type) && s.category == "PRIMARY" && try(contains(s.zones, %[1]q), false)
  ]
}
`, testAccServerZone)
}

const nicPortDataSourceName = "data.samsungcloudplatformv2_vpc_ports.nic"

func testAccServerNetworks(withNic bool) string {
	if !withNic {
		return `{
    interface_1 = {
      subnet_id = local.server_subnet_ids[0]
    }
  }`
	}
	return `{
    interface_1 = {
      subnet_id = local.server_subnet_ids[0]
    }
    interface_2 = {
      port_id = data.samsungcloudplatformv2_vpc_ports.nic.ports[0].id
    }
  }`
}

// testAccServerNicPortConfig looks up the port attached as interface_2.
// The port is created with the API in PreConfig of the NIC step (nicPort.create), before the plan reads this.
func testAccServerNicPortConfig(portName string) string {
	if portName == "" {
		return ""
	}
	return fmt.Sprintf(`
data "samsungcloudplatformv2_vpc_ports" "nic" {
  name = %q
}
`, portName)
}

func testAccServerConfig(p serverParams) string {
	state := p.state
	if state == "" {
		state = "ACTIVE"
	}
	imageId := p.imageId
	if imageId == "" {
		imageId = "data.samsungcloudplatformv2_virtualserver_images.test.ids[0]"
	}

	var optional strings.Builder
	if !p.noServerGroup {
		optional.WriteString("  server_group_id  = data.samsungcloudplatformv2_virtualserver_server_groups.test.ids[0]\n")
	}
	if p.productOffering != "" {
		fmt.Fprintf(&optional, "  product_offering = %q\n", p.productOffering)
	}
	if p.lock != "" {
		fmt.Fprintf(&optional, "  lock             = %s\n", p.lock)
	}

	return testAccServerLookups() + p.extraConfig + testAccServerNicPortConfig(p.nicPortName) + fmt.Sprintf(`
resource "samsungcloudplatformv2_virtualserver_server" "test" {
  name            = %[1]q
  state           = %[9]q
  image_id        = %[10]s
  server_type_id  = %[2]q
  keypair_name    = data.samsungcloudplatformv2_virtualserver_keypairs.test.names[0]
  zone            = %[3]q
  security_groups = %[4]s
%[11]s
  networks = %[5]s

  # delete_on_termination = true so that the boot volume does not remain after the test.
  boot_volume = {
    type                  = "SSD"
    size                  = %[6]d
    delete_on_termination = true
  }

  extra_volumes = %[7]s

  tags = {
    testscope = %[8]q
  }
}
`, p.name, p.serverType, p.zone, p.securityGroups, testAccServerNetworks(p.nicPortName != ""), p.bootSize, p.extraVolumes, p.tagValue,
		state, imageId, optional.String())
}

// testAccServerClient builds a client from ~/.scpconf, the same files the provider reads in the test.
func testAccServerClient() (client.Instance, error) {
	user, err := sysuser.Current()
	if err != nil {
		return client.Instance{}, err
	}

	providerConfig := config.ProviderConfig{}
	config.LoadServiceConfig(nil, filepath.Join(user.HomeDir, ".scpconf", config.ServiceConfigFile), &providerConfig)
	config.LoadCredentialsConfig(nil, filepath.Join(user.HomeDir, ".scpconf", config.CredentialConfigFile), &providerConfig)

	scpClient, err := client.NewSCPClient(&providerConfig)
	if err != nil {
		return client.Instance{}, fmt.Errorf("error creating SCP client: %w", err)
	}
	return client.Instance{Client: scpClient}, nil
}

// isNotFound reports whether err is a 404 from the API.
// virtualserverutil.GetStatusCodeFromError assumes an API error with an "errors" body and panics otherwise,
// so the status line of the API error is checked instead. Any other error is not a 404.
func isNotFound(err error) bool {
	var apiErr *scpsdk.GenericOpenAPIError
	return errors.As(err, &apiErr) && strings.HasPrefix(apiErr.Error(), "404")
}

// waitForVolumeGone waits until the volume is 404. A volume in an error state fails at once.
// A volume is deleted asynchronously after the server is deleted (delete_on_termination = true)
// and after it is detached (deleteExtraVolume does not wait for the result).
func waitForVolumeGone(ctx context.Context, inst client.Instance, volumeId string) error {
	return client.WaitForStatus(ctx, nil, []string{"PENDING"}, []string{"DELETED"}, func() (interface{}, string, error) {
		volume, err := inst.Client.VirtualServer.GetVolume(ctx, volumeId)
		if err != nil {
			if isNotFound(err) {
				return struct{}{}, "DELETED", nil
			}
			return nil, "", err
		}
		if strings.HasPrefix(volume.State, "error") {
			return nil, "", fmt.Errorf("volume %s is in state %s", volumeId, volume.State)
		}
		return volume, "PENDING", nil
	}, testAccVolumeDeleteTimeout, -1, -1, -1)
}

// testAccCheckServerDestroy reads every server of the last state and its volumes. Each must be gone (404).
// Delete waits until the server is gone (AsyncPollingServerDeleted), so the server is read once.
// The volumes with delete_on_termination = true are deleted after the server, so they are waited for.
func testAccCheckServerDestroy(s *terraform.State) error {
	inst, err := testAccServerClient()
	if err != nil {
		return err
	}
	ctx := context.Background()

	// The port of the NIC step is not in the state. nicPort.delete deletes it after this check.
	for _, rs := range s.RootModule().Resources {
		if rs.Type != serverResourceType {
			continue
		}

		_, err := inst.Client.VirtualServer.GetServer(ctx, rs.Primary.ID)
		if err == nil {
			return fmt.Errorf("server %s still exists after destroy", rs.Primary.ID)
		}
		if !isNotFound(err) {
			return fmt.Errorf("unexpected error while checking server %s: %v", rs.Primary.ID, err)
		}

		for _, volumeId := range volumesDeletedWithServer(rs.Primary.Attributes) {
			if err := waitForVolumeGone(ctx, inst, volumeId); err != nil {
				return fmt.Errorf("volume %s of server %s was not deleted: %v", volumeId, rs.Primary.ID, err)
			}
		}
	}
	return nil
}

// volumesDeletedWithServer returns the ids of the boot volume and the extra volumes
// that have delete_on_termination = true in the state.
func volumesDeletedWithServer(attrs map[string]string) []string {
	var ids []string
	for key, value := range attrs {
		if !strings.HasSuffix(key, ".delete_on_termination") || value != "true" {
			continue
		}
		prefix := strings.TrimSuffix(key, "delete_on_termination")
		if prefix != "boot_volume." && !strings.HasPrefix(prefix, "extra_volumes.") {
			continue
		}
		if id := attrs[prefix+"id"]; id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// rememberAttr keeps an attribute of the state for a later step.
func rememberAttr(address, key string, value *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[address]
		if !ok {
			return fmt.Errorf("%s is not in the state", address)
		}
		*value = rs.Primary.Attributes[key]
		if *value == "" {
			return fmt.Errorf("%s has no %s", address, key)
		}
		return nil
	}
}

// testAccCheckVolumeGone checks that a volume removed from extra_volumes is deleted, not only detached.
func testAccCheckVolumeGone(volumeId *string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		inst, err := testAccServerClient()
		if err != nil {
			return err
		}
		return waitForVolumeGone(context.Background(), inst, *volumeId)
	}
}

// testAccCheckServerAPI checks the server as the API has it, not as the state says.
func testAccCheckServerAPI(address string, check func(*scpvirtualserver.ServerShowResponseV1Dot6) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[address]
		if !ok {
			return fmt.Errorf("%s is not in the state", address)
		}
		inst, err := testAccServerClient()
		if err != nil {
			return err
		}
		srv, err := inst.Client.VirtualServer.GetServer(context.Background(), rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("get server %s: %w", rs.Primary.ID, err)
		}
		return check(srv)
	}
}

// testAccNicPortDeleteTimeout : right after the server is deleted, the port can still be attached.
const testAccNicPortDeleteTimeout = 5 * time.Minute

// nicPort is the port of the NIC step. The test creates and deletes it with the SDK, not with Terraform.
type nicPort struct {
	t        *testing.T
	name     string
	subnetId string // subnet of interface_1, set by the create step
	id       string // set by create
}

func vpcPortsAPI(inst client.Instance) *scpvpc.VpcV1PortsApiAPIService {
	return scpvpc.NewAPIClient(inst.Client.VpcV1Dot2.Config).VpcV1PortsApiAPI
}

// create creates the port without fixed_ip_address, so that the API assigns an IP, and registers its deletion.
// t.Cleanup runs after resource.Test has destroyed the server, so the port is deleted after the server.
func (p *nicPort) create() {
	inst, err := testAccServerClient()
	if err != nil {
		p.t.Fatal(err)
	}
	resp, _, err := vpcPortsAPI(inst).CreatePort(context.Background()).
		PortCreateRequest(*scpvpc.NewPortCreateRequest(p.name, p.subnetId)).Execute()
	if err != nil {
		p.t.Fatalf("create port %s: %v\n%s", p.name, err, client.GetDetailFromError(err))
	}
	port := resp.Port.Get()
	if port == nil {
		p.t.Fatalf("create port %s: no port in the response", p.name)
	}
	p.id = port.Id
	p.t.Cleanup(p.delete)
	p.t.Logf("  port %s (%s) created in subnet %s", p.id, port.FixedIpAddress, p.subnetId)
}

// delete deletes the port and waits until it is 404. The delete is retried while it fails (port still attached).
func (p *nicPort) delete() {
	inst, err := testAccServerClient()
	if err != nil {
		p.t.Errorf("[CLEANUP] port %s 삭제 FAIL: %v", p.id, err)
		return
	}
	api := vpcPortsAPI(inst)
	ctx := context.Background()
	from := time.Now()
	requested := false

	err = client.WaitForStatus(ctx, nil, []string{"PENDING"}, []string{"DELETED"}, func() (interface{}, string, error) {
		_, _, err := api.ShowPort(ctx, p.id).Execute()
		if isNotFound(err) {
			return struct{}{}, "DELETED", nil
		}
		if err != nil {
			return nil, "", err
		}
		if !requested {
			if _, err := api.DeletePort(ctx, p.id).Execute(); err != nil && !isNotFound(err) {
				p.t.Logf("  delete port %s failed, retrying: %v", p.id, err)
			} else {
				requested = true
			}
		}
		return struct{}{}, "PENDING", nil
	}, testAccNicPortDeleteTimeout, -1, -1, -1)

	if err != nil {
		p.t.Errorf("[CLEANUP] port %s 삭제 FAIL (%s): %v. 직접 삭제해야 한다.", p.id, time.Since(from).Round(time.Second), err)
		return
	}
	p.t.Logf("[CLEANUP] port %s 삭제 PASS (%s)", p.id, time.Since(from).Round(time.Second))
}

// testAccCheckNicPort checks in the API that the port is attached to the server with the IP in the state.
func testAccCheckNicPort(p *nicPort, serverAddress string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		server, ok := s.RootModule().Resources[serverAddress]
		if !ok {
			return fmt.Errorf("%s is not in the state", serverAddress)
		}
		inst, err := testAccServerClient()
		if err != nil {
			return err
		}
		resp, err := inst.Client.VpcV1Dot2.GetPort(context.Background(), p.id)
		if err != nil {
			return fmt.Errorf("get port %s: %w", p.id, err)
		}
		port := resp.GetPort()
		if port.AttachedResourceId != server.Primary.ID {
			return fmt.Errorf("port %s is attached to %q in the API, want server %s", p.id, port.AttachedResourceId, server.Primary.ID)
		}
		if got := server.Primary.Attributes["networks.interface_2.fixed_ip"]; got != port.FixedIpAddress {
			return fmt.Errorf("networks.interface_2.fixed_ip is %q, want %q (IP of port %s)", got, port.FixedIpAddress, p.id)
		}
		return nil
	}
}

// testAccCheckNicPortDetached checks in the API that the port is no longer an interface of the server.
// A detached port is not deleted, so it must still exist and not be attached to the server.
func testAccCheckNicPortDetached(p *nicPort, serverAddress string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		server, ok := s.RootModule().Resources[serverAddress]
		if !ok {
			return fmt.Errorf("%s is not in the state", serverAddress)
		}
		inst, err := testAccServerClient()
		if err != nil {
			return err
		}
		ctx := context.Background()

		itfs, err := inst.Client.VirtualServer.GetServerInterfaceList(ctx, server.Primary.ID)
		if err != nil {
			return fmt.Errorf("list interfaces of server %s: %w", server.Primary.ID, err)
		}
		for _, itf := range itfs.Interfaces {
			if itf.PortId == p.id {
				return fmt.Errorf("port %s is still an interface of server %s in the API", p.id, server.Primary.ID)
			}
		}

		resp, err := inst.Client.VpcV1Dot2.GetPort(ctx, p.id)
		if err != nil {
			return fmt.Errorf("get port %s (a detached port must remain): %w", p.id, err)
		}
		port := resp.GetPort()
		if port.AttachedResourceId == server.Primary.ID {
			return fmt.Errorf("port %s is still attached to server %s in the API", p.id, server.Primary.ID)
		}
		return nil
	}
}

// testAccCheckServerState checks the state of the server in the state and in the API.
func testAccCheckServerState(address, want string) resource.TestCheckFunc {
	return resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(address, "state", want),
		testAccCheckServerAPI(address, func(srv *scpvirtualserver.ServerShowResponseV1Dot6) error {
			if string(srv.State) != want {
				return fmt.Errorf("server %s is %s in the API, want %s", srv.Id, srv.State, want)
			}
			return nil
		}),
	)
}

func expectUpdate() resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(serverResourceName, plancheck.ResourceActionUpdate),
		},
	}
}

// TestAccServerResourceTest is the lifecycle test: create, update, import and delete.
//
// Not covered by an update step:
//   - server_group_id : immutable (ModifyPlan). It is set on create and checked there.
//   - boot volume QoS : the volume type cannot be changed, so the SSD boot volume cannot get QoS.
//     The QoS update of a volume (updateSingleVolume) is checked with the SSD_Provisioned extra volume.
func TestAccServerResourceTest(t *testing.T) {
	// A different name for every run, with the prefix the sweeper looks for.
	name := acctest.RandomWithPrefix("test-acc")
	// Port name: 3-20 characters of [a-zA-Z0-9-], so the server name is too long for it.
	nic := &nicPort{t: t, name: "test-acc-" + acctest.RandString(8)}

	// Each step changes one thing from the step before it.
	created := serverParams{
		name:           name,
		serverType:     testAccServerType,
		zone:           testAccServerZone,
		tagValue:       "test-acc",
		bootSize:       testAccServerBootSize,
		extraVolumes:   extraVolumesNone,
		securityGroups: `[]`,
	}

	renamed := created
	renamed.name = name + "-upd"
	renamed.tagValue = "test-acc-updated"

	resized := renamed
	resized.serverType = testAccServerTypeUpdated

	bootExtended := resized
	bootExtended.bootSize = testAccServerBootSizeUpdated

	volumesAdded := bootExtended
	volumesAdded.extraVolumes = extraVolumesAdded

	qosUpdated := volumesAdded
	qosUpdated.extraVolumes = extraVolumesQosUpdated

	volumeRemoved := qosUpdated
	volumeRemoved.extraVolumes = extraVolumesOneRemoved

	sgAdded := volumeRemoved
	sgAdded.securityGroups = `[` + securityGroupsDataSourceName + `.ids[0]]`

	nicAdded := sgAdded
	nicAdded.nicPortName = nic.name

	// interface_2 removed. The following steps, Import included, run with one NIC.
	nicRemoved := nicAdded
	nicRemoved.nicPortName = ""

	stopped := nicRemoved
	stopped.state = "SHUTOFF"

	deallocated := stopped // DEALLOCATED is for GPU Server only: rejected at plan
	deallocated.state = "DEALLOCATED"

	started := stopped
	started.state = "ACTIVE"

	locked := started
	locked.lock = "true"

	unlocked := locked // unlock. The server must be unlocked before the final destroy.
	unlocked.lock = "false"

	last := unlocked

	createdShutoff := created // SHUTOFF on create: rejected at plan
	createdShutoff.state = "SHUTOFF"

	createdDeallocated := created // DEALLOCATED on create: rejected at plan
	createdDeallocated.state = "DEALLOCATED"

	zoneChanged := last // zone cannot be changed
	zoneChanged.zone = testAccServerZoneOther

	var removedVolumeId, defaultPortId string

	steps := []accStep{
		// No server exists yet, so nothing is created when the plan is rejected.
		{
			name: "생성 거부: state=SHUTOFF",
			step: resource.TestStep{
				Config:      testAccServerConfig(createdShutoff),
				ExpectError: regexp.MustCompile(`Server state must be 'ACTIVE' during creation`),
			},
		},
		{
			name: "생성 거부: state=DEALLOCATED",
			step: resource.TestStep{
				Config:      testAccServerConfig(createdDeallocated),
				ExpectError: regexp.MustCompile(`Server state must be 'ACTIVE' during creation`),
			},
		},
		{
			name: "생성",
			step: resource.TestStep{
				Config: testAccServerConfig(created),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "name", created.name),
					resource.TestCheckResourceAttr(serverResourceName, "state", "ACTIVE"),
					resource.TestCheckResourceAttr(serverResourceName, "server_type_id", created.serverType),
					resource.TestCheckResourceAttr(serverResourceName, "zone", created.zone),
					resource.TestCheckResourceAttr(serverResourceName, "boot_volume.type", "SSD"),
					resource.TestCheckResourceAttr(serverResourceName, "boot_volume.size", fmt.Sprint(created.bootSize)),
					resource.TestCheckResourceAttr(serverResourceName, "boot_volume.delete_on_termination", "true"),
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.%", "0"),
					resource.TestCheckResourceAttr(serverResourceName, "security_groups.#", "0"),
					resource.TestCheckResourceAttr(serverResourceName, "networks.%", "1"),
					resource.TestCheckResourceAttr(serverResourceName, "tags.%", "1"),
					resource.TestCheckResourceAttr(serverResourceName, "tags.testscope", created.tagValue),
					resource.TestCheckResourceAttrPair(serverResourceName, "image_id",
						"data.samsungcloudplatformv2_virtualserver_images.test", "ids.0"),
					resource.TestCheckResourceAttrPair(serverResourceName, "keypair_name",
						"data.samsungcloudplatformv2_virtualserver_keypairs.test", "names.0"),
					resource.TestCheckResourceAttrPair(serverResourceName, "server_group_id",
						"data.samsungcloudplatformv2_virtualserver_server_groups.test", "ids.0"),
					resource.TestCheckResourceAttr(serverResourceName, "product_offering", "virtual_server"),
					resource.TestCheckResourceAttr(serverResourceName, "lock", "false"),
					resource.TestCheckResourceAttrSet(serverResourceName, "id"),
					resource.TestCheckResourceAttrSet(serverResourceName, "boot_volume.id"),
					resource.TestCheckResourceAttrSet(serverResourceName, "networks.interface_1.subnet_id"),
					resource.TestCheckResourceAttrSet(serverResourceName, "networks.interface_1.port_id"),
					resource.TestCheckResourceAttrSet(serverResourceName, "networks.interface_1.fixed_ip"),
					resource.TestCheckResourceAttrSet(serverResourceName, "vpc_id"),
					resource.TestCheckResourceAttrSet(serverResourceName, "created_at"),
					rememberAttr(serverResourceName, "networks.interface_1.subnet_id", &nic.subnetId),
					func(s *terraform.State) error {
						a := s.RootModule().Resources[serverResourceName].Primary.Attributes
						t.Logf("  server id=%s, subnet of interface_1=%s (fixed_ip %s)",
							a["id"], a["networks.interface_1.subnet_id"], a["networks.interface_1.fixed_ip"])
						return nil
					},
				),
			},
		},
		// Idempotency: after every step, plugin-testing runs a plan and fails if it is not empty.
		{
			name: "수정: name, tags",
			step: resource.TestStep{
				Config:           testAccServerConfig(renamed),
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "name", renamed.name),
					resource.TestCheckResourceAttr(serverResourceName, "tags.%", "1"),
					resource.TestCheckResourceAttr(serverResourceName, "tags.testscope", renamed.tagValue),
				),
			},
		},
		{
			name: "수정: server type " + resized.serverType,
			step: resource.TestStep{
				Config:           testAccServerConfig(resized),
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "server_type_id", resized.serverType),
					resource.TestCheckResourceAttr(serverResourceName, "state", "ACTIVE"),
				),
			},
		},
		{
			name: fmt.Sprintf("수정: boot volume 확장 %d -> %d", resized.bootSize, bootExtended.bootSize),
			step: resource.TestStep{
				Config:           testAccServerConfig(bootExtended),
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "boot_volume.size", fmt.Sprint(bootExtended.bootSize)),
					resource.TestCheckResourceAttr(serverResourceName, "boot_volume.type", "SSD"),
				),
			},
		},
		{
			name: "수정: extra volume 추가 (SSD_Provisioned, SSD)",
			step: resource.TestStep{
				Config:           testAccServerConfig(volumesAdded),
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.%", "2"),
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_2.type", "SSD"),
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_2.size", "8"),
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_2.delete_on_termination", "true"),
					resource.TestCheckResourceAttrSet(serverResourceName, "extra_volumes.volume_2.id"),
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_1.type", "SSD_Provisioned"),
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_1.size", "8"),
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_1.max_iops", "5000"),
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_1.max_throughput", "250"),
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_1.delete_on_termination", "true"),
					resource.TestCheckResourceAttrSet(serverResourceName, "extra_volumes.volume_1.id"),
					rememberAttr(serverResourceName, "extra_volumes.volume_2.id", &removedVolumeId),
				),
			},
		},
		{
			name: "수정: SSD_Provisioned QoS 5000/250 -> 10000/500",
			step: resource.TestStep{
				Config:           testAccServerConfig(qosUpdated),
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_1.max_iops", "10000"),
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_1.max_throughput", "500"),
				),
			},
		},
		{
			name: "수정: extra volume 제거 (volume_2 detach 후 삭제)",
			step: resource.TestStep{
				Config:           testAccServerConfig(volumeRemoved),
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.%", "1"),
					resource.TestCheckNoResourceAttr(serverResourceName, "extra_volumes.volume_2.id"),
					resource.TestCheckResourceAttrSet(serverResourceName, "extra_volumes.volume_1.id"),
					testAccCheckVolumeGone(&removedVolumeId),
				),
			},
		},
		{
			name: "수정: security group 추가",
			step: resource.TestStep{
				Config:           testAccServerConfig(sgAdded),
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "security_groups.#", "1"),
					resource.TestCheckResourceAttrPair(serverResourceName, "security_groups.0",
						securityGroupsDataSourceName, "ids.0"),
				),
			},
		},
	}

	steps = append(steps, accStep{
		name: "수정: NIC 추가 (port 생성 후 interface_2 로 attach)",
		step: resource.TestStep{
			PreConfig:        nic.create,
			Config:           testAccServerConfig(nicAdded),
			ConfigPlanChecks: expectUpdate(),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(serverResourceName, "networks.%", "2"),
				resource.TestCheckResourceAttrPtr(serverResourceName, "networks.interface_2.port_id", &nic.id),
				resource.TestCheckResourceAttrPtr(nicPortDataSourceName, "ports.0.id", &nic.id),
				resource.TestCheckResourceAttrPair(serverResourceName, "networks.interface_2.subnet_id",
					serverResourceName, "networks.interface_1.subnet_id"),
				testAccCheckNicPort(nic, serverResourceName),
				rememberAttr(serverResourceName, "networks.interface_1.port_id", &defaultPortId),
			),
		},
	}, accStep{
		name: "수정: NIC 해제 (interface_2 제거)",
		step: resource.TestStep{
			Config:           testAccServerConfig(nicRemoved),
			ConfigPlanChecks: expectUpdate(),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(serverResourceName, "networks.%", "1"),
				resource.TestCheckNoResourceAttr(serverResourceName, "networks.interface_2.port_id"),
				resource.TestCheckResourceAttrPtr(serverResourceName, "networks.interface_1.port_id", &defaultPortId),
				testAccCheckNicPortDetached(nic, serverResourceName),
			),
		},
	})

	steps = append(steps,
		accStep{
			name: "상태: ACTIVE -> SHUTOFF",
			step: resource.TestStep{
				Config:           testAccServerConfig(stopped),
				ConfigPlanChecks: expectUpdate(),
				Check:            testAccCheckServerState(serverResourceName, "SHUTOFF"),
			},
		},
		accStep{
			name: "상태 거부: Virtual Server 의 DEALLOCATED",
			step: resource.TestStep{ // ModifyPlan allows DEALLOCATED only for gpu_server and k8s_gpu_vm
				Config:      testAccServerConfig(deallocated),
				ExpectError: regexp.MustCompile(`'DEALLOCATED' is only allowed for GPU Server`),
			},
		},
		accStep{
			name: "상태: SHUTOFF -> ACTIVE",
			step: resource.TestStep{
				Config:           testAccServerConfig(started),
				ConfigPlanChecks: expectUpdate(),
				Check:            testAccCheckServerState(serverResourceName, "ACTIVE"),
			},
		},
		accStep{
			name: "Lock",
			step: resource.TestStep{
				Config:           testAccServerConfig(locked),
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "lock", "true"),
					testAccCheckServerAPI(serverResourceName, func(srv *scpvirtualserver.ServerShowResponseV1Dot6) error {
						if !srv.Locked {
							return fmt.Errorf("server %s is not locked in the API", srv.Id)
						}
						return nil
					}),
				),
			},
		},
		accStep{
			name: "Unlock",
			step: resource.TestStep{
				Config:           testAccServerConfig(unlocked),
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "lock", "false"),
					testAccCheckServerAPI(serverResourceName, func(srv *scpvirtualserver.ServerShowResponseV1Dot6) error {
						if srv.Locked {
							return fmt.Errorf("server %s is still locked in the API", srv.Id)
						}
						return nil
					}),
				),
			},
		},
		// No replace step: this resource has no RequiresReplace field.
		// Immutable fields (image_id, keypair_name, zone, server_group_id, ...) are rejected in ModifyPlan.
		accStep{
			name: "변경 불가: zone 변경 시 plan 에러",
			step: resource.TestStep{
				Config:      testAccServerConfig(zoneChanged),
				ExpectError: regexp.MustCompile(`Immutable fields cannot be modified`),
			},
		},
		accStep{
			name: "Import: ImportStateVerify",
			step: resource.TestStep{
				Config:            testAccServerConfig(last),
				ResourceName:      serverResourceName,
				ImportState:       true,
				ImportStateVerify: true,
				// user_data is not returned by the API, so Read keeps the prior state and it is null after import.
				ImportStateVerifyIgnore: []string{"user_data"},
			},
		},
		accStep{
			name: "Import: import 직후 plan 비어 있음",
			step: resource.TestStep{
				Config:          testAccServerConfig(last),
				ResourceName:    serverResourceName,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
			},
		},
	)

	report := newStepReport(t, steps, nil)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccServerProviders,
		CheckDestroy:             report.checkDestroy(testAccCheckServerDestroy),
		Steps:                    report.steps(),
	})
}

// TestAccServerResourceMultiAttributeUpdateTest changes name, server type, boot volume size,
// extra volumes and tags in one apply, in addition to the individual update steps above.
func TestAccServerResourceMultiAttributeUpdateTest(t *testing.T) {
	created := serverParams{
		name:           acctest.RandomWithPrefix("test-acc"),
		serverType:     testAccServerType,
		zone:           testAccServerZone,
		tagValue:       "test-acc",
		bootSize:       testAccServerBootSize,
		extraVolumes:   extraVolumesNone,
		securityGroups: `[]`,
	}

	updated := created
	updated.name += "-upd"
	updated.serverType = testAccServerTypeUpdated
	updated.bootSize = testAccServerBootSizeUpdated
	updated.extraVolumes = `{
    volume_1 = {
      type                  = "SSD"
      size                  = 8
      delete_on_termination = true
    }
  }`
	updated.tagValue = "test-acc-updated"

	var serverId, bootVolumeId string
	steps := []accStep{
		{
			name: "생성: 동시 수정 전 기본 구성",
			step: resource.TestStep{
				Config: testAccServerConfig(created),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "name", created.name),
					resource.TestCheckResourceAttr(serverResourceName, "server_type_id", created.serverType),
					resource.TestCheckResourceAttr(serverResourceName, "boot_volume.size", fmt.Sprint(created.bootSize)),
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.%", "0"),
					resource.TestCheckResourceAttr(serverResourceName, "tags.testscope", created.tagValue),
					rememberAttr(serverResourceName, "id", &serverId),
					rememberAttr(serverResourceName, "boot_volume.id", &bootVolumeId),
				),
			},
		},
		{
			name: "동시 수정: name, server type, boot volume, extra volume, tags",
			step: resource.TestStep{
				Config:           testAccServerConfig(updated),
				ConfigPlanChecks: expectUpdate(),
				Check: func(s *terraform.State) error {
					// The IDs are recorded during the create step, after the checks are constructed.
					return resource.ComposeAggregateTestCheckFunc(
						resource.TestCheckResourceAttr(serverResourceName, "id", serverId),
						resource.TestCheckResourceAttr(serverResourceName, "boot_volume.id", bootVolumeId),
						resource.TestCheckResourceAttr(serverResourceName, "name", updated.name),
						resource.TestCheckResourceAttr(serverResourceName, "state", "ACTIVE"),
						resource.TestCheckResourceAttr(serverResourceName, "server_type_id", updated.serverType),
						resource.TestCheckResourceAttr(serverResourceName, "boot_volume.type", "SSD"),
						resource.TestCheckResourceAttr(serverResourceName, "boot_volume.size", fmt.Sprint(updated.bootSize)),
						resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.%", "1"),
						resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_1.type", "SSD"),
						resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_1.size", "8"),
						resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.volume_1.delete_on_termination", "true"),
						resource.TestCheckResourceAttrSet(serverResourceName, "extra_volumes.volume_1.id"),
						resource.TestCheckResourceAttr(serverResourceName, "tags.%", "1"),
						resource.TestCheckResourceAttr(serverResourceName, "tags.testscope", updated.tagValue),
					)(s)
				},
			},
		},
	}

	report := newStepReport(t, steps, nil)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccServerProviders,
		CheckDestroy:             report.checkDestroy(testAccCheckServerDestroy),
		Steps:                    report.steps(),
	})
}

// expectDriftedValue is a plan check: the prior value of the attribute in the refresh plan is the value
// changed outside Terraform. It shows that Read put the real value in the state, so the diff is from that change.
type expectDriftedValue struct {
	address string
	attr    string
	want    interface{}
}

func (e expectDriftedValue) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	for _, rc := range req.Plan.ResourceChanges {
		if rc.Address != e.address || rc.Change == nil {
			continue
		}
		before, ok := rc.Change.Before.(map[string]interface{})
		if !ok {
			resp.Error = fmt.Errorf("%s has no prior value in the plan", e.address)
			return
		}
		if got := before[e.attr]; fmt.Sprint(got) != fmt.Sprint(e.want) {
			resp.Error = fmt.Errorf("%s.%s is %v in the refreshed state, want %v (changed outside Terraform)", e.address, e.attr, got, e.want)
		}
		return
	}
	resp.Error = fmt.Errorf("%s is not in the plan", e.address)
}

// driftPlanChecks are the checks of a plan-only step after a change outside Terraform:
// the server is updated in place and the refreshed state has the changed value.
func driftPlanChecks(attr string, drifted interface{}) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{
		PostApplyPostRefresh: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(serverResourceName, plancheck.ResourceActionUpdate),
			expectDriftedValue{address: serverResourceName, attr: attr, want: drifted},
		},
	}
}

// outside runs a change made outside Terraform (console, API) in PreConfig. A failure stops the test.
func outside(t *testing.T, what string, change func(ctx context.Context, inst client.Instance) error) func() {
	return func() {
		inst, err := testAccServerClient()
		if err != nil {
			t.Fatal(err)
		}
		if err := change(context.Background(), inst); err != nil {
			t.Fatalf("%s outside Terraform: %v", what, err)
		}
		t.Logf("  changed outside Terraform: %s", what)
	}
}

// waitForServerState waits until the server has the state in the API.
func waitForServerState(ctx context.Context, inst client.Instance, serverId, want string) error {
	return client.WaitForStatus(ctx, nil, []string{"PENDING"}, []string{want}, func() (interface{}, string, error) {
		srv, err := inst.Client.VirtualServer.GetServer(ctx, serverId)
		if err != nil {
			return nil, "", err
		}
		if srv.State == want {
			return srv, want, nil
		}
		if srv.State == "ERROR" {
			return nil, "", fmt.Errorf("server %s is in state ERROR", serverId)
		}
		return srv, "PENDING", nil
	}, 10*time.Minute, -1, -1, -1)
}

// TestAccServerResourceDriftTest checks that a change made outside Terraform shows up in the plan,
// and that applying the same config brings the value back.
//
// For each field: PreConfig changes it with the API, a plan-only step expects an update whose prior value
// is the changed one (Read reflects it), and the next step applies the config and checks the API.
//   - name  : UpdateServer
//   - tags  : tag.UpdateTags
//   - state : StopServer (ACTIVE -> SHUTOFF)
//   - lock  : LockVirtualServer. lock is Optional + Computed, so it is written in the config (lock = false);
//     without it, Terraform takes the value of the state and there is no diff.
//
// Not covered:
//   - Server deleted outside Terraform: Read returns an error on 404 instead of removing the resource
//     from the state (server.go Read), so the plan fails instead of planning a create.
//     Add the step (PreConfig: DeleteServer, then ExpectResourceAction Create) when Read handles 404.
func TestAccServerResourceDriftTest(t *testing.T) {
	p := serverParams{
		name:           acctest.RandomWithPrefix("test-acc"),
		serverType:     testAccServerType,
		zone:           testAccServerZone,
		tagValue:       "test-acc",
		bootSize:       testAccServerBootSize,
		extraVolumes:   extraVolumesNone,
		securityGroups: `[]`,
		lock:           "false",
	}
	cfg := testAccServerConfig(p)

	const (
		driftedName = "-changed-outside"
		driftedTag  = "changed-outside"
	)
	var serverId string

	steps := []accStep{
		{
			name: "생성",
			step: resource.TestStep{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "name", p.name),
					resource.TestCheckResourceAttr(serverResourceName, "tags.testscope", p.tagValue),
					resource.TestCheckResourceAttr(serverResourceName, "state", "ACTIVE"),
					resource.TestCheckResourceAttr(serverResourceName, "lock", "false"),
					rememberAttr(serverResourceName, "id", &serverId),
				),
			},
		},
		{
			name: "Drift 감지: name 외부 변경",
			step: resource.TestStep{
				PreConfig: outside(t, "rename the server", func(ctx context.Context, inst client.Instance) error {
					_, err := inst.Client.VirtualServer.UpdateServer(ctx, vsclient.ServerResource{
						Id:   types.StringValue(serverId),
						Name: types.StringValue(p.name + driftedName),
					})
					return err
				}),
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks:   driftPlanChecks("name", p.name+driftedName),
			},
		},
		{
			name: "Drift 복구: name",
			step: resource.TestStep{
				Config:           cfg,
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "name", p.name),
					testAccCheckServerAPI(serverResourceName, func(srv *scpvirtualserver.ServerShowResponseV1Dot6) error {
						if srv.Name != p.name {
							return fmt.Errorf("server name is %q in the API, want %q", srv.Name, p.name)
						}
						return nil
					}),
				),
			},
		},
		{
			name: "Drift 감지: tags 외부 변경",
			step: resource.TestStep{
				PreConfig: outside(t, "change the tags of the server", func(ctx context.Context, inst client.Instance) error {
					_, err := tag.UpdateTags(inst.Client, vsservice.ServiceNameVirtualServer, vsservice.ResourceTypeVirtualServer,
						serverId, map[string]attr.Value{"testscope": types.StringValue(driftedTag)}, false)
					return err
				}),
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks:   driftPlanChecks("tags", map[string]interface{}{"testscope": driftedTag}),
			},
		},
		{
			name: "Drift 복구: tags",
			step: resource.TestStep{
				Config:           cfg,
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "tags.%", "1"),
					resource.TestCheckResourceAttr(serverResourceName, "tags.testscope", p.tagValue),
					func(*terraform.State) error {
						inst, err := testAccServerClient()
						if err != nil {
							return err
						}
						tags, err := tag.GetTags(inst.Client, vsservice.ServiceNameVirtualServer, vsservice.ResourceTypeVirtualServer, serverId, false)
						if err != nil {
							return err
						}
						if got := tags.Elements()["testscope"]; got == nil || !got.Equal(types.StringValue(p.tagValue)) {
							return fmt.Errorf("tag testscope is %v in the API, want %q", got, p.tagValue)
						}
						return nil
					},
				),
			},
		},
		{
			name: "Drift 감지: state 외부 변경 (Stop)",
			step: resource.TestStep{
				PreConfig: outside(t, "stop the server", func(ctx context.Context, inst client.Instance) error {
					if err := inst.Client.VirtualServer.StopServer(ctx, serverId); err != nil {
						return err
					}
					// Stop is asynchronous. The plan must see SHUTOFF, not a transient state.
					return waitForServerState(ctx, inst, serverId, "SHUTOFF")
				}),
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks:   driftPlanChecks("state", "SHUTOFF"),
			},
		},
		{
			name: "Drift 복구: state (Start)",
			step: resource.TestStep{
				Config:           cfg,
				ConfigPlanChecks: expectUpdate(),
				Check:            testAccCheckServerState(serverResourceName, "ACTIVE"),
			},
		},
		{
			name: "Drift 감지: lock 외부 변경",
			step: resource.TestStep{
				PreConfig: outside(t, "lock the server", func(ctx context.Context, inst client.Instance) error {
					return inst.Client.VirtualServer.UpdateServerLock(ctx, serverId)
				}),
				Config:             cfg,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks:   driftPlanChecks("lock", true),
			},
		},
		{
			name: "Drift 복구: lock (Unlock)",
			step: resource.TestStep{ // The server must be unlocked before the final destroy.
				Config:           cfg,
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "lock", "false"),
					testAccCheckServerAPI(serverResourceName, func(srv *scpvirtualserver.ServerShowResponseV1Dot6) error {
						if srv.Locked {
							return fmt.Errorf("server %s is still locked in the API", srv.Id)
						}
						return nil
					}),
				),
			},
		},
	}

	report := newStepReport(t, steps, nil)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccServerProviders,
		CheckDestroy:             report.checkDestroy(testAccCheckServerDestroy),
		Steps:                    report.steps(),
	})
}

// accStep is a test step with a name for the result report.
type accStep struct {
	name string
	step resource.TestStep
}

const (
	stepNotRun  = "NOT RUN"
	stepRunning = "RUNNING"
	stepPass    = "PASS"
	stepFail    = "FAIL"
	stepSkip    = "SKIP"
)

// stepReport prints the result of every step while the test runs, and a summary at the end.
//
// plugin-testing has no hook after a step passes. A step passes when the next one starts,
// because a step that fails stops the test. So PreConfig of a step marks the step before it as PASS,
// and the last step is marked when CheckDestroy runs, or at the end of the test.
// If the final terraform destroy itself fails, CheckDestroy is not called and the last step is shown as FAIL.
// The go test output tells the two apart: "Step N/M error" or "Error running post-test destroy".
type stepReport struct {
	t        *testing.T
	accSteps []accStep
	skipped  []string
	status   []string
	started  []time.Time
	elapsed  []time.Duration
	current  int
	destroy  string
	testFrom time.Time
}

func newStepReport(t *testing.T, accSteps []accStep, skipped []string) *stepReport {
	r := &stepReport{
		t:        t,
		accSteps: accSteps,
		skipped:  skipped,
		status:   make([]string, len(accSteps)),
		started:  make([]time.Time, len(accSteps)),
		elapsed:  make([]time.Duration, len(accSteps)),
		current:  -1,
		destroy:  stepNotRun,
		testFrom: time.Now(),
	}
	for i := range r.status {
		r.status[i] = stepNotRun
	}
	for _, s := range skipped {
		t.Logf("[SKIP] %s", s)
	}
	t.Cleanup(r.summary)
	return r
}

// steps returns the test steps with a PreConfig that reports the start of each step.
func (r *stepReport) steps() []resource.TestStep {
	steps := make([]resource.TestStep, len(r.accSteps))
	for i, s := range r.accSteps {
		step := s.step
		preConfig := step.PreConfig
		step.PreConfig = func() {
			r.begin(i)
			if preConfig != nil {
				preConfig()
			}
		}
		steps[i] = step
	}
	return steps
}

func (r *stepReport) label(i int) string {
	return fmt.Sprintf("%d/%d %s", i+1, len(r.accSteps), r.accSteps[i].name)
}

func (r *stepReport) begin(i int) {
	r.passCurrent()
	r.current = i
	r.status[i] = stepRunning
	r.started[i] = time.Now()
	r.t.Logf("[STEP %s] 시작", r.label(i))
}

func (r *stepReport) end(i int, status string) {
	r.status[i] = status
	r.elapsed[i] = time.Since(r.started[i]).Round(time.Second)
	r.t.Logf("[STEP %s] %s (%s)", r.label(i), status, r.elapsed[i])
}

// passCurrent marks the running step as PASS: it is called only when the step has finished without error.
func (r *stepReport) passCurrent() {
	if r.current >= 0 && r.status[r.current] == stepRunning {
		r.end(r.current, stepPass)
	}
}

// checkDestroy wraps the CheckDestroy of the test case to report the deletion.
// It is called after the final terraform destroy has succeeded, also when a step has failed.
func (r *stepReport) checkDestroy(check resource.TestCheckFunc) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if !r.t.Failed() {
			r.passCurrent()
		}
		r.t.Log("[DESTROY] terraform destroy 완료, 삭제 확인 (CheckDestroy) 시작")
		from := time.Now()
		if err := check(s); err != nil {
			r.destroy = stepFail
			r.t.Logf("[DESTROY] FAIL (%s): %v", time.Since(from).Round(time.Second), err)
			return err
		}
		r.destroy = stepPass
		r.t.Logf("[DESTROY] PASS (%s)", time.Since(from).Round(time.Second))
		return nil
	}
}

func (r *stepReport) summary() {
	if r.current >= 0 && r.status[r.current] == stepRunning {
		if r.t.Failed() {
			r.end(r.current, stepFail)
		} else {
			r.end(r.current, stepPass)
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "\n===== %s 결과 (총 %s) =====\n", r.t.Name(), time.Since(r.testFrom).Round(time.Second))
	counts := map[string]int{}
	for i, s := range r.status {
		counts[s]++
		elapsed := ""
		if s == stepPass || s == stepFail {
			elapsed = fmt.Sprintf(" (%s)", r.elapsed[i])
		}
		fmt.Fprintf(&b, "  [%-7s] %s%s\n", s, r.label(i), elapsed)
	}
	for _, s := range r.skipped {
		counts[stepSkip]++
		fmt.Fprintf(&b, "  [%-7s] %s\n", stepSkip, s)
	}
	fmt.Fprintf(&b, "  [%-7s] 삭제 확인 (CheckDestroy)\n", r.destroy)
	fmt.Fprintf(&b, "  PASS %d, FAIL %d, NOT RUN %d, SKIP %d",
		counts[stepPass], counts[stepFail], counts[stepNotRun], counts[stepSkip])
	r.t.Log(b.String())
}
