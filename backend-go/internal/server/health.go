package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/adityajainlabs/ipo-kasauti/backend-go/internal/apierr"
)

// Unversioned operational endpoints for load balancers and orchestrators.

type LivenessData struct {
	Status string `json:"status" enum:"ok"`
}

type ReadinessData struct {
	Status string            `json:"status" enum:"ready"`
	Checks map[string]string `json:"checks"`
}

type livenessOutput struct {
	Body apierr.Envelope[LivenessData]
}

type readinessOutput struct {
	Body apierr.Envelope[ReadinessData]
}

func registerHealth(api huma.API, a *App) {
	huma.Register(api, huma.Operation{
		OperationID: "liveness",
		Method:      http.MethodGet,
		Path:        "/health",
		Summary:     "Liveness",
		Description: "The process is up. Never touches the database.",
		Tags:        []string{"health"},
	}, func(ctx context.Context, _ *struct{}) (*livenessOutput, error) {
		return &livenessOutput{Body: apierr.Envelope[LivenessData]{Data: LivenessData{Status: "ok"}}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "readiness",
		Method:      http.MethodGet,
		Path:        "/health/ready",
		Summary:     "Readiness",
		Description: "Ready to serve traffic: the database is configured and answers SELECT 1.",
		Tags:        []string{"health"},
		Errors:      []int{http.StatusServiceUnavailable},
	}, func(ctx context.Context, _ *struct{}) (*readinessOutput, error) {
		if a.Ready == nil {
			return nil, notReady(apierr.DatabaseNotConfigured().Code())
		}
		if err := a.Ready.Check(ctx); err != nil {
			code := apierr.DatabaseUnavailable().Code()
			var e *apierr.Error
			if errors.As(err, &e) {
				code = e.Code()
			}
			return nil, notReady(code)
		}
		return &readinessOutput{Body: apierr.Envelope[ReadinessData]{
			Data: ReadinessData{Status: "ready", Checks: map[string]string{"database": "ok"}},
		}}, nil
	})
}

func notReady(databaseCode string) error {
	return apierr.ServiceUnavailable("Not ready.", map[string]any{"checks": map[string]string{"database": databaseCode}})
}
