package backend

import (
	"context"
	"errors"
	"net/http"

	"github.com/mbadres/open-diocese/web-client/internal/apiclient"
	"github.com/mbadres/open-diocese/web-client/internal/auth"
)

var _ apiclient.RequestEditorFn = bearerToken

// bearerToken adds the signed-in user's access token to an API request. Pass it to
// every API call. Without a token in ctx it fails, and the request is not sent.
func bearerToken(ctx context.Context, req *http.Request) error {
	token, ok := auth.AccessToken(ctx)
	if !ok {
		return errors.New("no access token in context (page not behind RequireLogin?)")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return nil
}
