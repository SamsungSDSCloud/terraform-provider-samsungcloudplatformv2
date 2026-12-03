package virtualserver

import (
	"context"
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// scp-compute ServerCreateRequest / ServerUpdateRequest 의 name 제약과 동일하다.
const (
	serverNameMinLength = 1
	serverNameMaxLength = 63
	serverNamePattern   = `^[a-zA-Z0-9-_ ]*$`
)

// scp-compute Volume 모델: size > 0 이고 8 의 배수 → 최소 8.
const (
	volumeSizeMin      = 8
	volumeSizeMultiple = 8
)

func serverNameValidators() []validator.String {
	return []validator.String{
		stringvalidator.LengthBetween(serverNameMinLength, serverNameMaxLength),
		stringvalidator.RegexMatches(
			regexp.MustCompile(serverNamePattern),
			"must contain only alphanumeric characters, '-', '_' and spaces",
		),
	}
}

func serverStateValidators() []validator.String {
	return []validator.String{
		stringvalidator.OneOf(ServerStateActive, ServerStateShutoff, ServerStateDeallocated),
	}
}

func volumeSizeValidators() []validator.Int32 {
	return []validator.Int32{
		int32validator.AtLeast(volumeSizeMin),
		int32MultipleOf(volumeSizeMultiple),
	}
}

var _ validator.Int32 = int32MultipleOfValidator{}

type int32MultipleOfValidator struct {
	multiple int32
}

func int32MultipleOf(multiple int32) validator.Int32 {
	return int32MultipleOfValidator{multiple: multiple}
}

func (v int32MultipleOfValidator) Description(_ context.Context) string {
	return fmt.Sprintf("value must be a multiple of %d", v.multiple)
}

func (v int32MultipleOfValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v int32MultipleOfValidator) ValidateInt32(ctx context.Context, req validator.Int32Request, resp *validator.Int32Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueInt32()
	if value%v.multiple != 0 {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Attribute Value",
			fmt.Sprintf("Attribute %s %s, got: %d", req.Path, v.Description(ctx), value),
		)
	}
}
