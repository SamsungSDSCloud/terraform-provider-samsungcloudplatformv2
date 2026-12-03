package virtualserver_test

// GPU Server 의 Deallocate / Reallocate (DEALLOCATED 상태) 수용 테스트.
//
// Virtual Server 로 확인할 수 있는 항목(생성 시 DEALLOCATED 거부, Virtual Server 의 DEALLOCATED 거부,
// ACTIVE <-> SHUTOFF, Lock / Unlock)은 server_test.go 의 TestAccServerResourceTest 가 확인한다.
//
// 서버 생성에 필요한 자원은 server_test.go 와 같이 계정에서 조회한다. (server_test.go 상단 주석 참고)
// GPU 서버 타입과 이미지는 환경마다 다르므로 환경변수로 바꿀 수 있다.
//   SCP_GPU_SERVER_TYPE : 기본값 g1v16a1 (g1v64a4 는 dev2 에서 생성 직후 ERROR 가 되었다, 2026-11-05)
//   SCP_GPU_IMAGE_NAME  : 기본값 RHEL 9.6 GPU (ND 580.126.20)

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	testAccGpuServerTypeDefault = "g1v16a1"
	testAccGpuImageNameDefault  = "RHEL 9.6 GPU (ND 580.126.20)"

	gpuServersDataSourceName = "data.samsungcloudplatformv2_virtualserver_servers.deallocated"
)

func envOrDefault(name, value string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return value
}

func testAccGpuImageConfig(imageName string) string {
	return fmt.Sprintf(`
data "samsungcloudplatformv2_virtualserver_images" "gpu" {
  scp_image_type = "gpu_standard"
  status         = "active"
  name           = %q
}
`, imageName)
}

// testAccGpuDeallocatedServersConfig looks up the DEALLOCATED servers with the name of the test server.
func testAccGpuDeallocatedServersConfig(name string) string {
	return fmt.Sprintf(`
data "samsungcloudplatformv2_virtualserver_servers" "deallocated" {
  name  = %q
  state = "DEALLOCATED"
}
`, name)
}

// testAccCheckIdInList checks that the id of the resource is in the ids of the data source.
func testAccCheckIdInList(resourceAddress, dataSourceAddress string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceAddress]
		if !ok {
			return fmt.Errorf("%s is not in the state", resourceAddress)
		}
		ds, ok := s.RootModule().Resources[dataSourceAddress]
		if !ok {
			return fmt.Errorf("%s is not in the state", dataSourceAddress)
		}
		var n int
		fmt.Sscan(ds.Primary.Attributes["ids.#"], &n)
		for i := 0; i < n; i++ {
			if ds.Primary.Attributes[fmt.Sprintf("ids.%d", i)] == rs.Primary.ID {
				return nil
			}
		}
		return fmt.Errorf("server %s is not in %s (%d ids)", rs.Primary.ID, dataSourceAddress, n)
	}
}

