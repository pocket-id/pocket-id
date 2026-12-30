package appassets

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-fuego/fuego/option"
	"github.com/go-fuego/fuego/param"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/openapi"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
)

// imageTypes are the types of every image that utils.GetImageMimeType accepts, which the logo, background and default profile picture can have
var imageTypes = []string{"image/png", "image/jpeg", "image/svg+xml", "image/x-icon", "image/gif", "image/webp", "image/avif", "image/heic"}

// Module serves the logo, background, favicon, square logo, title font and default profile picture admins can replace
type Module struct {
	service *Service
	handler *handler
}

// New copies the bundled assets into the file storage where no custom ones exist, so it must run before the module serves anything
// The HTTP client downloads images from URLs, so it must guard against requests to internal hosts
func New(ctx context.Context, db *gorm.DB, fileStorage storage.FileStorage, httpClient *http.Client) (*Module, error) {
	err := Init(ctx, db, fileStorage)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize application assets: %w", err)
	}

	files, err := loadEnvFiles()
	if err != nil {
		return nil, fmt.Errorf("failed to load the application assets set in the environment: %w", err)
	}

	service := &Service{db: db, storage: fileStorage, httpClient: httpClient, envFiles: files}
	return &Module{
		service: service,
		handler: &handler{service: service},
	}, nil
}

