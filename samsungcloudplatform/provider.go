package samsungcloudplatform

import (
	"context"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/common"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/config"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/service"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ provider.Provider                       = &samsungcloudplatformv2Provider{}
	_ provider.ProviderWithEphemeralResources = &samsungcloudplatformv2Provider{}
)

// New is a helper function to simplify provider server and testing implementation.
func New(version string) func() provider.Provider {
	common.SetProviderVersion(version)
	return func() provider.Provider {
		return &samsungcloudplatformv2Provider{
			version: version,
		}
	}
}

func NewProvider(version string) provider.Provider {
	return New(version)()
}

// samsungcloudplatformv2Provider is the provider implementation.
type samsungcloudplatformv2Provider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// testing.
	version string
}

// Metadata returns the provider type name.
func (p *samsungcloudplatformv2Provider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "samsungcloudplatformv2"
	resp.Version = p.version
}

// Schema defines the provider-level schema for configuration data.
func (p *samsungcloudplatformv2Provider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Interact with samsungcloudplatformv2.",
		Attributes: map[string]schema.Attribute{
			"auth_url": schema.StringAttribute{
				Description: "Authentication URL for calling samsungcloudplatformv2 API. May also be provided via SCP_TF_AUTH_URL environment variable.",
				Optional:    true,
			},
			"endpoint_override": schema.StringAttribute{
				Description: "Endpoint override configuration for calling samsungcloudplatformv2 API. May also be provided via SCP_TF_ENDPOINT_OVERRIDE environment variable.",
				Optional:    true,
			},
			"account_id": schema.StringAttribute{
				Description: "Account ID for calling samsungcloudplatformv2 API. May also be provided via SCP_TF_ACCOUNT_ID environment variable.",
				Optional:    true,
			},
			"default_region": schema.StringAttribute{
				Description: "Default region configuration for calling samsungcloudplatformv2 API. May also be provided via SCP_TF_DEFAULT_REGION environment variable.",
				Optional:    true,
			},
			"access_key": schema.StringAttribute{
				Description: "Access key for calling samsungcloudplatformv2 API. May also be provided via SCP_TF_ACCESS_KEY environment variable.",
				Optional:    true,
				Sensitive:   true,
			},
			"secret_key": schema.StringAttribute{
				Description: "Secret key for calling samsungcloudplatformv2 API. May also be provided via SCP_TF_SECRET_KEY environment variable.",
				Optional:    true,
				Sensitive:   true,
			},
			"auth_token": schema.StringAttribute{
				Description: "Auth token for calling samsungcloudplatformv2 API",
				Optional:    true,
				Sensitive:   true,
			},
			"max_remain_days": schema.Int64Attribute{
				Description: "Set the remaining period of SDK microversion verification",
				Optional:    true,
			},
			"microversion_check_timeout": schema.Int64Attribute{
				Description: "SDK Microversion Check timeout",
				Optional:    true,
			},
			"skip_version_check": schema.BoolAttribute{
				Description: "Skip SDK version check on provider initialization",
				Optional:    true,
			},
		},
	}
}

// Configure prepares a samsungcloudplatformv2 API client for data sources and resources.
func (p *samsungcloudplatformv2Provider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	configureTime := time.Now()
	tflog.Info(ctx, "Configuring samsungcloudplatformv2 client")

	// Retrieve provider data from configuration
	providerConfig := config.ProviderConfig{}
	diags := req.Config.Get(ctx, &providerConfig)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	user, err := user.Current()
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to retrieve current user",
			"Error details: "+err.Error(),
		)
		return
	}

	configFilePath := filepath.Join(user.HomeDir, ".scpconf", config.ServiceConfigFile)
	credentialsFilePath := filepath.Join(user.HomeDir, ".scpconf", config.CredentialConfigFile)

	config.ConfigureServiceAndCredentials(resp, &providerConfig, configFilePath, credentialsFilePath)
	if resp.Diagnostics.HasError() {
		return
	}

	scpClient, err := client.NewSCPClient(&providerConfig)
	if err != nil {
		resp.Diagnostics.AddError(
			"Failed to create Samsungcloudplatform EngineClient",
			"Error details: "+err.Error(),
		)
		return
	}

	inst := client.Instance{
		Client: scpClient,
	}

	serviceList := client.AllowSDKDefaultVersion
	//var err error
	catalog := scpsdk.NewCatalog(
		providerConfig.AuthUrl.ValueString(),
		providerConfig.AccessKey.ValueString(),
		providerConfig.SecretKey.ValueString(),
		providerConfig.DefaultRegion.ValueString(),
	)

	if !providerConfig.SkipVersionCheck.ValueBool() {
		serviceBasePath, err := catalog.GetEndpointList(serviceList, providerConfig.AccountId.ValueString())
		if err != nil {
			resp.Diagnostics.AddError(
				"Failed to get endpoint list",
				"Error details: "+err.Error(),
			)
			return
		}

		var wg sync.WaitGroup
		results := make(chan string, len(serviceBasePath))

		for _, endpoint := range serviceBasePath {
			wg.Add(1)
			go catalog.AsyncVersionCheck(serviceList, endpoint, results, &wg, configureTime, providerConfig.MaxRemainDays.ValueInt64(), providerConfig.MicroversionCheckTimeout.ValueInt64())
		}
		wg.Wait()
		close(results)

		if len(results) != 0 {
			result_msg := ""

			var deprecated_msg = []string{"SDK Supported Until Check \n"}
			var err_msg = []string{"Service Check Failed List"}

			for v := range results {
				if strings.Contains(v, scpsdk.DEPRECATED_SDK_MSG_PREFIX) {
					deprecated_msg = append(deprecated_msg, v)
				} else {
					err_msg = append(err_msg, v)
				}
			}
			if len(deprecated_msg) > 1 {
				for _, msg := range deprecated_msg {
					result_msg += msg
				}
				result_msg += "\n"
			}
			if len(err_msg) > 1 {
				for _, msg := range err_msg {
					result_msg += msg + "\n"
				}
			}

			resp.Diagnostics.AddWarning(
				"Check the warning based on the results of the pre-inspection of the current Terraform provider version.\n"+
					"Please check and update the version if necessary.",
				result_msg,
			)
		}
	} else {
		tflog.Info(ctx, "Skipping SDK version check due to skip_version_check=true")
	}

	// Make the samsungcloudplatformv2 client available during DataSource and Resource
	// type Configure methods.
	resp.DataSourceData = inst
	resp.ResourceData = inst
	resp.EphemeralResourceData = inst

	tflog.Info(ctx, "Configured samsungcloudplatformv2 client", map[string]any{"success": true})
}

// DataSources defines the data sources implemented in the provider.
func (p *samsungcloudplatformv2Provider) DataSources(_ context.Context) []func() datasource.DataSource {
	return service.DataSourceConstructors
}

// Resources defines the resources implemented in the provider.
func (p *samsungcloudplatformv2Provider) Resources(_ context.Context) []func() resource.Resource {
	return service.ResourceConstructors
}

// Resources defines the resources implemented in the provider.
func (p *samsungcloudplatformv2Provider) EphemeralResources(_ context.Context) []func() ephemeral.EphemeralResource {
	return service.EphemeralResourceConstructors
}
