package auditlogs

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"time"

	"github.com/italypaleale/francis/builtin/ratelimit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/iplocation"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

type service struct {
	db               *gorm.DB
	emailSender      NewLoginEmailSender
	ipLocator        iplocation.Resolver
	appConfigService appconfig.AppConfigResolver
	browserTokens    browserTokenService
	// unconfirmedLimiter limits the notifications to email addresses the users never confirmed
	unconfirmedLimiter *ratelimit.RateLimitService
	// stream is nil when the audit log stream is off
	stream *stream
}

func newService(db *gorm.DB, emailSender NewLoginEmailSender, ipLocator iplocation.Resolver, appConfigService appconfig.AppConfigResolver, browserTokens browserTokenService) *service {
	return &service{
		db:               db,
		emailSender:      emailSender,
		ipLocator:        ipLocator,
		appConfigService: appConfigService,
		browserTokens:    browserTokens,
	}
}

// Create records an action users take on their own account while they sign in or authorize an app, before they hold a credential the entry could name
func (s *service) Create(ctx context.Context, event Event, ipAddress, userAgent, userID string, data Data, tx *gorm.DB) (AuditLog, bool) {
	origin := Origin{Principal: authz.Principal{UserID: userID}, IPAddress: ipAddress, UserAgent: userAgent}
	return s.Record(ctx, event, origin, userID, data, tx)
}

func (s *service) insert(ctx context.Context, entry AuditLog, ipAddress string, tx *gorm.DB) (AuditLog, bool) {
	country, city, err := s.ipLocator.GetLocationByIP(ctx, ipAddress)
	if err != nil {
		// Log the error but don't interrupt the operation
		slog.WarnContext(ctx, "Failed to get IP location", slog.String("ip", ipAddress), slog.Any("error", err))
	}
	entry.Country = country
	entry.City = city

	// The INET column on Postgres rejects anything else, which a client can send in the header of a trusted platform to stay out of the log
	if net.ParseIP(ipAddress) != nil {
		entry.IpAddress = &ipAddress
	}

	// The user ID references a user, so empty columns store NULL instead of an empty string
	var omit []string
	for column, value := range map[string]string{"UserID": entry.UserID, "ActorType": string(entry.ActorType), "ActorID": entry.ActorID, "ActorName": entry.ActorName} {
		if value == "" {
			omit = append(omit, column)
		}
	}
	err = tx.WithContext(ctx).Omit(omit...).Create(&entry).Error
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create audit log", "error", err)
		return AuditLog{}, false
	}

	// The shipper waits a moment before it reads, which usually lets the caller's transaction commit first
	if s.stream != nil {
		s.stream.nudge()
	}

	return entry, true
}

// KeepUsername copies the username into the user's entries, so they still name the user once deleting the user sets their user ID to NULL
func (s *service) KeepUsername(ctx context.Context, userID, username string, tx *gorm.DB) error {
	var data clause.Expr
	switch dialect := tx.Name(); dialect {
	case "sqlite":
		// json_set returns TEXT, so cast it back to the BLOB the column stores
		data = gorm.Expr("CAST(json_set(data, '$.username', ?) AS BLOB)", username)
	case "postgres":
		data = gorm.Expr("data || jsonb_build_object('username', ?::text)", username)
	default:
		return fmt.Errorf("unsupported database dialect: %s", dialect)
	}

	return tx.WithContext(ctx).Model(&AuditLog{}).Where("user_id = ?", userID).UpdateColumn("data", data).Error
}

// DateRange bounds a list by creation time, from inclusive and to exclusive; a zero bound is open
type DateRange struct {
	From time.Time
	To   time.Time
}

func (r DateRange) apply(query *gorm.DB) *gorm.DB {
	if !r.From.IsZero() {
		query = query.Where("created_at >= ?", datatype.DateTime(r.From))
	}
	if !r.To.IsZero() {
		query = query.Where("created_at < ?", datatype.DateTime(r.To))
	}
	return query
}

// ListAuditLogsForUser retrieves the entries about the user, leaving out what they did to other users, clients and groups
func (s *service) ListAuditLogsForUser(ctx context.Context, userID string, dateRange DateRange, listRequestOptions utils.ListRequestOptions) ([]AuditLog, utils.PaginationResponse, error) {
	// The handler hides where other actors were and what they used, which sorting by those columns would still give away
	if column := listRequestOptions.Sort.Column; column != "createdAt" && column != "event" {
		listRequestOptions.Sort.Column = "createdAt"
	}

	var logs []AuditLog
	query := dateRange.apply(s.db.
		WithContext(ctx).
		Preload("User").
		Model(&AuditLog{}).
		Where("user_id = ?", userID))

	pagination, err := utils.PaginateFilterAndSort(listRequestOptions, query, &logs)
	return logs, pagination, err
}

