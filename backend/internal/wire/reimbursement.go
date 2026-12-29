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

func WireReimbursement(
	queries *db.Queries,
	r *gin.Engine,
	lineItemService service.LineItemService,
) {
	reimbRepo := repository.NewReimbursementRepository(queries)
	reimbService := service.NewReimbursementService(reimbRepo, lineItemService)
	reimbHandler := handler.NewReimbursementHandler(reimbService)
	router.RegisterReimbursementRoutes(r, reimbHandler)
}
