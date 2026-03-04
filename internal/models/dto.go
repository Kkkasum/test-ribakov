package models

type CreateWithdrawalRequest struct {
	UserID         string `json:"user_id"         binding:"required"`
	Amount         int64  `json:"amount"          binding:"required"`
	Currency       string `json:"currency"        binding:"required"`
	Destination    string `json:"destination"     binding:"required"`
	IdempotencyKey string `json:"idempotency_key" binding:"required"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}
