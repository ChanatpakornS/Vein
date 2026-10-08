package line

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// Channel is an organisation's connection to its LINE Official Account
// (AC-08): the LINE Login channel people link LINE through, and the
// Messaging API channel access token notifications are sent with. The
// secret and the token are credentials: never answer, log or audit them.
type Channel struct {
	LoginChannelID     string
	LoginChannelSecret string
	MessagingToken     string
	ConnectedAt        time.Time
}

// Errors about an organisation's channel.
var (
	// ErrNoChannel reports an organisation that has not connected LINE.
	ErrNoChannel = errors.New("the organisation has not connected LINE")
	// ErrInvalidChannel reports a channel ID, secret or token that is not
	// in the form LINE gives it.
	ErrInvalidChannel = errors.New("the LINE channel ID, secret or token is not in LINE's form")
)

var (
	channelIDFormat = regexp.MustCompile(`^[0-9]{6,20}$`)
	secretFormat    = regexp.MustCompile(`^[0-9a-f]{32}$`)
	tokenFormat     = regexp.MustCompile(`^[A-Za-z0-9+/=._-]+$`)
)

// SaveChannel connects the organisation tx is scoped to to LINE with ch,
// replacing any channel it had, as connected at ch.ConnectedAt. A malformed
// field returns ErrInvalidChannel before the database is reached.
func SaveChannel(ctx context.Context, tx pgx.Tx, ch Channel) error {
	if !channelIDFormat.MatchString(ch.LoginChannelID) || !secretFormat.MatchString(ch.LoginChannelSecret) ||
		!tokenFormat.MatchString(ch.MessagingToken) ||
		len(ch.MessagingToken) < 20 || len(ch.MessagingToken) > 1000 {
		return fmt.Errorf("save LINE channel: %w", ErrInvalidChannel)
	}
	return db.InSavepoint(ctx, tx, func(sp pgx.Tx) error {
		_, err := sp.Exec(ctx, `
			INSERT INTO line_channels (login_channel_id, login_channel_secret, messaging_access_token, connected_at)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (org_id) DO UPDATE SET login_channel_id = EXCLUDED.login_channel_id,
			    login_channel_secret = EXCLUDED.login_channel_secret,
			    messaging_access_token = EXCLUDED.messaging_access_token, connected_at = EXCLUDED.connected_at`,
			ch.LoginChannelID, ch.LoginChannelSecret, ch.MessagingToken, ch.ConnectedAt)
		if db.ConstraintViolated(err, "line_channels_org_id_fkey") {
			return fmt.Errorf("save LINE channel: organisation: %w", db.ErrNotFound)
		}
		if err != nil {
			return fmt.Errorf("save LINE channel: %w", err)
		}
		return nil
	})
}

// GetChannel returns the channel of the organisation tx is scoped to, or
// ErrNoChannel.
func GetChannel(ctx context.Context, tx pgx.Tx) (Channel, error) {
	var ch Channel
	err := tx.QueryRow(ctx,
		"SELECT login_channel_id, login_channel_secret, messaging_access_token, connected_at FROM line_channels").
		Scan(&ch.LoginChannelID, &ch.LoginChannelSecret, &ch.MessagingToken, &ch.ConnectedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Channel{}, ErrNoChannel
	}
	if err != nil {
		return Channel{}, fmt.Errorf("get LINE channel: %w", err)
	}
	return ch, nil
}

// RemoveChannel disconnects the organisation tx is scoped to from LINE and
// reports whether it was connected.
func RemoveChannel(ctx context.Context, tx pgx.Tx) (bool, error) {
	tag, err := tx.Exec(ctx, "DELETE FROM line_channels")
	if err != nil {
		return false, fmt.Errorf("remove LINE channel: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}
