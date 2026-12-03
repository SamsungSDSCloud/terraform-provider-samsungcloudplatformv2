package kms

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const ServiceType = "scp-kms"

type KeyResource struct {
	Id                    types.String `tfsdk:"id"`
	AutoRotate            types.String `tfsdk:"auto_rotate"`
	Description           types.String `tfsdk:"description"`
	Name                  types.String `tfsdk:"name"`
	Purpose               types.String `tfsdk:"purpose"`
	RotateCycle           types.Int32  `tfsdk:"rotate_cycle"`
	AclCidr               types.String `tfsdk:"acl_cidr"`
	KeyType               types.String `tfsdk:"key_type"`
	PrivateAclEnabled     types.Bool   `tfsdk:"private_acl_enabled"`
	PrivateAclResourceIds types.Set    `tfsdk:"private_acl_resource_ids"`
	PublicAclEnabled      types.Bool   `tfsdk:"public_acl_enabled"`
	State                 types.String `tfsdk:"state"`
	AccountId             types.String `tfsdk:"account_id"`
	CreatedAt             types.String `tfsdk:"created_at"`
	CreatedBy             types.String `tfsdk:"created_by"`
	CurrentVersion        types.Int32  `tfsdk:"current_version"`
	ManagedType           types.String `tfsdk:"managed_type"`
	ModifiedAt            types.String `tfsdk:"modified_at"`
	ModifiedBy            types.String `tfsdk:"modified_by"`
	NextRotateAt          types.String `tfsdk:"next_rotate_at"`
	Offering              types.String `tfsdk:"offering"`
	Region                types.String `tfsdk:"region"`
	UseCount              types.Int32  `tfsdk:"use_count"`
	Tags                  types.Map    `tfsdk:"tags"`
}

type KeyDataSource struct {
	Id  types.String `tfsdk:"id"`
	Key types.Object `tfsdk:"key"`
}

type KeyDetail struct {
	AccountId             types.String `tfsdk:"account_id"`
	AclCidr               types.String `tfsdk:"acl_cidr"`
	AutoRotate            types.String `tfsdk:"auto_rotate"`
	CreatedAt             types.String `tfsdk:"created_at"`
	CreatedBy             types.String `tfsdk:"created_by"`
	CurrentVersion        types.Int32  `tfsdk:"current_version"`
	Description           types.String `tfsdk:"description"`
	Id                    types.String `tfsdk:"id"`
	KeyType               types.String `tfsdk:"key_type"`
	ManagedType           types.String `tfsdk:"managed_type"`
	ModifiedAt            types.String `tfsdk:"modified_at"`
	ModifiedBy            types.String `tfsdk:"modified_by"`
	Name                  types.String `tfsdk:"name"`
	NextRotateAt          types.String `tfsdk:"next_rotate_at"`
	Offering              types.String `tfsdk:"offering"`
	PrivateAclEnabled     types.Bool   `tfsdk:"private_acl_enabled"`
	PrivateAclResourceIds types.Set    `tfsdk:"private_acl_resource_ids"`
	PublicAclEnabled      types.Bool   `tfsdk:"public_acl_enabled"`
	Purpose               types.String `tfsdk:"purpose"`
	Region                types.String `tfsdk:"region"`
	RotateCycle           types.Int32  `tfsdk:"rotate_cycle"`
	State                 types.String `tfsdk:"state"`
	UseCount              types.Int32  `tfsdk:"use_count"`
}

func (m KeyDetail) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"account_id":               types.StringType,
		"acl_cidr":                 types.StringType,
		"auto_rotate":              types.StringType,
		"created_at":               types.StringType,
		"created_by":               types.StringType,
		"current_version":          types.Int32Type,
		"description":              types.StringType,
		"id":                       types.StringType,
		"key_type":                 types.StringType,
		"managed_type":             types.StringType,
		"modified_at":              types.StringType,
		"modified_by":              types.StringType,
		"name":                     types.StringType,
		"next_rotate_at":           types.StringType,
		"offering":                 types.StringType,
		"private_acl_enabled":      types.BoolType,
		"private_acl_resource_ids": types.SetType{ElemType: types.StringType},
		"public_acl_enabled":       types.BoolType,
		"purpose":                  types.StringType,
		"region":                   types.StringType,
		"rotate_cycle":             types.Int32Type,
		"state":                    types.StringType,
		"use_count":                types.Int32Type,
	}
}

type KeysDataSource struct {
	Size types.Int32  `tfsdk:"size"`
	Page types.Int32  `tfsdk:"page"`
	Sort types.String `tfsdk:"sort"`
	Name types.String `tfsdk:"name"`
	Keys []KeysItem   `tfsdk:"keys"`
}

type KeysItem struct {
	AccountId      types.String `tfsdk:"account_id"`
	AutoRotate     types.String `tfsdk:"auto_rotate"`
	CreatedAt      types.String `tfsdk:"created_at"`
	CreatedBy      types.String `tfsdk:"created_by"`
	CurrentVersion types.Int32  `tfsdk:"current_version"`
	Description    types.String `tfsdk:"description"`
	Id             types.String `tfsdk:"id"`
	KeyType        types.String `tfsdk:"key_type"`
	ManagedType    types.String `tfsdk:"managed_type"`
	ModifiedAt     types.String `tfsdk:"modified_at"`
	ModifiedBy     types.String `tfsdk:"modified_by"`
	Name           types.String `tfsdk:"name"`
	NextRotateAt   types.String `tfsdk:"next_rotate_at"`
	Purpose        types.String `tfsdk:"purpose"`
	Region         types.String `tfsdk:"region"`
	RotateCycle    types.Int32  `tfsdk:"rotate_cycle"`
	State          types.String `tfsdk:"state"`
	UseCount       types.Int32  `tfsdk:"use_count"`
}

func (m KeysItem) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"account_id":      types.StringType,
		"auto_rotate":     types.StringType,
		"created_at":      types.StringType,
		"created_by":      types.StringType,
		"current_version": types.Int32Type,
		"description":     types.StringType,
		"id":              types.StringType,
		"key_type":        types.StringType,
		"managed_type":    types.StringType,
		"modified_at":     types.StringType,
		"modified_by":     types.StringType,
		"name":            types.StringType,
		"next_rotate_at":  types.StringType,
		"purpose":         types.StringType,
		"region":          types.StringType,
		"rotate_cycle":    types.Int32Type,
		"state":           types.StringType,
		"use_count":       types.Int32Type,
	}
}
