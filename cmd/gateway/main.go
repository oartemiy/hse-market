package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"

	"hse-market/internal/shared/adapters/primary/httpapi"
	"hse-market/internal/shared/bootstrap"
)

func main() {
	bootstrap.Main(run)
}

func run(ctx context.Context) error {
	orders, err := upstream("ORDERS_URL", "http://localhost:8081")
	if err != nil {
		return err
	}
	payments, err := upstream("PAYMENTS_URL", "http://localhost:8082")
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", httpapi.Health)
	mux.Handle("/api/orders", orders)
	mux.Handle("/api/orders/", orders)
	mux.Handle("/api/accounts", payments)
	mux.Handle("/api/accounts/", payments)
	return bootstrap.Serve(ctx, mux)
}

func upstream(key, fallback string) (*httputil.ReverseProxy, error) {
	target, err := url.Parse(bootstrap.Env(key, fallback))
	if err != nil || target.Host == "" || (target.Scheme != "http" && target.Scheme != "https") {
		return nil, fmt.Errorf("%s must be an HTTP URL with a host", key)
	}
	return &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(target)
			request.SetXForwarded()
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			httpapi.Problem(w, http.StatusBadGateway, "upstream unavailable")
		},
	}, nil
}
