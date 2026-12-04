package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// ExecuteFunction runs one Appwrite function by id.
//
// The request body is forwarded verbatim as the function's payload; the
// function decides what it means.
func (h *Handlers) ExecuteFunction(c *gin.Context) {
	fn, ok := h.Base.Functions()
	if !ok {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "functions capability disabled"})
		return
	}

	body, err := c.GetRawData()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	exec, err := fn.Functions().CreateExecution(
		c.Param("id"),
		fn.Functions().WithCreateExecutionBody(string(body)),
	)
	if err != nil {
		writeSDKError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":     exec.Id,
		"status": exec.Status,
	})
}
