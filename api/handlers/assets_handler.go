package handlers

import (
	"net/http"
	"workerbee/internal"

	"github.com/gin-gonic/gin"
)

// ListAssets godoc
// @Summary      List public assets
// @Description  Lists logos and marketing files under assets/ in the CDN bucket.
// @Tags         assets
// @Produce      json
// @Success      200  {object}  map[string][]models.S3ObjectSummary
// @Failure      500  {object}  error
// @Router       /api/v2/assets [get]
func (h *Handler) ListAssets(c *gin.Context) {
	objects, err := h.Services.Storage.ListAssets(c.Request.Context())
	if internal.HandleError(c, err) {
		return
	}

	c.Header("Cache-Control", "public, max-age=300")
	c.JSON(http.StatusOK, gin.H{"objects": objects})
}