// RegisterRoutes mounts the application asset endpoints, where uploads pass through uploadLimit
func (m *Module) RegisterRoutes(r *authz.Router, uploadLimit gin.HandlerFunc) {
	// Every asset GET falls back to the bundled default unless asked not to
	fallback := option.QueryBool("default", "Return the bundled default if no custom one is set", param.Default(true))

	r.GET("/application-assets/logo", authz.Public, httpserver.Handle(m.handler.getLogoHandler),
		option.Summary("Get logo image"),
		option.Description("Get the logo image for the application"),
		option.Tags("Application Assets"),
		option.QueryBool("light", "Light mode logo (true) or dark mode logo (false)", param.Default(true)),
		fallback,
		openapi.File("Logo image", imageTypes...),
	)
	r.GET("/application-assets/email", authz.Public, httpserver.Handle(m.handler.getEmailLogoHandler),
		option.Summary("Get email logo image"),
		option.Description("Get the email logo image for use in emails"),
		option.Tags("Application Assets"),
		fallback,
		openapi.File("Email logo image", "image/png", "image/jpeg"),
	)
	r.GET("/application-assets/background", authz.Public, httpserver.Handle(m.handler.getBackgroundImageHandler),
		option.Summary("Get background image"),
		option.Description("Get the background image for the application"),
		option.Tags("Application Assets"),
		fallback,
		openapi.File("Background image", imageTypes...),
	)
	r.GET("/application-assets/favicon", authz.Public, httpserver.Handle(m.handler.getFaviconHandler),
		option.Summary("Get favicon"),
		option.Description("Get the favicon for the application"),
		option.Tags("Application Assets"),
		fallback,
		openapi.File("Favicon image", "image/svg+xml", "image/png", "image/x-icon"),
	)
	r.GET("/application-assets/square-logo", authz.Public, httpserver.Handle(m.handler.getSquareLogoHandler),
		option.Summary("Get square logo"),
		option.Description("Get the icon shown on home screens and in link previews"),
		option.Tags("Application Assets"),
		fallback,
		openapi.File("Square logo", "image/png"),
	)
	r.GET("/application-assets/font", authz.Public, httpserver.Handle(m.handler.getFontHandler),
		option.Summary("Get title font"),
		option.Description("Get the custom font of page and dialog titles"),
		option.Tags("Application Assets"),
		fallback,
		openapi.File("Font file", "font/woff2", "font/woff", "font/ttf", "font/otf"),
	)

	// Everything below changes the assets or reads the one only the admin UI shows
	admin := r.Group("/admin")
	admin.GET("/application-assets/default-profile-picture", authz.ConfigRead, httpserver.Handle(m.handler.getDefaultProfilePicture),
		option.Summary("Get default profile picture image"),
		option.Description("Get the default profile picture image for the application"),
		option.Tags("Application Assets"),
		fallback,
		openapi.File("Default profile picture image", imageTypes...),
	)

	uploads := admin.Upload(uploadLimit)
	uploads.PUT("/application-assets/logo", authz.ConfigWrite, httpserver.NoContent(m.handler.updateLogoHandler),
		option.Summary("Update logo"),
		option.Description("Update the application logo"),
		option.Tags("Application Assets"),
		option.QueryBool("light", "Light mode logo (true) or dark mode logo (false)", param.Default(true)),
		openapi.UploadOrURL("Logo image file"),
	)
	uploads.PUT("/application-assets/email", authz.ConfigWrite, httpserver.NoContent(m.handler.updateEmailLogoHandler),
		option.Summary("Update email logo"),
		option.Description("Update the email logo for use in emails"),
		option.Tags("Application Assets"),
		openapi.UploadOrURL("Email logo image file"),
	)
	uploads.PUT("/application-assets/background", authz.ConfigWrite, httpserver.NoContent(m.handler.updateBackgroundImageHandler),
		option.Summary("Update background image"),
		option.Description("Update the application background image"),
		option.Tags("Application Assets"),
		openapi.UploadOrURL("Background image file"),
	)
	uploads.PUT("/application-assets/favicon", authz.ConfigWrite, httpserver.NoContent(m.handler.updateFaviconHandler),
		option.Summary("Update favicon"),
		option.Description("Update the application favicon"),
		option.Tags("Application Assets"),
		openapi.UploadOrURL("Favicon file (.svg/.png/.ico)"),
	)
	uploads.PUT("/application-assets/square-logo", authz.ConfigWrite, httpserver.NoContent(m.handler.updateSquareLogoHandler),
		option.Summary("Update square logo"),
		option.Description("Update the icon shown on home screens and in link previews"),
		option.Tags("Application Assets"),
		openapi.UploadOrURL("Square logo file (.png)"),
	)
	uploads.PUT("/application-assets/default-profile-picture", authz.ConfigWrite, httpserver.NoContent(m.handler.updateDefaultProfilePicture),
		option.Summary("Update default profile picture image"),
		option.Description("Update the default profile picture image"),
		option.Tags("Application Assets"),
		openapi.UploadOrURL("Profile picture image file"),
	)
	uploads.PUT("/application-assets/font", authz.ConfigWrite, httpserver.NoContent(m.handler.updateFontHandler),
		option.Summary("Update title font"),
		option.Description("Update the custom font of page and dialog titles"),
		option.Tags("Application Assets"),
		openapi.Upload("Font file (.woff2/.woff/.ttf/.otf)"),
	)

	admin.DELETE("/application-assets/logo", authz.ConfigWrite, httpserver.NoContent(m.handler.deleteLogoHandler),
		option.Summary("Delete logo image"),
		option.Description("Delete the custom application logo and restore the default logo"),
		option.Tags("Application Assets"),
		option.QueryBool("light", "Light mode logo (true) or dark mode logo (false)", param.Default(true)),
	)
	admin.DELETE("/application-assets/background", authz.ConfigWrite, httpserver.NoContent(m.handler.deleteBackgroundImageHandler),
		option.Summary("Delete background image"),
		option.Description("Delete the application background image"),
		option.Tags("Application Assets"),
	)
	admin.DELETE("/application-assets/default-profile-picture", authz.ConfigWrite, httpserver.NoContent(m.handler.deleteDefaultProfilePicture),
		option.Summary("Delete default profile picture image"),
		option.Description("Delete the default profile picture image"),
		option.Tags("Application Assets"),
	)
	admin.DELETE("/application-assets/font", authz.ConfigWrite, httpserver.NoContent(m.handler.deleteFontHandler),
		option.Summary("Delete title font"),
		option.Description("Delete the custom font of page and dialog titles"),
		option.Tags("Application Assets"),
	)
}

// GetAsset returns an uploaded asset without falling back to the bundled default
func (m *Module) GetAsset(ctx context.Context, name string) (io.ReadCloser, int64, string, error) {
	return m.service.GetAsset(ctx, name)
}
