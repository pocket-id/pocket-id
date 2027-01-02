package webauthn

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/background"
	"github.com/pocket-id/pocket-id/backend/internal/kv"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

const domainMoveKey = "domain_move"

// reminderInterval is how long the reminder can't be sent again, which keeps a second click from emailing everyone twice
const reminderInterval = time.Hour

// domainMoveState is what an admin did about the move that Pocket ID can't tell by itself, stored as JSON in its kv row
type domainMoveState struct {
	// PreviousDomain is the domain of the move it belongs to, so a later move starts over
	PreviousDomain string     `json:"previousDomain"`
	AppsUpdated    bool       `json:"appsUpdated"`
	RemindedAt     *time.Time `json:"remindedAt,omitempty"`
}

// assignRPID records the domain of the passkeys that were stored before Pocket ID kept track of it
// They were created before a move that is going on now, so they belong to the previous domain if there is one
func (s *Service) assignRPID() error {
	rpID := s.webAuthn.Config.RPID
	if s.previousWebAuthn != nil {
		rpID = s.previousWebAuthn.Config.RPID
	}

	err := s.db.Model(&WebauthnCredential{}).Where("rp_id = ''").Update("rp_id", rpID).Error
	if err != nil {
		return fmt.Errorf("failed to assign the domain of existing passkeys: %w", err)
	}
	return nil
}

// outdatedPasskeys selects the passkeys of every other domain
// During a rolling upgrade an older replica can still store passkeys without a domain, which are not outdated
func (s *Service) outdatedPasskeys(ctx context.Context, db *gorm.DB) *gorm.DB {
	return db.WithContext(ctx).Model(&WebauthnCredential{}).Where("rp_id NOT IN ?", []string{"", s.webAuthn.Config.RPID})
}

// affectedUsers selects the enabled users with a passkey of another domain
func (s *Service) affectedUsers(ctx context.Context) *gorm.DB {
	return s.db.
		WithContext(ctx).
		Model(&model.User{}).
		Where("disabled = ?", false).
		Where("id IN (?)", s.outdatedPasskeys(ctx, s.db).Select("user_id"))
}

// remainingUsers selects the affected users who don't have a passkey of the current domain yet
func (s *Service) remainingUsers(ctx context.Context) *gorm.DB {
	current := s.db.Model(&WebauthnCredential{}).Select("user_id").Where("rp_id = ? AND user_id IS NOT NULL", s.webAuthn.Config.RPID)
	return s.affectedUsers(ctx).Where("id NOT IN (?)", current)
}

// GetDomainMove returns how far the admins and users are with moving to the current domain
func (s *Service) GetDomainMove(ctx context.Context) (domainMoveDto, error) {
	var move domainMoveDto

	// Count the passkeys and users that are left, which there can be after the move too
	err := s.outdatedPasskeys(ctx, s.db).Count(&move.OutdatedPasskeys).Error
	if err != nil {
		return domainMoveDto{}, fmt.Errorf("failed to count outdated passkeys: %w", err)
	}
	err = s.affectedUsers(ctx).Count(&move.UsersAffected).Error
	if err != nil {
		return domainMoveDto{}, fmt.Errorf("failed to count users with outdated passkeys: %w", err)
	}
	err = s.remainingUsers(ctx).Count(&move.UsersRemaining).Error
	if err != nil {
		return domainMoveDto{}, fmt.Errorf("failed to count users without a passkey for the current domain: %w", err)
	}
	err = s.remainingUsers(ctx).Where("email IS NOT NULL").Count(&move.UsersRemindable).Error
	if err != nil {
		return domainMoveDto{}, fmt.Errorf("failed to count users who can be reminded: %w", err)
	}

	if s.previousWebAuthn == nil {
		return move, nil
	}

	// Add what the admins did about the move that is going on
	move.PreviousDomain = s.previousWebAuthn.Config.RPID
	state, err := kv.Load[domainMoveState](ctx, s.db, domainMoveKey)
	if err != nil {
		return domainMoveDto{}, fmt.Errorf("failed to load the state of the move: %w", err)
	}
	if state.PreviousDomain == move.PreviousDomain {
		move.AppsUpdated = state.AppsUpdated
		if state.RemindedAt != nil {
			move.RemindedAt = new(datatype.DateTime(*state.RemindedAt))
		}
	}
	return move, nil
}

// ListRemainingUsers returns the users who still depend on a passkey of another domain, sorted by name
// Those without an email address come first, because a reminder can't reach them
func (s *Service) ListRemainingUsers(ctx context.Context, search string, options utils.ListRequestOptions) ([]model.User, utils.PaginationResponse, error) {
	query := s.remainingUsers(ctx).Order("email IS NOT NULL, LOWER(display_name), id")
	if search != "" {
		// Emails and usernames ignore case on their own, names only do on SQLite
		query = query.Where(
			`email LIKE @pattern ESCAPE '\' OR username LIKE @pattern ESCAPE '\' OR LOWER(display_name) LIKE LOWER(@pattern) ESCAPE '\'`,
			sql.Named("pattern", utils.LikeContainsPattern(search)))
	}

	var users []model.User
	pagination, err := utils.Paginate(options.Pagination.Page, options.Pagination.Limit, query, &users)
	return users, pagination, err
}

