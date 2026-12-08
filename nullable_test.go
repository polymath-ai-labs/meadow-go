package meadow

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// Response types read a nullable field as a plain pointer, request types
// keep Nullable[T] so an update can tell "left out" from "null".
func TestNullableOnlyOnRequestTypes(t *testing.T) {
	nullableType := reflect.TypeFor[Nullable[string]]()
	isNullable := func(f reflect.StructField) bool {
		return f.Type.Kind() == nullableType.Kind() && strings.HasPrefix(f.Type.String(), "nullable.Nullable[")
	}
	for _, v := range []any{MachineObject{}, Key{}, Project{}, Budget{}, Image{}, Exec{}, SSHAccess{}, UsageRequest{}, AuditLog{}, ProviderKey{}, MachineCost{}} {
		rt := reflect.TypeOf(v)
		for i := range rt.NumField() {
			if f := rt.Field(i); isNullable(f) {
				t.Errorf("response type %s field %s is %s", rt.Name(), f.Name, f.Type)
			}
		}
	}
	for name, v := range map[string]any{"KeyUpdate.MaxTokens": KeyUpdate{}, "ProjectUpdate.Name": ProjectUpdate{}, "BudgetWrite": BudgetWrite{}} {
		rt := reflect.TypeOf(v)
		found := false
		for i := range rt.NumField() {
			found = found || isNullable(rt.Field(i))
		}
		if !found {
			t.Errorf("request type %s has no Nullable field", name)
		}
	}

	var sb MachineObject
	if err := json.Unmarshal([]byte(`{"id":"mch_0000000000000000000000a1","name":null,"failure_reason":"image_pull_failed"}`), &sb); err != nil {
		t.Fatal(err)
	}
	if sb.Name != nil || sb.FailureReason == nil || *sb.FailureReason != MachineFailureReasonImagePullFailed {
		t.Fatalf("decoded name %v failure_reason %v", sb.Name, sb.FailureReason)
	}
}

// oapi-codegen writes a constant with the value "<nil>" for a null member of
// an enum. internal/genpointers drops them.
func TestNoNullEnumConstants(t *testing.T) {
	for _, path := range []string{"types.gen.go", "internal/apigen/types.gen.go"} {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), `"<nil>"`) || strings.Contains(string(src), "LessThanNil") {
			t.Errorf("%s has a null enum constant", path)
		}
	}
}
