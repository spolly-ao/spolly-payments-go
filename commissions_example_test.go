package spolly_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"

	spolly "github.com/spolly-ao/spolly-payments-go"
)

const comissaoDoExemplo = `{"id":"com_01JA9Cxxxxxxxxxxxxxxxxx","object":"commission","account":"mer_01JA9VENDEDOR000000",
"amount":{"amount":750000,"currency":"AOA"},"status":%q,"reference":"venda_8812","description":"10%% da venda 8812",
"metadata":{},"created_at":"2026-11-29T10:15:00Z","released_at":%s,"canceled_at":%s,"cancellation_reason":%q}`

// apiDasComissoes faz de API do Spolly Payments para os exemplos das
// comissões a contas ligadas.
func apiDasComissoes() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		const base = "/v1/accounts/mer_01JA9VENDEDOR000000/commissions"
		pendente := fmt.Sprintf(comissaoDoExemplo, "pending", "null", "null", "")
		libertada := fmt.Sprintf(comissaoDoExemplo, "released", `"2026-11-29T12:00:00Z"`, "null", "")
		switch r.Method + " " + r.URL.Path {
		case "POST " + base:
			w.WriteHeader(201)
			io.WriteString(w, pendente)
		case "GET " + base:
			io.WriteString(w, `{"object":"list","data":[`+libertada+`],"has_more":false}`)
		case "GET " + base + "/com_01JA9Cxxxxxxxxxxxxxxxxx":
			io.WriteString(w, libertada)
		case "POST " + base + "/com_01JA9Cxxxxxxxxxxxxxxxxx/cancel":
			io.WriteString(w, fmt.Sprintf(comissaoDoExemplo, "canceled", "null", `"2026-11-29T11:00:00Z"`, "A venda foi devolvida."))
		case "GET /v1/commissions":
			io.WriteString(w, `{"object":"list","data":[`+pendente+`],"has_more":false,"summary":{"object":"commission_summary",`+
				`"available":{"amount":-750000,"currency":"AOA"},"debt":{"amount":750000,"currency":"AOA"},`+
				`"pending":{"amount":750000,"currency":"AOA"},"pending_count":1,"debt_limit":{"amount":2000000,"currency":"AOA"}}}`)
		default:
			w.WriteHeader(404)
			io.WriteString(w, `{"erro":"comissao_nao_existe","mensagem":"Não existe."}`)
		}
	}))
}

// Declarar a comissão de uma conta ligada numa venda paga por fora do Spolly
// Payments. A referência da venda como Idempotency-Key faz com que repetir não
// declare duas vezes; sem saldo, a comissão fica pendente até o saldo da
// plataforma a cobrir.
func ExampleClient_CreateAccountCommission() {
	api := apiDasComissoes()
	defer api.Close()

	plataforma := spolly.NewClient("sk_test_exemplo", spolly.WithBaseURL(api.URL))
	k, err := plataforma.CreateAccountCommission(context.Background(), "mer_01JA9VENDEDOR000000", &spolly.CommissionParams{
		Amount:      750000, // 7.500,00 Kz
		Reference:   "venda_8812",
		Description: "10% da venda 8812",
	}, spolly.WithIdempotencyKey("venda_8812"))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(k.ID, k.Status)
	// Output:
	// com_01JA9Cxxxxxxxxxxxxxxxxx pending
}

// As comissões de uma conta ligada, as mais recentes primeiro.
func ExampleClient_ListAccountCommissions() {
	api := apiDasComissoes()
	defer api.Close()

	plataforma := spolly.NewClient("sk_test_exemplo", spolly.WithBaseURL(api.URL))
	l, err := plataforma.ListAccountCommissions(context.Background(), "mer_01JA9VENDEDOR000000", nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, k := range l.Data {
		fmt.Println(k.ID, k.Status, k.Amount.Amount)
	}
	// Output:
	// com_01JA9Cxxxxxxxxxxxxxxxxx released 750000
}

// Saber se uma comissão já passou à conta ligada.
func ExampleClient_GetAccountCommission() {
	api := apiDasComissoes()
	defer api.Close()

	plataforma := spolly.NewClient("sk_test_exemplo", spolly.WithBaseURL(api.URL))
	k, err := plataforma.GetAccountCommission(context.Background(), "mer_01JA9VENDEDOR000000", "com_01JA9Cxxxxxxxxxxxxxxxxx")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(k.Status == spolly.CommissionReleased, k.ReleasedAt.Format("2006-01-02"))
	// Output:
	// true 2026-11-29
}

// Cancelar uma comissão pendente, por exemplo quando a venda é devolvida: o
// valor volta ao saldo da plataforma.
func ExampleClient_CancelAccountCommission() {
	api := apiDasComissoes()
	defer api.Close()

	plataforma := spolly.NewClient("sk_test_exemplo", spolly.WithBaseURL(api.URL))
	k, err := plataforma.CancelAccountCommission(context.Background(), "mer_01JA9VENDEDOR000000", "com_01JA9Cxxxxxxxxxxxxxxxxx",
		&spolly.CancelCommissionParams{Reason: "A venda foi devolvida."})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(k.Status, strings.ToLower(k.CancellationReason))
	// Output:
	// canceled a venda foi devolvida.
}

// A dívida da plataforma e o que está por libertar, lidos do livro.
func ExampleClient_ListCommissions() {
	api := apiDasComissoes()
	defer api.Close()

	plataforma := spolly.NewClient("sk_test_exemplo", spolly.WithBaseURL(api.URL))
	l, err := plataforma.ListCommissions(context.Background(), &spolly.ListCommissionsParams{Status: spolly.CommissionPending})
	if err != nil {
		fmt.Println(err)
		return
	}
	s := l.Summary
	fmt.Println(s.Debt.Amount, s.Pending.Amount, s.PendingCount, s.DebtLimit.Amount)
	// Output:
	// 750000 750000 1 2000000
}
