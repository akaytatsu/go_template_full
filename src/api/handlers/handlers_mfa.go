package handlers

import (
	"app/api/middleware"
	"app/entity"
	"app/web"
	"encoding/json"
	"errors"
	"image/png"
	"log"
	"net/http"
	"strconv"
	"strings"

	usecase_mfa "app/usecase/mfa"

	"github.com/gin-gonic/gin"
)

// MFAHandlers renderiza o cadastro e a verificação do segundo fator, além dos
// endpoints WebAuthn.
type MFAHandlers struct {
	Usecase  usecase_mfa.IUsecaseMFA
	Renderer *web.Renderer
}

func NewMFAHandlers(usecase usecase_mfa.IUsecaseMFA, renderer *web.Renderer) *MFAHandlers {
	return &MFAHandlers{Usecase: usecase, Renderer: renderer}
}

// SetupPage lista os métodos disponíveis e permite cadastrar o segundo fator.
func (h *MFAHandlers) SetupPage(c *gin.Context) {
	flow, status, ok := h.flowAndStatus(c)
	if !ok {
		return
	}

	if target, allowed := setupTarget(flow, status); !allowed {
		c.Redirect(http.StatusSeeOther, target)
		return
	}

	h.renderMFAPage(c, http.StatusOK, "mfa_setup", flow, status, "", "")
}

// TOTPSetupPage gera (ou regenera) o segredo pendente e mostra o QR.
func (h *MFAHandlers) TOTPSetupPage(c *gin.Context) {
	flow, status, ok := h.flowAndStatus(c)
	if !ok {
		return
	}

	if target, allowed := setupTarget(flow, status); !allowed {
		c.Redirect(http.StatusSeeOther, target)
		return
	}

	if status.TOTPConfirmed {
		c.Redirect(http.StatusSeeOther, "/mfa/setup")
		return
	}

	h.renderTOTPPage(c, http.StatusOK, flow, "")
}

