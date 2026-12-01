package main

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/annguyen0511/social/internal/auth"
	"github.com/annguyen0511/social/internal/db"
	"github.com/annguyen0511/social/internal/env"
	"github.com/annguyen0511/social/internal/mailer"
	"github.com/annguyen0511/social/internal/realtime"
	"github.com/annguyen0511/social/internal/store"
	"github.com/annguyen0511/social/internal/upload"
	"go.uber.org/zap"
)

const version = "0.0.1"

//	@title			Social Network API
//	@version		0.0.1
//	@description	API for building social network.
//	@termsOfService	http://swagger.io/terms/

//	@contact.name	API Support
//	@contact.url	http://www.swagger.io/support
//	@contact.email	support@swagger.io

//	@license.name	Apache 2.0
//	@license.url	http://www.apache.org/licenses/LICENSE-2.0.html

// @securityDefinitions.apikey	ApiKeyAuth
// @in							header
// @name						Authorization
// @description				Enter your JWT token here to access protected, Example: "Bearer {token}"
func main() {
	cfg := config{
		addr:   env.GetString("ADDR", ":8080"),
		apiURL: env.GetString("EXTERNAL_URL", "http://localhost:8080"),
		dbConfig: dbConfig{
			addr:         env.GetString("DB_ADDR", "postgres://localhost:5432/socialnetwork?sslmode=disable"),
			maxOpenConns: env.GetInt("DB_MAX_OPEN_CONNS", 30),
			maxIdleConns: env.GetInt("DB_MAX_IDLE_CONNS", 10),
			maxIdleTime:  env.GetString("DB_MAX_IDLE_TIME", "15m"),
		},
		env:         env.GetString("ENV", "development"),
		uploadDir:   env.GetString("UPLOAD_DIR", "./uploads"),
		corsOrigins: strings.Split(env.GetString("CORS_ALLOWED_ORIGINS", "http://localhost:5173"), ","),
		trustedProxies: strings.FieldsFunc(env.GetString("TRUSTED_PROXY_CIDRS", ""), func(r rune) bool {
			return r == ',' || r == ' '
		}),
		auth: authConfig{
			secret: env.GetString("JWT_SECRET", ""),
			issuer: env.GetString("JWT_ISSUER", "social-network"),
			exp:    env.GetDuration("JWT_EXP", 3*24*time.Hour),
		},
		push: pushConfig{
			publicKey:  env.GetString("VAPID_PUBLIC_KEY", ""),
			privateKey: env.GetString("VAPID_PRIVATE_KEY", ""),
			subject:    env.GetString("VAPID_SUBJECT", ""),
		},
		mail: mailConfig{
			exp: env.GetDuration("INVITATION_EXP", 3*24*time.Hour),
			// Empty by default so the SMTP username can stand in for it below:
			// Gmail only sends as the account it signed in with.
			//
			// Mặc định để trống để tên đăng nhập SMTP thế chỗ ở bên dưới:
			// Gmail chỉ gửi dưới tên tài khoản đã đăng nhập.
			fromEmail:   env.GetString("MAIL_FROM_EMAIL", ""),
			fromName:    env.GetString("MAIL_FROM_NAME", "Social Network"),
			frontendURL: env.GetString("FRONTEND_URL", "http://localhost:5173"),
			sendGrid: sendGridConfig{
				apiKey: env.GetString("SENDGRID_API_KEY", ""),
				// Sandbox lets SendGrid validate the request and answer 200
				// without delivering, so development never mails real people.
				//
				// Sandbox để SendGrid kiểm tra request rồi trả 200 mà không
				// gửi đi, nên lúc dev không bao giờ làm phiền người thật.
				sandbox: env.GetBool("MAIL_SANDBOX", true),
			},
			smtp: smtpConfig{
				host:     env.GetString("SMTP_HOST", ""),
				port:     env.GetInt("SMTP_PORT", 587),
				username: env.GetString("SMTP_USERNAME", ""),
				password: env.GetString("SMTP_PASSWORD", ""),
			},
		},
	}

	//logger
	logger := zap.Must(zap.NewProduction()).Sugar()

	defer logger.Sync()

	// database
	db, err := db.New(cfg.dbConfig.addr, cfg.dbConfig.maxOpenConns, cfg.dbConfig.maxIdleConns, cfg.dbConfig.maxIdleTime)

	if err != nil {
		logger.Panicw("failed to connect database", "error", err)
	}

	defer db.Close()

	// authenticator
	if cfg.auth.secret == "" {
		if cfg.env == "production" {
			logger.Fatal("JWT_SECRET is required when ENV=production")
		}
		// A fixed development secret keeps sessions alive across restarts.
		// It is deliberately obvious so it can never be mistaken for a real
		// one, and production refuses to start without a proper value.
		//
		// Một secret cố định cho dev để phiên đăng nhập không mất sau mỗi lần
		// khởi động lại. Nó cố tình lộ liễu để không bao giờ bị nhầm là
		// secret thật, và production thì từ chối chạy nếu thiếu giá trị thật.
		cfg.auth.secret = "insecure-development-secret-do-not-use-in-production"
		logger.Warnw("JWT_SECRET not set, using the insecure development secret")
	}
	authenticator := auth.NewJWT(cfg.auth.secret, cfg.auth.issuer, cfg.auth.exp)

	// mailer
	if cfg.mail.fromEmail == "" {
		cfg.mail.fromEmail = cfg.mail.smtp.username
	}
	if cfg.mail.fromEmail == "" {
		cfg.mail.fromEmail = "no-reply@example.com"
	}

	var mailClient mailer.Client
	switch {
	case cfg.mail.smtp.host != "":
		if cfg.mail.smtp.username == "" || cfg.mail.smtp.password == "" {
			logger.Fatal("SMTP_HOST is set but SMTP_USERNAME or SMTP_PASSWORD is missing")
		}
		mailClient = mailer.NewSMTP(cfg.mail.smtp.host, cfg.mail.smtp.port, cfg.mail.smtp.username,
			cfg.mail.smtp.password, cfg.mail.fromEmail, cfg.mail.fromName)
		logger.Infow("mailer ready", "provider", "smtp", "host", cfg.mail.smtp.host, "from", cfg.mail.fromEmail)
	case cfg.mail.sendGrid.apiKey != "":
		mailClient = mailer.NewSendGrid(cfg.mail.sendGrid.apiKey, cfg.mail.fromEmail, cfg.mail.fromName, cfg.mail.sendGrid.sandbox)
		logger.Infow("mailer ready", "provider", "sendgrid", "sandbox", cfg.mail.sendGrid.sandbox)
	case cfg.env == "production":
		// Refusing to boot beats accepting registrations whose activation
		// mail silently goes nowhere.
		//
		// Thà không khởi động được còn hơn nhận đăng ký rồi thư kích hoạt
		// lặng lẽ không đi đâu cả.
		logger.Fatal("a mailer is required when ENV=production: set SMTP_HOST (with SMTP_USERNAME and SMTP_PASSWORD) or SENDGRID_API_KEY")
	default:
		mailClient = mailer.NewLog(logger.Infow)
		logger.Warnw("no mailer configured, activation links will only be logged")
	}

	// avatar storage
	// Two directories under the one upload root: avatars are public files
	// while post pictures are served through an authorised route, and
	// keeping them apart means a mistake in one cannot expose the other.
	//
	// Hai thư mục dưới cùng một gốc tải lên: avatar là file công khai còn ảnh
	// bài viết được phục vụ qua một route có kiểm quyền, tách riêng ra thì
	// một sai sót ở bên này không thể làm lộ bên kia.
	avatars, err := upload.NewStore(filepath.Join(cfg.uploadDir, "avatars"))
	if err != nil {
		logger.Panicw("failed to prepare upload directory", "dir", cfg.uploadDir, "error", err)
	}

	postImages, err := upload.NewStore(filepath.Join(cfg.uploadDir, "posts"))
	if err != nil {
		logger.Panicw("failed to prepare upload directory", "dir", cfg.uploadDir, "error", err)
	}

	chatImages, err := upload.NewStore(filepath.Join(cfg.uploadDir, "chat"))
	if err != nil {
		logger.Panicw("failed to prepare upload directory", "dir", cfg.uploadDir, "error", err)
	}

	if cfg.push.privateKey == "" {
		logger.Warnw("VAPID keys not set, push notifications are off")
	} else if cfg.push.subject == "" {
		// Push services reject a signature with no contact, so this would
		// fail on every send rather than at start-up.
		//
		// Dịch vụ push từ chối chữ ký không có thông tin liên hệ, nên thiếu
		// cái này thì lần gửi nào cũng hỏng chứ không phải hỏng lúc khởi động.
		logger.Fatal("VAPID_SUBJECT is required when VAPID keys are set")
	}

	logger.Infoln("database connection pool establised")
	store := store.NewStorage(db)

	app := &application{
		config:        cfg,
		store:         store,
		logger:        logger,
		mailer:        mailClient,
		authenticator: authenticator,
		avatars:       avatars,
		postImages:    postImages,
		chatImages:    chatImages,
		hub:           realtime.New(),
	}

	mux := app.mount()
	logger.Fatal(app.run(mux))
}
