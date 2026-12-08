package auth

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
)

// Me is GET /api/v1/me.
type Me struct {
	UserID      string  `json:"user_id"`
	PhoneMasked *string `json:"phone_masked" nullable:"true" doc:"+91******3210; null agar token me phone nahi"`
	CanApply    bool    `json:"can_apply" doc:"Is user ke liye IPO apply chalu hai ya nahi"`
}

type meOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         apierr.Envelope[Me]
}

// RegisterMe mounts GET /me on a protected group. canApply nil = hamesha false.
func RegisterMe(g huma.API, canApply func(User) bool) {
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
		me := Me{UserID: u.ID, CanApply: canApply != nil && canApply(u)}
		if u.Phone != "" {
			m := MaskPhone(u.Phone)
			me.PhoneMasked = &m
		}
		return &meOutput{CacheControl: "private, no-store", Body: apierr.Envelope[Me]{Data: me}}, nil
	})
}
