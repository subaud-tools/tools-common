package rolesign

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

const bodyHash = "0f1e2d3c4b5a69788796a5b4c3d2e1f00f1e2d3c4b5a69788796a5b4c3d2e1f0"

// It signs as billet-agent does: SigV4 with the role's credentials, for
// the lambda service (a function URL) in the config's region.
func TestItSignsForTheFunctionURLWithTheRolesCredentials(t *testing.T) {
	cfg := aws.Config{Region: "eu-west-1", Credentials: credentials.NewStaticCredentialsProvider("AKIDROLE", "secret", "session-token")}
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	sign := signer(cfg, func() time.Time { return at })

	req, _ := http.NewRequest(http.MethodPost, "https://abc.lambda-url.eu-west-1.on.aws/state/write", strings.NewReader("{}"))
	req.Header.Set("X-Billet", "1")
	if err := sign(context.Background(), req, bodyHash); err != nil {
		t.Fatal(err)
	}

	want, _ := http.NewRequest(http.MethodPost, "https://abc.lambda-url.eu-west-1.on.aws/state/write", strings.NewReader("{}"))
	want.Header.Set("X-Billet", "1")
	creds, _ := cfg.Credentials.Retrieve(context.Background())
	if err := v4.NewSigner().SignHTTP(context.Background(), creds, want, bodyHash, "lambda", "eu-west-1", at); err != nil {
		t.Fatal(err)
	}
	got := req.Header.Get("Authorization")
	if !strings.HasPrefix(got, "AWS4-HMAC-SHA256 Credential=AKIDROLE/20261201/eu-west-1/lambda/aws4_request") ||
		got != want.Header.Get("Authorization") || req.Header.Get("X-Amz-Security-Token") != "session-token" {
		t.Fatalf("Authorization %q\nwant %q", got, want.Header.Get("Authorization"))
	}
}

func TestNoRoleCredentialsIsAnError(t *testing.T) {
	cfg := aws.Config{Region: "eu-west-1", Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{}, errors.New("no EC2 IMDS role found")
	})}
	req, _ := http.NewRequest(http.MethodGet, "https://abc.lambda-url.eu-west-1.on.aws/", nil)
	err := New(cfg)(context.Background(), req, bodyHash)
	if err == nil || err.Error() != "instance role credentials: no EC2 IMDS role found" || req.Header.Get("Authorization") != "" {
		t.Fatalf("err %v, Authorization %q", err, req.Header.Get("Authorization"))
	}
}