// TestAccGpuServerResourceTest checks the Deallocate / Reallocate of a GPU Server.
//
// No replace step and no import of an ACTIVE server: they are the same as for a Virtual Server (TestAccServerResourceTest).
func TestAccGpuServerResourceTest(t *testing.T) {
	name := acctest.RandomWithPrefix("test-acc-gpu")
	serverType := envOrDefault("SCP_GPU_SERVER_TYPE", testAccGpuServerTypeDefault)
	imageName := envOrDefault("SCP_GPU_IMAGE_NAME", testAccGpuImageNameDefault)

	// Each step changes one thing from the step before it.
	created := serverParams{
		name:            name,
		serverType:      serverType,
		zone:            testAccServerZone,
		tagValue:        "test-acc",
		bootSize:        testAccServerBootSize,
		extraVolumes:    extraVolumesNone,
		securityGroups:  `[]`,
		imageId:         "data.samsungcloudplatformv2_virtualserver_images.gpu.ids[0]",
		productOffering: "gpu_server",
		noServerGroup:   true,
		extraConfig:     testAccGpuImageConfig(imageName),
	}

	deallocated := created
	deallocated.state = "DEALLOCATED"

	withDataSource := deallocated
	withDataSource.extraConfig = created.extraConfig + testAccGpuDeallocatedServersConfig(name)

	toShutoff := deallocated
	toShutoff.state = "SHUTOFF"

	reallocatedWithVolume := deallocated
	reallocatedWithVolume.state = "ACTIVE"
	reallocatedWithVolume.extraVolumes = `{
    volume_1 = {
      type                  = "SSD"
      size                  = 8
      delete_on_termination = true
    }
  }`

	stopped := reallocatedWithVolume
	stopped.state = "SHUTOFF"

	deallocatedFromShutoff := stopped
	deallocatedFromShutoff.state = "DEALLOCATED"

	reallocated := deallocatedFromShutoff
	reallocated.state = "ACTIVE"

	locked := reallocated
	locked.lock = "true"

	deallocateLocked := locked // Deallocate of a locked server fails in the API (Terraform does not check it)
	deallocateLocked.state = "DEALLOCATED"

	unlocked := locked // unlock. The server must be unlocked before the final destroy.
	unlocked.lock = "false"

	steps := []accStep{
		{
			name: "생성 (GPU Server, ACTIVE)",
			step: resource.TestStep{
				Config: testAccServerConfig(created),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "name", name),
					resource.TestCheckResourceAttr(serverResourceName, "product_offering", "gpu_server"),
					resource.TestCheckResourceAttr(serverResourceName, "server_type_id", serverType),
					resource.TestCheckResourceAttrPair(serverResourceName, "image_id",
						"data.samsungcloudplatformv2_virtualserver_images.gpu", "ids.0"),
					resource.TestCheckResourceAttrSet(serverResourceName, "id"),
					resource.TestCheckResourceAttrSet(serverResourceName, "boot_volume.id"),
					testAccCheckServerState(serverResourceName, "ACTIVE"),
					func(s *terraform.State) error {
						t.Logf("  server id=%s", s.RootModule().Resources[serverResourceName].Primary.ID)
						return nil
					},
				),
			},
		},
		// Read: after every step, plugin-testing runs a refresh plan and fails if it is not empty.
		{
			name: "상태: ACTIVE -> DEALLOCATED",
			step: resource.TestStep{
				Config:           testAccServerConfig(deallocated),
				ConfigPlanChecks: expectUpdate(),
				Check:            testAccCheckServerState(serverResourceName, "DEALLOCATED"),
			},
		},
		{
			name: "Data Source: servers state=DEALLOCATED 필터",
			step: resource.TestStep{
				Config: testAccServerConfig(withDataSource),
				Check:  testAccCheckIdInList(serverResourceName, gpuServersDataSourceName),
			},
		},
		{
			name: "Import: DEALLOCATED 서버 ImportStateVerify",
			step: resource.TestStep{
				Config:            testAccServerConfig(deallocated),
				ResourceName:      serverResourceName,
				ImportState:       true,
				ImportStateVerify: true,
				// user_data is not returned by the API, so Read keeps the prior state and it is null after import.
				ImportStateVerifyIgnore: []string{"user_data"},
			},
		},
		{
			name: "Import: DEALLOCATED 서버 import 직후 plan 비어 있음",
			step: resource.TestStep{
				Config:          testAccServerConfig(deallocated),
				ResourceName:    serverResourceName,
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithID,
			},
		},
		{
			name: "상태 거부: DEALLOCATED -> SHUTOFF",
			step: resource.TestStep{
				Config:      testAccServerConfig(toShutoff),
				ExpectError: regexp.MustCompile(`cannot be changed from 'DEALLOCATED' to 'SHUTOFF'`),
			},
		},
		{
			// A volume cannot be attached to a DEALLOCATED server, so this passes only when Reallocate runs first.
			name: "Update 순서: DEALLOCATED -> ACTIVE + 볼륨 추가",
			step: resource.TestStep{
				Config:           testAccServerConfig(reallocatedWithVolume),
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					testAccCheckServerState(serverResourceName, "ACTIVE"),
					resource.TestCheckResourceAttr(serverResourceName, "extra_volumes.%", "1"),
					resource.TestCheckResourceAttrSet(serverResourceName, "extra_volumes.volume_1.id"),
				),
			},
		},
		{
			name: "상태: ACTIVE -> SHUTOFF",
			step: resource.TestStep{
				Config:           testAccServerConfig(stopped),
				ConfigPlanChecks: expectUpdate(),
				Check:            testAccCheckServerState(serverResourceName, "SHUTOFF"),
			},
		},
		{
			name: "상태: SHUTOFF -> DEALLOCATED",
			step: resource.TestStep{
				Config:           testAccServerConfig(deallocatedFromShutoff),
				ConfigPlanChecks: expectUpdate(),
				Check:            testAccCheckServerState(serverResourceName, "DEALLOCATED"),
			},
		},
		{
			name: "상태: DEALLOCATED -> ACTIVE",
			step: resource.TestStep{
				Config:           testAccServerConfig(reallocated),
				ConfigPlanChecks: expectUpdate(),
				Check:            testAccCheckServerState(serverResourceName, "ACTIVE"),
			},
		},
		{
			name: "Lock",
			step: resource.TestStep{
				Config:           testAccServerConfig(locked),
				ConfigPlanChecks: expectUpdate(),
				Check:            resource.TestCheckResourceAttr(serverResourceName, "lock", "true"),
			},
		},
		{
			// The plan passes; the API rejects it with 409 VirtualServer.InvalidVirtualServerState.Locked.
			// The error must say which action failed, the HTTP status and the code of the API.
			// The state of the failed update stays as it was (ACTIVE, locked).
			name: "API 오류 전달: Lock 서버 Deallocate",
			step: resource.TestStep{
				Config:      testAccServerConfig(deallocateLocked),
				ExpectError: regexp.MustCompile(`(?s)deallocate\s+server.*409.*VirtualServer\.InvalidVirtualServerState\.Locked`),
			},
		},
		{
			name: "Unlock",
			step: resource.TestStep{
				Config:           testAccServerConfig(unlocked),
				ConfigPlanChecks: expectUpdate(),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(serverResourceName, "lock", "false"),
					testAccCheckServerState(serverResourceName, "ACTIVE"),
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
