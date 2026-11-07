package storage

import (
	"context"
	"strings"
	"testing"

	"openruntimes/handler/internal/config"
)

func TestDisabledWithoutConfig(t *testing.T) {
	store := New(config.R2{})
	if store.Enabled() {
		t.Fatal("storage must stay disabled without credentials")
	}
	if _, err := store.PresignPut(context.Background(), "avatars/x.jpg", "image/jpeg"); err != ErrNotConfigured {
		t.Errorf("err = %v, want ErrNotConfigured", err)
	}
}

func TestPresignPutBuildsSignedURL(t *testing.T) {
	store := New(config.R2{
		AccountID:     "account",
		AccessKey:     "access",
		SecretKey:     "secret",
		Bucket:        "bucket",
		PublicBaseURL: "https://cdn.example/",
	})
	if !store.Enabled() {
		t.Fatal("storage must be enabled")
	}

	url, err := store.PresignPut(context.Background(), "avatars/user/file.png", "image/png")
	if err != nil {
		t.Fatalf("presign: %v", err)
	}
	for _, fragment := range []string{"account.r2.cloudflarestorage.com", "bucket", "avatars/user/file.png", "X-Amz-Signature"} {
		if !strings.Contains(url, fragment) {
			t.Errorf("url = %q, want %q", url, fragment)
		}
	}
	if strings.Contains(url, "secret") {
		t.Error("secret leaked into url")
	}

	if got := store.PublicURL("avatars/user/file.png"); got != "https://cdn.example/avatars/user/file.png" {
		t.Errorf("public url = %q", got)
	}
}

func TestKeyFromURL(t *testing.T) {
	store := New(config.R2{
		AccountID: "account", AccessKey: "a", SecretKey: "s",
		Bucket: "bucket", PublicBaseURL: "https://cdn.example",
	})

	cases := map[string]string{
		"https://cdn.example/avatars/u1/a.png":   "avatars/u1/a.png",
		"https://other.example/avatars/u1/a.png": "",
		"https://cdn.example/../etc/passwd":      "",
	}
	for value, want := range cases {
		key, ok := store.KeyFromURL(value)
		if want == "" {
			if ok {
				t.Errorf("KeyFromURL(%q) = %q, want rejected", value, key)
			}
			continue
		}
		if !ok || key != want {
			t.Errorf("KeyFromURL(%q) = %q ok=%v, want %q", value, key, ok, want)
		}
	}
}

func TestDeleteRequiresConfig(t *testing.T) {
	if err := New(config.R2{}).Delete(context.Background(), "avatars/x.jpg"); err != ErrNotConfigured {
		t.Errorf("err = %v, want ErrNotConfigured", err)
	}
}