func (s *service) DeviceStringFromUserAgent(userAgent string) string {
	ua := utils.ParseUserAgent(userAgent)
	// API clients such as curl or Terraform report no operating system
	if ua.OS == "" {
		return ua.Name
	}
	return ua.Name + " on " + ua.OS + " " + ua.OSVersion
}

func (s *service) ListAllAuditLogs(ctx context.Context, dateRange DateRange, listRequestOptions utils.ListRequestOptions) ([]AuditLog, utils.PaginationResponse, error) {
	var logs []AuditLog

	query := dateRange.apply(s.db.
		WithContext(ctx).
		Preload("User").
		Model(&AuditLog{}))

	// Filtering by a user also shows the actions they took
	if userIDs, ok := listRequestOptions.Filters["userID"]; ok && len(userIDs) > 0 {
		userID, _ := userIDs[0].(string)
		query = query.Where("(user_id = ? OR (actor_type = ? AND actor_id = ?))", userID, ActorUser, userID)
	}

	if clientName, ok := listRequestOptions.Filters["clientName"]; ok {
		dialect := s.db.Name()
		switch dialect {
		case "sqlite":
			query = query.Where("json_extract(data, '$.clientName') IN ?", clientName)
		case "postgres":
			query = query.Where("data->>'clientName' IN ?", clientName)
		default:
			return nil, utils.PaginationResponse{}, fmt.Errorf("unsupported database dialect: %s", dialect)
		}
	}

	// Every address without the internal label is external, whether or not it could be geolocated
	// Entries without an address, such as those of background jobs, belong to neither network
	internal := slices.Contains(listRequestOptions.Filters["location"], "internal")
	external := slices.Contains(listRequestOptions.Filters["location"], "external")
	switch {
	case internal && external:
		query = query.Where("ip_address IS NOT NULL")
	case internal:
		query = query.Where("country = ?", iplocation.InternalNetwork)
	case external:
		query = query.Where("ip_address IS NOT NULL AND country <> ?", iplocation.InternalNetwork)
	}

	pagination, err := utils.PaginateFilterAndSort(listRequestOptions, query, &logs)
	if err != nil {
		return nil, pagination, err
	}

	return logs, pagination, nil
}

func (s *service) ListUsernamesWithIds(ctx context.Context) (users map[string]string, err error) {
	// Look up one entry per user instead of joining every entry, as there are far fewer users
	var results []model.User
	err = s.db.
		WithContext(ctx).
		Select("id, username").
		Where("EXISTS (SELECT 1 FROM audit_logs WHERE audit_logs.user_id = users.id)").
		Find(&results).
		Error
	if err != nil {
		return nil, fmt.Errorf("failed to query user IDs: %w", err)
	}

	users = make(map[string]string, len(results))
	for _, result := range results {
		users[result.ID] = result.Username
	}

	return users, nil
}

func (s *service) ListClientNames(ctx context.Context) (clientNames []string, err error) {
	var clientName string
	switch dialect := s.db.Name(); dialect {
	case "sqlite":
		clientName = "json_extract(data, '$.clientName')"
	case "postgres":
		clientName = "data->>'clientName'"
	default:
		return nil, fmt.Errorf("unsupported database dialect: %s", dialect)
	}

	// Jump from each name to the next one in the index, because DISTINCT reads every entry
	// The list starts empty instead of nil, so the response is [] when there are no names
	clientNames = []string{}
	err = s.db.
		WithContext(ctx).
		Raw(`WITH RECURSIVE names(name) AS (
			SELECT MIN(` + clientName + `) FROM audit_logs
			UNION ALL
			SELECT (SELECT MIN(` + clientName + `) FROM audit_logs WHERE ` + clientName + ` > names.name) FROM names WHERE names.name IS NOT NULL
		) SELECT name FROM names WHERE name IS NOT NULL`).
		Scan(&clientNames).
		Error
	if err != nil {
		return nil, fmt.Errorf("failed to query client names: %w", err)
	}

	return clientNames, nil
}
