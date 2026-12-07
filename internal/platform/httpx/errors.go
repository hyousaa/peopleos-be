package httpx

import "github.com/gin-gonic/gin"

type ErrorBody struct {
	Code      string  `json:"code"`
	Message   string  `json:"message"`
	Field     *string `json:"field,omitempty"`
	RequestID string  `json:"request_id"`
}

func WriteError(c *gin.Context, status int, code, message string) {
	body := ErrorBody{
		Code:      code,
		Message:   message,
		RequestID: c.GetString("request_id"),
	}
	c.JSON(status, body)
}

func WriteErrorWithField(c *gin.Context, status int, code, message, field string) {
	body := ErrorBody{
		Code:      code,
		Message:   message,
		Field:     &field,
		RequestID: c.GetString("request_id"),
	}
	c.JSON(status, body)
}
