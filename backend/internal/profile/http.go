package profile

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	pauth "cybercompass/internal/platform/auth"
	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
	"cybercompass/internal/profile/apigen"
)

// Handler implements the generated contract (openapi.yaml).
type Handler struct {
	svc *Service
	cfg config.Session
}

var _ apigen.StrictServerInterface = (*Handler)(nil)

func me(ctx context.Context) (uint64, error) {
	p, ok := pauth.From(ctx)
	if !ok {
		return 0, httpx.ErrUnauthorized
	}
	return p.UserID, nil
}

func (h *Handler) envelope(ctx context.Context, id uint64) (apicommon.UserEnvelope, error) {
	u, err := h.svc.View(ctx, id)
	return apicommon.UserEnvelope{Data: u}, err
}

func (h *Handler) UpdateProfile(ctx context.Context, req apigen.UpdateProfileRequestObject) (apigen.UpdateProfileResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := ProfileInput{Name: b.Name}
	if v, err := b.Phone.Get(); err == nil {
		in.Phone = &v
	}
	if v, err := b.DateOfBirth.Get(); err == nil {
		t := v.Time
		in.DateOfBirth = &t
	}
	if v, err := b.EducationLevel.Get(); err == nil {
		s := string(v)
		in.EducationLevel = &s
	}
	if err := h.svc.UpdateProfile(ctx, id, in); err != nil {
		return nil, err
	}
	env, err := h.envelope(ctx, id)
	return apigen.UpdateProfile200JSONResponse(env), err
}

func (h *Handler) UploadAvatar(ctx context.Context, req apigen.UploadAvatarRequestObject) (apigen.UploadAvatarResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	var data []byte
	for {
		part, err := req.Body.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, httpx.NewProblem(http.StatusBadRequest)
		}
		if part.FormName() != "avatar" {
			continue
		}
		// One byte past the limit is enough to know the file is too big.
		if data, err = io.ReadAll(io.LimitReader(part, AvatarMaxBytes+1)); err != nil {
			return nil, httpx.NewProblem(http.StatusBadRequest)
		}
		break
	}
	if data == nil {
		return nil, httpx.Validation(issue("avatar", "required", nil))
	}
	if err := h.svc.SetAvatar(ctx, id, data); err != nil {
		return nil, err
	}
	env, err := h.envelope(ctx, id)
	return apigen.UploadAvatar200JSONResponse(env), err
}

func (h *Handler) RemoveAvatar(ctx context.Context, _ apigen.RemoveAvatarRequestObject) (apigen.RemoveAvatarResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.RemoveAvatar(ctx, id); err != nil {
		return nil, err
	}
	env, err := h.envelope(ctx, id)
	return apigen.RemoveAvatar200JSONResponse(env), err
}

func (h *Handler) UpdatePreferences(ctx context.Context, req apigen.UpdatePreferencesRequestObject) (apigen.UpdatePreferencesResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := PreferencesInput{Timezone: b.Timezone, CompassEnabled: b.CompassEnabled, SyncOutlineFolding: b.SyncOutlineFolding}
	if b.Locale != nil {
		s := string(*b.Locale)
		in.Locale = &s
	}
	if b.Theme != nil {
		s := string(*b.Theme)
		in.Theme = &s
	}
	if b.Shortcuts != nil {
		in.Shortcuts = *b.Shortcuts
	}
	if err := h.svc.UpdatePreferences(ctx, id, in); err != nil {
		return nil, err
	}
	env, err := h.envelope(ctx, id)
	return apigen.UpdatePreferences200JSONResponse(env), err
}

func (h *Handler) UpdateLearningGoal(ctx context.Context, req apigen.UpdateLearningGoalRequestObject) (apigen.UpdateLearningGoalResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := GoalInput{}
	if b.Career.IsSpecified() {
		in.Career.Set = true
		if v, err := b.Career.Get(); err == nil {
			in.Career.Value = &v
		}
	}
	if b.SelfLevel.IsSpecified() {
		in.SelfLevel.Set = true
		if v, err := b.SelfLevel.Get(); err == nil {
			s := string(v)
			in.SelfLevel.Value = &s
		}
	}
	if b.WeeklyMinutes.IsSpecified() {
		in.WeeklyMinutes.Set = true
		if v, err := b.WeeklyMinutes.Get(); err == nil {
			in.WeeklyMinutes.Value = &v
		}
	}
	if b.Domains != nil {
		in.Domains = *b.Domains
		if in.Domains == nil {
			in.Domains = []string{}
		}
	}
	if err := h.svc.UpdateLearningGoal(ctx, id, in); err != nil {
		return nil, err
	}
	env, err := h.envelope(ctx, id)
	return apigen.UpdateLearningGoal200JSONResponse(env), err
}

func (h *Handler) UpdatePassword(ctx context.Context, req apigen.UpdatePasswordRequestObject) (apigen.UpdatePasswordResponseObject, error) {
	id, err := me(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	if err := h.svc.ChangePassword(ctx, id, b.CurrentPassword, b.Password, b.PasswordConfirmation); err != nil {
		return nil, err
	}
	// Every session of the user ended, this one too: the cookie goes with it.
	return apigen.UpdatePassword204Response{Headers: apigen.UpdatePassword204ResponseHeaders{SetCookie: new(pauth.ClearCookieHeader(h.cfg))}}, nil
}

// Mount adds the module's routes to r.
func Mount(r chi.Router, svc *Service, cfg config.Session) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc, cfg: cfg}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
