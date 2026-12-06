package main

import (
	"testing"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
)

func TestDescribeFieldErrors(t *testing.T) {
	err := apierr.ErrValidation.WithDetails(map[string]any{
		"fields":     map[string]string{"password": "too_short", "login": "invalid"},
		"min_length": 10,
	})
	got := describe(err).Error()
	want := "Проверьте заполнение полей: login: неверный формат; password: слишком короткое (минимум 10 символов)"
	if got != want {
		t.Fatalf("describe() = %q, want %q", got, want)
	}
}

func TestDescribePlainError(t *testing.T) {
	if got := describe(apierr.ErrLastAdmin).Error(); got != apierr.ErrLastAdmin.Message {
		t.Fatalf("describe() = %q", got)
	}
}
