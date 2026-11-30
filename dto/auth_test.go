package dto

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestAuthWritePayloadsIgnoreRoleField(t *testing.T) {
	generated := uuid.NewString()
	payloads := map[string]string{
		"daftar":     fmt.Sprintf(`{"name":"Uji","username":"uji_%s","email":"uji-%s@example.invalid","password":"%s","role":"admin"}`, generated, generated, generated),
		"profil":     fmt.Sprintf(`{"name":"Uji","full_name":"Uji","username":"uji_%s","role":"admin","status":"active"}`, generated),
		"kata sandi": fmt.Sprintf(`{"current_password":"%s","new_password":"%s","role":"admin"}`, generated, uuid.NewString()),
	}
	targets := map[string]any{
		"daftar":     &RegisterReq{},
		"profil":     &UpdateProfileReq{},
		"kata sandi": &ChangePasswordReq{},
	}

	for name, raw := range payloads {
		t.Run(name, func(t *testing.T) {
			target := targets[name]
			if err := json.Unmarshal([]byte(raw), target); err != nil {
				t.Fatalf("payload tidak terbaca: %v", err)
			}
			value := reflect.ValueOf(target).Elem()
			kind := value.Type()
			for i := 0; i < kind.NumField(); i++ {
				field := kind.Field(i)
				tag := strings.Split(field.Tag.Get("json"), ",")[0]
				if strings.EqualFold(field.Name, "role") || strings.EqualFold(tag, "role") {
					t.Fatalf("field role tidak boleh diterima DTO %s", name)
				}
			}
		})
	}
}

func TestRegisterPayloadStillDecodesAllowedFields(t *testing.T) {
	generated := uuid.NewString()
	raw := fmt.Sprintf(`{"name":"Uji","username":"uji_%s","email":"uji-%s@example.invalid","password":"%s","role":"admin"}`, generated, generated, generated)
	var req RegisterReq
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatal(err)
	}
	if req.Name != "Uji" || req.Username != "uji_"+generated || req.Password != generated {
		t.Fatalf("field lama berubah: %+v", req)
	}
}
