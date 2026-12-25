package finance

import (
	"encoding/base64"
	"html/template"
	"net/http"

	"github.com/google/uuid"
	"github.com/skip2/go-qrcode"
)

// The URL grants access to exactly one fake invoice. No student details, API
// session, account credentials or bank details are encoded in the QR.
func mockQR(addr, key string) (string, error) {
	png, err := qrcode.Encode("http://"+addr+"/pay/"+key, qrcode.Medium, 480)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(png), nil
}

// MockCheckout runs on a separate dev listener. Scanners can prefetch GET safely.
func (m *Module) MockCheckout() http.Handler {
	mux := http.NewServeMux()
	cfg := m.d.Config
	if cfg.QPay.Mode != "mock" || (cfg.Env != "dev" && cfg.Env != "test") {
		return mux
	}
	serve := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'self'")
		key := r.PathValue("key")
		if _, err := uuid.Parse(key); err != nil {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodPost {
			r.Body = http.MaxBytesReader(w, r.Body, 256)
			if r.ParseForm() != nil || r.PostForm.Get("confirm") != "yes" {
				http.Error(w, "Confirmation required", 400)
				return
			}
			if err := m.settle(r, key, ""); err != nil {
				http.Error(w, "Payment unavailable", 400)
				return
			}
		}
		var invoice struct {
			Reference string
			Amount    int64
			Paid      bool
		}
		err := m.d.DB.QueryRow(r.Context(), `select reference,amount,paid_at is not null from app.qpay_invoices where retired_at is null and transfer is null and mode='mock' and callback_key=$1`, key).Scan(&invoice.Reference, &invoice.Amount, &invoice.Paid)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := mockPage.Execute(w, invoice); err != nil {
			return
		}
	}
	mux.HandleFunc("GET /pay/{key}", serve)
	mux.HandleFunc("POST /pay/{key}", serve)
	return mux
}

var mockPage = template.Must(template.New("mock").Parse(`<!doctype html>
<html lang="mn"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Eduline · QPay туршилт</title>
<style>body{background:#f4f6fa;color:#082748;font:16px system-ui;padding:16px}main{max-width:380px;margin:8vh auto;padding:24px;border-radius:22px;background:white}small{color:#975300}h1{font-size:34px}button{border:0;border-radius:14px;width:100%;padding:16px;background:#082748;color:white;font: bold 17px system-ui}strong{color:#087c51}</style>
<main><small>EDULINE · QPAY MOCK</small><p>Нэхэмжлэх № {{.Reference}}</p>
<h1>{{.Amount}} ₮</h1><p>Туршилтын горим. Бодит мөнгө шилжихгүй.</p>
{{if .Paid}}<strong>✓ Төлсөн</strong><p>Энэ цонхыг хааж болно.</p>{{else}}
<form method="post"><button name="confirm" value="yes">Туршилтаар төлөх</button></form>{{end}}</main></html>`))
