package spolly

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
)

const comissaoJSON = `{"id":"com_01JA9COMISSAO0000000000","object":"commission","account":"mer_01JA9VENDEDOR000000",
"amount":{"amount":750000,"currency":"AOA"},"status":"pending","reference":"venda_8812","description":"10% da venda 8812",
"metadata":{"campanha":"novembro"},"created_at":"2026-11-29T10:15:00Z","released_at":null,"canceled_at":null,"cancellation_reason":""}`

const comissaoCanceladaJSON = `{"id":"com_01JA9COMISSAO0000000000","object":"commission","account":"mer_01JA9VENDEDOR000000",
"amount":{"amount":750000,"currency":"AOA"},"status":"canceled","reference":"venda_8812","description":"",
"metadata":{},"created_at":"2026-11-29T10:15:00Z","released_at":null,"canceled_at":"2026-11-29T11:00:00Z","cancellation_reason":"Devolvida."}`

const resumoJSON = `{"object":"commission_summary","available":{"amount":-750000,"currency":"AOA"},"debt":{"amount":750000,"currency":"AOA"},
"pending":{"amount":750000,"currency":"AOA"},"pending_count":1,"debt_limit":{"amount":2000000,"currency":"AOA"}}`

func TestAsComissoes(t *testing.T) {
	var (
		mu        sync.Mutex
		consultas []string
		contas    []string
	)
	c, s, _ := novoCliente(t, func(_ int, r *http.Request) (int, http.Header, string) {
		mu.Lock()
		consultas = append(consultas, r.URL.RawQuery)
		contas = append(contas, r.Header.Get(AccountHeader))
		mu.Unlock()
		p := r.URL.Path
		switch {
		case p == "/v1/commissions":
			return 200, nil, `{"object":"list","data":[` + comissaoJSON + `],"has_more":true,"summary":` + resumoJSON + `}`
		case strings.HasSuffix(p, "/cancel"):
			return 200, nil, comissaoCanceladaJSON
		case r.Method == "GET" && strings.HasSuffix(p, "/commissions"):
			return 200, nil, `{"object":"list","data":[` + comissaoJSON + `],"has_more":false}`
		case r.Method == "POST":
			return 201, nil, comissaoJSON
		}
		return 200, nil, comissaoJSON
	})
	// Pela cópia com a conta: as rotas das comissões nunca levam o cabeçalho.
	c = c.WithAccount("mer_01JA9OUTRA00000000")
	ctx := context.Background()
	const id = "mer_01JA9VENDEDOR000000"

	k, err := c.CreateAccountCommission(ctx, id, &CommissionParams{Amount: 750000, Currency: AOA, Reference: "venda_8812",
		Description: "10% da venda 8812", Metadata: map[string]string{"campanha": "novembro"}}, WithIdempotencyKey("venda_8812"))
	if err != nil || k.Status != CommissionPending || k.Amount != (Money{750000, AOA}) || k.ReleasedAt != nil || k.Metadata["campanha"] != "novembro" {
		t.Fatalf("%+v %v", k, err)
	}
	if k, err = c.GetAccountCommission(ctx, id, k.ID); err != nil || k.Reference != "venda_8812" {
		t.Fatal(k, err)
	}
	l, err := c.ListAccountCommissions(ctx, id, &ListCommissionsParams{Limit: 5, StartingAfter: "com_x", Status: CommissionPending, Account: "ignorada"})
	if err != nil || len(l.Data) != 1 || l.Summary != nil {
		t.Fatalf("%+v %v", l, err)
	}
	if _, err := c.ListAccountCommissions(ctx, id, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListAccountCommissions(ctx, id, &ListCommissionsParams{}); err != nil {
		t.Fatal(err)
	}
	todas, err := c.ListCommissions(ctx, &ListCommissionsParams{Account: id, Status: CommissionReleased})
	if err != nil || !todas.HasMore || todas.Summary.Debt.Amount != 750000 || todas.Summary.Available.Amount != -750000 ||
		todas.Summary.DebtLimit.Amount != 2000000 || todas.Summary.PendingCount != 1 {
		t.Fatalf("%+v %v", todas, err)
	}
	k, err = c.CancelAccountCommission(ctx, id, k.ID, &CancelCommissionParams{Reason: "Devolvida."})
	if err != nil || k.Status != CommissionCanceled || k.CanceledAt == nil || k.CancellationReason != "Devolvida." {
		t.Fatalf("%+v %v", k, err)
	}
	if _, err := c.CancelAccountCommission(ctx, id, k.ID, nil); err != nil {
		t.Fatal(err)
	}

	caminhos := []string{}
	for _, p := range s.pedidos {
		caminhos = append(caminhos, p.Metodo+" "+p.Caminho)
	}
	esperados := []string{
		"POST /v1/accounts/mer_01JA9VENDEDOR000000/commissions",
		"GET /v1/accounts/mer_01JA9VENDEDOR000000/commissions/com_01JA9COMISSAO0000000000",
		"GET /v1/accounts/mer_01JA9VENDEDOR000000/commissions",
		"GET /v1/accounts/mer_01JA9VENDEDOR000000/commissions",
		"GET /v1/accounts/mer_01JA9VENDEDOR000000/commissions",
		"GET /v1/commissions",
		"POST /v1/accounts/mer_01JA9VENDEDOR000000/commissions/com_01JA9COMISSAO0000000000/cancel",
		"POST /v1/accounts/mer_01JA9VENDEDOR000000/commissions/com_01JA9COMISSAO0000000000/cancel",
	}
	if strings.Join(caminhos, "\n") != strings.Join(esperados, "\n") {
		t.Fatalf("os pedidos:\n%s", strings.Join(caminhos, "\n"))
	}
	if s.pedidos[0].Chave != "venda_8812" || !strings.Contains(s.pedidos[0].Corpo, `"reference":"venda_8812"`) {
		t.Fatalf("a declaração: %+v", s.pedidos[0])
	}
	if s.pedidos[6].Corpo != `{"reason":"Devolvida."}` || s.pedidos[7].Corpo != `{}` || s.pedidos[7].Chave == "" {
		t.Fatalf("o cancelamento: %q %q", s.pedidos[6].Corpo, s.pedidos[7].Corpo)
	}
	if consultas[2] != "limit=5&starting_after=com_x&status=pending" || consultas[3] != "" || consultas[4] != "" ||
		consultas[5] != "account=mer_01JA9VENDEDOR000000&status=released" {
		t.Fatalf("as consultas: %q", consultas)
	}
	for i, conta := range contas {
		if conta != "" {
			t.Fatalf("o pedido %d levou o Spolly-Account %q", i, conta)
		}
	}
}

func TestAsRecusasDasComissoes(t *testing.T) {
	ctx := context.Background()
	c, _, _ := novoCliente(t, sempre(403, `{"erro":"comissoes_nao_habilitadas","mensagem":"Esta conta não tem as comissões a contas ligadas habilitadas."}`))
	chamadas := []func() error{
		func() error {
			_, err := c.CreateAccountCommission(ctx, "mer_1", &CommissionParams{Amount: 100000, Reference: "v"})
			return err
		},
		func() error { _, err := c.ListAccountCommissions(ctx, "mer_1", nil); return err },
		func() error { _, err := c.GetAccountCommission(ctx, "mer_1", "com_1"); return err },
		func() error { _, err := c.CancelAccountCommission(ctx, "mer_1", "com_1", nil); return err },
		func() error { _, err := c.ListCommissions(ctx, nil); return err },
	}
	for i, f := range chamadas {
		if err := f(); ErrorCode(err) != CodeCommissionsNotEnabled {
			t.Errorf("%d: %v", i, err)
		}
	}
	for codigo, chamar := range map[string]func(*Client) error{
		CodeDebtLimit: func(c *Client) error {
			_, err := c.CreateAccountCommission(ctx, "mer_1", &CommissionParams{Amount: 9000000, Reference: "v"})
			return err
		},
		CodeCommissionRepeated: func(c *Client) error {
			_, err := c.CreateAccountCommission(ctx, "mer_1", &CommissionParams{Amount: 100000, Reference: "v"})
			return err
		},
		CodeCommissionAlreadyReleased: func(c *Client) error {
			_, err := c.CancelAccountCommission(ctx, "mer_1", "com_1", nil)
			return err
		},
	} {
		c, _, _ := novoCliente(t, sempre(409, `{"erro":"`+codigo+`","mensagem":"recusada"}`))
		if err := chamar(c); !errors.Is(err, &Error{Code: codigo}) {
			t.Errorf("%s: %v", codigo, err)
		}
	}
	c, _, _ = novoCliente(t, sempre(404, `{"erro":"comissao_nao_existe","mensagem":"Não existe."}`))
	if _, err := c.GetAccountCommission(ctx, "mer_1", "com_1"); ErrorCode(err) != CodeCommissionNotFound {
		t.Fatal(err)
	}
}

func TestUmaRespostaDasComissoesQueNaoSeLe(t *testing.T) {
	ctx := context.Background()
	for _, corpo := range []string{`{}`, `não é json`, `{"object":"list"}`, `{"object":"list","data":[{"id":"com_1","object":"payout"}],"has_more":false}`,
		`{"id":"com_1","object":"commission","account":"x"}`, `{"object":"list","data":[],"has_more":false,"summary":{"object":"balance"}}`} {
		c, _, _ := novoCliente(t, sempre(200, corpo))
		if k, err := c.GetAccountCommission(ctx, "mer_1", "com_1"); k != nil || !errors.Is(err, ErrInvalidResponse) {
			t.Fatal(corpo, k, err)
		}
		if k, err := c.CreateAccountCommission(ctx, "mer_1", &CommissionParams{}); k != nil || !errors.Is(err, ErrInvalidResponse) {
			t.Fatal(corpo, k, err)
		}
		if k, err := c.CancelAccountCommission(ctx, "mer_1", "com_1", nil); k != nil || !errors.Is(err, ErrInvalidResponse) {
			t.Fatal(corpo, k, err)
		}
		if l, err := c.ListAccountCommissions(ctx, "mer_1", nil); l != nil || !errors.Is(err, ErrInvalidResponse) {
			t.Fatal(corpo, l, err)
		}
		if l, err := c.ListCommissions(ctx, nil); l != nil || !errors.Is(err, ErrInvalidResponse) {
			t.Fatal(corpo, l, err)
		}
	}
	// Uma lista sem o resumo não serve para ListCommissions.
	c, _, _ := novoCliente(t, sempre(200, `{"object":"list","data":[`+comissaoJSON+`],"has_more":false}`))
	if l, err := c.ListCommissions(ctx, nil); l != nil || !errors.Is(err, ErrInvalidResponse) {
		t.Fatal(l, err)
	}
}

// A comissão e o resumo do contrato lidos para os tipos e escritos de volta dão
// os mesmos campos.
func TestOsTiposDasComissoesBatemComOContrato(t *testing.T) {
	camposIguais(t, comissaoJSON, &Commission{})
	camposIguais(t, resumoJSON, &CommissionSummary{})
}
