// Package rolesign signs a workspace machine's calls to billet with the
// instance's IAM role: SigV4 for the lambda service (the API's function URL,
// whose IAM authorizer names the role to the API) in the config's region,
// as billet-agent signs its own. It is the store module's one AWS SDK user,
// kept out of package billet so a person's machine links no AWS code.
package rolesign

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/config"

	"github.com/subaud-tools/tools-common/store/billet"
)

// Load is New over the default AWS config: on a workspace machine, the
// instance role's credentials and the region its environment names.
func Load(ctx context.Context) (billet.Signer, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load AWS config: %w", err)
	}
	return New(cfg), nil
}

// New signs with cfg's credentials, fetched for each request (the SDK
// caches them until near their expiry), for the lambda service in
// cfg.Region.
func New(cfg aws.Config) billet.Signer { return signer(cfg, time.Now) }

func signer(cfg aws.Config, now func() time.Time) billet.Signer {
	s := v4.NewSigner()
	return func(ctx context.Context, req *http.Request, payloadHash string) error {
		creds, err := cfg.Credentials.Retrieve(ctx)
		if err != nil {
			return fmt.Errorf("instance role credentials: %w", err)
		}
		return s.SignHTTP(ctx, creds, req, payloadHash, "lambda", cfg.Region, now())
	}
}
