package mcp

import (
	"net/http"
	"os"

	"personal-finance/internal/bootstrap/environment"
	"personal-finance/internal/bootstrap/registry"
	mcpserver "personal-finance/internal/mcp"
	"personal-finance/internal/mcp/oauth"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/internal/plataform/health"
	"personal-finance/internal/usecase"
	"personal-finance/pkg/log"
	"personal-finance/pkg/metrics"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func Setup(r *gin.Engine, reg *registry.Registry) {
	s := oauth.New(reg.GetDB(), oauth.Config{})
	s.RegisterApp(r)
	admin := r.Group("/admin")
	admin.Use(authentication.AdminAuth())
	s.RegisterAdmin(admin)
}

func SetupJobs(jobs gin.IRoutes, reg *registry.Registry) {
	oauth.New(reg.GetDB(), oauth.Config{}).RegisterJobs(jobs)
}

func NewEngine(reg *registry.Registry, logger log.Logger) (*gin.Engine, error) {
	cfg, err := oauth.LoadConfig(environment.IsProduction(), os.Getenv)
	if err != nil {
		return nil, err
	}
	if environment.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(log.GinRecoveryMiddleware())
	r.Use(log.GinLoggerMiddleware(logger))
	r.Use(metrics.HTTPMetricsMiddleware())
	health.Register(r, reg.GetDB())

	srv := oauth.New(reg.GetDB(), cfg)
	srv.RegisterPublic(r)

	h := mcpserver.NewHandler(mcpserver.Options{Config: cfg, Verifier: srv, Deps: deps(reg, cfg)})
	r.Any("/mcp", gin.WrapH(h))
	r.NoRoute(func(c *gin.Context) { c.JSON(http.StatusNotFound, gin.H{"error": "not found"}) })
	return r, nil
}

func deps(reg *registry.Registry, cfg oauth.Config) mcpserver.Deps {
	movementRepo := reg.GetMovementRepository()
	walletRepo := reg.GetWalletRepository()
	creditCardRepo := reg.GetCreditCardRepository()
	invoiceRepo := reg.GetInvoiceRepository()
	recurrentRepo := reg.GetRecurrentMovementRepository()
	txManager := reg.GetTransactionManager()
	limitsValidator := reg.GetPlanLimitsValidator()

	invoiceService := usecase.NewInvoice(invoiceRepo, creditCardRepo, walletRepo, movementRepo, txManager)
	movementService := usecase.NewMovement(movementRepo, recurrentRepo, walletRepo, reg.GetSubCategoryRepository(),
		invoiceRepo, &invoiceService, creditCardRepo, txManager, limitsValidator)
	walletService := usecase.NewWallet(walletRepo, limitsValidator)
	categoryService := usecase.NewCategory(reg.GetCategoryRepository())
	creditCardService := usecase.NewCreditCard(creditCardRepo, invoiceRepo, txManager, limitsValidator)

	return mcpserver.Deps{
		DB:               reg.GetDB(),
		NewWriteServices: writeServices,
		WebAppURL:        cfg.WebAppURL,
		Wallets:          walletService,
		Categories:       categoryService,
		CreditCards:      creditCardService,
		Movements:        &movementService,
		Movement:         movementRepo,
		Invoices:         &invoiceService,
		Summary:          usecase.NewDashboard(movementRepo, reg.GetEstimateRepository(), &invoiceService),
		Estimates: usecase.NewEstimate(reg.GetEstimateRepository(), reg.GetCategoryRepository(),
			reg.GetSubCategoryRepository(), movementRepo, &invoiceService),
		Recurrents: recurrentRepo,
		Limits:     usecase.NewLimits(walletRepo, creditCardRepo, movementRepo, recurrentRepo),
	}
}

func writeServices(tx *gorm.DB) mcpserver.WriteServices {
	reg := registry.NewRegistry(tx)
	movementRepo := reg.GetMovementRepository()
	walletRepo := reg.GetWalletRepository()
	creditCardRepo := reg.GetCreditCardRepository()
	invoiceRepo := reg.GetInvoiceRepository()
	txManager := reg.GetTransactionManager()
	limitsValidator := reg.GetPlanLimitsValidator()

	invoiceService := usecase.NewInvoice(invoiceRepo, creditCardRepo, walletRepo, movementRepo, txManager)
	movementService := usecase.NewMovement(movementRepo, reg.GetRecurrentMovementRepository(), walletRepo,
		reg.GetSubCategoryRepository(), invoiceRepo, &invoiceService, creditCardRepo, txManager, limitsValidator)
	transferService := usecase.NewTransfer(movementRepo, walletRepo, txManager, limitsValidator)

	return mcpserver.WriteServices{
		Tx:       tx,
		Movement: &movementService,
		Transfer: &transferService,
		Estimate: usecase.NewEstimate(reg.GetEstimateRepository(), reg.GetCategoryRepository(),
			reg.GetSubCategoryRepository(), movementRepo, &invoiceService),
		Wallets:       walletRepo,
		Categories:    reg.GetCategoryRepository(),
		SubCategories: reg.GetSubCategoryRepository(),
		CreditCards:   creditCardRepo,
		Invoices:      invoiceRepo,
		Movements:     movementRepo,
	}
}
