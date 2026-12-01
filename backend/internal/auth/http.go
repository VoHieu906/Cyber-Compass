package auth

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml

import (
	"context"

	"github.com/go-chi/chi/v5"

	"cybercompass/internal/auth/apigen"
	pauth "cybercompass/internal/platform/auth"
	"cybercompass/internal/platform/config"
	"cybercompass/internal/platform/httpx"
	"cybercompass/internal/platform/httpx/apicommon"
	"cybercompass/internal/platform/httpx/middleware"
	"cybercompass/internal/platform/i18n"
)

// Handler implements the generated contract (openapi.yaml).
type Handler struct {
	svc *Service
	cfg config.Session
}

var _ apigen.StrictServerInterface = (*Handler)(nil)

func clientOf(ctx context.Context) (Client, string) {
	r := httpx.RequestFrom(ctx)
	if r == nil {
		return Client{}, i18n.Supported[0]
	}
	return Client{IP: middleware.ClientIP(r), UserAgent: r.UserAgent()}, i18n.FromAcceptLanguage(r.Header.Get("Accept-Language"))
}

func (h *Handler) Register(ctx context.Context, req apigen.RegisterRequestObject) (apigen.RegisterResponseObject, error) {
	c, locale := clientOf(ctx)
	b := req.Body
	sess, err := h.svc.Register(ctx, Registration{
		Name: b.Name, Email: b.Email, Password: b.Password, Confirmation: b.PasswordConfirmation, Locale: locale, Client: c,
	})
	if err != nil {
		return nil, err
	}
	user, err := h.svc.profiles.View(ctx, sess.UserID)
	if err != nil {
		return nil, err
	}
	return apigen.Register201JSONResponse{
		Body:    apicommon.UserEnvelope{Data: user},
		Headers: apigen.Register201ResponseHeaders{SetCookie: new(pauth.CookieHeader(h.cfg, sess.Token, sess.Remember, sess.Expires))},
	}, nil
}

func (h *Handler) Login(ctx context.Context, req apigen.LoginRequestObject) (apigen.LoginResponseObject, error) {
	c, _ := clientOf(ctx)
	b := req.Body
	remember := b.Remember != nil && *b.Remember
	sess, err := h.svc.Login(ctx, b.Email, b.Password, remember, c)
	if err != nil {
		return nil, err
	}
	user, err := h.svc.profiles.View(ctx, sess.UserID)
	if err != nil {
		return nil, err
	}
	return apigen.Login200JSONResponse{
		Body:    apicommon.UserEnvelope{Data: user},
		Headers: apigen.Login200ResponseHeaders{SetCookie: new(pauth.CookieHeader(h.cfg, sess.Token, sess.Remember, sess.Expires))},
	}, nil
}

func (h *Handler) Logout(ctx context.Context, _ apigen.LogoutRequestObject) (apigen.LogoutResponseObject, error) {
	if p, ok := pauth.From(ctx); ok {
		if err := h.svc.Logout(ctx, p.SessionID); err != nil {
			return nil, err
		}
	}
	return apigen.Logout204Response{Headers: apigen.Logout204ResponseHeaders{SetCookie: new(pauth.ClearCookieHeader(h.cfg))}}, nil
}

func (h *Handler) ForgotPassword(ctx context.Context, req apigen.ForgotPasswordRequestObject) (apigen.ForgotPasswordResponseObject, error) {
	if err := h.svc.RequestReset(ctx, req.Body.Email); err != nil {
		return nil, err
	}
	return apigen.ForgotPassword202JSONResponse{Data: struct {
		Message string `json:"message"`
	}{Message: "If an account exists for that email, a reset link is on its way."}}, nil
}

func (h *Handler) ResetPassword(ctx context.Context, req apigen.ResetPasswordRequestObject) (apigen.ResetPasswordResponseObject, error) {
	b := req.Body
	if err := h.svc.ResetPassword(ctx, b.Token, b.Email, b.Password, b.PasswordConfirmation); err != nil {
		return nil, err
	}
	return apigen.ResetPassword200JSONResponse{Data: struct {
		Message string `json:"message"`
	}{Message: "Your password has been reset."}}, nil
}

func (h *Handler) GetMe(ctx context.Context, _ apigen.GetMeRequestObject) (apigen.GetMeResponseObject, error) {
	p, ok := pauth.From(ctx)
	if !ok {
		return nil, httpx.ErrUnauthorized
	}
	user, err := h.svc.profiles.View(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	return apigen.GetMe200JSONResponse{Data: user}, nil
}

// Mount adds the module's routes to r. The principal comes from platform/auth's middleware, the
// access rules from the contract's `security` (platform/auth.Gate).
func Mount(r chi.Router, svc *Service, cfg config.Session) {
	strict := apigen.NewStrictHandlerWithOptions(&Handler{svc: svc, cfg: cfg}, nil, apigen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpx.WriteBadRequest,
		ResponseErrorHandlerFunc: httpx.WriteError,
	})
	apigen.HandlerWithOptions(strict, apigen.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.WriteBadRequest})
}
