package main

import (
	"net/http"
	"net/url"
	"time"

	"github.com/annguyen0511/social/docs" // This is required to generate swagger docs
	"github.com/annguyen0511/social/internal/auth"
	"github.com/annguyen0511/social/internal/mailer"
	"github.com/annguyen0511/social/internal/realtime"
	"github.com/annguyen0511/social/internal/store"
	"github.com/annguyen0511/social/internal/upload"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	httpSwagger "github.com/swaggo/http-swagger/v2"
	"go.uber.org/zap"
)

type application struct {
	config        config
	store         store.Storage
	logger        *zap.SugaredLogger
	mailer        mailer.Client
	authenticator auth.Authenticator
	avatars       *upload.Store
	postImages    *upload.Store
	chatImages    *upload.Store
	hub           *realtime.Hub
}

type config struct {
	addr     string
	dbConfig dbConfig
	env      string
	apiURL   string
	mail     mailConfig
	push     pushConfig

	// CIDRs of the reverse proxies in front of the API. Empty means none, and
	// the TCP peer is taken as the client.
	//
	// Dải CIDR của các reverse proxy đứng trước API. Rỗng nghĩa là không có,
	// và đầu bên kia của kết nối TCP được coi là client.
	trustedProxies []string
	auth           authConfig
	// corsOrigins lists the browser origins allowed to call the API. The
	// frontend runs on another port, so without this every request from it is
	// blocked before the handler ever runs.
	//
	// corsOrigins liệt kê các origin trình duyệt được phép gọi API. Frontend
	// chạy ở cổng khác, nên thiếu phần này thì mọi request từ nó bị chặn
	// trước cả khi handler chạy.
	corsOrigins []string
	// uploadDir is where avatar files are written. It sits outside the
	// repository tree by default, so a stray upload never ends up in a commit.
	//
	// uploadDir là nơi ghi các file avatar. Mặc định nó nằm ngoài cây mã nguồn,
	// để một file tải lên không bao giờ lọt vào commit.
	uploadDir string
}

type authConfig struct {
	secret string
	issuer string
	exp    time.Duration
}

type mailConfig struct {
	exp       time.Duration
	fromEmail string
	fromName  string
	sendGrid  sendGridConfig
	smtp      smtpConfig
	// frontendURL is where the activation link points. The API endpoint is a
	// PUT, which a mail client cannot follow, so the link goes to a page that
	// calls it.
	//
	// frontendURL là nơi đường dẫn kích hoạt trỏ tới. Endpoint của API là PUT
	// mà trình đọc mail không gọi được, nên link trỏ tới một trang rồi trang
	// đó gọi API.
	frontendURL string
}

// pushConfig holds the VAPID key pair push notifications are signed with.
// Empty keys switch push off. Generate a pair with `go run ./cmd/vapid`.
//
// pushConfig giữ cặp khoá VAPID dùng để ký thông báo đẩy. Khoá rỗng thì tắt
// push. Tạo một cặp bằng `go run ./cmd/vapid`.
type pushConfig struct {
	publicKey  string
	privateKey string
	// An email address or https URL push services can reach the sender at.
	// Một địa chỉ email hoặc URL https mà dịch vụ push dùng để liên hệ.
	subject string
}

type sendGridConfig struct {
	apiKey  string
	sandbox bool
}

// smtpConfig is for Gmail with an app password, or any SMTP server with TLS.
// smtpConfig dành cho Gmail với app password, hoặc bất kỳ server SMTP nào có TLS.
type smtpConfig struct {
	host     string
	port     int
	username string
	password string
}

type dbConfig struct {
	addr         string
	maxOpenConns int
	maxIdleConns int
	maxIdleTime  string
}

