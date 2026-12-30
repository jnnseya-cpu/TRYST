// Command identity-svc runs the TRYST identity service: sign-up, passkey registration and
// account-holder-only two-factor login (docs/spec/02_Shared_Contracts.md §3.3). It also
// mounts the profile and photo API (/v1/profile*) behind the same sign-in; in production
// that API is the profile module of core-svc.
//
// Environment:
//
//	TRYST_ENV       dev | prod (default prod; prod refuses dev shortcuts)
//	RP_ID           WebAuthn relying-party ID (e.g. localhost, app.example.com)
//	RP_ORIGINS      comma-separated allowed origins (e.g. http://localhost:3000)
//	CONTACT_PEPPER  hex, >= 32 bytes in prod (HSM-held in production)
//	PORT            default 8081
//	TRUSTED_PROXIES comma-separated proxy addresses whose X-Forwarded-For is believed
//	                (the web app's proxy, the edge gateway); dev default 127.0.0.1,::1
//	RATE_LIMIT_PER_MIN requests per client address per minute (default 120)
//	DATABASE_URL_IDENTITY, DATABASE_URL_PROFILE, DATABASE_URL_KEYS
//	                PostgreSQL DSNs, one database per domain (required in prod; dev falls
//	                back to memory when unset)
//	DATA_KEK        hex, 32 bytes: key-encryption key for member data keys (KMS in
//	                production; required whenever DATABASE_URL_KEYS is set)
//	SAFETY_INTERNAL_URL  the safety service's internal API (cmd/safety-svc; D-59)
//	INTERNAL_SECRET_SAFETY, INTERNAL_SECRET_PLATFORM  hex ≥ 32 bytes: signing secrets for
//	                calls to the safety service and from it (required outside dev)
//	INTERNAL_ADDR   private listener for the safety service (default 127.0.0.1:8091)
//	STAFF_*         staff sign-in for voucher issuing (see internal/staffauth.FromEnv)
//	DATABASE_URL_COMMERCE  entitlements, Keys ledger, processed events, vouchers
//	STRIPE_SECRET_KEY, STRIPE_WEBHOOK_SECRET  payments (dev uses a local test checkout)
//	STRIPE_PRICE_<KEY>  Stripe Price id per catalogue key, e.g. STRIPE_PRICE_TRYST_PLUS
//	DSR_SIGNING_KEY hex, 32-byte Ed25519 seed for deletion completion proofs (KMS in
//	                production; required outside dev)
//	VAPID_PRIVATE_KEY base64url P-256 scalar for content-free Web Push; VAPID_SUBJECT
//	                mailto: or https contact for push services (push is off without a key
//	                outside dev)
//	SMTP_HOST, SMTP_PORT (465), SMTP_USER, SMTP_PASSWORD, OTP_EMAIL_FROM  sign-up codes and
//	                trusted-contact alerts by email through a mailbox (e.g. smtp.hostinger.com)
//	POSTMARK_SERVER_TOKEN  the same through Postmark instead
//	Without TWILIO_*, sign-up and trusted contacts take email addresses only.
//	TWILIO_ACCOUNT_SID, TWILIO_AUTH_TOKEN, TWILIO_MESSAGING_SERVICE (or TWILIO_FROM)
//	                sign-up codes by SMS. Production needs at least one channel.
//	LIVENESS_URL, LIVENESS_API_KEY, LIVENESS_SECRET  identity provider gateway for the B2
//	                login face check and photo face match (fail closed without it)
//	SIGHTENGINE_USER, SIGHTENGINE_SECRET, PHOTODNA_KEY  photo checks; without all of them
//	                (and LIVENESS_URL) every photo waits for a person
//	ARC_URL, ARC_API_KEY, ARC_SECRET  the alarm-receiving centre (safety line, Panic). Optional
//	                (D-74): without it the safety line is hidden and trusted contacts are alerted
//	METRICS_ADDR    internal listener for /metrics (default 127.0.0.1:9090); never public
//	SALE_ITEMS      catalogue keys on sale, comma-separated, or "all" (default: TRYST+
//	                monthly and annual only; D-60)
//	ASSURANCE_URL, ASSURANCE_API_KEY, ASSURANCE_SECRET, ASSURANCE_CALLBACK_SECRET  the
//	                identity/age provider (required in prod; D-61)
//	ASSURANCE_CERTS JSON certification records, e.g. [{"name":"idv","certs":[{"scheme":
//	                "pad_iso30107_3_level2","lab":"iBeta","evidence":"ref","valid_until":
//	                "2027-06-30T00:00:00Z"}]}]; checks are refused while none is valid (G-NG-4)
//	ANCHOR_PEPPER   hex ≥ 32 bytes: keys one-way document codes (HSM in production)
//	PUBLIC_URL      member site origin for checkout return links (default first RP origin)
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jnnseya-cpu/tryst/backend/internal/opsguard"

	"github.com/jnnseya-cpu/tryst/backend/internal/assurance"
	"github.com/jnnseya-cpu/tryst/backend/internal/commercesvc"
	"github.com/jnnseya-cpu/tryst/backend/internal/comms"
	"github.com/jnnseya-cpu/tryst/backend/internal/consent"
	"github.com/jnnseya-cpu/tryst/backend/internal/dsr"
	"github.com/jnnseya-cpu/tryst/backend/internal/gate"
	"github.com/jnnseya-cpu/tryst/backend/internal/growthsignals"
	"github.com/jnnseya-cpu/tryst/backend/internal/identity"
	"github.com/jnnseya-cpu/tryst/backend/internal/metrics"
	"github.com/jnnseya-cpu/tryst/backend/internal/notify"
	"github.com/jnnseya-cpu/tryst/backend/internal/outbound"
	"github.com/jnnseya-cpu/tryst/backend/internal/outbox"
	"github.com/jnnseya-cpu/tryst/backend/internal/payments"
	"github.com/jnnseya-cpu/tryst/backend/internal/profilesvc"
	"github.com/jnnseya-cpu/tryst/backend/internal/safetysvc"
	"github.com/jnnseya-cpu/tryst/backend/internal/staffauth"
	"github.com/jnnseya-cpu/tryst/backend/internal/store"
	"github.com/jnnseya-cpu/tryst/backend/internal/svcauth"
	"github.com/jnnseya-cpu/tryst/backend/internal/svcenv"
	"github.com/jnnseya-cpu/tryst/backend/internal/vendors"
)