// SetAppsUpdated records whether the admins entered the current address in every app
func (s *Service) SetAppsUpdated(ctx context.Context, appsUpdated bool) error {
	return s.updateDomainMoveState(ctx, func(state *domainMoveState) error {
		state.AppsUpdated = appsUpdated
		return nil
	})
}

// updateDomainMoveState changes the state in its locked row, so two admins don't undo each other's change
func (s *Service) updateDomainMoveState(ctx context.Context, update func(state *domainMoveState) error) error {
	if s.previousWebAuthn == nil {
		return errNoDomainMove()
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, err := kv.Lock(ctx, tx, domainMoveKey)
		if err != nil {
			return err
		}
		state, err := kv.Load[domainMoveState](ctx, tx, domainMoveKey)
		if err != nil {
			return err
		}

		// The state of an earlier move says nothing about this one
		if state.PreviousDomain != s.previousWebAuthn.Config.RPID {
			state = domainMoveState{PreviousDomain: s.previousWebAuthn.Config.RPID}
		}
		err = update(&state)
		if err != nil {
			return err
		}
		return kv.Store(ctx, tx, domainMoveKey, state)
	})
}

// RemindRemainingUsers emails everyone who still depends on a passkey of the previous domain
// It returns once the mail server accepted the first email, so that a broken email setup is reported, and sends the others in the background
// A second reminder within reminderInterval is refused
func (s *Service) RemindRemainingUsers(ctx context.Context, dbConfig *appconfig.AppConfigModel) error {
	if s.previousWebAuthn == nil {
		return errNoDomainMove()
	}

	var users []model.User
	err := s.remainingUsers(ctx).Where("email IS NOT NULL").Find(&users).Error
	if err != nil {
		return fmt.Errorf("failed to load the users to remind: %w", err)
	}
	if len(users) == 0 {
		return apperror.ValidationMessage("Nobody with an email address still has to replace a passkey")
	}

	// Claim the reminder before any email leaves, so a second click or another admin can't send everyone the same email again
	var remindedBefore *time.Time
	err = s.updateDomainMoveState(ctx, func(state *domainMoveState) error {
		remindedBefore = state.RemindedAt
		if remindedBefore != nil && time.Since(*remindedBefore) < reminderInterval {
			return apperror.ValidationMessage("Everyone was already reminded less than an hour ago")
		}
		state.RemindedAt = new(time.Now())
		return nil
	})
	if err != nil {
		return err
	}

	remind := func(ctx context.Context, user model.User) error {
		// An address the user entered without confirming it may be a stranger's, who must not get a text the sender can choose
		fullName := user.FullName()
		if user.EmailUnconfirmed {
			fullName = ""
		}
		err := s.emailSender.SendPasskeyMoveReminder(ctx, dbConfig, fullName, *user.Email, user.Locale, s.previousWebAuthn.Config.RPID, s.webAuthn.Config.RPID)
		if err != nil {
			slog.ErrorContext(ctx, "Failed to remind a user to replace their passkey", slog.String("user", user.ID), slog.Any("error", err))
		}
		return err
	}

	// Try a few users before giving up, because a single rejected address must not keep the others from being reminded
	next := 0
	for next < min(3, len(users)) {
		err = remind(ctx, users[next])
		next++
		if err == nil {
			break
		}
	}
	if err != nil {
		// Nobody was reminded, so the admin may try again as soon as the email setup works, also when the request was cancelled
		return errors.Join(err, s.updateDomainMoveState(context.WithoutCancel(ctx), func(state *domainMoveState) error {
			state.RemindedAt = remindedBefore
			return nil
		}))
	}

	background.Go(func() {
		// Keep the request's tracing info but not its cancellation, which would stop the delivery when the request ends
		innerCtx := context.WithoutCancel(ctx)
		for _, user := range users[next:] {
			_ = remind(innerCtx, user)
		}
	})
	return nil
}

func errNoDomainMove() error {
	return apperror.ValidationMessage("PREVIOUS_APP_URL is not set, so Pocket ID is not moving to a new domain")
}

// DeleteOutdatedPasskeys removes the passkeys of every other domain on behalf of origin once the move is finished
func (s *Service) DeleteOutdatedPasskeys(ctx context.Context, origin auditlogs.Origin) error {
	if s.previousWebAuthn != nil {
		return apperror.ValidationMessage("The passkeys of the previous domain are in use until PREVIOUS_APP_URL is removed")
	}

	tx := s.db.Begin()
	defer func() {
		tx.Rollback()
	}()

	var deleted []WebauthnCredential
	err := s.outdatedPasskeys(ctx, tx).Clauses(clause.Returning{}).Delete(&deleted).Error
	if err != nil {
		return fmt.Errorf("failed to delete outdated passkeys: %w", err)
	}

	// Every owner sees the removal in their audit log, like when an admin removes a single passkey
	for _, credential := range deleted {
		s.auditLog.Record(ctx, auditlogs.EventPasskeyRemoved, origin, credential.UserID, auditlogs.Data{"credentialID": hex.EncodeToString(credential.CredentialID), "passkeyName": credential.Name}, tx)
	}

	err = tx.WithContext(ctx).Delete(&kv.Row{}, "key = ?", domainMoveKey).Error
	if err != nil {
		return fmt.Errorf("failed to delete the state of the move: %w", err)
	}

	err = tx.Commit().Error
	if err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}
