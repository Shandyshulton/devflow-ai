package middleware

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

// APIResponse is the standard JSON response envelope across all endpoints.
type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
	Meta    interface{} `json:"meta,omitempty"`
	Error   string      `json:"error,omitempty"`
}

// RespondSuccess sends a standardized JSON success response.
func RespondSuccess(c *gin.Context, statusCode int, message string, data interface{}) {
	c.JSON(statusCode, APIResponse{
		Success: true,
		Message: message,
		Data:    data,
	})
}

// RespondSuccessWithMeta sends a standardized JSON success response with extra metadata.
func RespondSuccessWithMeta(c *gin.Context, statusCode int, message string, data interface{}, meta interface{}) {
	c.JSON(statusCode, APIResponse{
		Success: true,
		Message: message,
		Data:    data,
		Meta:    meta,
	})
}

// RespondError sends a standardized JSON error response.
func RespondError(c *gin.Context, statusCode int, message string, errDetail string) {
	c.JSON(statusCode, APIResponse{
		Success: false,
		Message: message,
		Error:   errDetail,
	})
}

// JSONRecovery intercepts panics and returns a clean 500 JSON response.
func JSONRecovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		log.Printf("[recovery] panic recovered: %v", recovered)
		RespondError(c, http.StatusInternalServerError, "Internal server error", "An unexpected server error occurred")
		c.Abort()
	})
}
