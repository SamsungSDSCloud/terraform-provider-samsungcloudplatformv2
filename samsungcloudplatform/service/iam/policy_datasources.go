package iam

import (
	"context"
	"fmt"
	"strings"

	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client"
	"github.com/SamsungSDSCloud/terraform-provider-samsungcloudplatformv2/v7/samsungcloudplatform/client/iam"
	scpsdk "github.com/SamsungSDSCloud/terraform-sdk-samsungcloudplatformv2/v7/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ datasource.DataSource              = &iamPolicyDataSources{}
	_ datasource.DataSourceWithConfigure = &iamPolicyDataSources{}
)

const exampleUserEmail = "  - example : 'user@example.com'"

func NewIamPolicyDataSources() datasource.DataSource { return &iamPolicyDataSources{} }

type iamPolicyDataSources struct {
	config  *scpsdk.Configuration
	client  *iam.Client
	clients *client.SCPClient
}

func (d *iamPolicyDataSources) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_iam_policies"
}

func (d *iamPolicyDataSources) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	inst, ok := req.ProviderData.(client.Instance)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *client.Instance, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	d.client = inst.Client.Iam
	d.clients = inst.Client
}

func (d *iamPolicyDataSources) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Show IAM Policies",
		Attributes: map[string]schema.Attribute{
			"size": schema.Int32Attribute{
				Optional: true,
				Computed: true,
				Description: "Size (between 1 and 10000)\n" +
					"  - example : 100",
				Validators: []validator.Int32{
					int32validator.Between(1, 10000),
				},
			},
			"page": schema.Int32Attribute{
				Optional: true,
				Computed: true,
				Description: "Page (between 0 and 10000)\n" +
					"  - example : 0",
				Validators: []validator.Int32{
					int32validator.Between(0, 10000),
				},
			},
			"total_count": schema.Int32Attribute{
				Computed: true,
				Description: "Total number of policies.\n" +
					"  - example : 20",
			},
			"sort": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "Sort order for results.\n" +
					"  - example : 'createdAt,desc'",
			},
			"account_id": schema.StringAttribute{
				Optional: true,
				Description: "Filter by account ID.\n" +
					"  - example : '05c637cbb79a4a54937c844e36734e21'",
			},
			"service_type": schema.StringAttribute{
				Optional: true,
				Description: "Filter by service type.\n" +
					"  - example : 'iam'",
			},
			"creator_name": schema.StringAttribute{
				Optional: true,
				Description: "Filter by creator name.\n" +
					"  - example : 'John Doe'",
			},
			"creator_email": schema.StringAttribute{
				Optional: true,
				Description: "Filter by creator email.\n" +
					exampleUserEmail,
			},
			"modifier_name": schema.StringAttribute{
				Optional: true,
				Description: "Filter by modifier name.\n" +
					"  - example : 'John Doe'",
			},
			"modifier_email": schema.StringAttribute{
				Optional: true,
				Description: "Filter by modifier email.\n" +
					exampleUserEmail,
			},
			"exclude_group_id": schema.StringAttribute{
				Optional: true,
				Description: "Exclude policies bound to this group ID.\n" +
					"  - example : 'grp-1234567890abcdef'",
			},
			"exclude_user_id": schema.StringAttribute{
				Optional: true,
				Description: "Exclude policies bound to this user ID.\n" +
					"  - example : 'usr-1234567890abcdef'",
			},
			"id": schema.StringAttribute{
				Optional: true,
				Description: "Filter by policy ID.\n" +
					"  - example : 'pol-1234567890abcdef'",
			},
			"policy_name": schema.StringAttribute{
				Optional: true,
				Description: "Filter by policy name.\n" +
					"  - example : 'MyPolicy'",
			},
			"policy_type": schema.StringAttribute{
				Optional: true,
				Description: "Type of the policy (e.g., IDENTITY_BASED, RESOURCE_BASED).\n" +
					"  - example : 'IDENTITY_BASED'",
			},
			"policies": schema.ListNestedAttribute{
				Optional: true,
				Computed: true,
				Description: "A list of policy\n" +
					"  - example : [{\"id\": \"pol-1234567890abcdef\", \"policy_name\": \"MyPolicy\", \"policy_type\": \"USER_DEFINED\", ...}]",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"account_id": schema.StringAttribute{
							Computed: true,
							Description: "Account ID that owns the policy.\n" +
								"  - example : '123456789012'",
						},
						"created_at": schema.StringAttribute{
							Computed: true,
							Description: "Timestamp when the policy was created.\n" +
								"  - example : '2024-01-01T00:00:00Z'",
						},
						"created_by": schema.StringAttribute{
							Computed: true,
							Description: "User who created the policy.\n" +
								exampleUserEmail,
						},
						"creator_email": schema.StringAttribute{
							Computed: true,
							Description: "Email of the user who created the policy.\n" +
								exampleUserEmail,
						},
						"creator_name": schema.StringAttribute{
							Computed: true,
							Description: "Name of the user who created the policy.\n" +
								"  - example : 'John Doe'",
						},
						"default_version_id": schema.StringAttribute{
							Computed: true,
							Description: "Default version ID of the policy.\n" +
								"  - example : 'pol-1234567890abcdef'",
						},
						"description": schema.StringAttribute{
							Computed: true,
							Description: "Human-readable description of the policy.\n" +
								"  - example : 'My policy description'",
						},
						"domain_name": schema.StringAttribute{
							Computed: true,
							Description: "Domain name associated with the policy.\n" +
								"  - example : 'scp'",
						},
						"id": schema.StringAttribute{
							Computed: true,
							Description: "Unique identifier of the policy.\n" +
								"  - example : 'pol-1234567890abcdef'",
						},
						"modified_at": schema.StringAttribute{
							Computed: true,
							Description: "Timestamp when the policy was last modified.\n" +
								"  - example : '2024-01-01T00:00:00Z'",
						},
						"modified_by": schema.StringAttribute{
							Computed: true,
							Description: "User who last modified the policy.\n" +
								exampleUserEmail,
						},
						"modifier_email": schema.StringAttribute{
							Computed: true,
							Description: "Email of the user who last modified the policy.\n" +
								exampleUserEmail,
						},
						"modifier_name": schema.StringAttribute{
							Computed: true,
							Description: "Name of the user who last modified the policy.\n" +
								"  - example : 'John Doe'",
						},
						"policy_category": schema.StringAttribute{
							Computed: true,
							Description: "Category of the policy.\n" +
								"  - example : 'IDENTITY_BASED'",
						},
						"policy_name": schema.StringAttribute{
							Computed: true,
							Description: "Name of the policy.\n" +
								"  - example : 'PolicyName'",
						},
						"policy_type": schema.StringAttribute{
							Computed: true,
							Description: "Type of the policy.\n" +
								"  - example : 'USER_DEFINED'",
						},
						"policy_versions": schema.ListNestedAttribute{
							Optional: true,
							Description: "List of versions of the policy.\n" +
								"  - example : [{\"id\": \"v-1234567890abcdef\", \"policy_version_name\": \"v1\", ...}]",
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"created_at": schema.StringAttribute{
										Computed: true,
										Description: "Timestamp when the policy version was created.\n" +
											"  - example : '2024-01-01T00:00:00Z'",
									},
									"created_by": schema.StringAttribute{
										Computed: true,
										Description: "User who created the policy version.\n" +
											exampleUserEmail,
									},
									"id": schema.StringAttribute{
										Computed: true,
										Description: "Unique identifier of the policy version.\n" +
											"  - example : 'pol-1234567890abcdef'",
									},
									"modified_at": schema.StringAttribute{
										Computed: true,
										Description: "Timestamp when the policy version was last modified.\n" +
											"  - example : '2024-01-01T00:00:00Z'",
									},
									"modified_by": schema.StringAttribute{
										Computed: true,
										Description: "User who last modified the policy version.\n" +
											exampleUserEmail,
									},
									"policy_document": schema.SingleNestedAttribute{
										Computed: true,
										Description: "The policy document containing permission definitions.\n" +
											"  - example : {\"version\": \"2012-10-17\", \"statement\": [{\"sid\": \"Stmt1\", \"effect\": \"Allow\", ...}]}",
										Attributes: map[string]schema.Attribute{
											"statement": schema.ListNestedAttribute{
												Computed:    true,
												Description: "Statement - list of permission statements in the policy.\n  - example : [{'Sid': 'Stmt1', 'Effect': 'Allow', 'Action': [...], 'Resource': '*'}]",
												NestedObject: schema.NestedAttributeObject{
													Attributes: map[string]schema.Attribute{
														"action": schema.ListAttribute{
															Optional: true,
															Description: "List of actions allowed by this statement.\n" +
																"  - example : ['iam:CreateRole']",
															ElementType: types.StringType,
														},
														"not_action": schema.ListAttribute{
															Optional:    true,
															Description: "List of actions that are not allowed by this statement.\n  - example : ['iam:DeleteRole']",
															ElementType: types.StringType,
														},
														"effect": schema.StringAttribute{
															Computed: true,
															Description: "Effect of the statement (Allow or Deny).\n" +
																"  - example : 'Allow'",
														},
														"resource": schema.ListAttribute{
															Computed:    true,
															Description: "Resources that the policy statement applies to.\n  - example : ['*']",
															ElementType: types.StringType,
														},
														"sid": schema.StringAttribute{
															Computed:    true,
															Description: "Statement ID (SID) - unique identifier for the policy statement.\n  - example : 'Sid1'",
														},
														"condition": schema.MapAttribute{
															Description: "Condition for the policy statement. Specifies constraints on when the policy applies. For example, use with IpAddress or DateGreaterThan.\n" +
																"  - example : {\"aws:PrincipalTag/department\": [\"engineering\"]}",
															ElementType: types.MapType{
																ElemType: types.ListType{
																	ElemType: types.StringType,
																},
															},
															Optional: true,
														},
														"principal": schema.SingleNestedAttribute{
															Optional:    true,
															Description: "Principal - the entity (user, group, or service) that the policy statement applies to.\n  - example : {'Service': ['ec2.amazonaws.com']}",
															Attributes: map[string]schema.Attribute{
																"principal_string": schema.StringAttribute{
																	Optional: true,
																	Description: "Principal as a string. Specifies the IAM user, role, or account that the policy applies to.\n" +
																		"  - example : 'arn:aws:iam::123456789012:user/admin'",
																},
																"principal_map": schema.MapAttribute{
																	Optional: true,
																	Description: "Principal as a map. Specifies multiple principals using key-value pairs.\n" +
																		"  - example : {\"AWS\": [\"arn:aws:iam::123456789012:root\"]}",
																	ElementType: types.ListType{
																		ElemType: types.StringType,
																	},
																},
															},
														},
													},
												},
											},
											"version": schema.StringAttribute{
												Computed: true,
												Description: "Policy Version.\n" +
													"  - example : '2024-07-01'",
											},
										},
									},

									"policy_id": schema.StringAttribute{
										Computed: true,
										Description: "Unique identifier of the policy.\n" +
											"  - example : 'pol-1234567890abcdef'",
									},
									"policy_version_name": schema.StringAttribute{
										Computed: true,
										Description: "Name of the policy version.\n" +
											"  - example : 'POLICY_VERSION_1'",
									},
								},
							},
						},
						"resource_type": schema.StringAttribute{
							Computed: true,
							Description: "Type of resource the policy applies to.\n" +
								"  - example : 'policy'",
						},
						"service_name": schema.StringAttribute{
							Computed: true,
							Description: "Name of the service.\n" +
								"  - example : 'Identity Access Management'",
						},
						"service_type": schema.StringAttribute{
							Computed: true,
							Description: "Type of service.\n" +
								"  - example : 'iam'",
						},
						"srn": schema.StringAttribute{
							Computed: true,
							Description: "Service Resource Name (SRN).\n" +
								"  - example : 'srn:e:::::iam:policy/policy-12345678'",
						},
						"state": schema.StringAttribute{
							Computed: true,
							Description: "Current state of the policy.\n" +
								"  - example : 'ACTIVE'",
						},
					},
				},
			},
		},
	}
}

func (d *iamPolicyDataSources) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state iam.PolicyDatasource

	diags := req.Config.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data, err := d.client.GetPolicies(ctx, state)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Policies",
			err.Error(),
		)
		return
	}

	state.TotalCount = types.Int32Value(data.Count)
	state.Page = types.Int32Value(data.Page)
	state.Size = types.Int32Value(data.Size)
	state.Sort = types.StringValue(strings.Join(data.Sort, ","))

	// policies
	policies, hasError := getPolicies(ctx, data.Policies)
	if hasError {
		return
	}

	state.Policies = policies

	// Set state
	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}