// TOTPQR devolve o PNG do QR code do segredo pendente.
func (h *MFAHandlers) TOTPQR(c *gin.Context) {
	flow, status, ok := h.flowAndStatus(c)
	if !ok {
		return
	}

	if status.TOTPConfirmed {
		h.Renderer.RenderError(c.Writer, http.StatusNotFound)
		return
	}

	img, err := h.Usecase.GetTOTPQR(flow.User.ID)
	if err != nil {
		if errors.Is(err, entity.ErrTOTPNotConfigured) || errors.Is(err, usecase_mfa.ErrMFAUnavailable) {
			h.Renderer.RenderError(c.Writer, http.StatusNotFound)
			return
		}

		log.Printf("erro ao gerar o QR TOTP: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	c.Header("Content-Type", "image/png")
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)

	if err := png.Encode(c.Writer, img); err != nil {
		log.Printf("erro ao escrever o QR TOTP: %v", err)
	}
}

// TOTPConfirm valida o código e conclui o cadastro do aplicativo autenticador.
func (h *MFAHandlers) TOTPConfirm(c *gin.Context) {
	flow, status, ok := h.flowAndStatus(c)
	if !ok {
		return
	}

	if target, allowed := setupTarget(flow, status); !allowed {
		c.Redirect(http.StatusSeeOther, target)
		return
	}

	if status.TOTPConfirmed {
		c.Redirect(http.StatusSeeOther, "/mfa/setup")
		return
	}

	code := strings.TrimSpace(c.PostForm("code"))
	if err := h.Usecase.ConfirmTOTP(flow.User.ID, code); err != nil {
		if errors.Is(err, entity.ErrInvalidTOTP) || errors.Is(err, entity.ErrTOTPNotConfigured) {
			// Regenerar mantém a tela utilizável; o segredo pendente anterior
			// permanece apenas até o novo QR ser exibido.
			h.renderTOTPPage(c, http.StatusBadRequest, flow, "Código inválido. Confira o aplicativo e tente novamente.")
			return
		}

		if errors.Is(err, usecase_mfa.ErrMFAUnavailable) {
			log.Printf("MFA indisponível ao confirmar TOTP (user_id=%d)", flow.User.ID)
			h.renderTOTPPage(c, http.StatusServiceUnavailable, flow, "MFA indisponível; contate o administrador.")
			return
		}

		log.Printf("erro ao confirmar TOTP: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	h.completeFactor(c, flow, "Aplicativo autenticador ativado.")
}

// VerifyPage oferece TOTP e WebAuthn quando ambos existirem.
func (h *MFAHandlers) VerifyPage(c *gin.Context) {
	flow, status, ok := h.flowAndStatus(c)
	if !ok {
		return
	}

	if flow.FromSession && flow.User.MFAVerified {
		c.Redirect(http.StatusSeeOther, "/dashboard")
		return
	}

	if !status.Confirmed() {
		c.Redirect(http.StatusSeeOther, "/mfa/setup")
		return
	}

	h.renderMFAPage(c, http.StatusOK, "mfa_verify", flow, status, "", "")
}

// VerifyTOTP valida o segundo fator por aplicativo autenticador.
func (h *MFAHandlers) VerifyTOTP(c *gin.Context) {
	flow, status, ok := h.flowAndStatus(c)
	if !ok {
		return
	}

	if flow.FromSession && flow.User.MFAVerified {
		c.Redirect(http.StatusSeeOther, "/dashboard")
		return
	}

	if !status.Confirmed() {
		c.Redirect(http.StatusSeeOther, "/mfa/setup")
		return
	}

	code := strings.TrimSpace(c.PostForm("code"))
	if err := h.Usecase.VerifyTOTP(flow.User.ID, code); err != nil {
		if errors.Is(err, entity.ErrInvalidTOTP) || errors.Is(err, entity.ErrTOTPNotConfigured) {
			h.renderMFAPage(c, http.StatusUnauthorized, "mfa_verify", flow, status, "Código inválido. Tente novamente.", "")
			return
		}

		if errors.Is(err, usecase_mfa.ErrMFAUnavailable) {
			log.Printf("MFA indisponível ao verificar TOTP (user_id=%d)", flow.User.ID)
			h.renderMFAPage(c, http.StatusServiceUnavailable, "mfa_verify", flow, status, "MFA indisponível; contate o administrador.", "")
			return
		}

		log.Printf("erro ao verificar TOTP: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	h.issueAndRedirect(c, flow, "/dashboard")
}

// WebAuthnLoginBegin inicia o login sem senha (passkey descobrível).
func (h *MFAHandlers) WebAuthnLoginBegin(c *gin.Context) {
	assertion, session, err := h.Usecase.BeginDiscoverableLogin()
	if err != nil {
		log.Printf("erro ao iniciar WebAuthn descobrível: %v", err)
		writeJSONError(c, http.StatusInternalServerError, "Não foi possível iniciar o WebAuthn.")

		return
	}

	if err := web.SetWASessionCookie(c.Writer, web.WASession{
		Data:    *session,
		Flow:    "login",
		Expires: session.Expires,
	}); err != nil {
		log.Printf("erro ao gravar a sessão WebAuthn: %v", err)
		writeJSONError(c, http.StatusInternalServerError, "Não foi possível iniciar o WebAuthn.")

		return
	}

	writeJSON(c, http.StatusOK, assertion)
}

// WebAuthnLoginFinish conclui o login sem senha.
func (h *MFAHandlers) WebAuthnLoginFinish(c *gin.Context) {
	session, ok := h.webAuthnSession(c, "login")
	if !ok {
		return
	}

	user, _, err := h.Usecase.FinishDiscoverableLogin(session.Data, c.Request)
	if err != nil {
		log.Printf("falha no WebAuthn descobrível: %v", err)
		writeJSONError(c, http.StatusUnauthorized, "Não foi possível validar a chave.")

		return
	}

	if err := h.issueSession(c, user); err != nil {
		log.Printf("erro ao emitir a sessão pós-WebAuthn: %v", err)
		writeJSONError(c, http.StatusInternalServerError, "Não foi possível concluir o login.")

		return
	}

	writeJSON(c, http.StatusOK, gin.H{"redirect": web.SafeNext(c.Query("next"), "/dashboard")})
}

// WebAuthnVerifyBegin inicia o WebAuthn como segundo fator.
func (h *MFAHandlers) WebAuthnVerifyBegin(c *gin.Context) {
	flow, status, ok := h.flowAndStatusJSON(c)
	if !ok {
		return
	}

	if flow.FromSession && flow.User.MFAVerified {
		writeJSONError(c, http.StatusConflict, "Sessão já verificada.")
		return
	}

	if status.WebAuthnCount == 0 {
		writeJSONError(c, http.StatusBadRequest, "Nenhuma chave WebAuthn cadastrada.")
		return
	}

	assertion, session, err := h.Usecase.BeginLogin(&flow.User)
	if err != nil {
		log.Printf("erro ao iniciar WebAuthn de verificação: %v", err)
		writeJSONError(c, http.StatusBadRequest, "Não foi possível iniciar a verificação.")

		return
	}

	if err := web.SetWASessionCookie(c.Writer, web.WASession{
		Data:    *session,
		Flow:    "verify",
		UserID:  flow.User.ID,
		Epoch:   flow.User.MFAEpoch,
		Expires: session.Expires,
	}); err != nil {
		log.Printf("erro ao gravar a sessão WebAuthn: %v", err)
		writeJSONError(c, http.StatusInternalServerError, "Não foi possível iniciar a verificação.")

		return
	}

	writeJSON(c, http.StatusOK, assertion)
}

// WebAuthnVerifyFinish conclui o WebAuthn como segundo fator.
func (h *MFAHandlers) WebAuthnVerifyFinish(c *gin.Context) {
	flow, _, ok := h.flowAndStatusJSON(c)
	if !ok {
		return
	}

	if flow.FromSession && flow.User.MFAVerified {
		writeJSONError(c, http.StatusConflict, "Sessão já verificada.")
		return
	}

	session, ok := h.webAuthnSessionFor(c, "verify", flow)
	if !ok {
		return
	}

	if _, err := h.Usecase.FinishLogin(&flow.User, session.Data, c.Request); err != nil {
		log.Printf("falha no WebAuthn de verificação: %v", err)
		writeJSONError(c, http.StatusUnauthorized, "Não foi possível validar a chave.")

		return
	}

	if err := h.issueSession(c, &flow.User); err != nil {
		log.Printf("erro ao emitir a sessão pós-WebAuthn: %v", err)
		writeJSONError(c, http.StatusInternalServerError, "Não foi possível concluir o login.")

		return
	}

	next := flow.Next
	if next == "" {
		next = "/dashboard"
	}

	writeJSON(c, http.StatusOK, gin.H{"redirect": web.SafeNext(next, "/dashboard")})
}

// WebAuthnRegisterBegin inicia o cadastro de uma chave WebAuthn.
func (h *MFAHandlers) WebAuthnRegisterBegin(c *gin.Context) {
	flow, status, ok := h.flowAndStatusJSON(c)
	if !ok {
		return
	}

	if _, allowed := setupTarget(flow, status); !allowed {
		writeJSONError(c, http.StatusForbidden, "Conclua a verificação de MFA antes de cadastrar outra chave.")
		return
	}

	creation, session, err := h.Usecase.BeginRegistration(&flow.User)
	if err != nil {
		log.Printf("erro ao iniciar registro WebAuthn: %v", err)
		writeJSONError(c, http.StatusBadRequest, "Não foi possível iniciar o cadastro.")

		return
	}

	if err := web.SetWASessionCookie(c.Writer, web.WASession{
		Data:    *session,
		Flow:    "register",
		UserID:  flow.User.ID,
		Epoch:   flow.User.MFAEpoch,
		Expires: session.Expires,
	}); err != nil {
		log.Printf("erro ao gravar a sessão WebAuthn: %v", err)
		writeJSONError(c, http.StatusInternalServerError, "Não foi possível iniciar o cadastro.")

		return
	}

	writeJSON(c, http.StatusOK, creation)
}

// WebAuthnRegisterFinish conclui o cadastro e, no fluxo pendente, emite a
// sessão verificada.
func (h *MFAHandlers) WebAuthnRegisterFinish(c *gin.Context) {
	flow, status, ok := h.flowAndStatusJSON(c)
	if !ok {
		return
	}

	if _, allowed := setupTarget(flow, status); !allowed {
		writeJSONError(c, http.StatusForbidden, "Conclua a verificação de MFA antes de cadastrar outra chave.")
		return
	}

	session, ok := h.webAuthnSessionFor(c, "register", flow)
	if !ok {
		return
	}

	if _, err := h.Usecase.FinishRegistration(&flow.User, session.Data, c.Request); err != nil {
		if errors.Is(err, entity.ErrCredentialExists) {
			writeJSONError(c, http.StatusConflict, "Esta chave já está cadastrada.")
			return
		}

		log.Printf("falha no registro WebAuthn: %v", err)
		writeJSONError(c, http.StatusBadRequest, "Não foi possível cadastrar a chave.")

		return
	}

	if flow.FromSession && flow.User.MFAVerified {
		web.SetFlashCookie(c.Writer, web.Flash{Kind: "success", Message: "WebAuthn ativado."})
		writeJSON(c, http.StatusOK, gin.H{"redirect": "/mfa/setup"})

		return
	}

	if err := h.issueSession(c, &flow.User); err != nil {
		log.Printf("erro ao emitir a sessão pós-cadastro WebAuthn: %v", err)
		writeJSONError(c, http.StatusInternalServerError, "Não foi possível concluir o cadastro.")

		return
	}

	next := flow.Next
	if next == "" {
		next = "/dashboard"
	}

	writeJSON(c, http.StatusOK, gin.H{"redirect": web.SafeNext(next, "/dashboard")})
}

// flowAndStatus resolve o estágio e o status; em erro já escreve a resposta.
func (h *MFAHandlers) flowAndStatus(c *gin.Context) (middleware.MFAFlow, entity.MFAStatus, bool) {
	flow, ok := middleware.CurrentMFAFlow(c)
	if !ok {
		c.Redirect(http.StatusSeeOther, "/login")
		return flow, entity.MFAStatus{}, false
	}

	status, err := h.Usecase.MFAStatus(flow.User.ID)
	if err != nil {
		log.Printf("erro ao consultar o status de MFA: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return flow, entity.MFAStatus{}, false
	}

	return flow, status, true
}

func (h *MFAHandlers) flowAndStatusJSON(c *gin.Context) (middleware.MFAFlow, entity.MFAStatus, bool) {
	flow, ok := middleware.CurrentMFAFlow(c)
	if !ok {
		writeJSONError(c, http.StatusUnauthorized, "Sessão expirada.")
		return flow, entity.MFAStatus{}, false
	}

	status, err := h.Usecase.MFAStatus(flow.User.ID)
	if err != nil {
		log.Printf("erro ao consultar o status de MFA: %v", err)
		writeJSONError(c, http.StatusInternalServerError, "Erro interno.")

		return flow, entity.MFAStatus{}, false
	}

	return flow, status, true
}

// setupTarget centraliza o gating: no fluxo pendente (ou numa sessão ainda não
// verificada) quem já tem fator precisa verificar antes de cadastrar outro.
func setupTarget(flow middleware.MFAFlow, status entity.MFAStatus) (string, bool) {
	if !status.Confirmed() {
		return "", true
	}

	if !flow.FromSession || !flow.User.MFAVerified {
		return "/mfa/verify", false
	}

	return "", true
}

// renderMFAPage monta o PageData comum às telas de MFA.
func (h *MFAHandlers) renderMFAPage(
	c *gin.Context,
	status int,
	page string,
	flow middleware.MFAFlow,
	mfaStatus entity.MFAStatus,
	errorMessage string,
	secret string,
) {
	view := web.MFAView{
		TOTPConfirmed: mfaStatus.TOTPConfirmed,
		WebAuthnCount: mfaStatus.WebAuthnCount,
		Secret:        secret,
		Next:          flow.Next,
		Error:         errorMessage,
		UserName:      flow.User.Name,
		UserEmail:     flow.User.Email,
		Pending:       !flow.FromSession,
	}

	// A lista de credenciais só aparece para quem já tem sessão: no fluxo
	// pendente (senha sem segundo fator) ela não é exibida.
	if page == "mfa_setup" && flow.FromSession && mfaStatus.WebAuthnCount > 0 {
		credentials, err := h.Usecase.ListWebAuthnCredentials(flow.User.ID)
		if err != nil {
			log.Printf("erro ao listar as credenciais WebAuthn (user_id=%d): %v", flow.User.ID, err)
		} else {
			view.Credentials = web.NewWebAuthnCredentialViews(credentials)
		}
	}

	data := web.PageData{
		Title:   "Segurança",
		AppName: appName(),
		CSRF:    middleware.CSRFToken(c),
		Flash:   web.PopFlash(c.Writer, c.Request),
		MFA:     &view,
	}

	if flow.FromSession {
		userView := web.NewUserView(flow.User)
		data.User = &userView
		data.ActiveNav = "security"
	}

	h.Renderer.Render(c.Writer, status, page, data)
}

func (h *MFAHandlers) renderTOTPPage(c *gin.Context, status int, flow middleware.MFAFlow, errorMessage string) {
	key, err := h.Usecase.GenerateTOTPSecret(flow.User.ID, flow.User.Email)
	if err != nil {
		if errors.Is(err, entity.ErrTOTPAlreadyConfirmed) {
			c.Redirect(http.StatusSeeOther, "/mfa/setup")
			return
		}

		if errors.Is(err, usecase_mfa.ErrMFAUnavailable) {
			log.Printf("MFA indisponível ao gerar TOTP (user_id=%d)", flow.User.ID)
			h.Renderer.RenderError(c.Writer, http.StatusServiceUnavailable)
			return
		}

		log.Printf("erro ao gerar o segredo TOTP: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	// O status é lido antes da geração; TOTP continua não confirmado.
	h.renderMFAPage(c, status, "mfa_totp", flow, entity.MFAStatus{}, errorMessage, key.Secret())
}

// completeFactor finaliza o cadastro de um fator conforme o estágio atual.
func (h *MFAHandlers) completeFactor(c *gin.Context, flow middleware.MFAFlow, message string) {
	if flow.FromSession && flow.User.MFAVerified {
		web.SetFlashCookie(c.Writer, web.Flash{Kind: "success", Message: message})
		c.Redirect(http.StatusSeeOther, "/mfa/setup")

		return
	}

	next := flow.Next
	if next == "" {
		next = "/dashboard"
	}

	h.issueAndRedirect(c, flow, next)
}

// issueAndRedirect emite a sessão verificada e redireciona.
func (h *MFAHandlers) issueAndRedirect(c *gin.Context, flow middleware.MFAFlow, next string) {
	if err := h.issueSession(c, &flow.User); err != nil {
		log.Printf("erro ao emitir a sessão pós-MFA: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	c.Redirect(http.StatusSeeOther, web.SafeNext(next, "/dashboard"))
}

// issueSession emite um JWT de acesso novo com mfa_verified=true e limpa os
// cookies de trânsito (pendente, WebAuthn e CSRF).
func (h *MFAHandlers) issueSession(c *gin.Context, user *entity.EntityUser) error {
	user.MFAVerified = true

	token, err := user.JWTTokenGenerator()
	if err != nil {
		return err
	}

	web.SetSessionCookie(c.Writer, token)
	web.ClearMFAPendingCookie(c.Writer)
	web.ClearWebAuthnSessionCookie(c.Writer)
	web.ClearCSRFCookie(c.Writer)

	return nil
}

// webAuthnSession lê, valida e consome o cookie da cerimônia. O cookie é
// limpo no sucesso e no erro (uso único).
func (h *MFAHandlers) webAuthnSession(c *gin.Context, flow string) (*web.WASession, bool) {
	cookie, err := c.Cookie(web.WebAuthnSessionCookieName)
	if err != nil || cookie == "" {
		writeJSONError(c, http.StatusBadRequest, "Sessão expirada.")
		return nil, false
	}

	web.ClearWebAuthnSessionCookie(c.Writer)

	session, err := web.DecodeWASession(cookie)
	if err != nil || session.Flow != flow {
		writeJSONError(c, http.StatusBadRequest, "Sessão expirada.")
		return nil, false
	}

	return session, true
}

// webAuthnSessionFor valida também usuário e epoch do fluxo corrente.
func (h *MFAHandlers) webAuthnSessionFor(c *gin.Context, flowName string, flow middleware.MFAFlow) (*web.WASession, bool) {
	session, ok := h.webAuthnSession(c, flowName)
	if !ok {
		return nil, false
	}

	if session.UserID != flow.User.ID || session.Epoch != flow.User.MFAEpoch {
		writeJSONError(c, http.StatusBadRequest, "Sessão expirada.")
		return nil, false
	}

	return session, true
}

func writeJSON(c *gin.Context, status int, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		log.Printf("erro ao serializar a resposta JSON: %v", err)
		writeJSONError(c, http.StatusInternalServerError, "Erro interno.")

		return
	}

	c.Header("Cache-Control", "no-store")
	c.Data(status, "application/json; charset=utf-8", data)
}

func writeJSONError(c *gin.Context, status int, message string) {
	c.Header("Cache-Control", "no-store")
	c.AbortWithStatusJSON(status, gin.H{"error": message})
}

// parseIntParam converte um parâmetro de rota em inteiro positivo.
func parseIntParam(c *gin.Context, name string) (int, bool) {
	value, err := strconv.Atoi(c.Param(name))
	if err != nil || value <= 0 {
		return 0, false
	}

	return value, true
}