type logSender struct{}

// Send logs that a code was issued without logging the code or the contact (dev only; the
// code is returned in X-Dev-OTP in dev).
func (logSender) Send(contact, _ string) error {
	log.Printf("otp issued (dev sender)")
	comms.Default.Record("account.signup_code", comms.Email, comms.Sandbox, "dev log", "contact", contact, false)
	return nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// openStore connects to the database named by envVar. Production refuses to run without
// it; development falls back to memory (data is lost on restart) and says so.
func openStore(ctx context.Context, mode, envVar string) store.Store {
	dsn := os.Getenv(envVar)
	if dsn == "" {
		if mode != "dev" {
			log.Fatalf("%s is required in production", envVar)
		}
		log.Printf("DEV MODE: %s not set; using memory (lost on restart)", envVar)
		return store.NewMemory()
	}
	p, err := store.OpenPostgres(ctx, dsn)
	if err != nil {
		log.Fatalf("%s: %v", envVar, err)
	}
	return p
}

func openVault(mode string, keys store.Store) *store.Vault {
	kek, err := hex.DecodeString(os.Getenv("DATA_KEK"))
	if err != nil || len(kek) != 32 {
		if mode != "dev" {
			log.Fatal("DATA_KEK (hex, 32 bytes) is required in production")
		}
		kek = make([]byte, 32)
		_, _ = rand.Read(kek)
		log.Printf("DEV MODE: DATA_KEK not set; using a random key (stored photos unreadable after restart)")
	}
	v, err := store.NewVault(keys, kek)
	if err != nil {
		log.Fatal(err)
	}
	return v
}

// app is the wired service set, shared by the server and the admin commands.
type app struct {
	mode string
	srv  *identity.Server
	prof *profilesvc.Service
	// signals is the outbox of on-device safety signals for the safety service.
	signals    *outbox.Box
	signalKick chan struct{}
	toSafety   *svcauth.Client
	commerce   *commercesvc.Service
	notifier   *notify.Service
	rights     *dsr.Service
	consents   *consent.Ledger
	stores     map[string]store.Store // by database name, for readiness and admin
	vault      *store.Vault
	mailer     outbound.Mailer // nil when no mailbox is configured (dev)
	activity   *growthsignals.Counters
}

func main() {
	// Container health check (the runtime image has no shell or curl).
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		c := &http.Client{Timeout: 3 * time.Second}
		resp, err := c.Get("http://127.0.0.1:" + env("PORT", "8081") + "/readyz")
		if err != nil || resp.StatusCode != 200 {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if len(os.Args) > 2 && os.Args[1] == "admin" {
		svcenv.Lock = svcenv.AdminLock(os.Args[2]) // read-only commands run beside the live service
	}
	a := build()
	if len(os.Args) > 1 && os.Args[1] == "admin" {
		os.Exit(runAdmin(a, os.Args[2:]))
	}
	serve(a)
}

// build reads the environment and wires every service. It starts nothing.
func build() *app {
	mode := env("TRYST_ENV", "prod")
	cfg := identity.Config{
		RPID:          env("RP_ID", "localhost"),
		RPDisplayName: "Member services", // neutral: shown in the device's passkey manager
		RPOrigins:     strings.Split(env("RP_ORIGINS", "http://localhost:3000"), ","),
		Env:           mode,
	}
	if v := os.Getenv("TRUSTED_PROXIES"); v != "" {
		cfg.TrustedProxies = strings.Split(v, ",")
	} else if mode == "dev" {
		cfg.TrustedProxies = []string{"127.0.0.1", "::1"}
	}
	if v := os.Getenv("RATE_LIMIT_PER_MIN"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			log.Fatal("RATE_LIMIT_PER_MIN must be a positive number")
		}
		cfg.RateLimitPerMin = n
	}
	if p := os.Getenv("CONTACT_PEPPER"); p != "" {
		b, err := hex.DecodeString(p)
		if err != nil {
			log.Fatal("CONTACT_PEPPER must be hex")
		}
		cfg.ContactPepper = b
	}
	if mode == "dev" {
		cfg.Liveness = identity.DevLiveness{}
		cfg.DevBirthYM = os.Getenv("DEV_BIRTH_YM") // tests only; dev members verify through the stand-in provider
		cfg.Sender = logSender{}
		if cfg.ContactPepper == nil {
			cfg.ContactPepper = []byte("dev-only-pepper")
		}
		log.Printf("DEV MODE: liveness auto-approves and OTPs are returned in X-Dev-OTP. Never use in production.")
	}
	out := otpSender()
	if out != nil {
		cfg.Sender = out
	} else if mode != "dev" {
		log.Fatal("sign-up codes can't be delivered: set SMTP_* (a mailbox such as Hostinger's), POSTMARK_SERVER_TOKEN and/or TWILIO_* (see the header of this file)")
	}
	cfg.EmailOnly = mode != "dev" && !out.Phones()
	idGateway := gateway("LIVENESS")
	if idGateway != nil {
		cfg.Liveness = &vendors.Liveness{G: idGateway}
	}
	// Identity and age assurance (V1/V2, D-61).
	if ag := gateway("ASSURANCE"); ag != nil {
		sec := os.Getenv("ASSURANCE_CALLBACK_SECRET")
		if len(sec) < 32 {
			log.Fatal("ASSURANCE_CALLBACK_SECRET (≥ 32 characters) is required with ASSURANCE_URL")
		}
		cfg.Assurance = &vendors.Assurance{G: ag, CallbackSecret: sec, ProviderName: env("ASSURANCE_PROVIDER", "assurance")}
		cfg.AssuranceRoute = assuranceRoute()
	} else if mode == "dev" {
		cfg.Assurance = identity.DevAssurance{}
		log.Printf("DEV MODE: identity and age checks use a local stand-in (/verify/dev). Never use in production.")
	} else {
		log.Fatal("ASSURANCE_URL is required in production: nobody can be verified without the identity provider (D-61)")
	}
	cfg.AssuranceReturnURL = env("PUBLIC_URL", cfg.RPOrigins[0]) + "/verify"
	cfg.RecoveryReturnURL = env("PUBLIC_URL", cfg.RPOrigins[0]) + "/recover"
	cfg.LivenessReturnURL = env("PUBLIC_URL", cfg.RPOrigins[0]) + "/liveness-done"
	if v := os.Getenv("ANCHOR_PEPPER"); v != "" {
		b, err := hex.DecodeString(v)
		if err != nil || len(b) < 32 {
			log.Fatal("ANCHOR_PEPPER must be hex, ≥ 32 bytes")
		}
		cfg.AnchorPepper = b
	}
	ctx := context.Background()
	idStore := openStore(ctx, mode, "DATABASE_URL_IDENTITY")
	svcenv.SingleInstance(ctx, idStore, "tryst-identity-svc") // state is in memory: one copy only
	profStore := openStore(ctx, mode, "DATABASE_URL_PROFILE")
	keyStore := openStore(ctx, mode, "DATABASE_URL_KEYS")
	vault := openVault(mode, keyStore)
	cfg.Persist = idStore
	// Notifications are created after identity (they authenticate through it); producers
	// reach them through this indirection.
	var notifier *notify.Service
	notifyFn := func(account, kind, link string) {
		if notifier != nil {
			notifier.Notify(account, kind, link)
		}
	}
	cfg.Notify = notifyFn
	// The consent ledger lives with the profile data (core-svc, 03 §11). Identity records the
	// conduct declaration in it and reads biometric_login before the face check.
	var consents *consent.Ledger
	cfg.Consent = func(account, kind, version string) {
		if _, err := consents.Append(context.Background(), account, kind, true, version); err != nil {
			log.Printf("consent append failed: %v", err)
		}
	}
	cfg.ConsentGranted = func(account, kind string) bool { return consents.Granted(account, kind) }
	var prof *profilesvc.Service
	cfg.OnLock = func(account string, locked bool) { prof.Lock(account, locked) }
	// When every session ends (burn, emergency lock, recovery, ban, erasure) the old devices'
	// message keys go too, so a lost or seized phone stops receiving new messages (D-76).
	cfg.OnSessionsRevoked = func(account string) {
		if prof != nil {
			prof.ClearDeviceKeys(account)
		}
	}
	srv, err := identity.New(cfg, identity.NewStore())
	if err != nil {
		log.Fatal(err)
	}
	consents, err = consent.New(ctx, profStore, func(r *http.Request) (string, bool) {
		a, ok := srv.Authenticate(r)
		return a.ID, ok
	})
	if err != nil {
		log.Fatal(err)
	}
	var mod profilesvc.Moderator = profilesvc.NoModerator{}
	if u, sec, pd := os.Getenv("SIGHTENGINE_USER"), os.Getenv("SIGHTENGINE_SECRET"), os.Getenv("PHOTODNA_KEY"); u != "" && sec != "" && pd != "" && idGateway != nil {
		mod = &vendors.PhotoModerator{Sightengine: &vendors.Sightengine{User: u, Secret: sec}, PhotoDNA: &vendors.PhotoDNA{Key: pd}, Faces: idGateway}
	} else if mode == "dev" {
		mod = profilesvc.DevModerator{}
		log.Printf("DEV MODE: photo moderation vendors are simulated; AI-label checks run for real.")
	}
	prof, err = profilesvc.NewWithStore(srv, mod, mode, profStore, vault)
	if err != nil {
		log.Fatal(err)
	}
	prof.Notify = notifyFn
	activity := growthsignals.New(ctx, profStore, nil) // weekly counts by city only (D-73)
	if kek, err := hex.DecodeString(os.Getenv("DATA_KEK")); err == nil && len(kek) == 32 {
		m := hmac.New(sha256.New, kek) // the weekly dedup key is derived, never stored (D-76)
		m.Write([]byte("tryst-growth-counters/v1"))
		activity.SetSecret(m.Sum(nil))
	}
	prof.Activity = activity
	prof.Consent = consents.Granted
	prof.EmailOnlyAlerts = mode != "dev" && !out.Phones()
	prof.ShieldKeyOf, prof.BlindShield = srv.ShieldKeyOf, srv.BlindShield
	consents.OnChange = prof.ConsentChanged
	notifier = openNotify(mode, srv, profStore)
	if arc := gateway("ARC"); arc != nil {
		if out == nil {
			log.Fatal("the safety line needs a message channel for trusted contacts (SMTP_*, POSTMARK_* or TWILIO_*)")
		}
		prof.Alerts = &vendors.ARCAlerting{ARC: arc, Contact: out}
	} else if mode != "dev" {
		// No alarm centre contracted (D-74): the safety line is hidden and never claimed;
		// missed check-ins, duress and Panic alert the trusted contact, and Panic shows 999.
		if out == nil {
			log.Fatal("meet safety needs a message channel for trusted contacts (SMTP_*, POSTMARK_* or TWILIO_*)")
		}
		prof.Alerts = &vendors.ContactAlerting{Contact: out}
		prof.NoSafetyLine = true
		log.Printf("no alarm-receiving centre configured (ARC_URL): the safety line is hidden; trusted contacts are alerted")
	} else {
		prof.Alerts = &profilesvc.LogAlerting{}
		log.Printf("DEV MODE: safety alerts go to the log, not to real contacts or the alarm-receiving centre.")
	}
	// Staff sign-in (voucher issuing here; the moderator console is the safety service's).
	staff, err := staffauth.FromEnv(mode, os.Getenv)
	if err != nil {
		log.Fatal(err)
	}

	// The safety service is standalone (D-59). Signals from conversations go to it through
	// a durable outbox in the profile database; data rights reach it over its internal API.
	toSafety := &svcauth.Client{BaseURL: svcenv.Env("SAFETY_INTERNAL_URL", devOnly(mode, "SAFETY_INTERNAL_URL", "http://127.0.0.1:8092")),
		Caller: "profile", Secret: svcenv.InternalSecret(mode, "INTERNAL_SECRET_SAFETY")}
	signals := &outbox.Box{Name: "signals", St: profStore, Send: func(ctx context.Context, m outbox.Message) error {
		return toSafety.Do(ctx, "POST", "/internal/v1/signals", m.Payload, nil)
	}}
	signalKick := make(chan struct{}, 1)
	prof.OnSignal = func(threadID, reporter, subject, kind string) {
		id := make([]byte, 12)
		_, _ = rand.Read(id)
		if err := signals.Add(context.Background(), map[string]string{"id": "sg_" + hex.EncodeToString(id), "thread_id": threadID,
			"reporter": reporter, "subject": subject, "kind": kind}); err != nil {
			log.Printf("queue safety signal failed: %v", err)
		}
		select {
		case signalKick <- struct{}{}:
		default:
		}
	}
	safetyPart := safetysvc.RemotePart{C: toSafety}

	commerceStore := openStore(ctx, mode, "DATABASE_URL_COMMERCE")
	commerce := openCommerce(mode, srv, staff, cfg.RPOrigins[0], notifyFn, commerceStore)
	prof.Plan = func(account string) string { return commerce.Entitled(account).Plan }
	prof.SpendKeys, prof.RefundKeys = commerce.SpendKeys, commerce.RefundKeys

	// Data rights: export and erasure. Order matters: the profile part destroys the member's
	// data key and removes them from discovery first; identity goes last.
	seed, err := hex.DecodeString(os.Getenv("DSR_SIGNING_KEY"))
	if err != nil || len(seed) != 32 {
		if mode != "dev" {
			log.Fatal("DSR_SIGNING_KEY (hex, 32 bytes) is required in production")
		}
		seed = make([]byte, 32)
		_, _ = rand.Read(seed)
		log.Printf("DEV MODE: DSR_SIGNING_KEY not set; deletion proofs use a temporary key")
	}
	rights, err := dsr.New(func(r *http.Request) (string, bool) {
		a, ok := srv.Authenticate(r)
		return a.ID, ok
	}, idStore, seed, prof, safetyPart, commerce, notifier, consents, srv)
	if err != nil {
		log.Fatal(err)
	}
	// The erasure ledger lives in its own database with its own backups: after any restore,
	// erasures newer than the backup are applied again (admin reapply-erasures, D-57).
	ledger := openStore(ctx, mode, "DATABASE_URL_LEDGER")
	rights.Ledger = ledger
	rights.StepUp = srv.StepUpOK
	var mailer outbound.Mailer
	if out != nil {
		mailer = out.Email
	}
	return &app{mailer: mailer, mode: mode, srv: srv, prof: prof, commerce: commerce, notifier: notifier, rights: rights, vault: vault, consents: consents,
		signals: signals, signalKick: signalKick, toSafety: toSafety, activity: activity,
		stores: map[string]store.Store{"identity": idStore, "profile": profStore, "keys": keyStore, "commerce": commerceStore, "ledger": ledger}}
}

// serve runs the HTTP server, background sweeps and the metrics listener.
func serve(a *app) {
	mode, prof, notifier, rights := a.mode, a.prof, a.notifier, a.rights
	go func() { // deliver safety signals now, and every 15 s whatever failed
		t := time.NewTicker(15 * time.Second)
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			a.signals.Deliver(ctx)
			cancel()
			select {
			case <-a.signalKick:
			case <-t.C:
			}
		}
	}()
	// Internal API (private listener, signed calls only): the safety service, and the growth
	// service on its one aggregates path (D-73).
	internal := svcenv.Verifiers(mode, map[string]string{"safety": "INTERNAL_SECRET_PLATFORM", "growth": "INTERNAL_SECRET_GROWTH"})
	svcenv.ServeInternal(svcenv.Env("INTERNAL_ADDR", "127.0.0.1:8091"),
		internal.Wrap(byCaller(internalAPI(a.srv, prof, notifier, a.mailer), growthAPI(a.activity))))
	go func() {
		for range time.Tick(time.Minute) {
			rights.Sweep(context.Background())
		}
	}()
	go func() { // expired sign-in state, idle sessions (D-76)
		for range time.Tick(identity.SweepEvery) {
			a.srv.Sweep(context.Background())
		}
	}()
	go func() {
		for range time.Tick(30 * time.Second) {
			prof.SweepSafety(context.Background())
		}
	}()
	go func() {
		for range time.Tick(time.Hour) {
			prof.SweepMessages(context.Background())
			prof.SweepRetention(context.Background()) // area history 14 d, daily list 1 day (02 §7)
		}
	}()
	root := routes(a)

	m := metrics.Default
	m.Help("tryst_http_requests_total", "Requests by route shape, method and status.")
	m.Help("tryst_safety_alert_failures_total", "Safety alerts that could not be delivered after a retry.")
	m.Help("tryst_erasure_seconds", "Account erasure duration (NFR-01: < 60 s p99).")
	m.Help("tryst_consent_chains_broken", "Consent ledger chains failing hash verification (should always be 0).")
	m.Gauge("tryst_consent_chains_broken", func() float64 { _, broken := a.consents.VerifyAll(); return float64(broken) })
	m.Gauge("tryst_outbox_pending", func() float64 { return float64(a.signals.Pending(context.Background())) })
	go func() {
		mux := http.NewServeMux()
		mux.Handle("GET /metrics", m.Handler())
		ms := &http.Server{Addr: env("METRICS_ADDR", "127.0.0.1:9090"), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
		if err := ms.ListenAndServe(); err != nil {
			log.Printf("metrics listener: %v", err)
		}
	}()

	addr := ":" + env("PORT", "8081")
	log.Printf("identity-svc (%s) listening on %s", mode, addr)
	hs := &http.Server{Addr: addr, Handler: m.Middleware(apiHeaders(root)), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 60 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second}

	// Graceful shutdown (container stop, deploys): stop taking requests, finish in-flight
	// ones, and let dispatched safety alerts and pushes complete.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	drained := make(chan struct{})
	go func() {
		<-stop
		log.Printf("shutting down")
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		_ = hs.Shutdown(ctx) // returns when in-flight requests are done
		prof.WaitAlerts()
		notifier.Wait()
		close(drained)
	}()
	if err := hs.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
	<-drained
}

// openCommerce builds the commerce service: Stripe when configured, the local test checkout
// in dev, and no processor otherwise (purchases answer 503 until Stripe is approved).
func openCommerce(mode string, members *identity.Server, staff staffauth.Auth, origin string, notifyFn func(string, string, string), st store.Store) *commercesvc.Service {
	cfg := commercesvc.Config{Members: members, Store: st, Env: mode, OnSale: saleItems(), MinTier: gate.V1, Notify: notifyFn,
		StaffLead: func(r *http.Request) (string, bool) {
			st, ok := staff.Authenticate(r)
			if !ok {
				return "", false
			}
			for _, role := range st.Roles {
				if role == "lead" {
					return st.ID, true
				}
			}
			return "", false
		}}
	var stripe *payments.Stripe
	if key := os.Getenv("STRIPE_SECRET_KEY"); key != "" {
		public := env("PUBLIC_URL", origin)
		stripe = &payments.Stripe{SecretKey: key, WebhookSecret: os.Getenv("STRIPE_WEBHOOK_SECRET"), Prices: map[string]payments.StripePrice{},
			SuccessURL: public + "/billing?done=1", CancelURL: public + "/billing"}
		if stripe.WebhookSecret == "" {
			log.Fatal("STRIPE_WEBHOOK_SECRET is required with STRIPE_SECRET_KEY")
		}
		for _, it := range commercesvc.Catalogue {
			if id := os.Getenv("STRIPE_PRICE_" + strings.ToUpper(it.Key)); id != "" {
				stripe.Prices[it.Key] = payments.StripePrice{PriceID: id, Subscription: it.Period != ""}
			}
		}
		cfg.Provider = stripe
	} else if mode == "dev" {
		cfg.Provider = commercesvc.NewDevProvider()
		cfg.MinTier = gate.V0
		log.Printf("DEV MODE: payments use a local test checkout; no money moves.")
	} else {
		log.Printf("STRIPE_SECRET_KEY not set: purchases are unavailable (503) until payments are configured.")
	}
	svc, err := commercesvc.New(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if stripe != nil {
		stripe.SubscriptionFor = svc.SubscriptionFor
	}
	return svc
}

// openNotify builds the notification service. Push needs a VAPID key; dev generates one.
func openNotify(mode string, members *identity.Server, st store.Store) *notify.Service {
	var push notify.Pusher
	var key *ecdsa.PrivateKey
	var err error
	if v := os.Getenv("VAPID_PRIVATE_KEY"); v != "" {
		if key, err = notify.ParseVAPIDKey(v); err != nil {
			log.Fatal(err)
		}
	} else if mode == "dev" {
		key, _ = notify.GenerateVAPIDKey()
		log.Printf("DEV MODE: VAPID_PRIVATE_KEY not set; push subscriptions won't survive a restart")
	} else {
		log.Printf("VAPID_PRIVATE_KEY not set: push notifications are unavailable (in-app notices still work)")
	}
	if key != nil {
		push = &notify.WebPush{Key: key, Subject: env("VAPID_SUBJECT", "mailto:privacy@example.invalid"), AllowHost: notify.HostAllowed(notify.DefaultPushHosts)}
	}
	n, err := notify.New(members, st, push)
	if err != nil {
		log.Fatal(err)
	}
	return n
}

// otpSender returns the configured email/SMS sender, or nil if none is configured.
func otpSender() *outbound.Sender {
	var out outbound.Sender
	from := env("OTP_EMAIL_FROM", "Member services <codes@example.invalid>")
	if t := os.Getenv("POSTMARK_SERVER_TOKEN"); t != "" {
		out.Email = &outbound.Postmark{Token: t, From: from}
	} else if h := os.Getenv("SMTP_HOST"); h != "" {
		m := &outbound.SMTP{Host: h, Port: env("SMTP_PORT", "465"), User: os.Getenv("SMTP_USER"), Password: os.Getenv("SMTP_PASSWORD"), From: from}
		if m.User == "" || m.Password == "" {
			log.Fatal("SMTP_HOST needs SMTP_USER and SMTP_PASSWORD")
		}
		out.Email = m
	}
	if sid := os.Getenv("TWILIO_ACCOUNT_SID"); sid != "" {
		out.SMS = &outbound.Twilio{AccountSID: sid, AuthToken: os.Getenv("TWILIO_AUTH_TOKEN"),
			MessagingService: os.Getenv("TWILIO_MESSAGING_SERVICE"), From: os.Getenv("TWILIO_FROM")}
		if out.SMS.AuthToken == "" || (out.SMS.MessagingService == "" && out.SMS.From == "") {
			log.Fatal("TWILIO_ACCOUNT_SID needs TWILIO_AUTH_TOKEN and TWILIO_MESSAGING_SERVICE or TWILIO_FROM")
		}
	}
	if out.Email == nil && out.SMS == nil {
		return nil
	}
	return &out
}

// gateway reads a vendor gateway from <PREFIX>_URL, _API_KEY and _SECRET.
func gateway(prefix string) *vendors.Gateway {
	u := os.Getenv(prefix + "_URL")
	if u == "" {
		return nil
	}
	if !strings.HasPrefix(u, "https://") || os.Getenv(prefix+"_SECRET") == "" {
		log.Fatalf("%s_URL must be https and %s_SECRET is required", prefix, prefix)
	}
	return &vendors.Gateway{BaseURL: u, APIKey: os.Getenv(prefix + "_API_KEY"), Secret: os.Getenv(prefix + "_SECRET")}
}

// routes is the public HTTP surface. Every route here is covered by the route security
// test (routes_test.go), driven from the OpenAPI contracts.
func routes(a *app) *http.ServeMux {
	srv, rights, stores := a.srv, a.rights, a.stores
	// Identity's per-address limit covers only its own routes: profile, commerce and notices
	// get a per-account limit of their own.
	lim := profilesvc.NewAccountLimit(srv, 0)
	prof, commerce, notifier := lim.Wrap(a.prof), lim.Wrap(a.commerce), lim.Wrap(a.notifier)
	root := http.NewServeMux()
	root.Handle("/v1/profile", prof)
	root.Handle("/v1/profile/", prof)
	root.Handle("/v1/tonight", prof)
	root.Handle("/v1/tonight/", prof)
	root.Handle("/v1/threads", prof)
	root.Handle("/v1/threads/", prof)
	root.Handle("/v1/devices/", prof)
	root.Handle("/v1/meets/", prof)
	root.Handle("/v1/safety/", prof)
	// Reports, appeals, standing and the moderator console are served by the safety
	// service (cmd/safety-svc); the web proxy routes them there.
	root.Handle("/ops/v1/vouchers", opsguard.RefuseFrom(os.Getenv("OPS_REFUSE_FROM"), opsguard.Wrap(commerce))) // D-76: no cross-site posts
	root.Handle("/v1/consents", a.consents)
	for _, p := range []string{"/v1/intake/", "/v1/slate", "/v1/slate/", "/v1/pass", "/v1/save", "/v1/intent", "/v1/intents",
		"/v1/intents/", "/v1/handshake/", "/v1/envoy/", "/v1/couple", "/v1/couple/"} {
		root.Handle(p, prof) // introductions and couples (FR-128)
	}
	root.Handle("/v1/discretion", prof)
	root.Handle("/v1/discretion/", prof)
	root.Handle("/v1/account/pause", prof)
	root.Handle("/v1/account/vanish", prof)
	root.Handle("/v1/account/resume", prof)
	root.Handle("/v1/account", rights)
	root.Handle("/v1/account/export", rights)
	root.Handle("/v1/deletion-proofs/", rights)
	root.Handle("/v1/notices", notifier)
	root.Handle("/v1/notices/", notifier)
	root.Handle("/v1/notifications/", notifier)
	for _, p := range []string{"/v1/entitlements", "/v1/deposit", "/v1/keys/", "/v1/subscription", "/v1/subscription/", "/v1/vouchers/", "/v1/billing/"} {
		root.Handle(p, commerce)
	}
	root.Handle("/", srv)
	// Readiness: every database answers.
	root.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		for name, st := range stores {
			if p, ok := st.(interface{ Ping(context.Context) error }); ok {
				if err := p.Ping(ctx); err != nil {
					log.Printf("readyz: %s database unreachable", name)
					http.Error(w, "not ready", http.StatusServiceUnavailable)
					return
				}
			}
		}
		_, _ = w.Write([]byte("ok"))
	})

	return root
}

