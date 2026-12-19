package api

import (
	"strings"
	"testing"

	gen "github.com/saeedafri/sms-be/internal/gen/api"
)

// The allowlist named "POST /v1/auth/password" while the contract has always
// had PATCH, so a viewer could never change its own password: the guard
// matched nothing and refused it as any other write. An entry that names no
// operation fails closed in silence, so every entry must name one.
func TestEveryViewerWriteNamesAContractOperation(t *testing.T) {
	spec, err := gen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	for key := range viewerMayWrite {
		method, path, _ := strings.Cut(key, " ")
		item := spec.Paths.Find(path)
		if item == nil || item.GetOperation(method) == nil {
			t.Errorf("viewerMayWrite[%q] names no operation in the contract", key)
		}
	}
}
