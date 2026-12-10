package actions

import (
	"context"
	"fmt"
	"time"
)

const guidanceTime = "2006-01-02 15:04 MST"

// InvitationGuidance is a ready-to-paste message for chat, for teams without mail delivery.
func InvitationGuidance(ctx context.Context, issued IssuedInvitation) string {
	text := fmt.Sprintf(
		"Context Atlas に招待されました。\n次の URL を開き、パスキーを登録してください（%s まで・1 回限り有効）。\n登録するメールアドレス: %s\n%s",
		issued.Invitation.ExpiresAt.Local().Format(guidanceTime), issued.Invitation.Email, issued.URL(ctx),
	)
	if issued.Code != "" {
		text += "\n確認コード: " + issued.Code + "（URL とは別の経路で伝えてください）"
	}

	return text
}

func RecoveryGuidance(ctx context.Context, issued IssuedRecovery) string {
	return fmt.Sprintf(
		"Context Atlas のパスキー再登録リンクです（%s まで・1 回限り有効）。\n開くと、これまでのパスキーはすべて無効になり、新しいパスキーに置き換わります。\n%s",
		issued.ExpiresAt.Local().Format(guidanceTime), issued.URL(ctx),
	)
}

// Disclosure is what an administrator sees once after issuing an invitation: the link, a message
// to paste into chat and the optional verification code.
type Disclosure struct {
	URL       string    `json:"url"`
	Guidance  string    `json:"guidance"`
	Code      string    `json:"code,omitempty"`
	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expires_at"`
}

func Disclose(ctx context.Context, issued IssuedInvitation) Disclosure {
	return Disclosure{
		URL: issued.URL(ctx), Guidance: InvitationGuidance(ctx, issued), Code: issued.Code,
		Email: issued.Invitation.Email, ExpiresAt: issued.Invitation.ExpiresAt,
	}
}
