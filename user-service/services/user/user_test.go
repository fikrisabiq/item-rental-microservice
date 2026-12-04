package services

import (
	"context"
	"strings"
	"testing"
	"user-service/constants"
	errConstant "user-service/constants/error"
	"user-service/domain/dto"

	"github.com/google/uuid"
)

func TestAuthorizeUserAccessCanonicalUUID(t *testing.T) {
	svc := &UserService{}
	ownID := uuid.New()
	otherID := uuid.New()

	ctx := context.WithValue(context.Background(), constants.UserLogin, &dto.UserResponse{
		UUID: ownID,
		Role: "customer",
	})

	parsedUpper, err := uuid.Parse(strings.ToUpper(ownID.String()))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if err := svc.authorizeUserAccess(ctx, parsedUpper.String()); err != nil {
		t.Fatalf("expected self-access with canonicalized uppercase UUID to succeed, got %v", err)
	}

	if err := svc.authorizeUserAccess(ctx, otherID.String()); err != errConstant.ErrForbidden {
		t.Fatalf("expected ErrForbidden for other user UUID, got %v", err)
	}
}
