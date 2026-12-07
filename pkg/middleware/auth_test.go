package middleware

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/golang-jwt/jwt/v5"
)

// TestGenerateTokenWithTenantID verifies that generated tokens contain tenant_id and agent_num.
func TestGenerateTokenWithTenantID(t *testing.T) {
	token, err := GenerateTokenWithAgentNum("3", "张三", "agent", "1001", "1", "test-secret")
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	parsed, err := jwt.Parse(token, func(tok *jwt.Token) (interface{}, error) {
		return []byte("test-secret"), nil
	})
	if err != nil || !parsed.Valid {
		t.Fatalf("parse token: %v", err)
	}
	claims := parsed.Claims.(jwt.MapClaims)
	if got := claims["tenant_id"]; got != "1" {
		t.Fatalf("tenant_id = %v, want %q", got, "1")
	}
	if got := claims["agent_num"]; got != "1001" {
		t.Fatalf("agent_num = %v, want %q", got, "1001")
	}
}

func TestJWTStoresTenantIDInContext(t *testing.T) {
	token, err := GenerateTokenWithAgentNum("7", "1007", "agent", "1007", "3", "test-secret")
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	ctx := app.NewContext(0)
	ctx.Request.Header.Set("Authorization", "Bearer "+token)
	JWT("test-secret")(context.Background(), ctx)

	tenantID, exists := ctx.Get("tenant_id")
	if !exists {
		t.Fatal("tenant_id was not stored in request context")
	}
	if got, ok := tenantID.(uint64); !ok || got != 3 {
		t.Fatalf("tenant_id = %#v, want uint64(3)", tenantID)
	}
}
