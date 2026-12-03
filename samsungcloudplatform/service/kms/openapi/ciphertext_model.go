package openapi

import (
	"crypto/sha256"
	"encoding/hex"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type ciphertextModel struct {
	Id         types.String `tfsdk:"id"`
	KeyId      types.String `tfsdk:"key_id"`
	Plaintext  types.String `tfsdk:"plaintext"`
	Ciphertext types.String `tfsdk:"ciphertext"`
	KeyVersion types.Int32  `tfsdk:"key_version"`
}

func ciphertextId(ciphertext string) string {
	sum := sha256.Sum256([]byte(ciphertext))
	return hex.EncodeToString(sum[:])
}
