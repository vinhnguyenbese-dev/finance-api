// Package gmail talks to the Gmail API and to the Google-signed tokens that
// come with Pub/Sub push requests. Everything here is an adapter: the rules
// live in internal/service.
package gmail

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/api/idtoken"
)

// IDTokenValidator checks the OIDC token that Pub/Sub attaches to a push
// request: signed by Google, for the audience, and issued to ServiceAccount.
// The audience alone is not proof, because any Google service account can get
// a token for any audience.
type IDTokenValidator struct {
	ServiceAccount string // the account the push subscription signs with
}

// Validate implements handler.TokenValidator.
func (v IDTokenValidator) Validate(ctx context.Context, token, audience string) error {
	payload, err := idtoken.Validate(ctx, token, audience)
	if err != nil {
		return err
	}
	return checkPushSender(payload.Claims, v.ServiceAccount)
}

// checkPushSender accepts the token only when its verified email is
// serviceAccount.
func checkPushSender(claims map[string]any, serviceAccount string) error {
	if serviceAccount == "" {
		return errors.New("no push service account configured")
	}
	email, _ := claims["email"].(string)
	verified, _ := claims["email_verified"].(bool)
	if email != serviceAccount || !verified {
		return fmt.Errorf("token issued to %q (verified %t), want %q", email, verified, serviceAccount)
	}
	return nil
}
