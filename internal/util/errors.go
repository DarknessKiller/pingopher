package util

import (
	"errors"
	"log"
	"net/http"

	"github.com/DarknessKiller/pingopher/internal/dto"
	"github.com/gin-gonic/gin"
)

func HandleError(ctx *gin.Context, err error) {
	returnError := func(status int, msg string) { ctx.JSON(status, gin.H{"status": "error", "message": msg}) }

	validation, invalid := errors.AsType[dto.ValidationError](err)
	switch {
	case invalid:
		returnError(http.StatusBadRequest, validation.Error())
	case errors.Is(err, dto.ErrUnsupportedMediaType):
		returnError(http.StatusUnsupportedMediaType, dto.ErrUnsupportedMediaType.Error())
	default:
		log.Printf("Internal error: %v", err)
		returnError(http.StatusInternalServerError, "internal server error")
	}
}
