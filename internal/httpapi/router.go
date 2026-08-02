package httpapi

import "net/http"

// NewRouter configures the OrderSync HTTP routes.
func NewRouter(
	orderHandler *OrderHandler,
) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc(
		"GET /{$}",
		func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			_ = writeJSON(
				w,
				http.StatusOK,
				map[string]string{
					"service": "ordersync",
					"status":  "running",
				},
			)
		},
	)

	mux.HandleFunc(
		"POST /api/v1/orders",
		orderHandler.Create,
	)

	mux.HandleFunc(
		"GET /api/v1/orders/{orderID}",
		orderHandler.GetByID,
	)
	mux.HandleFunc(
		"PATCH /api/v1/orders/{orderID}/status",
		orderHandler.TransitionStatus,
	)
	return mux
}
