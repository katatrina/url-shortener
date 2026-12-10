package response

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/katatrina/url-shortener/internal/apperror"
)

func Success(c *gin.Context, status int, data any) error {
	c.JSON(status, envelope{Data: data})
	return nil
}

func NoContent(c *gin.Context) error {
	c.Status(http.StatusNoContent)
	return nil
}

func Fail(c *gin.Context, e *apperror.AppError) {
	if e.RetryAfter > 0 {
		c.Header("Retry-After", strconv.Itoa(retryAfterSeconds(e.RetryAfter)))
	}
	c.JSON(e.HTTPStatus, envelope{Error: &errorBody{
		Code:    e.Code,
		Message: e.Message,
		Fields:  e.Fields,

		CaptchaRequired: e.CaptchaRequired,
	}})
}

func Internal(c *gin.Context) {
	Fail(c, apperror.New(http.StatusInternalServerError, apperror.CodeInternalServerError,
		"Something went wrong. Please try again later"))
}

func RouteNotFound(c *gin.Context) {
	Fail(c, apperror.New(http.StatusNotFound, apperror.CodeRouteNotFound,
		"No route for "+c.Request.Method+" "+c.Request.URL.Path))
}

// retryAfterSeconds rounds up so a client never retries too early, and never sends 0.
func retryAfterSeconds(d time.Duration) int {
	return max(1, int(math.Ceil(d.Seconds())))
}
