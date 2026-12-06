package wasmstate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrStaleCursor means another poll was committed after this cursor was read.
	ErrStaleCursor = errors.New("delivery state cursor is stale")
	// ErrUnknownMessage means the account has no inbox entry for that message ID.
	ErrUnknownMessage = errors.New("delivery state inbox message was not found")
)

// Cursor holds an opaque provider value and the account's poll revision.
// Pass the value returned by Store.Cursor back to CommitPoll unchanged.
type Cursor struct {
	Value      string
	revision   int64
	accountKey string
}

// InboxMessage contains only fields the host can pass to the message bus.
// Payload must already be normalized and safe for the model. The ID must be a
// stable platform message key, including the conversation when needed for
// uniqueness within the account.
type InboxMessage struct {
	ID      string
	ChatID  string
	Payload []byte
}

// PollMessage separates provider-private reply state from the inbox payload.
// ReplyContext is never returned by Pending.
type PollMessage struct {
	InboxMessage
	ReplyContext []byte `json:"-"`
}

// Cursor reads the last committed poll state.
func (s *Store) Cursor(ctx context.Context) (Cursor, error) {
	cursor := Cursor{accountKey: s.accountKey}
	err := s.db.QueryRowContext(ctx, "SELECT cursor, revision FROM poll_state WHERE id = 1").
		Scan(&cursor.Value, &cursor.revision)
	return cursor, err
}

// CommitPoll atomically advances the cursor and stores a deduplicated batch
// with its private reply contexts. A stale caller commits nothing. Replayed
// message IDs keep their original payload and acknowledgement state.
func (s *Store) CommitPoll(ctx context.Context, previous Cursor, next string, messages []PollMessage) error {
	if previous.accountKey != s.accountKey {
		return ErrStaleCursor
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := applyPoll(ctx, tx, previous, next, messages); err != nil {
		return err
	}
	return tx.Commit()
}

func applyPoll(ctx context.Context, tx *sql.Tx, previous Cursor, next string, messages []PollMessage) error {
	update, err := tx.ExecContext(ctx, `UPDATE poll_state SET cursor = ?, revision = revision + 1
		WHERE id = 1 AND cursor = ? AND revision = ?`, next, previous.Value, previous.revision)
	if err != nil {
		return err
	}
	if count, err := update.RowsAffected(); err != nil {
		return err
	} else if count == 0 {
		return ErrStaleCursor
	}
	for _, message := range messages {
		if err := insertInboxMessage(ctx, tx, message); err != nil {
			return err
		}
	}
	return nil
}

func insertInboxMessage(ctx context.Context, tx *sql.Tx, message PollMessage) error {
	if strings.TrimSpace(message.ID) == "" || strings.TrimSpace(message.ChatID) == "" {
		return errors.New("a poll message requires a stable ID and chat ID")
	}
	var reply []byte
	if len(message.ReplyContext) != 0 {
		reply = message.ReplyContext
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO inbox (id, chat_id, payload, reply_context)
		VALUES (?, ?, ?, ?) ON CONFLICT(id) DO NOTHING`, message.ID, message.ChatID, message.Payload, reply)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		var chatID string
		if err := tx.QueryRowContext(ctx, "SELECT chat_id FROM inbox WHERE id = ?", message.ID).Scan(&chatID); err != nil {
			return err
		}
		if chatID != message.ChatID {
			return errors.New("a poll message ID belongs to a different chat")
		}
		return nil
	}
	if reply != nil {
		_, err = tx.ExecContext(ctx, "DELETE FROM native_reply WHERE chat_id = ?", message.ChatID)
	}
	return err
}

// SeedNative imports legacy state on first use. Once the account has been
// seeded, polled or used to send a message, seeding is a no-op.
func (s *Store) SeedNative(ctx context.Context, cursor string, contexts map[string]string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE poll_state SET cursor = ?, revision = 1
		WHERE id = 1 AND revision = 0 AND NOT EXISTS (SELECT 1 FROM outbox)`, cursor)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count == 0 {
		return err
	}
	for chatID, reply := range contexts {
		if strings.TrimSpace(chatID) == "" {
			return errors.New("a native reply context requires a chat ID")
		}
		if reply == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO native_reply (chat_id, reply_context) VALUES (?, ?)", chatID, []byte(reply)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Pending returns unacknowledged messages in commit order. An inbox entry
// remains pending across crashes until the caller acknowledges accepted
// delivery. Downstream consumers must recognize redeliveries by the same ID.
func (s *Store) Pending(ctx context.Context, limit int) ([]InboxMessage, error) {
	if limit <= 0 {
		return nil, errors.New("delivery state pending limit must be positive")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, chat_id, payload FROM inbox
		WHERE acked = 0 ORDER BY sequence LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pending []InboxMessage
	for rows.Next() {
		var item InboxMessage
		if err := rows.Scan(&item.ID, &item.ChatID, &item.Payload); err != nil {
			return nil, err
		}
		pending = append(pending, item)
	}
	return pending, rows.Err()
}

// Ack removes a delivered payload from Pending while retaining its ID for
// deduplication and its private reply context for an asynchronous reply.
// A repeated acknowledgement of the same entry succeeds.
func (s *Store) Ack(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, "UPDATE inbox SET acked = 1, payload = NULL WHERE id = ?", id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrUnknownMessage
	}
	return nil
}

// ReplyContext looks up the sending credential for a message in the requested
// chat. When messageID is empty it returns that chat's most recent known
// context or its legacy seed. No matching private context is reported as nil.
// The returned bytes belong only in the provider request builder.
func (s *Store) ReplyContext(ctx context.Context, chatID, messageID string) ([]byte, error) {
	var row *sql.Row
	if messageID != "" {
		row = s.db.QueryRowContext(ctx, "SELECT reply_context FROM inbox WHERE chat_id = ? AND id = ?", chatID, messageID)
	} else {
		row = s.db.QueryRowContext(ctx, `SELECT COALESCE(
			(SELECT reply_context FROM inbox WHERE chat_id = ? AND reply_context IS NOT NULL ORDER BY sequence DESC LIMIT 1),
			(SELECT reply_context FROM native_reply WHERE chat_id = ?))`, chatID, chatID)
	}
	var reply []byte
	if err := row.Scan(&reply); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("read private reply context: %w", err)
	}
	return reply, nil
}