func (app *application) mount() *chi.Mux {
	r := chi.NewRouter()
	// A good base middleware stack
	r.Use(middleware.RequestID)

	// Behind a reverse proxy the connection always comes from the proxy, so
	// the real address has to be read from X-Forwarded-For — but only when
	// the hop that wrote it is one of ours. Trusting the header from anyone
	// would let a client claim to be any address it likes.
	//
	// Đứng sau reverse proxy thì kết nối luôn tới từ proxy, nên địa chỉ thật
	// phải đọc từ X-Forwarded-For — nhưng chỉ khi chặng ghi ra nó là của mình.
	// Tin header đó từ bất kỳ ai thì client muốn nhận là địa chỉ nào cũng được.
	if len(app.config.trustedProxies) > 0 {
		r.Use(middleware.ClientIPFromXFF(app.config.trustedProxies...))
	} else {
		r.Use(middleware.ClientIPFromRemoteAddr)
	}

	// The ClientIP middleware only stores the address in the context, while
	// middleware.Logger prints r.RemoteAddr — which behind Caddy is always
	// Caddy. Copying the resolved address across is what makes the log name
	// the person who made the request.
	//
	// Middleware ClientIP chỉ cất địa chỉ vào context, còn middleware.Logger
	// lại in r.RemoteAddr — mà đứng sau Caddy thì đó luôn là Caddy. Chép địa
	// chỉ đã xác định sang là thứ khiến log ghi đúng người đã gửi request.
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if ip := middleware.GetClientIP(r.Context()); ip != "" {
				r.RemoteAddr = ip
			}
			next.ServeHTTP(w, r)
		})
	})
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Deliberately NOT r.Use: the timeout belongs on every route except the
	// event stream, which is meant to stay open for hours. Applied at the
	// root it would cancel that request's context after a minute, and
	// nothing inside the handler can undo a deadline already on the
	// context — the route has to sit outside it instead.
	//
	// Cố tình KHÔNG dùng r.Use: giới hạn thời gian này thuộc về mọi route
	// trừ luồng sự kiện, vốn sinh ra để mở hàng giờ. Đặt ở gốc thì nó sẽ huỷ
	// context của request đó sau một phút, mà không gì bên trong handler gỡ
	// được một deadline đã nằm trên context — route buộc phải nằm ngoài nó.
	withTimeout := middleware.Timeout(60 * time.Second)

	// AllowCredentials is what lets the browser send the session cookie to
	// another origin; it forbids the "*" wildcard, so the origins must be
	// listed explicitly.
	//
	// AllowCredentials là thứ cho phép trình duyệt gửi cookie phiên sang
	// origin khác; nó cấm dùng ký tự đại diện "*", nên phải liệt kê origin ra
	// cụ thể.
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   app.config.corsOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Route("/v1", func(r chi.Router) {
		// The one route that must outlive a request timeout. It sits here,
		// before the group below applies one, and carries requireAuth of its
		// own.
		//
		// Route duy nhất phải sống lâu hơn một giới hạn thời gian request. Nó
		// nằm ở đây, trước khi group bên dưới áp giới hạn đó, và tự mang theo
		// requireAuth của riêng mình.
		r.With(app.requireAuth).Get("/events", app.eventsHandler)

		r.Group(func(r chi.Router) {
			r.Use(withTimeout)

			// Every write that may concern somebody else runs inside this, so
			// the nudges it records go out once the handler is done and the
			// transaction behind them has committed.
			//
			// Mọi lệnh ghi có thể liên quan tới người khác đều chạy bên trong
			// đây, nên các cú huých nó ghi lại được gửi đi sau khi handler xong
			// và transaction phía sau đã commit.
			r.Use(app.withEvents)

			r.Get("/health", app.healthCheckHandler)

			// Relative to /v1/swagger/index.html, so it resolves to
			// /v1/swagger/doc.json on whatever host and port serves the page.
			r.Get("/swagger/*", httpSwagger.Handler(httpSwagger.URL("doc.json")))

			// Outside requireAuth so an <img> loads on its own. See
			// serveAvatarHandler.
			//
			// Nằm ngoài requireAuth để một thẻ <img> tự tải được. Xem
			// serveAvatarHandler.
			r.Get("/uploads/avatars/{name}", app.serveAvatarHandler)

			r.Route("/authentication", func(r chi.Router) {
				r.Post("/register", app.registerHandler)
				r.Put("/activate/{token}", app.activateUserHandler)
				r.Post("/login", app.loginHandler)
				r.Post("/logout", app.logoutHandler)

				// Không nằm sau requireAuth, và đó là chủ đích: người quên mật
				// khẩu thì đúng là người không đăng nhập được.
				//
				// Not behind requireAuth, deliberately: someone who forgot their
				// password is precisely someone who cannot sign in.
				r.Post("/forgot-password", app.forgotPasswordHandler)
				r.Post("/reset-password", app.resetPasswordHandler)
			})

			r.Route("/posts", func(r chi.Router) {
				r.Use(app.requireAuth)

				r.Post("/", app.createPostHandler)
				r.Route("/{postID}", func(r chi.Router) {
					r.Use(app.postContextMiddileware)

					r.Get("/", app.getPostHandler)
					r.Get("/image/{imageName}", app.servePostImageHandler)
					r.Post("/comment", app.createCommentHandler)
					r.Get("/comments/{commentID}/replies", app.listRepliesHandler)
					r.Patch("/comments/{commentID}", app.updateCommentHandler)
					r.Delete("/comments/{commentID}", app.deleteCommentHandler)
					r.Put("/like", app.likeHandler)
					r.Delete("/like", app.unlikeHandler)
					r.Put("/save", app.saveHandler)
					r.Delete("/save", app.unsaveHandler)
					r.Put("/repost", app.repostHandler)
					r.Delete("/repost", app.unrepostHandler)
					r.Patch("/", app.updatePostHandler)
					r.Delete("/", app.deletePostHandler)
				})
			})
			r.Route("/notifications", func(r chi.Router) {
				r.Use(app.requireAuth)

				r.Get("/", app.listNotificationsHandler)
				r.Get("/unread-count", app.unreadNotificationsHandler)
				r.Put("/read", app.readAllNotificationsHandler)
				r.Put("/{notificationID}/read", app.readNotificationHandler)
			})

			r.Route("/push", func(r chi.Router) {
				r.Use(app.requireAuth)

				r.Get("/public-key", app.pushKeyHandler)
				r.Post("/subscriptions", app.subscribePushHandler)
				r.Delete("/subscriptions", app.unsubscribePushHandler)
			})

			r.Route("/conversations", func(r chi.Router) {
				r.Use(app.requireAuth)

				r.Get("/", app.listConversationsHandler)
				r.Get("/unread-count", app.unreadConversationsHandler)
				r.Post("/direct", app.openDirectConversationHandler)
				r.Post("/group", app.createGroupHandler)
				r.Route("/{conversationID}", func(r chi.Router) {
					r.Use(app.conversationContextMiddleware)

					r.Get("/", app.getConversationHandler)
					r.Patch("/", app.renameConversationHandler)
					r.Get("/messages", app.listMessagesHandler)
					r.Post("/messages", app.sendMessageHandler)
					r.Post("/messages/image", app.sendImageHandler)
					r.Get("/messages/{messageID}/image", app.serveMessageImageHandler)
					r.Post("/typing", app.typingHandler)
					r.Get("/messages/{messageID}", app.getMessageHandler)
					r.Put("/messages/{messageID}/reaction", app.reactHandler)
					r.Delete("/messages/{messageID}/reaction", app.unreactHandler)
					r.Put("/read", app.readConversationHandler)
					r.Get("/members", app.listMembersHandler)
					r.Post("/members", app.addMembersHandler)
					r.Delete("/members/{userID}", app.removeMemberHandler)
					r.Post("/leave", app.leaveConversationHandler)
				})
			})

			r.Route("/users", func(r chi.Router) {
				r.Use(app.requireAuth)
				r.Route("/{userID}", func(r chi.Router) {
					r.Use(app.userContextMiddleware)
					// Chỉ nhóm này. Nhóm /friend-ship/{userID} bên dưới cố tình
					// không có, vì lệnh gỡ chặn nằm ở đó.
					//
					// This group only. The /friend-ship/{userID} group below
					// deliberately has none, because unblocking lives there.
					r.Use(app.requireNotBlockedUser)

					r.Get("/", app.getUserHandler)
					r.Get("/posts", app.listUserPostsHandler)
					r.Get("/reposts", app.listUserRepostsHandler)
					r.Get("/followers", app.listFollowersOfUserHandler)
					r.Get("/following", app.listFollowingOfUserHandler)
				})
				r.Group(func(r chi.Router) {
					r.Get("/me", app.getCurrentUserHandler)
					r.Patch("/me", app.updateProfileHandler)
					r.Put("/me/password", app.changePasswordHandler)
					r.Post("/me/avatar", app.uploadAvatarHandler)
					r.Delete("/me/avatar", app.deleteAvatarHandler)
					r.Get("/me/saved", app.listSavedHandler)
					r.Get("/feed", app.getFeedHandler)
					r.Get("/search", app.searchUsersHandler)
					r.Get("/mentionable", app.listMentionableHandler)
				})
			})

			// The {userID} below is always the target of the action
			r.Route("/friend-ship", func(r chi.Router) {
				r.Use(app.requireAuth)

				r.Get("/followers", app.listFollowersHandler)
				r.Get("/following", app.listFollowingHandler)
				r.Get("/blocking", app.listBlockingHandler)
				r.Get("/close-friends", app.listCloseFriendsHandler)

				r.Route("/{userID}", func(r chi.Router) {
					r.Use(app.userContextMiddleware)

					r.Get("/", app.friendshipStatusHandler)

					r.Put("/follow", app.followUserHandler)
					r.Delete("/follow", app.unfollowUserHandler)

					r.Put("/block", app.blockUserHandler)
					r.Delete("/block", app.unblockUserHandler)

					r.Put("/close-friend", app.addCloseFriendHandler)
					r.Delete("/close-friend", app.removeCloseFriendHandler)
				})
			})
		})
	})
	return r
}

func (app *application) run(mux *chi.Mux) error {

	// This is required to set for swagger docs
	docs.SwaggerInfo.Version = version
	docs.SwaggerInfo.BasePath = "/v1"

	// Swagger 2.0 wants host without the scheme ("localhost:8080"), and the
	// scheme listed separately. Passing "http://localhost:8080" as the host
	// makes "Try it out" call http://http://localhost:8080/v1/...
	if u, err := url.Parse(app.config.apiURL); err == nil && u.Host != "" {
		docs.SwaggerInfo.Host = u.Host
		docs.SwaggerInfo.Schemes = []string{u.Scheme}
	}

	srv := http.Server{
		Addr:         app.config.addr,
		Handler:      mux,
		WriteTimeout: time.Second * 30,
		ReadTimeout:  time.Second * 10,
		IdleTimeout:  time.Minute,
	}

	app.logger.Infow("starting server on", "address", app.config.addr, "env", app.config.env)
	return srv.ListenAndServe()
}