// apiHeaders is the shared API response policy (svcenv.APIHeaders).
func apiHeaders(next http.Handler) http.Handler { return svcenv.APIHeaders(next) }

// devOnly returns def in dev; in production the variable must be set.
func devOnly(mode, envVar, def string) string {
	if mode != "dev" && os.Getenv(envVar) == "" {
		log.Fatalf("%s is required in production", envVar)
	}
	return def
}

// saleItems reads SALE_ITEMS (comma-separated catalogue keys, or "all"); the default is
// the launch catalogue (D-60).
func saleItems() map[string]bool {
	v := os.Getenv("SALE_ITEMS")
	if v == "all" {
		return nil
	}
	keys := commercesvc.LaunchSaleItems
	if v != "" {
		keys = strings.Split(v, ",")
	}
	out := map[string]bool{}
	for _, k := range keys {
		out[strings.TrimSpace(k)] = true
	}
	return out
}

// assuranceRoute refuses identity checks unless a provider holds a valid presentation-attack
// certificate, and (until the native apps exist) an injection-attack one too, since web
// capture needs it (internal/assurance; D-44, D-49).
func assuranceRoute() func() error {
	providers, err := assurance.ParseRecords(os.Getenv("ASSURANCE_CERTS"))
	if err != nil {
		log.Fatal("ASSURANCE_CERTS: ", err)
	}
	if _, err := assurance.Choose(providers, assurance.Web, time.Now()); err != nil {
		log.Printf("WARNING: no certified identity provider on record (ASSURANCE_CERTS): verification is refused until one is")
	}
	return func() error {
		route, err := assurance.Choose(providers, assurance.Web, time.Now())
		if err != nil {
			return err
		}
		if route.HandOff {
			return errors.New("web capture needs an injection-attack certificate until the native apps ship")
		}
		return nil
	}
}
