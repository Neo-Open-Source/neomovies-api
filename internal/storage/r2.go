package storage

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"openruntimes/handler/internal/config"
)

const presignTTL = 10 * time.Minute

var ErrNotConfigured = errors.New("storage is not configured")

type R2 struct {
	client     *s3.Client
	presign    *s3.PresignClient
	bucket     string
	publicBase string
}

func New(cfg config.R2) *R2 {
	if cfg.AccountID == "" || cfg.AccessKey == "" || cfg.SecretKey == "" || cfg.Bucket == "" {
		return &R2{}
	}

	endpoint := cfg.Endpoint
	if endpoint == "" {
		endpoint = "https://" + cfg.AccountID + ".r2.cloudflarestorage.com"
	}

	client := s3.NewFromConfig(aws.Config{
		Region:      "auto",
		Credentials: credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
	}, func(options *s3.Options) {
		options.BaseEndpoint = aws.String(endpoint)
		options.UsePathStyle = true
	})

	return &R2{
		client:     client,
		presign:    s3.NewPresignClient(client),
		bucket:     cfg.Bucket,
		publicBase: strings.TrimRight(cfg.PublicBaseURL, "/"),
	}
}

func (r *R2) Enabled() bool {
	return r.presign != nil
}

func (r *R2) PresignPut(ctx context.Context, key, contentType string) (string, error) {
	if r.presign == nil {
		return "", ErrNotConfigured
	}

	request, err := r.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(r.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	}, s3.WithPresignExpires(presignTTL))
	if err != nil {
		return "", err
	}
	return request.URL, nil
}

func (r *R2) PublicURL(key string) string {
	if r.publicBase == "" {
		return ""
	}
	return r.publicBase + "/" + key
}

func (r *R2) Delete(ctx context.Context, key string) error {
	if r.client == nil {
		return ErrNotConfigured
	}
	_, err := r.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(r.bucket),
		Key:    aws.String(key),
	})
	return err
}

func (r *R2) KeyFromURL(value string) (string, bool) {
	if r.publicBase == "" || !strings.HasPrefix(value, r.publicBase+"/") {
		return "", false
	}

	key := strings.TrimPrefix(value, r.publicBase+"/")
	if key == "" || strings.Contains(key, "..") {
		return "", false
	}
	return key, true
}
