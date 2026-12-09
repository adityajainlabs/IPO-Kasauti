package auth

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
)

// Me is GET /api/v1/me.
type Me struct {
	UserID      string `json:"user_id"`
	EmailMasked string `json:"email_masked" doc:"a***@gmail.com (poora email kabhi nahi)"`
	CanApply    bool   `json:"can_apply" doc:"Is user ke liye IPO apply chalu hai ya nahi"`
	IsAdmin     bool   `json:"is_admin" doc:"ADMIN_EMAILS me hai (admin screen dikhane ke liye; asli rok /admin par)"`
}

type meOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[Me]
}

// RegisterMe mounts GET /me on a protected group. canApply / isAdmin nil = hamesha false.
func RegisterMe(g huma.API, canApply func(User) bool, isAdmin func(email string) bool) {
	huma.Register(g, huma.Operation{
		OperationID: "get-me",
		Method:      http.MethodGet,
		Path:        "/me",
		Summary:     "Signed-in user",
		Tags:        []string{"account"},
	}, func(ctx context.Context, _ *struct{}) (*meOutput, error) {
		u, ok := FromContext(ctx)
		if !ok {
			return nil, unauthorized()
		}
		me := Me{UserID: u.ID, EmailMasked: MaskEmail(u.Email), CanApply: canApply != nil && canApply(u),
			IsAdmin: isAdmin != nil && isAdmin(u.Email)}
		return &meOutput{CacheControl: "private, no-store", Body: apierr.Envelope[Me]{Data: me}}, nil
	})
}
