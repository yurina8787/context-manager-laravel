package actions

import (
	"context"
	"encoding/json"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"go.laravel.com/db"
)

const (
	flowRegister   = "register"
	flowLogin      = "login"
	flowAddPasskey = "add_passkey"
	flowRecover    = "recover"

	challengeTTL = 5 * time.Minute
)

type challengeRow struct {
	ID        string    `db:"id"`
	Flow      string    `db:"flow"`
	UserID    *int64    `db:"user_id"`
	Payload   string    `db:"payload"`
	ExpiresAt time.Time `db:"expires_at"`
	CreatedAt time.Time `db:"created_at"`
}

// challengeState is what a begin step leaves for its finish step.
type challengeState struct {
	Session webauthn.SessionData `json:"session"`
	Data    json.RawMessage      `json:"data,omitempty"`
}

// challengeID is the primary key for a WebAuthn challenge: the browser echoes the challenge in
// clientDataJSON, so the finish step needs nothing else (no session) to find its state.
func challengeID(challenge string) string { return HashToken(challenge) }

func storeChallenge(ctx context.Context, flow string, userID *int64, session *webauthn.SessionData, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(challengeState{Session: *session, Data: raw})
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	// Expired challenges are never usable, so deleting them as we go keeps the table small.
	if _, err := db.Exec(ctx, "delete from webauthn_challenges where expires_at <= ?", now); err != nil {
		return err
	}
	_, err = db.Exec(ctx,
		"insert into webauthn_challenges (id, flow, user_id, payload, expires_at, created_at) values (?, ?, ?, ?, ?, ?)",
		challengeID(session.Challenge), flow, userID, string(payload), now.Add(challengeTTL), now)

	return err
}

// consumeChallenge loads and deletes a challenge in one atomic step. The conditional DELETE is
// the single-use guarantee: of any number of concurrent or repeated submissions of the same
// response, only the one that deletes the row gets the state back.
func consumeChallenge(ctx context.Context, flow, challenge string) (challengeState, *int64, error) {
	id := challengeID(challenge)
	rows, err := db.Select[challengeRow](ctx, "select * from webauthn_challenges where id = ? and flow = ?", id, flow)
	if err != nil {
		return challengeState{}, nil, err
	}
	if len(rows) == 0 {
		return challengeState{}, nil, ErrChallengeUnavailable
	}

	res, err := db.Exec(ctx, "delete from webauthn_challenges where id = ? and flow = ? and expires_at > ?", id, flow, time.Now().UTC())
	if err != nil {
		return challengeState{}, nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return challengeState{}, nil, ErrChallengeUnavailable
	}

	var state challengeState
	if err := json.Unmarshal([]byte(rows[0].Payload), &state); err != nil {
		return challengeState{}, nil, err
	}

	return state, rows[0].UserID, nil
}

func decodeData[T any](state challengeState) (T, error) {
	var data T
	err := json.Unmarshal(state.Data, &data)

	return data, err
}
