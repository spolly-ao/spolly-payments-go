package spolly

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Os estados de uma comissão à conta ligada.
const (
	// CommissionPending: declarada, à espera de que o saldo disponível da
	// plataforma a cubra. Ainda não conta no saldo da conta ligada.
	CommissionPending = "pending"
	// CommissionReleased: no saldo disponível da conta ligada.
	CommissionReleased = "released"
	// CommissionCanceled: cancelada pela plataforma; o valor voltou ao saldo
	// disponível dela.
	CommissionCanceled = "canceled"
)

// Commission é a comissão de uma conta ligada numa venda que a
// plataforma recebeu por fora do Spolly Payments.
type Commission struct {
	ID     string `json:"id"`
	Object string `json:"object"`
	// Account é a conta ligada.
	Account string `json:"account"`
	Amount  Money  `json:"amount"`
	// Status é um dos Commission*.
	Status string `json:"status"`
	// Reference é a referência da venda do lado da plataforma: uma venda tem
	// uma comissão só, por modo.
	Reference   string            `json:"reference"`
	Description string            `json:"description"`
	Metadata    map[string]string `json:"metadata"`
	CreatedAt   time.Time         `json:"created_at"`
	// ReleasedAt é quando passou à conta ligada, ou nil.
	ReleasedAt *time.Time `json:"released_at"`
	// CanceledAt é quando foi cancelada, ou nil.
	CanceledAt *time.Time `json:"canceled_at"`
	// CancellationReason é o motivo dado ao cancelar, ou vazio.
	CancellationReason string `json:"cancellation_reason"`
}

func (k *Commission) valido() bool {
	return strings.HasPrefix(k.ID, "com_") && k.Object == "commission" && strings.HasPrefix(k.Account, "mer_")
}

