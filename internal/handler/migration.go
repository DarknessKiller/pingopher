package handler

import (
	"net/http"

	"github.com/DarknessKiller/pingopher/internal/model"
	"github.com/DarknessKiller/pingopher/internal/util"
	"github.com/gin-gonic/gin"
)

var migrations = []any{
	&model.Host{},
	&model.History{},
	&model.Notification{},
}

func (h *Handler) Migration(ctx *gin.Context) {
	if err := h.db.AutoMigrate(migrations...); err != nil {
		util.HandleError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"status": "ok", "message": "database migrated"})
}
