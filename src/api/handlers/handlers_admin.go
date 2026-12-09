package handlers

import (
	"app/api/middleware"
	"app/entity"
	"app/web"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	usecase_account "app/usecase/account"
	usecase_mfa "app/usecase/mfa"
	usecase_user "app/usecase/user"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const adminUsersPageSize = 50

// AdminHandlers expõe a listagem, o console e o CRUD de usuários.
type AdminHandlers struct {
	Users    usecase_user.IUsecaseUser
	Account  usecase_account.IUsecaseAccount
	MFA      usecase_mfa.IUsecaseMFA
	Renderer *web.Renderer
}

func NewAdminHandlers(users usecase_user.IUsecaseUser, account usecase_account.IUsecaseAccount, mfaUsecase usecase_mfa.IUsecaseMFA, renderer *web.Renderer) *AdminHandlers {
	return &AdminHandlers{Users: users, Account: account, MFA: mfaUsecase, Renderer: renderer}
}

// UsersPage lista usuários com busca, filtro de status e paginação.
func (h *AdminHandlers) UsersPage(c *gin.Context) {
	query := strings.TrimSpace(c.Query("q"))
	status := normalizeStatus(c.Query("status"))
	page := parsePage(c.Query("page"))

	filters := entity.EntityUserFilters{
		Search:   query,
		Page:     page,
		PageSize: adminUsersPageSize,
	}

	switch status {
	case "active":
		active := true
		filters.Active = &active
	case "inactive":
		active := false
		filters.Active = &active
	case "pending":
		pending := true
		filters.ActivationPending = &pending
	}

	users, total, err := h.Users.GetUsers(filters)
	if err != nil {
		log.Printf("erro ao listar usuários: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	stats, err := h.Users.GetUserStats()
	if err != nil {
		log.Printf("erro ao agregar a base de usuários: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	ids := make([]int, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.ID)
	}

	statuses, err := h.MFA.MFAStatuses(ids)
	if err != nil {
		log.Printf("erro ao consultar os status de MFA: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	rows := make([]web.AdminUserView, 0, len(users))
	for _, user := range users {
		view := web.NewAdminUserView(user, statuses[user.ID])
		// A lista não oferece desativar a própria conta: a ação seria recusada
		// pelo handler, então o registro mostra "Sua conta" no lugar.
		view.IsSelf = h.isSelf(c, user.ID)
		rows = append(rows, view)
	}

	hasNext := int64((page+1)*adminUsersPageSize) < total

	rangeStart := 0
	rangeEnd := 0

	if len(rows) > 0 {
		rangeStart = page*adminUsersPageSize + 1
		rangeEnd = page*adminUsersPageSize + len(rows)
	}

	data := h.pageData(c, "Usuários")
	data.Admin = &web.AdminUsersView{
		Query:      query,
		Status:     status,
		Page:       page,
		PageNumber: page + 1,
		Total:      total,
		RangeStart: rangeStart,
		RangeEnd:   rangeEnd,
		PrevPage:   page - 1,
		NextPage:   page + 1,
		HasPrev:    page > 0,
		HasNext:    hasNext,
		Stats:      stats,
		Users:      rows,
	}

	h.Renderer.Render(c.Writer, http.StatusOK, "admin_users", data)
}

// NewUserPage exibe o formulário de criação.
func (h *AdminHandlers) NewUserPage(c *gin.Context) {
	data := h.pageData(c, "Novo usuário")
	data.AdminForm = &web.AdminUserFormView{IsCreate: true, Active: true}

	h.Renderer.Render(c.Writer, http.StatusOK, "admin_user_form", data)
}

// CreateUser cria uma conta pendente e dispara o convite de ativação. O
// administrador não define mais a senha inicial.
func (h *AdminHandlers) CreateUser(c *gin.Context) {
	form := &web.AdminUserFormView{
		IsCreate: true,
		Name:     strings.TrimSpace(c.PostForm("name")),
		Email:    strings.TrimSpace(c.PostForm("email")),
		IsAdmin:  c.PostForm("is_admin") == "true",
		Active:   true,
	}

	password, err := entity.NewUnusablePassword()
	if err != nil {
		log.Printf("erro ao gerar senha inicial inutilizável: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	user := &entity.EntityUser{
		Name:              form.Name,
		Email:             form.Email,
		Password:          password,
		IsAdmin:           form.IsAdmin,
		Active:            true,
		ActivationPending: true,
	}

	if err := h.Users.Create(user); err != nil {
		if isUniqueViolation(err) {
			h.renderFormError(c, http.StatusBadRequest, form, "Já existe uma conta com este e-mail.")

			return
		}

		if message := validationMessage(err); message != "" {
			h.renderFormError(c, http.StatusBadRequest, form, message)

			return
		}

		log.Printf("erro ao criar usuário: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	log.Printf("auditoria: usuário criado (admin_id=%d target_id=%d)", currentAdminID(c), user.ID)

	if err := h.Account.StartActivation(c.Request.Context(), user); err != nil {
		log.Printf("erro ao enviar o convite (target_id=%d): %v", user.ID, err)
		web.SetFlashCookie(c.Writer, web.Flash{
			Kind:    "warning",
			Message: "Usuário criado, mas o convite não pôde ser enviado. Use \"Reenviar convite\" ou gere uma senha temporária.",
		})
	} else {
		web.SetFlashCookie(c.Writer, web.Flash{
			Kind:    "success",
			Message: "Usuário criado. Convite enviado para " + user.Email + ".",
		})
	}

	c.Redirect(http.StatusSeeOther, detailURL(user.ID))
}

// UserDetailPage é o console do usuário, com as ações administrativas.
func (h *AdminHandlers) UserDetailPage(c *gin.Context) {
	target, status, ok := h.loadTargetWithMFA(c)
	if !ok {
		return
	}

	data := h.pageData(c, target.Name)
	data.AdminDetail = &web.AdminUserDetailView{
		User:   web.NewAdminUserView(*target, status),
		IsSelf: h.isSelf(c, target.ID),
	}

	h.Renderer.Render(c.Writer, http.StatusOK, "admin_user", data)
}

// EditUserPage exibe o formulário de edição com os dados atuais.
func (h *AdminHandlers) EditUserPage(c *gin.Context) {
	target, ok := h.loadTargetUser(c)
	if !ok {
		return
	}

	data := h.pageData(c, "Editar usuário")
	data.AdminForm = &web.AdminUserFormView{
		ID:                target.ID,
		Name:              target.Name,
		Email:             target.Email,
		IsAdmin:           target.IsAdmin,
		Active:            target.Active,
		ActivationPending: target.ActivationPending,
		IsSelf:            h.isSelf(c, target.ID),
	}

	h.Renderer.Render(c.Writer, http.StatusOK, "admin_user_form", data)
}

// UpdateUser aplica nome, e-mail, papel e status. Um administrador não pode
// rebaixar nem desativar a própria conta por esta tela.
func (h *AdminHandlers) UpdateUser(c *gin.Context) {
	target, ok := h.loadTargetUser(c)
	if !ok {
		return
	}

	self := h.isSelf(c, target.ID)

	isAdmin := target.IsAdmin
	active := target.Active

	if !self {
		isAdmin = c.PostForm("is_admin") == "true"
		active = c.PostForm("active") != "false"
	}

	name := strings.TrimSpace(c.PostForm("name"))
	email := strings.TrimSpace(c.PostForm("email"))

	form := &web.AdminUserFormView{
		ID:      target.ID,
		Name:    name,
		Email:   email,
		IsAdmin: isAdmin,
		Active:  active,
		IsSelf:  self,
	}

	if err := h.Users.AdminUpdate(target.ID, name, email, isAdmin, active); err != nil {
		if isUniqueViolation(err) {
			h.renderFormError(c, http.StatusBadRequest, form, "Já existe uma conta com este e-mail.")

			return
		}

		if message := validationMessage(err); message != "" {
			h.renderFormError(c, http.StatusBadRequest, form, message)

			return
		}

		if errors.Is(err, gorm.ErrRecordNotFound) {
			h.Renderer.RenderError(c.Writer, http.StatusNotFound)

			return
		}

		log.Printf("erro ao atualizar usuário %d: %v", target.ID, err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	log.Printf("auditoria: usuário atualizado (admin_id=%d target_id=%d)", currentAdminID(c), target.ID)

	// Um e-mail novo invalida links enviados ao endereço antigo; desativar
	// também encerra convites e redefinições pendentes.
	if !active || target.Email != email {
		if err := h.Account.InvalidateUserTokens(target.ID); err != nil {
			log.Printf("erro ao invalidar tokens do usuário %d após edição: %v", target.ID, err)
		}
	}

	web.SetFlashCookie(c.Writer, web.Flash{
		Kind:    "success",
		Message: "Dados de " + name + " atualizados.",
	})

	c.Redirect(http.StatusSeeOther, detailURL(target.ID))
}

// ActivateUser reativa uma conta desativada. Não há confirmação: a ação devolve
// acesso, não o retira.
func (h *AdminHandlers) ActivateUser(c *gin.Context) {
	target, ok := h.loadTargetUser(c)
	if !ok {
		return
	}

	redirect := detailURL(target.ID)

	// A listagem administrativa reativa direto na linha e volta para o próprio
	// registro. O valor é um destino fechado, nunca uma URL recebida.
	if c.PostForm("return") == "list" {
		redirect = "/admin/users"
	}

	if target.Active {
		web.SetFlashCookie(c.Writer, web.Flash{Kind: "info", Message: "A conta já está ativa."})
		c.Redirect(http.StatusSeeOther, redirect)

		return
	}

	if err := h.Users.AdminUpdate(target.ID, target.Name, target.Email, target.IsAdmin, true); err != nil {
		log.Printf("erro ao reativar usuário %d: %v", target.ID, err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	log.Printf("auditoria: usuário reativado (admin_id=%d target_id=%d)", currentAdminID(c), target.ID)

	web.SetFlashCookie(c.Writer, web.Flash{
		Kind:    "success",
		Message: "Conta de " + target.Name + " reativada.",
	})

	c.Redirect(http.StatusSeeOther, redirect)
}

// DeactivateConfirmPage mostra o que a desativação interrompe antes do POST.
func (h *AdminHandlers) DeactivateConfirmPage(c *gin.Context) {
	target, status, ok := h.loadTargetWithMFA(c)
	if !ok {
		return
	}

	if h.rejectSelf(c, target.ID, "desativar a própria conta") {
		return
	}

	h.renderConfirm(c, target, status, &web.AdminConfirmView{
		Title:       "Desativar conta",
		Description: "O usuário perderá o acesso à aplicação imediatamente.",
		ActionURL:   fmt.Sprintf("/admin/users/%d/deactivate", target.ID),
		SubmitLabel: "Desativar conta",
		Danger:      true,
		Warnings: []string{
			"Todas as sessões ativas deixam de valer.",
			"Os fatores de MFA e o histórico da conta são mantidos.",
		},
		CancelURL: detailURL(target.ID),
	})
}

// DeactivateUser grava Active=false. O login e as sessões passam a recusar a
// conta no próximo request.
func (h *AdminHandlers) DeactivateUser(c *gin.Context) {
	target, ok := h.loadTargetUser(c)
	if !ok {
		return
	}

	if h.rejectSelf(c, target.ID, "desativar a própria conta") {
		return
	}

	if !target.Active {
		web.SetFlashCookie(c.Writer, web.Flash{Kind: "info", Message: "A conta já está desativada."})
		c.Redirect(http.StatusSeeOther, detailURL(target.ID))

		return
	}

	if err := h.Users.AdminUpdate(target.ID, target.Name, target.Email, target.IsAdmin, false); err != nil {
		log.Printf("erro ao desativar usuário %d: %v", target.ID, err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	log.Printf("auditoria: usuário desativado (admin_id=%d target_id=%d)", currentAdminID(c), target.ID)

	if err := h.Account.InvalidateUserTokens(target.ID); err != nil {
		log.Printf("erro ao invalidar tokens do usuário %d desativado: %v", target.ID, err)
	}

	web.SetFlashCookie(c.Writer, web.Flash{
		Kind:    "success",
		Message: "Conta de " + target.Name + " desativada. O acesso foi interrompido.",
	})

	c.Redirect(http.StatusSeeOther, detailURL(target.ID))
}

// DeleteConfirmPage mostra o aviso permanente antes da exclusão.
func (h *AdminHandlers) DeleteConfirmPage(c *gin.Context) {
	target, status, ok := h.loadTargetWithMFA(c)
	if !ok {
		return
	}

	if h.rejectSelf(c, target.ID, "excluir a própria conta") {
		return
	}

	h.renderConfirm(c, target, status, &web.AdminConfirmView{
		Title:       "Excluir usuário",
		Description: "A conta e os fatores de MFA serão removidos permanentemente.",
		ActionURL:   fmt.Sprintf("/admin/users/%d/delete", target.ID),
		SubmitLabel: "Excluir usuário",
		Danger:      true,
		Warnings: []string{
			"Esta ação não pode ser desfeita.",
			"O e-mail voltará a ficar disponível para um novo cadastro.",
		},
		CancelURL: detailURL(target.ID),
	})
}

// DeleteUser apaga a conta e os fatores de MFA na mesma transação.
func (h *AdminHandlers) DeleteUser(c *gin.Context) {
	target, ok := h.loadTargetUser(c)
	if !ok {
		return
	}

	if h.rejectSelf(c, target.ID, "excluir a própria conta") {
		return
	}

	if err := h.Users.Delete(target); err != nil {
		log.Printf("erro ao excluir usuário %d: %v", target.ID, err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	log.Printf("auditoria: usuário excluído (admin_id=%d target_id=%d)", currentAdminID(c), target.ID)

	web.SetFlashCookie(c.Writer, web.Flash{
		Kind:    "success",
		Message: "Usuário " + target.Email + " excluído.",
	})

	c.Redirect(http.StatusSeeOther, "/admin/users")
}

// PasswordConfirmPage explica que a senha atual será substituída.
func (h *AdminHandlers) PasswordConfirmPage(c *gin.Context) {
	target, status, ok := h.loadTargetWithMFA(c)
	if !ok {
		return
	}

	if h.rejectSelf(c, target.ID, "gerar uma senha temporária para a própria conta") {
		return
	}

	h.renderConfirm(c, target, status, &web.AdminConfirmView{
		Title:       "Gerar senha temporária",
		Description: "Uma nova senha aleatória será criada e exibida uma única vez.",
		ActionURL:   fmt.Sprintf("/admin/users/%d/password", target.ID),
		SubmitLabel: "Gerar senha",
		Warnings: []string{
			"A senha atual deixa de funcionar imediatamente.",
			"As sessões ativas serão encerradas.",
			"Copie e entregue a senha por um canal seguro.",
		},
		CancelURL: detailURL(target.ID),
	})
}

// GeneratePassword troca a senha e renderiza o texto puro uma única vez, sem
// passar por cookie, flash ou redirect.
func (h *AdminHandlers) GeneratePassword(c *gin.Context) {
	target, ok := h.loadTargetUser(c)
	if !ok {
		return
	}

	if h.rejectSelf(c, target.ID, "gerar uma senha temporária para a própria conta") {
		return
	}

	password, err := h.Users.GenerateTemporaryPassword(target.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			h.Renderer.RenderError(c.Writer, http.StatusNotFound)

			return
		}

		log.Printf("erro ao gerar senha temporária do usuário %d: %v", target.ID, err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	log.Printf("auditoria: senha temporária gerada (admin_id=%d target_id=%d)", currentAdminID(c), target.ID)

	// O link de redefinição pendente perde a função: a senha temporária é o
	// novo canal. O convite de ativação, se houver, continua válido.
	if err := h.Account.InvalidatePasswordResetTokens(target.ID); err != nil {
		log.Printf("erro ao invalidar links de redefinição do usuário %d: %v", target.ID, err)
	}

	status, err := h.MFA.MFAStatus(target.ID)
	if err != nil {
		log.Printf("erro ao consultar MFA do usuário %d: %v", target.ID, err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	data := h.pageData(c, "Senha temporária")
	data.AdminPassword = &web.AdminPasswordView{
		Target:   web.NewAdminUserView(*target, status),
		Password: password,
	}

	h.Renderer.Render(c.Writer, http.StatusOK, "admin_password", data)
}

// ResetConfirmPage mostra a confirmação antes de resetar o MFA.
func (h *AdminHandlers) ResetConfirmPage(c *gin.Context) {
	target, status, ok := h.loadTargetWithMFA(c)
	if !ok {
		return
	}

	if h.rejectSelf(c, target.ID, "resetar o MFA da própria conta") {
		return
	}

	h.renderConfirm(c, target, status, &web.AdminConfirmView{
		Title:       "Resetar MFA",
		Description: "O usuário perderá todos os fatores cadastrados e precisará configurar o MFA no próximo login.",
		ActionURL:   fmt.Sprintf("/admin/users/%d/mfa/reset", target.ID),
		SubmitLabel: "Resetar MFA",
		Danger:      true,
		Warnings: []string{
			"As sessões ativas serão encerradas.",
			"O TOTP e as credenciais WebAuthn serão apagados.",
		},
		CancelURL: detailURL(target.ID),
	})
}

// Reset apaga os fatores do alvo, incrementa o epoch e volta ao console.
func (h *AdminHandlers) Reset(c *gin.Context) {
	target, ok := h.loadTargetUser(c)
	if !ok {
		return
	}

	if h.rejectSelf(c, target.ID, "resetar o MFA da própria conta") {
		return
	}

	if err := h.MFA.ResetUserMFA(target.ID); err != nil {
		log.Printf("erro ao resetar MFA: %v", err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return
	}

	// Auditoria sem segredos: apenas quem executou e quem foi alvo.
	log.Printf("auditoria: MFA resetado (admin_id=%d target_id=%d)", currentAdminID(c), target.ID)

	web.SetFlashCookie(c.Writer, web.Flash{
		Kind:    "success",
		Message: "MFA resetado para " + target.Email + ".",
	})

	c.Redirect(http.StatusSeeOther, detailURL(target.ID))
}

// PasswordEmailConfirmPage explica o link de redefinição antes do POST.
func (h *AdminHandlers) PasswordEmailConfirmPage(c *gin.Context) {
	target, status, ok := h.loadTargetWithMFA(c)
	if !ok {
		return
	}

	if h.rejectSelf(c, target.ID, "enviar o link de redefinição para a própria conta") {
		return
	}

	if !target.Active || target.ActivationPending {
		web.SetFlashCookie(c.Writer, web.Flash{
			Kind:    "info",
			Message: "A conta precisa estar ativa e já ativada para receber o link de redefinição.",
		})
		c.Redirect(http.StatusSeeOther, detailURL(target.ID))

		return
	}

	h.renderConfirm(c, target, status, &web.AdminConfirmView{
		Title:       "Enviar link de redefinição",
		Description: "O usuário receberá um e-mail com um link para definir uma nova senha.",
		ActionURL:   fmt.Sprintf("/admin/users/%d/password-email", target.ID),
		SubmitLabel: "Enviar e-mail",
		Warnings: []string{
			"O link expira em 1 hora e só pode ser usado uma vez.",
			"A senha atual continua válida até o link ser usado.",
			"As sessões ativas serão encerradas quando a senha for redefinida.",
		},
		CancelURL: detailURL(target.ID),
	})
}

// SendPasswordResetEmail dispara o link de redefinição. Não altera a senha
// atual: isso só acontece quando o usuário consome o link.
func (h *AdminHandlers) SendPasswordResetEmail(c *gin.Context) {
	target, ok := h.loadTargetUser(c)
	if !ok {
		return
	}

	if h.rejectSelf(c, target.ID, "enviar o link de redefinição para a própria conta") {
		return
	}

	if err := h.Account.SendPasswordReset(c.Request.Context(), target.ID); err != nil {
		switch {
		case errors.Is(err, usecase_account.ErrRecentlySent):
			web.SetFlashCookie(c.Writer, web.Flash{
				Kind:    "info",
				Message: "Um e-mail foi enviado há pouco. Verifique a caixa de entrada.",
			})
		case errors.Is(err, usecase_account.ErrActivationNotPending):
			web.SetFlashCookie(c.Writer, web.Flash{
				Kind:    "info",
				Message: "A conta ainda está pendente de ativação. Reenvie o convite.",
			})
		case errors.Is(err, usecase_account.ErrAccountInactive):
			web.SetFlashCookie(c.Writer, web.Flash{
				Kind:    "info",
				Message: "Reative a conta antes de enviar o link.",
			})
		default:
			log.Printf("erro ao enviar link de redefinição (target_id=%d): %v", target.ID, err)
			web.SetFlashCookie(c.Writer, web.Flash{
				Kind:    "error",
				Message: "Não foi possível enviar o e-mail. Verifique a configuração de e-mail e tente novamente.",
			})
		}

		c.Redirect(http.StatusSeeOther, detailURL(target.ID))

		return
	}

	log.Printf("auditoria: link de redefinição enviado (admin_id=%d target_id=%d)", currentAdminID(c), target.ID)

	web.SetFlashCookie(c.Writer, web.Flash{
		Kind:    "success",
		Message: "Link de redefinição enviado para " + target.Email + ".",
	})

	c.Redirect(http.StatusSeeOther, detailURL(target.ID))
}

// ResendActivation regenera e reenvia o convite de uma conta pendente.
func (h *AdminHandlers) ResendActivation(c *gin.Context) {
	target, ok := h.loadTargetUser(c)
	if !ok {
		return
	}

	if h.rejectSelf(c, target.ID, "reenviar o convite para a própria conta") {
		return
	}

	if err := h.Account.ResendActivation(c.Request.Context(), target.ID); err != nil {
		switch {
		case errors.Is(err, usecase_account.ErrRecentlySent):
			web.SetFlashCookie(c.Writer, web.Flash{
				Kind:    "info",
				Message: "Um e-mail foi enviado há pouco. Verifique a caixa de entrada.",
			})
		case errors.Is(err, usecase_account.ErrActivationNotPending):
			web.SetFlashCookie(c.Writer, web.Flash{
				Kind:    "info",
				Message: "A conta já foi ativada; não há convite pendente.",
			})
		case errors.Is(err, usecase_account.ErrAccountInactive):
			web.SetFlashCookie(c.Writer, web.Flash{
				Kind:    "info",
				Message: "Reative a conta antes de reenviar o convite.",
			})
		default:
			log.Printf("erro ao reenviar convite (target_id=%d): %v", target.ID, err)
			web.SetFlashCookie(c.Writer, web.Flash{
				Kind:    "error",
				Message: "Não foi possível enviar o e-mail. Verifique a configuração de e-mail e tente novamente.",
			})
		}

		c.Redirect(http.StatusSeeOther, detailURL(target.ID))

		return
	}

	log.Printf("auditoria: convite reenviado (admin_id=%d target_id=%d)", currentAdminID(c), target.ID)

	web.SetFlashCookie(c.Writer, web.Flash{
		Kind:    "success",
		Message: "Convite reenviado para " + target.Email + ".",
	})

	c.Redirect(http.StatusSeeOther, detailURL(target.ID))
}

// pageData monta o conjunto comum de todas as páginas administrativas.
func (h *AdminHandlers) pageData(c *gin.Context, title string) web.PageData {
	data := web.PageData{
		Title:     title,
		AppName:   appName(),
		CSRF:      middleware.CSRFToken(c),
		Flash:     web.PopFlash(c.Writer, c.Request),
		ActiveNav: "admin",
	}

	if user, ok := middleware.CurrentUser(c); ok {
		userView := web.NewUserView(user)
		data.User = &userView
	}

	return data
}

// renderFormError reexibe o formulário com os valores digitados e a mensagem.
func (h *AdminHandlers) renderFormError(c *gin.Context, status int, form *web.AdminUserFormView, message string) {
	title := "Editar usuário"
	if form.IsCreate {
		title = "Novo usuário"
	}

	data := h.pageData(c, title)
	data.AdminForm = form
	data.Error = message

	h.Renderer.Render(c.Writer, status, "admin_user_form", data)
}

// renderConfirm carrega o status de MFA e renderiza a página de confirmação.
func (h *AdminHandlers) renderConfirm(c *gin.Context, target *entity.EntityUser, status entity.MFAStatus, confirm *web.AdminConfirmView) {
	confirm.Target = web.NewAdminUserView(*target, status)

	data := h.pageData(c, confirm.Title)
	data.AdminConfirm = confirm

	h.Renderer.Render(c.Writer, http.StatusOK, "admin_confirm", data)
}

// loadTargetUser resolve o usuário do parâmetro `:id` ou responde 404/500.
func (h *AdminHandlers) loadTargetUser(c *gin.Context) (*entity.EntityUser, bool) {
	id, ok := parseIntParam(c, "id")
	if !ok {
		h.Renderer.RenderError(c.Writer, http.StatusNotFound)

		return nil, false
	}

	user, err := h.Users.GetUser(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			h.Renderer.RenderError(c.Writer, http.StatusNotFound)

			return nil, false
		}

		log.Printf("erro ao carregar usuário %d: %v", id, err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return nil, false
	}

	if user == nil {
		h.Renderer.RenderError(c.Writer, http.StatusNotFound)

		return nil, false
	}

	return user, true
}

// loadTargetWithMFA combina o usuário com o resumo de MFA.
func (h *AdminHandlers) loadTargetWithMFA(c *gin.Context) (*entity.EntityUser, entity.MFAStatus, bool) {
	target, ok := h.loadTargetUser(c)
	if !ok {
		return nil, entity.MFAStatus{}, false
	}

	status, err := h.MFA.MFAStatus(target.ID)
	if err != nil {
		log.Printf("erro ao consultar MFA do usuário %d: %v", target.ID, err)
		h.Renderer.RenderError(c.Writer, http.StatusInternalServerError)

		return nil, entity.MFAStatus{}, false
	}

	return target, status, true
}

// isSelf identifica uma ação sobre a conta do administrador da sessão.
func (h *AdminHandlers) isSelf(c *gin.Context, targetID int) bool {
	admin, ok := middleware.CurrentUser(c)

	return ok && admin.ID == targetID
}

// rejectSelf devolve o administrador ao console quando a ação é sobre a própria
// conta. O mesmo guarda cobre a confirmação (GET) e o POST.
func (h *AdminHandlers) rejectSelf(c *gin.Context, targetID int, action string) bool {
	if !h.isSelf(c, targetID) {
		return false
	}

	web.SetFlashCookie(c.Writer, web.Flash{
		Kind:    "error",
		Message: "Não é possível " + action + ".",
	})

	c.Redirect(http.StatusSeeOther, detailURL(targetID))

	return true
}

// currentAdminID devolve o ID do administrador da sessão, ou 0 nos testes que
// montam o handler sem esse contexto.
func currentAdminID(c *gin.Context) int {
	if admin, ok := middleware.CurrentUser(c); ok {
		return admin.ID
	}

	return 0
}

func detailURL(id int) string {
	return "/admin/users/" + strconv.Itoa(id)
}

// normalizeStatus aceita apenas os filtros conhecidos; o resto vira "todos".
func normalizeStatus(raw string) string {
	switch strings.TrimSpace(raw) {
	case "active", "inactive", "pending":
		return strings.TrimSpace(raw)
	default:
		return ""
	}
}

// validationMessage traduz os erros do validator em mensagens de interface.
func validationMessage(err error) string {
	for _, fieldError := range entity.GetStructError(err) {
		switch fieldError.Field {
		case "Name":
			switch fieldError.Tag {
			case "required":
				return "Informe o nome."
			case "min":
				return "O nome deve ter pelo menos 3 caracteres."
			case "max":
				return "O nome deve ter no máximo 120 caracteres."
			}
		case "Email":
			return "Informe um e-mail válido."
		case "Password":
			return "A senha deve ter entre 8 e 120 caracteres."
		}
	}

	return ""
}

// isUniqueViolation identifica a violação do índice único de e-mail.
func isUniqueViolation(err error) bool {
	message := strings.ToLower(err.Error())

	return strings.Contains(message, "23505") || strings.Contains(message, "duplicate key")
}

// parsePage converte o parâmetro de página; valores inválidos viram 0.
func parsePage(raw string) int {
	if raw == "" {
		return 0
	}

	page, err := strconv.Atoi(raw)
	if err != nil || page < 0 {
		return 0
	}

	return page
}
