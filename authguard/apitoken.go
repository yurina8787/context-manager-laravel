package authguard

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

const tokenPrefixMarker = "ctxm_"

type patContextKey struct{}

type resolvedToken struct {
	user *models.User
	pat  *models.PersonalAccessToken
}

var resolveCached = laravel.OnceFor(func(ctx context.Context, raw string) (resolvedToken, error) {
	user, pat, err := ResolveToken(ctx, raw)
	if err != nil {
		return resolvedToken{}, err
	}

	return resolvedToken{user: user, pat: pat}, nil
})

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))

	return hex.EncodeToString(sum[:])
}

func IssueToken(
	ctx context.Context,
	user *models.User,
	name string,
	scopes []string,
	projectIDs []int64,
	expiresAt *time.Time,
) (string, models.PersonalAccessToken, error) {
	var secret [24]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", models.PersonalAccessToken{}, fmt.Errorf("generate PAT bytes: %w", err)
	}

	raw := tokenPrefixMarker + hex.EncodeToString(secret[:])
	if scopes == nil {
		scopes = []string{}
	}
	if projectIDs == nil {
		projectIDs = []int64{}
	}

	pat := models.PersonalAccessToken{
		UserID:      user.ID,
		Name:        name,
		TokenPrefix: raw[:12],
		TokenHash:   HashToken(raw),
		Scopes:      db.NewJSON(scopes),
		ProjectIDs:  db.NewJSON(projectIDs),
		ExpiresAt:   expiresAt,
	}
	if err := model.Create(ctx, &pat); err != nil {
		return "", models.PersonalAccessToken{}, fmt.Errorf("create PAT: %w", err)
	}

	return raw, pat, nil
}

func ResolveToken(ctx context.Context, raw string) (*models.User, *models.PersonalAccessToken, error) {
	if raw == "" {
		return nil, nil, nil
	}

	pat, err := model.Query[models.PersonalAccessToken]().
		WhereEq("token_hash", HashToken(raw)).
		First(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, nil
		}

		return nil, nil, fmt.Errorf("lookup PAT: %w", err)
	}

	if !pat.IsActive(date.Now(ctx)) {
		return nil, nil, nil
	}

	user, err := model.Find[models.User](ctx, pat.UserID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, nil
		}

		return nil, nil, fmt.Errorf("lookup PAT owner: %w", err)
	}

	return &user, &pat, nil
}

// APIToken is a go.laravel.com/auth.Via request guard that resolves Bearer PATs.
func APIToken(r *web.Request) (*models.User, error) {
	raw := r.BearerToken()
	if raw == "" {
		return nil, nil
	}

	res, err := resolveCached(r, raw)
	if err != nil {
		return nil, err
	}

	return res.user, nil
}

// AttachPAT injects the already-resolved PAT claims into the request context
// after auth.Via(APIToken) runs, reusing the per-request OnceFor cache with zero
// additional database queries.
type AttachPAT struct{}

func (AttachPAT) Handle(r *web.Request, next web.Next) *web.Response {
	raw := r.BearerToken()
	if raw == "" {
		return next(r)
	}

	res, err := resolveCached(r, raw)
	if err != nil {
		return web.Fail(err)
	}
	if res.pat == nil {
		return next(r)
	}

	ctx := context.WithValue(r.Context(), patContextKey{}, res.pat)

	return next(r.WithContext(ctx))
}

func WithToken(ctx context.Context, user *models.User, pat *models.PersonalAccessToken) context.Context {
	ctx = auth.WithUser(ctx, user)
	if pat != nil {
		ctx = context.WithValue(ctx, patContextKey{}, pat)
	}

	return ctx
}

func CurrentToken(ctx context.Context) *models.PersonalAccessToken {
	pat, _ := ctx.Value(patContextKey{}).(*models.PersonalAccessToken)

	return pat
}
