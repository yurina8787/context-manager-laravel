// Package authguard authenticates personal access tokens. The HTTP API and the stdio MCP
// server resolve tokens through the same ResolveToken, so both reject a revoked token, an
// expired one or a suspended owner the same way.
package authguard

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"regexp"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// TokenMarker starts every token, so a leaked one is easy to recognise in logs and secret scanners.
const TokenMarker = "ctxm_"

var tokenFormat = regexp.MustCompile(`^ctxm_([0-9a-f]{8})_[0-9a-f]{32}$`)

// lastUsedEvery limits how often a busy token's last_used_at is written.
const lastUsedEvery = time.Minute

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))

	return hex.EncodeToString(sum[:])
}

// ResolveToken returns the owner and token for raw, or nil for both when raw is malformed,
// unknown, revoked or expired, or its owner is no longer an active user.
func ResolveToken(ctx context.Context, raw string) (*models.User, *models.PersonalAccessToken, error) {
	match := tokenFormat.FindStringSubmatch(raw)
	if match == nil {
		return nil, nil, nil
	}
	hash := HashToken(raw)

	pat, err := model.Query[models.PersonalAccessToken]().Where("token_hash", "=", hash).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	now := date.Now(ctx).UTC()
	if subtle.ConstantTimeCompare([]byte(pat.TokenHash), []byte(hash)) != 1 || pat.TokenPrefix != match[1] || !pat.IsActive(now) {
		return nil, nil, nil
	}

	user, err := model.Find[models.User](ctx, pat.UserID)
	if db.IsNotFound(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if user.Status != models.StatusActive || user.SuspendedAt != nil {
		return nil, nil, nil
	}

	if pat.LastUsedAt == nil || now.Sub(*pat.LastUsedAt) >= lastUsedEvery {
		// Bookkeeping only: a failure here must never fail the request or abort its transaction.
		_, _ = model.Query[models.PersonalAccessToken]().Where("id", "=", pat.ID).Update(db.Outside(ctx), db.Values{"last_used_at": now})
	}

	return &user, &pat, nil
}

type resolved struct {
	user *models.User
	pat  *models.PersonalAccessToken
}

// resolveOnce lets APIToken and AttachPAT share one lookup per request.
var resolveOnce = laravel.OnceFor(func(ctx context.Context, raw string) (resolved, error) {
	user, pat, err := ResolveToken(ctx, raw)

	return resolved{user, pat}, err
})

// APIToken is the request guard for auth.Via. Session cookies are never consulted.
func APIToken(r *web.Request) (*models.User, error) {
	raw := r.BearerToken()
	if raw == "" {
		return nil, nil
	}
	found, err := resolveOnce(r, raw)

	return found.user, err
}

// AttachPAT puts the request's token in its context. It runs right after auth.Via(APIToken),
// whose lookup it reuses.
type AttachPAT struct{}

func (AttachPAT) Handle(r *web.Request, next web.Next) *web.Response {
	raw := r.BearerToken()
	if raw == "" {
		return web.Fail(auth.ErrUnauthenticated)
	}
	found, err := resolveOnce(r, raw)
	if err != nil {
		return web.Fail(err)
	}
	if found.pat == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}

	return next(r.WithContext(WithPAT(r.Context(), found.pat)))
}

type patKey struct{}

func WithPAT(ctx context.Context, pat *models.PersonalAccessToken) context.Context {
	return context.WithValue(ctx, patKey{}, pat)
}

// WithToken authenticates ctx as the token's owner, for callers without a request guard such as the stdio MCP server.
func WithToken(ctx context.Context, user *models.User, pat *models.PersonalAccessToken) context.Context {
	return WithPAT(auth.WithUser(ctx, user), pat)
}

// PATFrom returns the token that authenticated ctx, or nil.
func PATFrom(ctx context.Context) *models.PersonalAccessToken {
	pat, _ := ctx.Value(patKey{}).(*models.PersonalAccessToken)

	return pat
}

// AuthorizePAT applies the token's half of the intersection rule: the token must carry scope
// and reach projectID (0 when no single project is involved). The owner's half, their current
// role, is the policy every action checks, so the effective right is role ∩ scopes ∩ projects.
func AuthorizePAT(ctx context.Context, pat *models.PersonalAccessToken, scope string, projectID int64) error {
	if pat == nil || !auth.Check(ctx) || models.CurrentUser(ctx).ID != pat.UserID {
		return auth.ErrUnauthenticated
	}
	if !pat.HasScope(scope) {
		return auth.Deny("This token lacks the " + scope + " scope.")
	}
	if projectID != 0 && !pat.AllowsProject(projectID) {
		return &auth.Denial{Status: http.StatusNotFound, Message: "That project does not exist."}
	}

	return nil
}