// CommissionParams é a declaração de uma comissão.
type CommissionParams struct {
	// Amount em unidades menores; em AOA, kwanzas inteiros (múltiplo de 100).
	Amount int64 `json:"amount"`
	// Currency é AOA, a única; vazio é AOA.
	Currency Currency `json:"currency,omitempty"`
	// Reference é a referência da venda (1 a 200 carateres), obrigatória.
	Reference   string            `json:"reference"`
	Description string            `json:"description,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// CancelCommissionParams é o motivo de um cancelamento, opcional.
type CancelCommissionParams struct {
	Reason string `json:"reason,omitempty"`
}

// ListCommissionsParams filtra e pagina as listas das comissões. nil é a
// primeira página, com 20.
type ListCommissionsParams struct {
	// Limit é quantas por página, de 1 a 100. Zero é 20.
	Limit int
	// StartingAfter é o ID da última comissão da página anterior.
	StartingAfter string
	// Status devolve só as comissões neste estado (um dos Commission*).
	Status string
	// Account, só em ListCommissions, devolve só as desta conta ligada.
	Account string
}

func (p *ListCommissionsParams) consulta(comConta bool) string {
	if p == nil {
		return ""
	}
	q := url.Values{}
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	if p.StartingAfter != "" {
		q.Set("starting_after", p.StartingAfter)
	}
	if p.Status != "" {
		q.Set("status", p.Status)
	}
	if comConta && p.Account != "" {
		q.Set("account", p.Account)
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

// CommissionSummary é o resumo das comissões da plataforma, lido do livro.
type CommissionSummary struct {
	Object string `json:"object"`
	// Available é o saldo disponível da plataforma; negativo enquanto deve
	// comissões.
	Available Money `json:"available"`
	// Debt é o que falta ao disponível para voltar a zero.
	Debt Money `json:"debt"`
	// Pending é a soma das comissões por libertar.
	Pending      Money `json:"pending"`
	PendingCount int64 `json:"pending_count"`
	// DebtLimit é o teto da dívida que vale para a plataforma.
	DebtLimit Money `json:"debt_limit"`
}

// CommissionList é uma página de comissões, da mais recente para a mais
// antiga. Summary só vem em ListCommissions.
type CommissionList struct {
	Object string       `json:"object"`
	Data   []Commission `json:"data"`
	// HasMore diz que há mais: pede-se a página seguinte com StartingAfter
	// igual ao ID da última de Data.
	HasMore bool               `json:"has_more"`
	Summary *CommissionSummary `json:"summary,omitempty"`
}

func (l *CommissionList) valido() bool {
	if l.Object != "list" || l.Data == nil {
		return false
	}
	if l.Summary != nil && l.Summary.Object != "commission_summary" {
		return false
	}
	for i := range l.Data {
		if !l.Data[i].valido() {
			return false
		}
	}
	return true
}

func caminhoDasComissoes(conta string) string { return caminhoDaConta(conta, "/commissions") }

// CreateAccountCommission declara a comissão de uma conta ligada numa venda que a
// plataforma recebeu por fora (POST /v1/accounts/{id}/commissions). O valor
// sai na hora do saldo disponível da plataforma, que pode ficar negativo até
// ao teto da dívida (acima, *Error com CodeDebtLimit), e passa à conta ligada
// quando o disponível o cobrir (CommissionReleased), na hora ou quando entrar
// dinheiro, pela ordem das declarações. A mesma Reference duas vezes é *Error
// com CodeCommissionRepeated.
func (c *Client) CreateAccountCommission(ctx context.Context, id string, p *CommissionParams, opts ...RequestOption) (*Commission, error) {
	var k Commission
	if err := c.pedir(ctx, http.MethodPost, caminhoDasComissoes(id), p, &k, opts); err != nil {
		return nil, err
	}
	return &k, nil
}

// ListAccountCommissions lista as comissões de uma conta ligada (GET
// /v1/accounts/{id}/commissions). Params.Account não se usa aqui.
func (c *Client) ListAccountCommissions(ctx context.Context, id string, p *ListCommissionsParams) (*CommissionList, error) {
	var l CommissionList
	if err := c.pedir(ctx, http.MethodGet, caminhoDasComissoes(id)+p.consulta(false), nil, &l, nil); err != nil {
		return nil, err
	}
	return &l, nil
}

// GetAccountCommission lê uma comissão (GET
// /v1/accounts/{id}/commissions/{commission_id}).
func (c *Client) GetAccountCommission(ctx context.Context, id, commissionID string) (*Commission, error) {
	var k Commission
	if err := c.pedir(ctx, http.MethodGet, caminhoCom(caminhoDasComissoes(id), commissionID), nil, &k, nil); err != nil {
		return nil, err
	}
	return &k, nil
}

// CancelAccountCommission cancela uma comissão pendente (POST
// /v1/accounts/{id}/commissions/{commission_id}/cancel): o valor volta ao
// saldo disponível da plataforma. Uma libertada já é da conta ligada: *Error com
// CodeCommissionAlreadyReleased.
func (c *Client) CancelAccountCommission(ctx context.Context, id, commissionID string, p *CancelCommissionParams, opts ...RequestOption) (*Commission, error) {
	if p == nil {
		p = &CancelCommissionParams{}
	}
	var k Commission
	if err := c.pedir(ctx, http.MethodPost, caminhoCom(caminhoDasComissoes(id), commissionID)+"/cancel", p, &k, opts); err != nil {
		return nil, err
	}
	return &k, nil
}

// ListCommissions lista as comissões de todas as contas ligadas da plataforma (GET
// /v1/commissions), com o resumo da dívida em Summary.
func (c *Client) ListCommissions(ctx context.Context, p *ListCommissionsParams) (*CommissionList, error) {
	var l CommissionList
	if err := c.pedir(ctx, http.MethodGet, "/v1/commissions"+p.consulta(true), nil, &l, nil); err != nil {
		return nil, err
	}
	if l.Summary == nil {
		return nil, ErrInvalidResponse
	}
	return &l, nil
}
