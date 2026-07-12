package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGetAllTaskRejectsInvalidChannelID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, channelID := range []string{"health", "cooldown", "-1", "1.5"} {
		t.Run(channelID, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/api/task?channel_id="+channelID, nil)

			GetAllTask(ctx)

			require.Equal(t, http.StatusBadRequest, recorder.Code)
			var payload struct {
				Success bool   `json:"success"`
				Message string `json:"message"`
			}
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
			require.False(t, payload.Success)
			require.Equal(t, "channel_id must be a non-negative integer", payload.Message)
		})
	}
}
