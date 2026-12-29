package mcp

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"personal-finance/internal/bootstrap/environment"
	"personal-finance/internal/bootstrap/registry"
	"personal-finance/internal/bootstrap/statement"
	"personal-finance/internal/infrastructure/push"
	mcpserver "personal-finance/internal/mcp"
	"personal-finance/internal/mcp/oauth"
	"personal-finance/internal/plataform/health"
	"personal-finance/internal/usecase"
	"personal-finance/pkg/log"
	"personal-finance/pkg/metrics"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func Setup(r *gin.Engine, reg *registry.Registry) {
	connection := usecase.NewMcpConnection(reg.GetDeviceRepository(), push.NewExpoClient())
	oauth.New(reg.GetDB(), oauth.Config{}).WithNotifier(connection).RegisterApp(r)
}

func SetupPublic(r gin.IRoutes, reg *registry.Registry) {
	cfg, err := oauth.LoadConnectInfoConfig(os.Getenv)
	if err != nil {
		log.Warn("mcp connect-info config", log.Err(err))
	}
	oauth.New(reg.GetDB(), cfg).RegisterConnectInfo(r)
}

func SetupJobs(jobs gin.IRoutes, reg *registry.Registry) {
	oauth.New(reg.GetDB(), oauth.Config{}).RegisterJobs(jobs)
}

func NewEngine(reg *registry.Registry, logger log.Logger, claims oauth.ClaimsReader) (*gin.Engine, error) {
	cfg, err := oauth.LoadConfig(environment.IsProduction(), os.Getenv)
	if err != nil {
		return nil, err
	}
	if environment.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, fmt.Errorf("trusted proxies: %w", err)
	}
	r.RemoteIPHeaders = []string{"X-Forwarded-For"}
	r.Use(log.GinRecoveryMiddleware())
	r.Use(log.GinLoggerMiddleware(logger))
	r.Use(metrics.HTTPMetricsMiddleware())
	health.Register(r, reg.GetDB())

	srv := oauth.New(reg.GetDB(), cfg).WithPlans(oauth.NewPlans(claims, time.Now))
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
	creditCardService := usecase.NewCreditCard(creditCardRepo, invoiceRepo, movementRepo, txManager, limitsValidator)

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
			reg.GetSubCategoryRepository(), movementRepo, &invoiceService, txManager),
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
	importService := usecase.NewStatementUseCase(nil, nil, movementRepo, reg.GetCategoryRepository(), limitsValidator, nil,
		&invoiceService, invoiceRepo, creditCardRepo, txManager, reg.GetImportRepository(), statement.PaymentInvoices)

	return mcpserver.WriteServices{
		Tx:       tx,
		Movement: &movementService,
		Transfer: &transferService,
		Estimate: usecase.NewEstimate(reg.GetEstimateRepository(), reg.GetCategoryRepository(),
			reg.GetSubCategoryRepository(), movementRepo, &invoiceService, txManager),
		Wallets:       walletRepo,
		Categories:    reg.GetCategoryRepository(),
		SubCategories: reg.GetSubCategoryRepository(),
		CreditCards:   creditCardRepo,
		Invoices:      invoiceRepo,
		Movements:     movementRepo,
		Import:        importService,
	}
}
