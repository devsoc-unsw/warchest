// builds repo -> service -> handler and registers the routes

package wire

import (
	"backend/db"
	"backend/internal/handler"
	"backend/internal/repository"
	"backend/internal/router"
	"backend/internal/service"

	"github.com/gin-gonic/gin"
)

func WireReimbursement(queries *db.Queries, r *gin.Engine) {
	reimbRepo := repository.NewReimbursementRepository(queries)
	lineItemRepo := repository.NewLineItemRepository(queries)
	lineItemService := service.NewLineItemService(lineItemRepo)
	reimbService := service.NewReimbursementService(reimbRepo, lineItemService)
	reimbHandler := handler.NewReimbursementHandler(reimbService)
	router.RegisterReimbursementRoutes(r, reimbHandler)
}
